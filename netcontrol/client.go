package netcontrol

import (
	"bufio"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"fynescope/control"
	"fynescope/genericps"
	"fynescope/settings"
)

type analogueOffsetKey struct {
	voltageRange int
	coupling     genericps.Coupling
}

type analogueOffsetVal struct {
	max float32
	min float32
}

// Client implements control.ScopeController over a TCP connection to a netcontrol.Server.
// All fire-and-forget commands are encoded and sent immediately.
// Synchronous queries block until the matching ResponseMessage arrives (keyed by request ID).
type Client struct {
	conn net.Conn
	br   *bufio.Reader
	bw   *bufio.Writer
	enc  *gob.Encoder
	dec  *gob.Decoder

	// nextID is used to generate unique command IDs for synchronous RPCs.
	nextID atomic.Uint64

	// cachedInterval stores the most recently received sampling interval in float64 bits.
	cachedInterval atomic.Uint64

	// scopeModel caches the active hardware model family.
	scopeModel atomic.Uint32

	// Fast atomic caches for frequently polled client state.
	streamEnabledKnown atomic.Bool
	streamEnabled      atomic.Bool
	maxSamplingRate    atomic.Uint32
	isDemoKnown        atomic.Bool
	isDemo             atomic.Bool

	// info caches the device variant / identification string.
	infoMu sync.RWMutex
	info   string

	// cacheMu protects structured hardware metadata caches.
	cacheMu          sync.RWMutex
	channelRanges    map[genericps.ChannelId][]int32
	analogueOffsets  map[analogueOffsetKey]analogueOffsetVal
	minMaxKnown      bool
	minVal, maxVal   int32
	etsLimitsKnown   bool
	etsMaxInterleave int16
	etsMaxCycles     int16
	batchSerialKnown bool
	batchSerial      string

	// mu guards the encoder (writes) and the pending map.
	mu      sync.Mutex
	pending map[uint64]chan *ResponseMessage

	// Callbacks registered by the GUI layer.
	cbMu               sync.RWMutex
	refreshCallback    func(buffers [][]int16, buffersMin [][]int16, digitalBuffers [][]int16, startTimeOffset int64, xRoundError float64, samplingTimeInterval float64)
	refreshEtsCallback func(buffers [][]int16, etsOutBuffer []int64, xRoundError float64, samplingTimeInterval float64)
	bufferCallback     func(size int)
	etsBufferCallback  func(size int)
	displayStatus      func(s string, errorType control.ScopeError)
	triggerStateCb     func(triggered bool)

	telemetryCh    chan func()
	frameMu        sync.Mutex
	pendingFrameFn func()
	frameNotify    chan struct{}
	closed         chan struct{}
	closeOnce      sync.Once
}

// Dial connects to a netcontrol.Server at addr and returns a ready-to-use Client.
// A background goroutine is started to receive telemetry and RPC responses.
func Dial(addr string) (*Client, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("netcontrol: Dial %s: %w", addr, err)
	}
	return NewClient(conn), nil
}

// NewClient wraps an already-established net.Conn and starts the receive loop.
func NewClient(conn net.Conn) *Client {
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}
	br := bufio.NewReaderSize(conn, 64*1024)
	bw := bufio.NewWriterSize(conn, 64*1024)
	c := &Client{
		conn:            conn,
		br:              br,
		bw:              bw,
		enc:             gob.NewEncoder(bw),
		dec:             gob.NewDecoder(br),
		channelRanges:   make(map[genericps.ChannelId][]int32),
		analogueOffsets: make(map[analogueOffsetKey]analogueOffsetVal),
		pending:         make(map[uint64]chan *ResponseMessage),
		telemetryCh:     make(chan func(), 64),
		frameNotify:     make(chan struct{}, 1),
		closed:          make(chan struct{}),
	}
	// Seed the ID counter so 0 is never used (0 means fire-and-forget).
	c.nextID.Store(1)
	go c.telemetryWorker()
	go c.recvLoop()
	return c
}

func (c *Client) telemetryWorker() {
	for {
		select {
		case <-c.closed:
			return
		case fn, ok := <-c.telemetryCh:
			if !ok {
				return
			}
			fn()
			continue
		default:
		}
		select {
		case <-c.closed:
			return
		case fn, ok := <-c.telemetryCh:
			if !ok {
				return
			}
			fn()
		case <-c.frameNotify:
			c.frameMu.Lock()
			fn := c.pendingFrameFn
			c.pendingFrameFn = nil
			c.frameMu.Unlock()
			if fn != nil {
				fn()
			}
		}
	}
}

func (c *Client) enqueueTelemetry(fn func()) {
	select {
	case <-c.closed:
	case c.telemetryCh <- fn:
	}
}

func (c *Client) enqueueFrame(fn func()) {
	c.frameMu.Lock()
	c.pendingFrameFn = fn
	c.frameMu.Unlock()
	select {
	case <-c.closed:
	case c.frameNotify <- struct{}{}:
	default:
	}
}

// Close closes the underlying TCP connection and stops the receive loop.
func (c *Client) Close() error {
	var err error
	c.closeOnce.Do(func() {
		close(c.closed)
		err = c.conn.Close()
	})
	return err
}

// recvLoop reads ServerMessages from the connection and dispatches them.
func (c *Client) recvLoop() {
	for {
		var msg ServerMessage
		if err := c.dec.Decode(&msg); err != nil {
			select {
			case <-c.closed:
				return
			default:
			}
			if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
				slog.Debug("netcontrol client: server closed connection")
			} else {
				slog.Warn("netcontrol client: recv error", "err", err)
			}
			// Cancel all pending RPCs.
			c.mu.Lock()
			for id, ch := range c.pending {
				ch <- &ResponseMessage{ID: id, Success: false, Error: "connection closed"}
				delete(c.pending, id)
			}
			c.mu.Unlock()
			return
		}
		c.dispatch(&msg)
	}
}

func (c *Client) dispatch(msg *ServerMessage) {
	switch msg.Type {
	case TypeResponse:
		rsp, ok := msg.Payload.(*ResponseMessage)
		if !ok {
			slog.Warn("netcontrol client: malformed Response payload", "type", fmt.Sprintf("%T", msg.Payload))
			return
		}
		c.mu.Lock()
		ch, found := c.pending[rsp.ID]
		if found {
			delete(c.pending, rsp.ID)
		}
		c.mu.Unlock()
		if found {
			ch <- rsp
		}

	case TypeRefresh:
		data, ok := msg.Payload.(*DataMessage)
		if !ok {
			return
		}
		if data.SamplingTimeInterval > 0 {
			c.cachedInterval.Store(math.Float64bits(data.SamplingTimeInterval))
		}
		c.cbMu.RLock()
		cb := c.refreshCallback
		c.cbMu.RUnlock()
		if cb != nil {
			c.enqueueFrame(func() {
				cb(data.Buffers, data.BuffersMin, data.DigitalBuffers, data.StartTimeOffset, data.XRoundError, data.SamplingTimeInterval)
			})
		}

	case TypeRefreshEts:
		data, ok := msg.Payload.(*EtsDataMessage)
		if !ok {
			return
		}
		if data.SamplingTimeInterval > 0 {
			c.cachedInterval.Store(math.Float64bits(data.SamplingTimeInterval))
		}
		c.cbMu.RLock()
		cb := c.refreshEtsCallback
		c.cbMu.RUnlock()
		if cb != nil {
			c.enqueueFrame(func() {
				cb(data.Buffers, data.EtsOutBuffer, data.XRoundError, data.SamplingTimeInterval)
			})
		}

	case TypeBufferResize:
		data, ok := msg.Payload.(*BufferResizeMessage)
		if !ok {
			return
		}
		c.cbMu.RLock()
		cb := c.bufferCallback
		c.cbMu.RUnlock()
		if cb != nil {
			c.enqueueTelemetry(func() {
				cb(data.Size)
			})
		}

	case TypeEtsBufferResize:
		data, ok := msg.Payload.(*EtsBufferResizeMessage)
		if !ok {
			return
		}
		c.cbMu.RLock()
		cb := c.etsBufferCallback
		c.cbMu.RUnlock()
		if cb != nil {
			c.enqueueTelemetry(func() {
				cb(data.Size)
			})
		}

	case TypeStatus:
		data, ok := msg.Payload.(*StatusMessage)
		if !ok {
			return
		}
		c.cbMu.RLock()
		cb := c.displayStatus
		c.cbMu.RUnlock()
		if cb != nil {
			c.enqueueTelemetry(func() {
				cb(data.Text, data.ErrorType)
			})
		}

	case TypeTriggerState:
		data, ok := msg.Payload.(*TriggerStateMessage)
		if !ok {
			return
		}
		c.cbMu.RLock()
		cb := c.triggerStateCb
		c.cbMu.RUnlock()
		if cb != nil {
			c.enqueueTelemetry(func() {
				cb(data.Triggered)
			})
		}

	default:
		slog.Warn("netcontrol client: unknown server message type", "type", msg.Type)
	}
}

// send encodes a CommandMessage to the server. The caller must not hold c.mu.
func (c *Client) send(cmd *CommandMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
	err := c.enc.Encode(cmd)
	if err == nil {
		err = c.bw.Flush()
	}
	_ = c.conn.SetWriteDeadline(time.Time{})
	return err
}

// rpc sends a command with a unique ID and waits for the matching ResponseMessage.
func (c *Client) rpc(cmdType string, payload any, timeout time.Duration) (*ResponseMessage, error) {
	id := c.nextID.Add(1)
	ch := make(chan *ResponseMessage, 1)

	c.mu.Lock()
	c.pending[id] = ch
	_ = c.conn.SetWriteDeadline(time.Now().Add(30 * time.Second))
	err := c.enc.Encode(&CommandMessage{ID: id, Type: cmdType, Payload: payload})
	if err == nil {
		err = c.bw.Flush()
	}
	_ = c.conn.SetWriteDeadline(time.Time{})
	if err != nil {
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("netcontrol rpc %s: encode: %w", cmdType, err)
	}
	c.mu.Unlock()

	select {
	case rsp := <-ch:
		if !rsp.Success {
			return rsp, fmt.Errorf("netcontrol rpc %s: server error: %s", cmdType, rsp.Error)
		}
		return rsp, nil
	case <-time.After(timeout):
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("netcontrol rpc %s: timeout after %v", cmdType, timeout)
	case <-c.closed:
		return nil, fmt.Errorf("netcontrol rpc %s: client closed", cmdType)
	}
}

const defaultRPCTimeout = 60 * time.Second

// --- ScopeController: Fire-and-forget commands ---

func (c *Client) SetTrigger(msg *control.TriggerDescMsg) {
	cmd := &CommandMessage{
		ID:      0,
		Type:    TypeSetTrigger,
		Payload: &SetTriggerCmd{Desc: msg.TriggerDesc},
	}
	if err := c.send(cmd); err != nil {
		slog.Error("netcontrol client: SetTrigger send error", "err", err)
	}
	// Signal done immediately so the caller is not blocked — the server
	// will apply the trigger asynchronously on its side.
	if msg.Done != nil {
		msg.Done <- struct{}{}
	}
}

func (c *Client) SetChannel(msg *settings.ChSettings) {
	ch := *msg
	if err := c.send(&CommandMessage{ID: 0, Type: TypeSetChannel, Payload: &SetChannelCmd{Settings: ch}}); err != nil {
		slog.Error("netcontrol client: SetChannel send error", "err", err)
	}
}

func (c *Client) SetDigitalPort(msg *control.DigitalPortMsg) {
	portMsg := *msg
	if err := c.send(&CommandMessage{ID: 0, Type: TypeSetDigitalPort, Payload: &SetDigitalPortCmd{Msg: portMsg}}); err != nil {
		slog.Error("netcontrol client: SetDigitalPort send error", "err", err)
	}
}

func (c *Client) SetGenerator(msg *control.GeneratorDescMsg) {
	cmd := &CommandMessage{
		ID:      0,
		Type:    TypeSetGenerator,
		Payload: &SetGeneratorCmd{Desc: msg.GeneratorDesc},
	}
	if err := c.send(cmd); err != nil {
		slog.Error("netcontrol client: SetGenerator send error", "err", err)
	}
	if msg.Done != nil {
		msg.Done <- struct{}{}
	}
}

func (c *Client) SetDemoGen(msg *control.GeneratorDescMsg) {
	cmd := &CommandMessage{
		ID:      0,
		Type:    TypeSetDemoGen,
		Payload: &SetDemoGenCmd{Desc: msg.GeneratorDesc},
	}
	if err := c.send(cmd); err != nil {
		slog.Error("netcontrol client: SetDemoGen send error", "err", err)
	}
	if msg.Done != nil {
		msg.Done <- struct{}{}
	}
}

func (c *Client) SetInterpolationMode(mode settings.InterpolationType) {
	if err := c.send(&CommandMessage{ID: 0, Type: TypeSetInterpolationMode, Payload: &SetInterpolationModeCmd{Mode: mode}}); err != nil {
		slog.Error("netcontrol client: SetInterpolationMode send error", "err", err)
	}
}

func (c *Client) SetScopeScreenWidth(width float64) {
	if err := c.send(&CommandMessage{ID: 0, Type: TypeSetScopeScreenWidth, Payload: &SetScopeScreenWidthCmd{Width: width}}); err != nil {
		slog.Error("netcontrol client: SetScopeScreenWidth send error", "err", err)
	}
}

func (c *Client) SetMaxScreenTime(t float64) {
	if err := c.send(&CommandMessage{ID: 0, Type: TypeSetMaxScreenTime, Payload: &SetMaxScreenTimeCmd{Time: t}}); err != nil {
		slog.Error("netcontrol client: SetMaxScreenTime send error", "err", err)
	}
}

func (c *Client) SuggestSampleCount(sc uint64) {
	if err := c.send(&CommandMessage{ID: 0, Type: TypeSuggestSampleCount, Payload: &SuggestSampleCountCmd{Count: sc}}); err != nil {
		slog.Error("netcontrol client: SuggestSampleCount send error", "err", err)
	}
}

func (c *Client) SetETSMode() error {
	rsp, err := c.rpc(TypeSetETSMode, &SetETSModeCmd{}, defaultRPCTimeout)
	if err != nil {
		return err
	}
	_ = rsp
	return nil
}

func (c *Client) SetBlockMode() error {
	rsp, err := c.rpc(TypeSetBlockMode, &SetBlockModeCmd{}, defaultRPCTimeout)
	if err != nil {
		return err
	}
	_ = rsp
	return nil
}

func (c *Client) Stop() error {
	rsp, err := c.rpc(TypeStop, &StopCmd{}, defaultRPCTimeout)
	if err != nil {
		return err
	}
	_ = rsp
	return nil
}

func (c *Client) Shutdown() {
	if err := c.send(&CommandMessage{ID: 0, Type: TypeShutdown, Payload: &ShutdownCmd{}}); err != nil {
		slog.Error("netcontrol client: Shutdown send error", "err", err)
	}
}

func (c *Client) SetResolutionMode(mode genericps.RatioMode) {
	if err := c.send(&CommandMessage{ID: 0, Type: TypeSetResolutionMode, Payload: &SetResolutionModeCmd{Mode: mode}}); err != nil {
		slog.Error("netcontrol client: SetResolutionMode send error", "err", err)
	}
}

func (c *Client) SetDigitalPortEnabled(port int, enabled bool) {
	if err := c.send(&CommandMessage{ID: 0, Type: TypeSetDigitalPortEnabled, Payload: &SetDigitalPortEnabledCmd{Port: port, Enabled: enabled}}); err != nil {
		slog.Error("netcontrol client: SetDigitalPortEnabled send error", "err", err)
	}
}

func (c *Client) SetMaxSamplingRate(rate uint32) {
	c.maxSamplingRate.Store(rate)
	if err := c.send(&CommandMessage{ID: 0, Type: TypeSetMaxSamplingRate, Payload: &SetMaxSamplingRateCmd{Rate: rate}}); err != nil {
		slog.Error("netcontrol client: SetMaxSamplingRate send error", "err", err)
	}
}

func (c *Client) RequestRestart() {
	if err := c.send(&CommandMessage{ID: 0, Type: TypeRequestRestart, Payload: &RequestRestartCmd{}}); err != nil {
		slog.Error("netcontrol client: RequestRestart send error", "err", err)
	}
}

func (c *Client) SetStreamEnabled(b bool) {
	c.streamEnabled.Store(b)
	c.streamEnabledKnown.Store(true)
	if err := c.send(&CommandMessage{ID: 0, Type: TypeSetStreamEnabled, Payload: &SetStreamEnabledCmd{Enabled: b}}); err != nil {
		slog.Error("netcontrol client: SetStreamEnabled send error", "err", err)
	}
}

func (c *Client) NewChannels(numberOfChannels int) {
	if err := c.send(&CommandMessage{ID: 0, Type: TypeNewChannels, Payload: &NewChannelsCmd{NumberOfChannels: numberOfChannels}}); err != nil {
		slog.Error("netcontrol client: NewChannels send error", "err", err)
	}
}

func (c *Client) SetInfo(info string) {
	c.infoMu.Lock()
	c.info = info
	c.infoMu.Unlock()
	if err := c.send(&CommandMessage{ID: 0, Type: TypeSetInfo, Payload: &SetInfoCmd{Info: info}}); err != nil {
		slog.Error("netcontrol client: SetInfo send error", "err", err)
	}
}

func (c *Client) SetScopeModel(model control.ScopeType) {
	c.scopeModel.Store(uint32(model))
	if err := c.send(&CommandMessage{ID: 0, Type: TypeSetScopeModel, Payload: &SetScopeModelCmd{Model: model}}); err != nil {
		slog.Error("netcontrol client: SetScopeModel send error", "err", err)
	}
}

func (c *Client) CallBufferCallback(size int) {
	c.cbMu.RLock()
	cb := c.bufferCallback
	c.cbMu.RUnlock()
	if cb != nil {
		cb(size)
	}
}

func (c *Client) CallRefreshCallback(buffers [][]int16, buffersMin [][]int16, digitalBuffers [][]int16, startTimeOffset int64, xRoundError float64, samplingTimeInterval float64) {
	c.cbMu.RLock()
	cb := c.refreshCallback
	c.cbMu.RUnlock()
	if cb != nil {
		cb(buffers, buffersMin, digitalBuffers, startTimeOffset, xRoundError, samplingTimeInterval)
	}
}

func (c *Client) ShowDisplayStatus(s string, errorType control.ScopeError) {
	c.cbMu.RLock()
	cb := c.displayStatus
	c.cbMu.RUnlock()
	if cb != nil {
		cb(s, errorType)
	}
}

func (c *Client) SetDemoDigitalGen(port0Enabled, port1Enabled bool, freq float64, dir genericps.DigitalDemoGenDirection, enc genericps.DigitalDemoGenEncoding, mode genericps.DigitalDemoGenMode, bitDelay float64) error {
	_, err := c.rpc(TypeSetDemoDigitalGen, &SetDemoDigitalGenCmd{
		Port0Enabled: port0Enabled,
		Port1Enabled: port1Enabled,
		Frequency:    freq,
		Direction:    dir,
		Encoding:     enc,
		Mode:         mode,
		BitDelay:     bitDelay,
	}, defaultRPCTimeout)
	return err
}

func (c *Client) SetDemoRlcFilter(channel genericps.ChannelId, genSource genericps.ChannelId, enabled bool, filterType string, r float64, runit string, l float64, lunit string, cval float64, cunit string, q float64) error {
	_, err := c.rpc(TypeSetDemoRlcFilter, &SetDemoRlcFilterCmd{
		Channel:    channel,
		GenSource:  genSource,
		Enabled:    enabled,
		FilterType: filterType,
		R:          r,
		RUnit:      runit,
		L:          l,
		LUnit:      lunit,
		C:          cval,
		CUnit:      cunit,
		Q:          q,
	}, defaultRPCTimeout)
	return err
}

// --- ScopeController: Synchronous query methods ---

func (c *Client) GetInfo() string {
	c.infoMu.RLock()
	val := c.info
	c.infoMu.RUnlock()
	if val != "" {
		return val
	}
	rsp, err := c.rpc(TypeGetInfo, &GetInfoReq{}, defaultRPCTimeout)
	if err != nil {
		slog.Error("netcontrol client: GetInfo error", "err", err)
		return ""
	}
	if r, ok := rsp.Result.(*GetInfoRsp); ok {
		c.infoMu.Lock()
		c.info = r.Info
		c.infoMu.Unlock()
		return r.Info
	}
	return ""
}

func (c *Client) GetScopeModel() control.ScopeType {
	if m := control.ScopeType(c.scopeModel.Load()); m != control.ScopeUnknown {
		return m
	}
	rsp, err := c.rpc(TypeGetScopeModel, &GetScopeModelReq{}, defaultRPCTimeout)
	if err != nil {
		slog.Error("netcontrol client: GetScopeModel error", "err", err)
		return 0
	}
	if r, ok := rsp.Result.(*GetScopeModelRsp); ok {
		c.scopeModel.Store(uint32(r.Model))
		return r.Model
	}
	return 0
}

func (c *Client) GetMaxSamplingRate() uint32 {
	if rate := c.maxSamplingRate.Load(); rate != 0 {
		return rate
	}
	rsp, err := c.rpc(TypeGetMaxSamplingRate, &GetMaxSamplingRateReq{}, defaultRPCTimeout)
	if err != nil {
		slog.Error("netcontrol client: GetMaxSamplingRate error", "err", err)
		return 0
	}
	if r, ok := rsp.Result.(*GetMaxSamplingRateRsp); ok {
		if r.Rate != 0 {
			c.maxSamplingRate.Store(r.Rate)
		}
		return r.Rate
	}
	return 0
}

func (c *Client) GetStreamEnabled() bool {
	if c.streamEnabledKnown.Load() {
		return c.streamEnabled.Load()
	}
	rsp, err := c.rpc(TypeGetStreamEnabled, &GetStreamEnabledReq{}, defaultRPCTimeout)
	if err != nil {
		slog.Error("netcontrol client: GetStreamEnabled error", "err", err)
		return false
	}
	if r, ok := rsp.Result.(*GetStreamEnabledRsp); ok {
		c.streamEnabled.Store(r.Enabled)
		c.streamEnabledKnown.Store(true)
		return r.Enabled
	}
	return false
}

func (c *Client) GetSamplingTimeInterval() float64 {
	if bits := c.cachedInterval.Load(); bits != 0 {
		return math.Float64frombits(bits)
	}
	rsp, err := c.rpc(TypeGetSamplingTimeInterval, &GetSamplingTimeIntervalReq{}, defaultRPCTimeout)
	if err != nil {
		slog.Error("netcontrol client: GetSamplingTimeInterval error", "err", err)
		return 0
	}
	if r, ok := rsp.Result.(*GetSamplingTimeIntervalRsp); ok {
		c.cachedInterval.Store(math.Float64bits(r.Interval))
		return r.Interval
	}
	return 0
}

func (c *Client) GetTimeBase() uint64 {
	rsp, err := c.rpc(TypeGetTimeBase, &GetTimeBaseReq{}, defaultRPCTimeout)
	if err != nil {
		slog.Error("netcontrol client: GetTimeBase error", "err", err)
		return 0
	}
	if r, ok := rsp.Result.(*GetTimeBaseRsp); ok {
		return r.TimeBase
	}
	return 0
}

func (c *Client) ChannelRanges(chIndex genericps.ChannelId) ([]int32, error) {
	c.cacheMu.RLock()
	cached, ok := c.channelRanges[chIndex]
	c.cacheMu.RUnlock()
	if ok {
		out := make([]int32, len(cached))
		copy(out, cached)
		return out, nil
	}
	rsp, err := c.rpc(TypeChannelRanges, &ChannelRangesReq{Channel: chIndex}, defaultRPCTimeout)
	if err != nil {
		return nil, err
	}
	r, ok := rsp.Result.(*ChannelRangesRsp)
	if !ok {
		return nil, fmt.Errorf("netcontrol: unexpected ChannelRanges response type %T", rsp.Result)
	}
	c.cacheMu.Lock()
	stored := make([]int32, len(r.Ranges))
	copy(stored, r.Ranges)
	c.channelRanges[chIndex] = stored
	c.cacheMu.Unlock()
	out := make([]int32, len(r.Ranges))
	copy(out, r.Ranges)
	return out, nil
}

func (c *Client) NumberOfEnabledAnalogChannels() int {
	rsp, err := c.rpc(TypeNumberOfEnabledAnalogChannels, &NumberOfEnabledAnalogChannelsReq{}, defaultRPCTimeout)
	if err != nil {
		slog.Error("netcontrol client: NumberOfEnabledAnalogChannels error", "err", err)
		return 0
	}
	if r, ok := rsp.Result.(*NumberOfEnabledAnalogChannelsRsp); ok {
		return r.Count
	}
	return 0
}

func (c *Client) MinMaxValues() (min, max int32, err error) {
	c.cacheMu.RLock()
	if c.minMaxKnown {
		min, max = c.minVal, c.maxVal
		c.cacheMu.RUnlock()
		return min, max, nil
	}
	c.cacheMu.RUnlock()

	rsp, rpcErr := c.rpc(TypeMinMaxValues, &MinMaxValuesReq{}, defaultRPCTimeout)
	if rpcErr != nil {
		return 0, 0, rpcErr
	}
	r, ok := rsp.Result.(*MinMaxValuesRsp)
	if !ok {
		return 0, 0, fmt.Errorf("netcontrol: unexpected MinMaxValues response type %T", rsp.Result)
	}
	c.cacheMu.Lock()
	c.minVal, c.maxVal = r.Min, r.Max
	c.minMaxKnown = true
	c.cacheMu.Unlock()
	return r.Min, r.Max, nil
}

func (c *Client) UnitVariantInfo() (info string, err error) {
	rsp, rpcErr := c.rpc(TypeUnitVariantInfo, &UnitVariantInfoReq{}, defaultRPCTimeout)
	if rpcErr != nil {
		return "", rpcErr
	}
	r, ok := rsp.Result.(*UnitVariantInfoRsp)
	if !ok {
		return "", fmt.Errorf("netcontrol: unexpected UnitVariantInfo response type %T", rsp.Result)
	}
	c.infoMu.Lock()
	c.info = r.Info
	c.infoMu.Unlock()
	if model := control.StringToScopeType(r.Info); model != control.ScopeUnknown {
		c.scopeModel.Store(uint32(model))
	}
	return r.Info, nil
}

func (c *Client) UnitBatchAndSerialInfo() (info string, err error) {
	c.cacheMu.RLock()
	if c.batchSerialKnown {
		info = c.batchSerial
		c.cacheMu.RUnlock()
		return info, nil
	}
	c.cacheMu.RUnlock()

	rsp, rpcErr := c.rpc(TypeUnitBatchAndSerialInfo, &UnitBatchAndSerialInfoReq{}, defaultRPCTimeout)
	if rpcErr != nil {
		return "", rpcErr
	}
	r, ok := rsp.Result.(*UnitBatchAndSerialInfoRsp)
	if !ok {
		return "", fmt.Errorf("netcontrol: unexpected UnitBatchAndSerialInfo response type %T", rsp.Result)
	}
	c.cacheMu.Lock()
	c.batchSerial = r.Info
	c.batchSerialKnown = true
	c.cacheMu.Unlock()
	return r.Info, nil
}

func (c *Client) GetAnalogueOffset(voltageRange int, coupling genericps.Coupling) (maximumVoltage, minimumVoltage float32, err error) {
	key := analogueOffsetKey{voltageRange: voltageRange, coupling: coupling}
	c.cacheMu.RLock()
	if val, ok := c.analogueOffsets[key]; ok {
		c.cacheMu.RUnlock()
		return val.max, val.min, nil
	}
	c.cacheMu.RUnlock()

	rsp, rpcErr := c.rpc(TypeGetAnalogueOffset, &GetAnalogueOffsetReq{VoltageRange: voltageRange, Coupling: coupling}, defaultRPCTimeout)
	if rpcErr != nil {
		return 0, 0, rpcErr
	}
	r, ok := rsp.Result.(*GetAnalogueOffsetRsp)
	if !ok {
		return 0, 0, fmt.Errorf("netcontrol: unexpected GetAnalogueOffset response type %T", rsp.Result)
	}
	c.cacheMu.Lock()
	c.analogueOffsets[key] = analogueOffsetVal{max: r.Max, min: r.Min}
	c.cacheMu.Unlock()
	return r.Max, r.Min, nil
}

func (c *Client) GetEtsLimits() (maxInterleave, maxCycles int16) {
	c.cacheMu.RLock()
	if c.etsLimitsKnown {
		maxInterleave, maxCycles = c.etsMaxInterleave, c.etsMaxCycles
		c.cacheMu.RUnlock()
		return maxInterleave, maxCycles
	}
	c.cacheMu.RUnlock()

	rsp, err := c.rpc(TypeGetEtsLimits, &GetEtsLimitsReq{}, defaultRPCTimeout)
	if err != nil {
		slog.Error("netcontrol client: GetEtsLimits error", "err", err)
		return 0, 0
	}
	if r, ok := rsp.Result.(*GetEtsLimitsRsp); ok {
		c.cacheMu.Lock()
		c.etsMaxInterleave, c.etsMaxCycles = r.MaxInterleave, r.MaxCycles
		c.etsLimitsKnown = true
		c.cacheMu.Unlock()
		return r.MaxInterleave, r.MaxCycles
	}
	return 0, 0
}

func (c *Client) IsDemo() bool {
	if c.isDemoKnown.Load() {
		return c.isDemo.Load()
	}
	rsp, err := c.rpc(TypeIsDemo, &IsDemoReq{}, defaultRPCTimeout)
	if err != nil {
		slog.Error("netcontrol client: IsDemo error", "err", err)
		return false
	}
	if r, ok := rsp.Result.(*IsDemoRsp); ok {
		c.isDemo.Store(r.IsDemo)
		c.isDemoKnown.Store(true)
		return r.IsDemo
	}
	return false
}

// PrefetchMetadata warms hardware and session metadata caches off the UI thread.
func (c *Client) PrefetchMetadata() {
	_, _ = c.UnitBatchAndSerialInfo()
	_, _ = c.UnitVariantInfo()
	_ = c.GetInfo()
	_ = c.GetScopeModel()
	_ = c.IsDemo()
	_, _, _ = c.MinMaxValues()
	_ = c.GetStreamEnabled()
	_ = c.GetMaxSamplingRate()
	_, _ = c.GetEtsLimits()
}

// --- ScopeController: Callback registration ---

func (c *Client) SetRefreshCallback(cb func(buffers [][]int16, buffersMin [][]int16, digitalBuffers [][]int16, startTimeOffset int64, xRoundError float64, samplingTimeInterval float64)) {
	c.cbMu.Lock()
	c.refreshCallback = cb
	c.cbMu.Unlock()
}

func (c *Client) SetRefreshEtsCallback(cb func(buffers [][]int16, etsOutBuffer []int64, xRoundError float64, samplingTimeInterval float64)) {
	c.cbMu.Lock()
	c.refreshEtsCallback = cb
	c.cbMu.Unlock()
}

func (c *Client) SetBufferCallback(cb func(size int)) {
	c.cbMu.Lock()
	c.bufferCallback = cb
	c.cbMu.Unlock()
}

func (c *Client) SetEtsBufferCallback(cb func(size int)) {
	c.cbMu.Lock()
	c.etsBufferCallback = cb
	c.cbMu.Unlock()
}

func (c *Client) SetDisplayStatus(cb func(s string, errorType control.ScopeError)) {
	c.cbMu.Lock()
	c.displayStatus = cb
	c.cbMu.Unlock()
}

// SetTriggerStateCallback registers the callback invoked when the server reports
// whether the latest acquisition was released by a real trigger event.
// It makes Client a control.TriggerStateReporter.
func (c *Client) SetTriggerStateCallback(cb func(triggered bool)) {
	c.cbMu.Lock()
	c.triggerStateCb = cb
	c.cbMu.Unlock()
}

var _ control.TriggerStateReporter = (*Client)(nil)

// --- ScopeController: Connection bypass ---

// GetCon returns nil; the remote client has no direct hardware connection.
func (c *Client) GetCon() *genericps.Connection {
	return nil
}
