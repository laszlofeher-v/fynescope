package gui

import (
	"fmt"
	"fynescope/control"
	"fynescope/demo"
	"fynescope/disp7"
	"fynescope/genericps"
	"fynescope/selectscroll"
	"fynescope/settings"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/png"
	"io"
	"log/slog"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"gonum.org/v1/gonum/dsp/fourier"
)

// Sampling-rate limits (samples/sec), UI timing and status/label strings.
const (
	maxSampling100M  = 100000000
	maxSampling200M  = 200000000
	maxSampling500M  = 500000000
	maxSampling1G    = 1000000000
	errorDisplayTime = 10 // seconds

	streamEnabledLabel  = "Stream: Enabled"
	streamDisabledLabel = "Stream: Disabled"
	triggeredStat       = "Trig'd"
	triggerStopStat     = "Stop  "
	triggerWaitStat     = "Wait  "
	triggerAutoStat     = "Auto  "
	// ErrFrequencyCannotBeDetected is returned when f(f) cannot lock onto the signal.
	ErrFrequencyCannotBeDetected = "Frequency cannot be detected"
	ErrWrongFfTrigger            = "Error: f(f) requires Simple, Advanced, or Window trigger"
	ErrDemoFfGenOff              = "Sweep generator Off: enable 'On' in Generator Settings"
)

// Function (tab) indices. They identify the active scope function and are
// stored in the settings, so the order must be kept stable.
const (
	ftTabIndex = iota
	fvTabIndex
	dftTabIndex
	ffTabIndex
	rlcTabIndex
	digPortTabIndex
	genTabIndex
	extgenTabIndex
	digGenTabIndex
	vchTabIndex
	decodeTabIndex
	filterTabIndex
	corrTabIndex
	multiTabIndex
	nyquistTabIndex
)

// tabNames holds the tab titles, indexed by the *TabIndex constants.
// dontCare marks a disabled trigger source; chA..chD are channel shortcuts.
var (
	tabNames = []string{"f(t)", "f(v)", "FFT", "f(f)", "RLC", "digital", "gen", "extgen", "digGen", "vch", "decode", "filter", "corr", "multiscope", "Nyquist"}

	dontCare genericps.ChannelId = -1 // trigger is disabled
	chA                          = genericps.ChA
	chB                          = genericps.ChB
	chC                          = genericps.ChC
	chD                          = genericps.ChD
)

type (
	// timeBaseDescs lists the supported timebases with their maximum sample
	// count and the resulting sample interval.
	timeBaseDescs []struct {
		timeBase     uint32
		maxSamples   int32
		timeInterval int32
	}
	// triggerDesc describes a single channel trigger (threshold/hysteresis in
	// ADC counts, mv is the threshold in millivolts).
	triggerDesc struct {
		enabled    bool
		threshold  int16
		hysteresis int32
		mv         int32
	}
	// RemoteChannelDesc describes a channel received from a remote Multiscope
	// client, including its display settings and sample buffer.
	RemoteChannelDesc struct {
		ClientID       string              `json:"client_id"`
		RemoteChanIdx  int                 `json:"remote_chan_idx"`
		Name           string              `json:"name"`
		Enabled        bool                `json:"enabled"`
		VRange         genericps.RangeEnum `json:"range"`
		CoupleType     genericps.Coupling  `json:"coupling"`
		Offset         float32             `json:"offset"`
		Inverted       bool                `json:"inverted"`
		X10            bool                `json:"x10"`
		DisplayVOffset int                 `json:"display_v_offset"`
		Color          color.NRGBA         `json:"color"`
		Buffer         []float32           `json:"-"`
	}

	// ScpDesc is the central scope GUI state: settings, hardware controller,
	// rasters/drawers for each function tab, widgets, locks and sample buffers.
	ScpDesc struct {
		Measure                     MeasureDesc
		runningMode                 genericps.RunningModeType
		running                     bool
		GifEnabled                  bool
		IsMSO                       bool
		repartition, themeChanged   chan struct{}
		triggerSettingMsg           control.TriggerDescMsg
		triggerUpdateMu             sync.Mutex
		triggerUpdatePending        *control.TriggerDescMsg
		triggerUpdateActive         bool
		rangeMargin                 float32
		controlSamplingTimeInterval float64
		controlXRoundError          float64
		maxScreenTime               float64
		signalTime                  float64
		App                         fyne.App

		theme                               fyne.Theme
		Window, genWindow, digGenWindow     fyne.Window
		MaxChannel, triggerSource           genericps.ChannelId
		channelCount                        genericps.NumOfChannelEnum
		lastRange                           genericps.RangeEnum
		ratioMode                           genericps.RatioMode
		displayMovedDivs, timeDiv, timeUnit int // timeUnit: -12: ps, -9: ns, -6: us, -3:ms, 0: s
		MaxValue, MinValue                  int32
		controlTriggerTimeOffset            int64
		dftScopeFullScreen                  rasterImage
		dftScopeSignalScreen                rasterImage
		ftScopeFullScreen                   rasterImage
		ftScopeSignalScreen                 rasterImage
		ftPersistentLayers                  []*image.RGBA
		dftPersistentLayers                 []*image.RGBA
		delayedClearTimer                   *time.Timer
		GenFreqDelayStr                     string
		GenFreqStepStr                      string
		GenFreqStr                          string
		fvScopeFullScreen                   rasterImage
		fvScopeSignalScreen                 rasterImage
		ffScopeFullScreen                   rasterImage
		ffScopeSignalScreen                 rasterImage
		ffFullRefresh                       bool
		nyquistScopeFullScreen              rasterImage
		nyquistScopeSignalScreen            rasterImage
		nyquistFullRefresh                  bool
		screenLocker                        sync.Mutex
		ffLocker                            sync.Mutex
		settingsLocker                      sync.Mutex
		demoGenQueueMu                      sync.Mutex
		demoGenQueue                        []*control.GeneratorDescMsg
		demoGenQueueActive                  bool
		genQueueMu                          sync.Mutex
		genQueue                            []*control.GeneratorDescMsg
		genQueueActive                      bool
		suppressGenPanelApply               bool
		ffSweepQuit                         chan struct{}
		ffSweepDataReady                    chan struct{}
		ffSweepAcquireTime                  time.Time
		ffBufferDone                        chan struct{}
		currentFfFreq                       float64
		measuredFfFreq                      float64
		// status field containing UI label and numeric code
		status *InitStatus
		// FFT caches for processFfData — reallocated only when sample count changes
		ffFftObj          *fourier.FFT
		ffFftBuf          []float64
		ffFftResult       []complex128
		ffFftSamples      int
		filterPaddedBuf   []float32
		refreshPending    int32
		lastAutoRefreshNs atomic.Int64
		saveTimerMu       sync.Mutex
		saveTimer         *time.Timer
		ffAutoRangedFreq  float64
		ffOriginalRanges  map[genericps.ChannelId]genericps.RangeEnum
		ffCurrentFreqDisp *disp7.DigitArray
		ffMinFreqDisp     *disp7.DigitArray
		ffMaxFreqDisp     *disp7.DigitArray
		ffStepFreqDisp    *disp7.DigitArray
		ffDeltaTDisp      *disp7.DigitArray
		ffCyclesDisp      *disp7.DigitArray
		ffAmpDisp         *disp7.DigitArray
		ffOffsetDisp      *disp7.DigitArray

		nyquistCurrentFreqDisp *disp7.DigitArray
		nyquistMinFreqDisp     *disp7.DigitArray
		nyquistMaxFreqDisp     *disp7.DigitArray
		nyquistStepFreqDisp    *disp7.DigitArray
		nyquistDeltaTDisp      *disp7.DigitArray
		nyquistCyclesDisp      *disp7.DigitArray
		nyquistAmpDisp         *disp7.DigitArray
		nyquistOffsetDisp      *disp7.DigitArray
		nyquistGenOnCheck      *widget.Check
		ffGenOnCheck           *widget.Check
		nyquistLogXCheck       *widget.Check
		ffLogXCheck            *widget.Check
		nyquistRefChecks       []*widget.Check
		ffRefChecks            []*widget.Check
		nyquistUnitSelect      *selectscroll.SelectScroll
		nyquistAutoScaleCheck  *widget.Check

		bodeBuffers                  [][]bodePoint
		maxSamplingRate              uint32
		segmentIndex                 uint32 // maxSamplingRate: sample/sec
		controlTab                   *container.AppTabs
		dftTab                       *container.TabItem
		fraTab                       *container.TabItem
		ftTab                        *container.TabItem
		fvTab                        *container.TabItem
		ffTab                        *container.TabItem
		nyquistTab                   *container.TabItem
		genTab                       *container.TabItem
		digGenTab                    *container.TabItem
		rlcTab                       *container.TabItem
		filterTab                    *container.TabItem
		extgenTab                    *container.TabItem
		vchTab                       *container.TabItem
		decodeTab                    *container.TabItem
		decodeLayout                 *fyne.Container
		digPortTab                   *container.TabItem
		digPortLayout                *fyne.Container
		corrTab                      *container.TabItem
		multiTab                     *container.TabItem
		multiLayout                  *fyne.Container
		multiServer                  net.Listener
		multiClients                 []multiClientInfo
		multiClientConn              net.Conn
		multiServerMu                sync.Mutex
		multiClientsLabel            *widget.Label
		multiSyncStatusLabel         *widget.Label
		multiServerStatusLabel       *widget.Label
		multiServerStatusIndicator   *canvas.Circle
		remoteChannelsMu             sync.RWMutex
		remoteChannels               []RemoteChannelDesc
		remoteChannelsWindow         fyne.Window
		remoteChannelsContainer      *fyne.Container
		ftRemoteChannelLabels        []ftRemoteChannelLabelViewer
		tzRemoteChannelLabels        []ftRemoteChannelLabelViewer
		corrWindow                   fyne.Window
		corrLayout                   *fyne.Container
		corrLabels                   [genericps.MaxChannel][genericps.MaxChannel]*widget.Label
		corrStrengthLabels           [genericps.MaxChannel][genericps.MaxChannel]*widget.Label
		corrTypeSelect               *selectscroll.SelectScroll
		corrSelectedType             string
		corrSelectedPair             string
		corrXCFRaster                *corrXCFRaster
		setTab                       *container.TabItem
		DecodeState                  control.DecoderState
		psControl                    control.ScopeController
		virtualChannelEngines        []*VirtualChannelEngine
		vchMeasureIndex              int // index of selected virtual channel in the tab (-1 = none)
		vchMinV                      *disp7.DigitArray
		vchMaxV                      *disp7.DigitArray
		vchFrq                       *disp7.DigitArray
		vchPeriod                    *disp7.DigitArray
		triggerHysteresisDisp        *disp7.DigitArray
		triggerThresholdDisp         *disp7.DigitArray
		boxTriggerHysteresisDisp     *fyne.Container
		triggerLowerThresholdDisp    *disp7.DigitArray
		triggerLowerHysteresisDisp   *disp7.DigitArray
		intervalTypeSelect           *selectscroll.SelectScroll
		intervalTimeLowerDisp        *disp7.DigitArray
		intervalTimeUpperDisp        *disp7.DigitArray
		intervalTimeSingleDisp       *disp7.DigitArray
		boxTriggerIntervalDisp       *fyne.Container
		boxIntervalTimeSingle        *fyne.Container
		boxIntervalTimeRange         *fyne.Container
		digital                      *fyne.Container
		genLayout                    *fyne.Container
		digGenLayout                 *fyne.Container
		rlcLayout                    *fyne.Container
		filterLayout                 *fyne.Container
		extgenLayout                 *fyne.Container
		statusCheckCount             int
		extgenWindow                 fyne.Window
		filterWindow                 fyne.Window
		awgWindow                    fyne.Window
		patternWindow                fyne.Window
		virtualChWindow              fyne.Window
		decodeWindow                 fyne.Window
		digPortWindow                fyne.Window
		multiWindow                  fyne.Window
		digPortLogicLevelDisp        [2]*disp7.DigitArray
		triggerDisplays              *fyne.Container
		dftRaster                    *screenRaster
		ftRaster                     *screenRaster
		fvRaster                     *screenRaster
		ffRaster                     *screenRaster
		nyquistRaster                *screenRaster
		fvViewer                     *fvViewer
		ffViewer                     drawer // actually *ffViewer but drawer interface helps compilation here if not yet defined
		nyquistViewer                drawer // actually *nyquistViewer
		ipmSelect                    *selectscroll.SelectScroll
		resSelect                    *selectscroll.SelectScroll
		sampleRateSelect             *selectscroll.SelectScroll
		sampleUnitSelect             *selectscroll.SelectScroll
		timeSelect                   *selectscroll.SelectScroll
		timeUnitSelect               *selectscroll.SelectScroll
		triggerCalculationModeSelect *selectscroll.SelectScroll
		triggerModeSelect            *selectscroll.SelectScroll
		triggerTypeSelect            *selectscroll.SelectScroll
		Settings                     *settings.PsSettings
		runblockButton               *widget.Button
		triggerStatusLabel           *widget.Label
		toolbar                      *fyne.Container
		streamEnableButton           *widget.Button
		etsInterleaveDisp            *disp7.DigitArray
		etsCyclesDisp                *disp7.DigitArray
		etsSamplingRateDisp          *disp7.DigitArray
		boxEtsSettings               *fyne.Container
		apiServer                    *APIServer
		apiServerMu                  sync.Mutex
		// actualSampleTime                    *FocusableLabel

		triggerCheck               []*widget.Check
		displayBuffers             [][]float32 // signal stored in mv
		digitalDisplayBuffer       [][]uint8   // digital signals stored per port
		displayBuffersMin          [][]float32 // min signal stored in mv for ED mode
		etsBuffer                  []int64
		channelViewers             []channelViewerDesc
		dftDrawers                 []drawer
		ftDrawers                  []drawer
		ftVChannelLabels           []ftVChannelLabelViewer
		dftVChannelLabels          []dftVChannelLabelViewer
		fvDrawers                  []drawer
		ffDrawers                  []drawer
		nyquistDrawers             []drawer
		ftBottomLabelViewer        drawer
		dftBottomLabelViewer       drawer
		triggerPoint               drawer
		triggerSources             []string
		dftDivsX                   []float32
		dftDivsY                   [numberOfDivs + 1]float32
		ftDivsX                    [numberOfDivs + 1]float32
		ftDivsY                    [numberOfDivs + 1]float32
		fvDivsX                    [numberOfDivs + 1]float32
		fvDivsY                    [numberOfDivs + 1]float32
		binWidthLabel              *widget.Label
		dftDataCollectionTimeLabel *widget.Label
		dftSampleRateSelect        *selectscroll.SelectScroll
		dftSampleUnitSelect        *selectscroll.SelectScroll
		dftMinFreqDisp             *disp7.DigitArray
		dftMaxFreqDisp             *disp7.DigitArray
		SettingFileName            string
		extGen                     control.ExtGenDesc
		ExtGenEnabled              bool
		MultiEnabled               bool
		FfAutoRangeEnabled         bool
		useExtGenCheck             *widget.Check
		nyquistUseExtGenCheck      *widget.Check
		complexTriggerCheck        *widget.Check
		complexTriggerFocus        *widget.Check
		timeZoomButton             *widget.Button

		timeZoomWindow            fyne.Window
		timeZoomRaster            *screenRaster
		timeZoomMaxScreenTime     float64
		timeZoomScopeFullScreen   rasterImage
		timeZoomScopeSignalScreen rasterImage
		timeZoomDrawers           []drawer
		tzVChannelLabels          []ftVChannelLabelViewer
		timeZoomBoxOffset         float64
		timeZoomBottomLabelViewer drawer
		timeZoomDivsX             [numberOfDivs + 1]float32
		timeZoomDivsY             [numberOfDivs + 1]float32
		timeZoomTriggerPoint      drawer
		timeZoomTimeDiv           int
		timeZoomTimeUnit          int
		tzRepartition             chan struct{}
		activeRasterContainer     *fyne.Container
		digitalRasterContainer    *fyne.Container
		digitalRaster             *digitalRaster
		digitalVSplit             *container.Split
		mainSplit                 *fyne.Container
		mouseX, mouseY            float32
		lastSaveDir               fyne.ListableURI
		gifRecording              bool
		gifFrames                 *gif.GIF
		gifTicker                 *time.Ticker
		gifStopChan               chan struct{}
		recordGifButton           *widget.Button
		tabFocusRect              *canvas.Rectangle
		currentFocused            fyne.Focusable
		focusedSince              time.Time
		MobileMode                bool
		OnDisconnect              func()
	}
)

// isMobileLayout reports whether the compact mobile UI layout with vertically
// scrollable control tabs is active.
func (scp *ScpDesc) isMobileLayout() bool {
	return scp != nil && (scp.MobileMode || fyne.CurrentDevice().IsMobile())
}

// wrapTabContent wraps a tab's root container in a vertical scroll container
// when mobile layout is active so all control tabs can be scrolled vertically
// on small landscape screens.
func (scp *ScpDesc) wrapTabContent(content fyne.CanvasObject) fyne.CanvasObject {
	if !scp.isMobileLayout() || content == nil {
		return content
	}
	if _, ok := content.(*container.Scroll); ok {
		return content
	}
	return container.NewVScroll(content)
}

// ControlTabs returns the active control tab items when the control tab container is initialized.
func (scp *ScpDesc) ControlTabs() []*container.TabItem {
	if scp == nil || scp.controlTab == nil {
		return nil
	}
	return scp.controlTab.Items
}

// createFlag creates a buffered (size 1) channel used as a non-blocking signal.
func createFlag() (ch chan struct{}) {
	ch = make(chan struct{}, 1)
	return
}

// setFlag raises the flag without blocking; repeated sets are coalesced.
func setFlag(flag chan struct{}) {
	if flag == nil {
		return
	}
	select {
	case flag <- struct{}{}:
	default:
	}
}

// getFlag reports whether the flag was raised, clearing it. Never blocks.
func getFlag(flag chan struct{}) bool {
	if flag == nil {
		return false
	}
	select {
	case <-flag:
		return true
	default:
		return false
	}
}

// SaveSettings asynchronously persists the settings to SettingFileName,
// coalescing rapid updates (e.g. slider/label drags) via a short debounce timer.
// Writes are serialized by settingsLocker; it is a no-op without a file name.
func (scp *ScpDesc) SaveSettings() {
	if scp.SettingFileName == "" {
		return
	}
	scp.saveTimerMu.Lock()
	defer scp.saveTimerMu.Unlock()
	if scp.saveTimer != nil {
		scp.saveTimer.Reset(500 * time.Millisecond)
		return
	}
	scp.saveTimer = time.AfterFunc(500*time.Millisecond, scp.saveSettingsImmediate)
}

// SaveSettingsNow cancels any pending debounced write and persists settings immediately.
func (scp *ScpDesc) SaveSettingsNow() {
	if scp.SettingFileName == "" {
		return
	}
	scp.saveTimerMu.Lock()
	if scp.saveTimer != nil {
		scp.saveTimer.Stop()
		scp.saveTimer = nil
	}
	scp.saveTimerMu.Unlock()
	scp.saveSettingsImmediate()
}

func (scp *ScpDesc) saveSettingsImmediate() {
	scp.settingsLocker.Lock()
	defer scp.settingsLocker.Unlock()
	if err := settings.Save(scp.SettingFileName, scp.Settings); err != nil {
		slog.Error("failed to save settings", "err", err)
	}
}

// UpdateMousePos stores the mouse position in window coordinates, converting
// from coordinates local to the active raster container.
func (scp *ScpDesc) UpdateMousePos(localX, localY float32) {
	if scp.activeRasterContainer != nil {
		scp.mouseX = localX + scp.activeRasterContainer.Position().X
		scp.mouseY = localY + scp.activeRasterContainer.Position().Y
	}
}

// ResetMousePos marks the mouse position as unknown (e.g. cursor left window).
func (scp *ScpDesc) ResetMousePos() {
	scp.mouseX = -1
	scp.mouseY = -1
}

// getLastSaveDir returns the directory of the last save dialog, defaulting to
// the current working directory.
func (scp *ScpDesc) getLastSaveDir() fyne.ListableURI {
	if scp.lastSaveDir == nil {
		cwd, err := os.Getwd()
		if err == nil {
			if luri, err := storage.ListerForURI(storage.NewFileURI(cwd)); err == nil {
				scp.lastSaveDir = luri
			}
		}
	}
	return scp.lastSaveDir
}

// updateLastSaveDir remembers the parent directory of the saved file.
func (scp *ScpDesc) updateLastSaveDir(uri fyne.URI) {
	if parent, err := storage.Parent(uri); err == nil {
		if lister, err := storage.ListerForURI(parent); err == nil {
			scp.lastSaveDir = lister
		}
	}
}

// compositeOverBackground flattens img onto an opaque bg-colored image so
// transparent areas are not lost when saved as PNG.
func compositeOverBackground(img image.Image, bg color.Color) image.Image {
	bounds := img.Bounds()
	opaqueImg := image.NewRGBA(bounds)
	draw.Draw(opaqueImg, bounds, &image.Uniform{bg}, image.ZP, draw.Src)
	draw.Draw(opaqueImg, bounds, img, bounds.Min, draw.Over)
	return opaqueImg
}

// drawFakeCursor paints an arrow cursor with its tip at (cx, cy), used in
// window screenshots because the capture does not include the real cursor.
func drawFakeCursor(img draw.Image, cx, cy int) {
	if cx < 0 || cy < 0 {
		return
	}
	cOut := color.RGBA{0, 0, 0, 255}
	cIn := color.RGBA{255, 255, 255, 255}
	// Larger cursor with a 2-pixel thick black outline for visibility.
	// '1' = outer border, '2' = inner fill, ' ' = transparent (skip).
	// Each row is rendered offset from (cx, cy).
	pattern := []string{
		"11",
		"111",
		"1221",
		"12221",
		"122221",
		"1222221",
		"12222221",
		"122222221",
		"1222222221",
		"12222222221",
		"122222222221",
		"1222222111111",
		"12221221",
		"12221 1221",
		"1221  1221",
		"121   1221",
		"11     1221",
		"1      1221",
		"        1221",
		"        1111",
	}
	for y, row := range pattern {
		for x, char := range row {
			px, py := cx+x, cy+y
			switch char {
			case '1':
				img.Set(px, py, cOut)
			case '2':
				img.Set(px, py, cIn)
			}
		}
	}
}

// saveRasterToPng saves the raster of the active function to a PNG file chosen
// via a save dialog. It does nothing under the fuzzer.
func (scp *ScpDesc) saveRasterToPng() {
	var img image.Image
	switch scp.Settings.Window.Function {
	case dftTabIndex:
		img = scp.dftScopeFullScreen
	case fvTabIndex:
		img = scp.fvScopeFullScreen
	case ffTabIndex:
		img = scp.ffScopeFullScreen
	case nyquistTabIndex:
		img = scp.nyquistScopeFullScreen
	case rlcTabIndex:
		img = scp.ftScopeFullScreen
	default:
		img = scp.ftScopeFullScreen
	}
	if img != nil {
		if IsFuzzer() {
			return
		}
		bg := scp.theme.Color(ColorNameSignalBackground, 0)
		opaqueImg := compositeOverBackground(img, bg)
		fd := dialog.NewFileSave(func(uc fyne.URIWriteCloser, err error) {
			if err != nil {
				slog.Error("file save error", "err", err)
				return
			}
			if uc == nil {
				return
			}
			defer uc.Close()
			scp.updateLastSaveDir(uc.URI())
			png.Encode(uc, opaqueImg)
		}, scp.Window)
		fd.SetFilter(storage.NewExtensionFileFilter([]string{".png"}))
		fd.SetFileName(time.Now().Format("raster_20060102_150405.png"))
		if dir := scp.getLastSaveDir(); dir != nil {
			fd.SetLocation(dir)
		}
		fd.Show()
	}
}

// cancelWriter wraps an io.Writer and fails writes once cancel is closed,
// allowing a long GIF encode to be aborted.
type cancelWriter struct {
	writer io.Writer
	cancel chan struct{}
}

// Write implements io.Writer, returning an error if cancelled.
func (cw *cancelWriter) Write(p []byte) (int, error) {
	select {
	case <-cw.cancel:
		return 0, fmt.Errorf("cancelled")
	default:
		return cw.writer.Write(p)
	}
}

// toggleGifRecording starts or stops GIF recording and updates the button icon.
func (scp *ScpDesc) toggleGifRecording() {
	if scp.gifRecording {
		scp.gifRecording = false
		scp.gifTicker.Stop()
		close(scp.gifStopChan)

		scp.recordGifButton.SetIcon(theme.MediaRecordIcon())
	} else {
		scp.gifRecording = true
		scp.gifFrames = &gif.GIF{}
		scp.gifTicker = time.NewTicker(100 * time.Millisecond)
		scp.gifStopChan = make(chan struct{})

		scp.recordGifButton.SetIcon(theme.MediaStopIcon())

		type rawGifFrame struct {
			img    image.Image
			mx, my float32
			scale  float32
		}

		// Atomic counters for progress tracking.
		var capturedFrames atomic.Int64  // total frames sent to frameChan
		var processedFrames atomic.Int64 // frames finished quantization

		frameChan := make(chan rawGifFrame, 1000)
		var wg sync.WaitGroup
		wg.Add(1)

		// Processing goroutine
		go func() {
			defer wg.Done()
			for raw := range frameChan {
				bg := scp.theme.Color(theme.ColorNameMenuBackground, 0)
				opaqueImg := compositeOverBackground(raw.img, bg)

				if raw.mx >= 0 && raw.my >= 0 {
					if rgba, ok := opaqueImg.(*image.RGBA); ok {
						drawFakeCursor(rgba, int(raw.mx*raw.scale), int(raw.my*raw.scale))
					}
				}

				bounds := opaqueImg.Bounds()
				palettedImg := image.NewPaletted(bounds, palette.Plan9)
				draw.FloydSteinberg.Draw(palettedImg, bounds, opaqueImg, image.ZP)

				scp.gifFrames.Image = append(scp.gifFrames.Image, palettedImg)
				scp.gifFrames.Delay = append(scp.gifFrames.Delay, 10)
				processedFrames.Add(1)
			}
		}()

		// Capture goroutine
		go func() {
			for {
				select {
				case <-scp.gifTicker.C:
					var img image.Image
					var mx, my float32
					var scale float32
					waitChan := make(chan struct{})
					fyne.Do(func() {
						img = scp.Window.Canvas().Capture()
						mx, my = scp.mouseX, scp.mouseY
						scale = scp.Window.Canvas().Scale()
						close(waitChan)
					})
					<-waitChan
					if img != nil {
						select {
						case frameChan <- rawGifFrame{img: img, mx: mx, my: my, scale: scale}:
							capturedFrames.Add(1)
						default:
							slog.Warn("GIF frame dropped due to buffer full")
						}
					}
				case <-scp.gifStopChan:
					close(frameChan)

					fyne.Do(func() {
						if IsFuzzer() {
							go wg.Wait()
							return
						}
						fd := dialog.NewFileSave(func(uc fyne.URIWriteCloser, err error) {
							if err != nil {
								slog.Error("file save error", "err", err)
								go wg.Wait()
								return
							}
							if uc == nil {
								go wg.Wait()
								return
							}

							scp.updateLastSaveDir(uc.URI())

							totalFrames := capturedFrames.Load()

							progressBar := widget.NewProgressBar()
							progressBar.Min = 0
							progressBar.Max = 1
							statusLabel := widget.NewLabel(fmt.Sprintf("Quantizing frames 0 / %d (0%%)", totalFrames))
							statusLabel.Alignment = fyne.TextAlignCenter
							progressContent := container.NewVBox(progressBar, statusLabel)
							progressDlg := dialog.NewCustom("Generating GIF", "Cancel", progressContent, scp.Window)

							cancelChan := make(chan struct{})
							cancelled := false
							progressDlg.SetOnClosed(func() {
								cancelled = true
								close(cancelChan)
							})
							progressDlg.Show()

							go func() {
								defer uc.Close()

								// Wait for remaining frames to process, updating progress bar.
								wgChan := make(chan struct{})
								go func() {
									wg.Wait()
									close(wgChan)
								}()

								ticker := time.NewTicker(100 * time.Millisecond)
								defer ticker.Stop()
							quantizeLoop:
								for {
									select {
									case <-cancelChan:
										storage.Delete(uc.URI())
										return
									case <-wgChan:
										break quantizeLoop
									case <-ticker.C:
										done := processedFrames.Load()
										var frac float64
										if totalFrames > 0 {
											frac = float64(done) / float64(totalFrames)
										}
										// Reserve the last 10% for encoding.
										barVal := frac * 0.9
										pct := int(frac * 100)
										labelText := fmt.Sprintf("Quantizing frames %d / %d (%d%%)", done, totalFrames, pct)
										fyne.Do(func() {
											progressBar.SetValue(barVal)
											statusLabel.SetText(labelText)
										})
									}
								}

								// Phase 2: encoding
								fyne.Do(func() {
									progressBar.SetValue(0.9)
									statusLabel.SetText("Encoding GIF…")
								})

								// Now write the GIF
								cw := &cancelWriter{writer: uc, cancel: cancelChan}
								encodeErr := gif.EncodeAll(cw, scp.gifFrames)
								if encodeErr != nil && !cancelled {
									slog.Error("gif encode error", "err", encodeErr)
								}

								if cancelled {
									storage.Delete(uc.URI())
								} else {
									fyne.Do(func() {
										progressBar.SetValue(1.0)
										statusLabel.SetText("Done!")
									})
									time.Sleep(300 * time.Millisecond)
									progressDlg.Hide()
								}
							}()
						}, scp.Window)
						fd.SetFilter(storage.NewExtensionFileFilter([]string{".gif"}))
						fd.SetFileName(time.Now().Format("screen_20060102_150405.gif"))
						if dir := scp.getLastSaveDir(); dir != nil {
							fd.SetLocation(dir)
						}
						fd.Show()
					})
					return
				}
			}
		}()
	}
}

// saveWindowToPng captures the whole window (with a synthetic mouse cursor)
// and saves it as a PNG via a save dialog.
func (scp *ScpDesc) saveWindowToPng() {
	if IsFuzzer() {
		return
	}
	img := scp.Window.Canvas().Capture()
	if img != nil {
		bg := scp.theme.Color(theme.ColorNameMenuBackground, 0) // Or ColorNameSignalBackground
		opaqueImg := compositeOverBackground(img, bg)

		if scp.mouseX >= 0 && scp.mouseY >= 0 {
			scale := float32(1.0)
			if scp.Window != nil && scp.Window.Canvas() != nil {
				scale = scp.Window.Canvas().Scale()
			}
			if rgba, ok := opaqueImg.(*image.RGBA); ok {
				drawFakeCursor(rgba, int(scp.mouseX*scale), int(scp.mouseY*scale))
			}
		}

		fd := dialog.NewFileSave(func(uc fyne.URIWriteCloser, err error) {
			if err != nil {
				slog.Error("file save error", "err", err)
				return
			}
			if uc == nil {
				return
			}
			defer uc.Close()
			scp.updateLastSaveDir(uc.URI())
			png.Encode(uc, opaqueImg)
		}, scp.Window)
		fd.SetFilter(storage.NewExtensionFileFilter([]string{".png"}))
		fd.SetFileName(time.Now().Format("window_20060102_150405.png"))
		if dir := scp.getLastSaveDir(); dir != nil {
			fd.SetLocation(dir)
		}
		fd.Show()
	}
}

// refreshRastersDirect redraws the raster(s) of the active display function (and the
// digital raster when ports are enabled) directly. It must be called on the Fyne UI thread.
func (scp *ScpDesc) refreshRastersDirect() {
	if scp.Settings == nil {
		return
	}
	targetFunction := scp.Settings.Window.Function
	if targetFunction == genTabIndex || targetFunction == filterTabIndex || targetFunction == extgenTabIndex || targetFunction == vchTabIndex || targetFunction == digPortTabIndex || targetFunction == corrTabIndex || targetFunction == multiTabIndex {
		targetFunction = scp.Settings.Window.LastDispFunction
	}

	switch targetFunction {
	case dftTabIndex:
		if scp.dftRaster != nil {
			canvas.Refresh(scp.dftRaster)
		}
	case fvTabIndex:
		if scp.fvRaster != nil {
			canvas.Refresh(scp.fvRaster)
		}
	case ffTabIndex:
		if scp.ffRaster != nil {
			canvas.Refresh(scp.ffRaster)
		}
	case nyquistTabIndex:
		if scp.nyquistRaster != nil {
			canvas.Refresh(scp.nyquistRaster)
		}
	default:
		if scp.ftRaster != nil {
			canvas.Refresh(scp.ftRaster)
		}
		if scp.timeZoomRaster != nil {
			canvas.Refresh(scp.timeZoomRaster)
		}
	}
	if scp.digitalRaster != nil && (scp.Settings.Digital.Ports[0].Enabled || scp.Settings.Digital.Ports[1].Enabled) {
		scp.digitalRaster.refresh()
	}
}

// refreshRasters redraws the raster(s) of the active display function (and the
// digital raster when ports are enabled) on the Fyne UI thread.
func (scp *ScpDesc) refreshRasters() {
	fyne.Do(scp.refreshRastersDirect)
}

// adcToMv converts a raw ADC value to millivolts for the given input range.
func (scp *ScpDesc) adcToMv(raw float64, chRange genericps.RangeEnum) float64 {
	if scp.MaxValue == 0 {
		return 0
	}
	rangeMv := genericps.InputRangeMv(chRange)
	return math.Round(float64(raw) * float64(rangeMv) / float64(scp.MaxValue))
}

// mvToAdc converts millivolts to a signed ADC value, clamped to
// [MinValue, MaxValue].
func (scp *ScpDesc) mvToAdc(mv int32, chRange genericps.RangeEnum) int32 {
	rangeMv := genericps.InputRangeMv(chRange)
	if rangeMv == 0 || scp.MaxValue == 0 {
		return 0
	}
	adc := int32(math.Round(float64(mv)*float64(scp.MaxValue)) / float64(rangeMv))
	if adc > scp.MaxValue {
		adc = scp.MaxValue
	} else if adc < scp.MinValue {
		adc = scp.MinValue
	}
	return adc
}

// mvToUAdc is like mvToAdc but clamps only the upper bound.
func (scp *ScpDesc) mvToUAdc(mv int32, chRange genericps.RangeEnum) int32 {
	rangeMv := genericps.InputRangeMv(chRange)
	if rangeMv == 0 || scp.MaxValue == 0 {
		return 0
	}
	adc := int32(math.Round(float64(mv)*float64(scp.MaxValue)) / float64(rangeMv))
	if adc > scp.MaxValue {
		adc = scp.MaxValue
	}
	return adc
}

// getScreenScale returns the UI scale factor for the configured screen size.
func (scp *ScpDesc) getScreenScale() float32 {
	if scp.Settings == nil || scp.Settings.ScreenSize == "" {
		return 1.0
	}
	switch scp.Settings.ScreenSize {
	case settings.ScreenSize1920x1080:
		return 1.0
	case settings.ScreenSize1366x768:
		return 0.71
	case settings.ScreenSize1280x720:
		return 0.66
	case settings.ScreenSize1024x768:
		return 0.53
	default:
		return 1.0
	}
}

// getScreenDimensions returns the maximum window size for the configured
// screen size (1920x1080 maps to 1920x1000 to leave room for decorations).
func (scp *ScpDesc) getScreenDimensions() (float32, float32) {
	if scp.Settings == nil || scp.Settings.ScreenSize == "" {
		return 1920, 1000
	}
	parts := strings.Split(scp.Settings.ScreenSize, "x")
	if len(parts) == 2 {
		w, err1 := strconv.ParseFloat(parts[0], 32)
		h, err2 := strconv.ParseFloat(parts[1], 32)
		if err1 == nil && err2 == nil {
			if w == 1920 && h == 1080 {
				return 1920, 1000
			}
			return float32(w), float32(h)
		}
	}
	return 1920, 1000
}

// build2000Gui builds the main window content: tabs, rasters, toolbar and
// controls shared by all supported scope variants.
func (scp *ScpDesc) build2000Gui() {
	scp.psControl.SetMaxSamplingRate(scp.maxSamplingRate)
	initMaps()
	sortInputRanges()
	var (
		themeChangeAction *widget.Button
		changeSide        *widget.Button
		restoreScreen     *widget.Button
		fullScreen        *widget.Button
		logout            *widget.Button
		content           *fyne.Container
	)

	undockable := !scp.isMobileLayout()
	ftLayout := container.New(layout.NewVBoxLayout())
	scp.genLayout = container.New(layout.NewVBoxLayout())
	scp.ftTab = container.NewTabItem(tabNames[ftTabIndex], scp.wrapTabContent(ftLayout))
	fvControls := container.New(layout.NewVBoxLayout())
	scp.genTab = container.NewTabItem(tabNames[genTabIndex], scp.wrapTabContent(scp.genLayout))
	scp.fvTab = container.NewTabItem(tabNames[fvTabIndex], scp.wrapTabContent(fvControls))
	dftLayout := container.New(layout.NewVBoxLayout())
	scp.dftTab = container.NewTabItem(tabNames[dftTabIndex], scp.wrapTabContent(dftLayout))
	ffLayout := container.New(layout.NewVBoxLayout())
	scp.ffTab = container.NewTabItem(tabNames[ffTabIndex], scp.wrapTabContent(ffLayout))
	nyquistLayout := container.New(layout.NewVBoxLayout())
	scp.nyquistTab = container.NewTabItem(tabNames[nyquistTabIndex], scp.wrapTabContent(nyquistLayout))
	scp.rlcLayout = container.New(layout.NewVBoxLayout())
	scp.rlcTab = container.NewTabItem(tabNames[rlcTabIndex], scp.wrapTabContent(scp.rlcLayout))
	scp.filterLayout = container.NewMax()
	scp.filterTab = container.NewTabItem(tabNames[filterTabIndex], scp.filterLayout)
	scp.extgenLayout = container.New(layout.NewVBoxLayout())
	scp.extgenTab = container.NewTabItem(tabNames[extgenTabIndex], scp.wrapTabContent(scp.extgenLayout))
	scp.vchMeasureIndex = -1
	scp.vchTab = container.NewTabItem(tabNames[vchTabIndex], scp.buildVirtualChannelContent(undockable))
	scp.decodeLayout = container.NewMax()
	scp.refreshDecodeTab()
	scp.digGenLayout = container.NewVBox()
	digGenPanel, _ := scp.newDemoDigGenPanel(undockable)
	scp.digGenLayout.Add(digGenPanel)
	scp.digGenTab = container.NewTabItem(tabNames[digGenTabIndex], scp.wrapTabContent(scp.digGenLayout))
	scp.decodeTab = container.NewTabItem(tabNames[decodeTabIndex], scp.decodeLayout)
	scp.digPortLayout = container.NewVBox(scp.buildDigitalPortContent(undockable))
	scp.digPortTab = container.NewTabItem(tabNames[digPortTabIndex], scp.wrapTabContent(scp.digPortLayout))
	scp.corrLayout = container.NewMax()
	scp.corrTab = container.NewTabItem(tabNames[corrTabIndex], scp.corrLayout)
	scp.multiLayout = scp.newMultiscopePanel(undockable)
	scp.multiTab = container.NewTabItem(tabNames[multiTabIndex], scp.wrapTabContent(scp.multiLayout))
	scp.controlTab = container.NewAppTabs(
		scp.ftTab, scp.fvTab, scp.dftTab, scp.ffTab, scp.nyquistTab, scp.rlcTab, scp.digPortTab, scp.genTab, scp.extgenTab, scp.digGenTab, scp.vchTab, scp.decodeTab, scp.filterTab, scp.corrTab, scp.multiTab)
	if !scp.IsMSO {
		scp.controlTab.Remove(scp.digPortTab)
		scp.controlTab.Remove(scp.digGenTab)
	}
	if scp.runningMode != genericps.DemoMode {
		scp.controlTab.Remove(scp.rlcTab)
	}
	if !scp.ExtGenEnabled {
		scp.controlTab.Remove(scp.extgenTab)
	}
	if scp.runningMode == genericps.ScopeMode {
		scp.controlTab.Remove(scp.digGenTab)
	}
	if !scp.MultiEnabled {
		scp.controlTab.Remove(scp.multiTab)
	}

	scp.activeRasterContainer = container.NewMax(scp.ftRaster, scp.dftRaster, scp.fvRaster, scp.ffRaster, scp.nyquistRaster)
	scp.digitalRasterContainer, scp.digitalRaster = scp.newDigitalRaster(scp.Window)
	if scp.digitalRaster.tappable != nil {
		addToTest(scp.digitalRaster.tappable, digitalRasterId, ftTabIndex)
	}
	scp.digitalVSplit = container.NewVSplit(scp.activeRasterContainer, scp.digitalRasterContainer)
	scp.digitalVSplit.Offset = 0.7
	scp.mainSplit = container.NewMax(scp.activeRasterContainer)
	scp.updateDigitalSplit()
	scp.updateDigitalTrigger()

	scp.controlTab.OnSelected = func(t *container.TabItem) {
		prevTab := scp.Settings.Window.Function
		newTab := scp.getFunctionIndex(t)
		scp.handleTabTransition(prevTab, newTab)

		scp.Settings.Window.Function = newTab
		switch newTab {
		case ftTabIndex, fvTabIndex, dftTabIndex, ffTabIndex, nyquistTabIndex:
			scp.Settings.Window.LastDispFunction = newTab
		}
		scp.SaveSettings()
		slog.Debug("tab", "t", *t)

		targetFunction := scp.Settings.Window.Function
		if t == scp.genTab ||
			t == scp.filterTab ||
			t == scp.extgenTab ||
			t == scp.vchTab ||
			t == scp.digPortTab ||
			t == scp.corrTab ||
			t == scp.multiTab {
			targetFunction = scp.Settings.Window.LastDispFunction
		}

		scp.ftRaster.Hide()
		scp.dftRaster.Hide()
		scp.fvRaster.Hide()
		scp.ffRaster.Hide()
		scp.nyquistRaster.Hide()

		showTimeZoom := false
		switch targetFunction {
		case dftTabIndex:
			scp.dftRaster.Show()
			if scp.dftBottomLabelViewer != nil {
				scp.dftBottomLabelViewer.enableRefresh()
			}
		case fvTabIndex:
			scp.fvRaster.Show()
		case ffTabIndex:
			scp.ffFullRefresh = true
			scp.ffRaster.Show()
		case nyquistTabIndex:
			scp.nyquistFullRefresh = true
			scp.nyquistRaster.Show()
		case rlcTabIndex:
			scp.ftRaster.Show()
			showTimeZoom = true
		default:
			scp.ftRaster.Show()
			showTimeZoom = true
		}
		if scp.timeZoomButton != nil {
			if showTimeZoom {
				scp.timeZoomButton.Show()
			} else {
				scp.timeZoomButton.Hide()
			}
		}

		scp.updateAcquisitionParameters()
		scp.activeRasterContainer.Refresh()

		if scp.running {
			if isFreqSweepFunction(targetFunction) && (scp.Settings.Trigger.Type == settings.TriggerTypeInterval || scp.Settings.Trigger.Type == settings.TriggerTypePulseWidth || scp.Settings.Trigger.Type == settings.TriggerTypeDropout || scp.Settings.Trigger.Type == settings.TriggerTypeWindowDropout) {
				scp.psControl.ShowDisplayStatus(ErrWrongFfTrigger, control.Warning)
			}
		}
	}

	scp.timeZoomButton = widget.NewButtonWithIcon("", theme.SearchIcon(), func() {
		scp.openTimeZoomWindow()
	})

	initTabItem := scp.getTabItem(scp.Settings.Window.Function)
	isTabPresent := false
	for _, item := range scp.controlTab.Items {
		if item == initTabItem {
			isTabPresent = true
			break
		}
	}
	if !isTabPresent {
		initTabItem = scp.ftTab
	}

	if initTabItem != nil {
		if scp.controlTab.Selected() == initTabItem {
			if scp.controlTab.OnSelected != nil {
				scp.controlTab.OnSelected(initTabItem)
			}
		} else {
			scp.controlTab.Select(initTabItem)
		}
	}

	for _, item := range scp.controlTab.Items {
		if item != nil {
		}
	}
	addToTest(scp.controlTab, ftFuncId, -1)
	addToTest(scp.controlTab, fvFuncId, -1)
	addToTest(scp.controlTab, dftFuncId, -1)
	addToTest(scp.controlTab, ffFuncId, -1)
	addToTest(scp.controlTab, nyquistFuncId, -1)
	addToTest(scp.controlTab, rlcFuncId, -1)
	addToTest(scp.controlTab, digPortFuncId, -1)
	addToTest(scp.controlTab, genFuncId, -1)
	addToTest(scp.controlTab, extgenFuncId, -1)
	addToTest(scp.controlTab, digGenFuncId, -1)
	addToTest(scp.controlTab, vchFuncId, -1)
	addToTest(scp.controlTab, decodeFuncId, -1)
	addToTest(scp.controlTab, filterFuncId, -1)
	addToTest(scp.controlTab, corrFuncId, -1)
	scp.newChannelPanels(ftLayout)
	scp.newSetTimeDivPanel(ftLayout)
	scp.updateTriggerUIForType()

	scp.newFvPanel(fvControls)
	scp.newDftPanel(dftLayout)
	scp.newFfPanel(ffLayout)
	scp.newNyquistPanel(nyquistLayout)
	scp.newRlcPanel(scp.rlcLayout)
	scp.newDigitalFilterPanel(scp.filterLayout, undockable)
	scp.newCorrPanel(scp.corrLayout, undockable)
	if scp.ExtGenEnabled {
		scp.extgenLayout.Add(scp.newExtGenTab(undockable))
	}
	left := container.New(layout.NewVBoxLayout())
	themeChangeAction = widget.NewButtonWithIcon("", theme.CheckButtonIcon(), func() {
		if scp.theme == Theme(settings.DarkTheme) {
			scp.theme = Theme(settings.LightTheme)
			scp.Settings.Theme = settings.LightTheme
			scp.Settings.ChannelColorIndex = settings.LightChannel
			themeChangeAction.SetIcon(theme.CheckButtonIcon())
			for i := range scp.channelViewers {
				scp.channelViewers[i].enableCheckbox.Refresh()
			}
			fyne.CurrentApp().Settings().SetTheme(scp.theme)
		} else {
			scp.theme = Theme(settings.DarkTheme)
			scp.Settings.ChannelColorIndex = settings.DarkChannel
			scp.Settings.Theme = settings.DarkTheme
			themeChangeAction.SetIcon(theme.CheckButtonIcon())
			fyne.CurrentApp().Settings().SetTheme(scp.theme)
		}
		for i := range scp.channelViewers {
			col := scp.Settings.Channels[i].Col[scp.Settings.ChannelColorIndex]
			scp.channelViewers[i].enableCheckbox.SetColor(col)
			scp.SetChannelColors(col, genericps.ChannelId(i))
		}
		setFlag(scp.themeChanged)
		slog.Debug("themeChanged")
		if scp.toolbar != nil {
			scp.toolbar.Refresh()
		}
		scp.refreshRasters()
		scp.SaveSettings()
	})
	addToTest(themeChangeAction, themeChangeActionId, -1)
	scp.streamEnableButton = widget.NewButton(streamEnabledLabel, func() {
		if scp.psControl == nil {
			return
		}
		newValue := !scp.psControl.GetStreamEnabled()
		scp.psControl.SetStreamEnabled(newValue)
		if scp.Settings != nil {
			scp.Settings.StreamEnabled = &newValue
			scp.SaveSettings()
		}
		scp.updateStreamButtonState()
		if scp.running {
			scp.psControl.RequestRestart()
		}
	})
	scp.updateStreamButtonState()

	scp.runblockButton = widget.NewButtonWithIcon("", theme.MediaPlayIcon(), func() {
		if !scp.running {
			scp.StartRunning()
		} else {
			scp.StopRunning()
		}
	})
	addToTest(scp.runblockButton, runblockButtonId, -1)
	scp.triggerStatusLabel = widget.NewLabel(triggerStopStat)
	scp.triggerStatusLabel.TextStyle = fyne.TextStyle{Bold: true, Monospace: true}
	scp.triggerStatusLabel.Importance = widget.DangerImportance
	addToTest(scp.triggerStatusLabel, triggerStatusLabelId, -1)
	setfullscreen := func() {
		if IsFuzzer() {
			return
		}
		scp.Settings.Window.Fullscreen = true
		scp.Window.SetFullScreen(true)
		go func() {
			time.Sleep(250 * time.Millisecond)
			scp.CalibrateSleepTime()
		}()
	}
	setnofullscreen := func() {
		if IsFuzzer() {
			return
		}
		scp.Settings.Window.Fullscreen = false
		scp.Window.SetFullScreen(false)
		go func() {
			time.Sleep(250 * time.Millisecond)
			scp.CalibrateSleepTime()
		}()
	}

	mode, ok := resolutionModes[scp.Settings.Time.ResolutionMode]
	if !ok {
		mode = genericps.RatioModeNone
	}
	scp.psControl.SetResolutionMode(mode)

	scp.initStatus()
	var saveRasterButton, saveWindowButton, disconnectButton *widget.Button
	if scp.OnDisconnect != nil {
		disconnectButton = widget.NewButtonWithIcon("Server", theme.HomeIcon(), func() {
			if scp.running {
				scp.StopRunning()
			}
			scp.stopStatus()
			scp.OnDisconnect()
		})
		addToTest(disconnectButton, "disconnectButton", -1)
	}
	wrapTopBar := func(tb *fyne.Container) fyne.CanvasObject {
		if scp.isMobileLayout() {
			return container.NewHScroll(tb)
		}
		return tb
	}
	slog.Debug("build2000Gui", "scp.psControl.GetInfo()", scp.psControl.GetInfo())
	if scp.runningMode != genericps.ScopeMode && scp.IsMSO {
		if scp.psControl != nil {
			go func(p0, p1 settings.DigitalPortSettings) {
				scp.psControl.SetDigitalPort(&control.DigitalPortMsg{Port: genericps.Port0, Settings: p0})
				scp.psControl.SetDigitalPort(&control.DigitalPortMsg{Port: genericps.Port1, Settings: p1})
			}(scp.Settings.Digital.Ports[0], scp.Settings.Digital.Ports[1])
		}
	}
	changeSideFunc := func() {
		if changeSide.Icon == theme.NavigateBackIcon() {
			scp.Settings.Window.LeftControl = true
			scp.toolbar.RemoveAll()
			if disconnectButton != nil {
				scp.toolbar.Add(disconnectButton)
			}
			scp.toolbar.Add(scp.runblockButton)
			scp.toolbar.Add(scp.triggerStatusLabel)
			scp.toolbar.Add(scp.streamEnableButton)
			scp.toolbar.Add(scp.timeZoomButton)
			if scp.GifEnabled {
				scp.toolbar.Add(scp.recordGifButton)
			}

			scp.toolbar.Add(saveRasterButton)
			scp.toolbar.Add(saveWindowButton)
			scp.toolbar.Add(fullScreen)
			scp.toolbar.Add(restoreScreen)
			scp.toolbar.Add(changeSide)
			scp.toolbar.Add(themeChangeAction)
			scp.toolbar.Add(logout)
			scp.toolbar.Add(layout.NewSpacer())
			scp.toolbar.Add(scp.status.label)
			content = container.NewBorder(wrapTopBar(scp.toolbar), nil, scp.controlTab, left, scp.mainSplit)
			changeSide.SetIcon(theme.NavigateNextIcon())
		} else {
			scp.Settings.Window.LeftControl = false
			scp.toolbar.RemoveAll()
			scp.toolbar.Add(scp.status.label)
			scp.toolbar.Add(layout.NewSpacer())
			if disconnectButton != nil {
				scp.toolbar.Add(disconnectButton)
			}
			scp.toolbar.Add(scp.runblockButton)
			scp.toolbar.Add(scp.triggerStatusLabel)
			scp.toolbar.Add(scp.streamEnableButton)
			scp.toolbar.Add(scp.timeZoomButton)
			if scp.GifEnabled {
				scp.toolbar.Add(scp.recordGifButton)
			}

			scp.toolbar.Add(saveRasterButton)
			scp.toolbar.Add(saveWindowButton)
			scp.toolbar.Add(fullScreen)
			scp.toolbar.Add(restoreScreen)
			scp.toolbar.Add(changeSide)
			scp.toolbar.Add(themeChangeAction)
			scp.toolbar.Add(logout)
			content = container.NewBorder(wrapTopBar(scp.toolbar), nil, left, scp.controlTab, scp.mainSplit)
			changeSide.SetIcon(theme.NavigateBackIcon())
		}
		scp.toolbar.Refresh()
		scp.Window.SetContent(content)
	}
	saveRasterButton = widget.NewButtonWithIcon("R", theme.DocumentSaveIcon(), func() {
		scp.saveRasterToPng()
	})
	saveWindowButton = widget.NewButtonWithIcon("W", theme.DocumentSaveIcon(), func() {
		scp.saveWindowToPng()
	})
	scp.recordGifButton = widget.NewButtonWithIcon("GIF", theme.MediaRecordIcon(), func() {
		scp.toggleGifRecording()
	})

	fullScreen = widget.NewButtonWithIcon("", theme.ViewFullScreenIcon(), setfullscreen)
	restoreScreen = widget.NewButtonWithIcon("", theme.ViewRestoreIcon(), setnofullscreen)
	if scp.isMobileLayout() {
		fullScreen.Hide()
		restoreScreen.Hide()
	}
	changeSide = widget.NewButtonWithIcon("", theme.NavigateBackIcon(), changeSideFunc)
	if scp.Settings.Window.LeftControl {
		changeSide.SetIcon(theme.NavigateNextIcon())
	}
	addToTest(saveRasterButton, "saveRasterButton", -1)
	addToTest(saveWindowButton, "saveWindowButton", -1)
	if scp.GifEnabled && scp.recordGifButton != nil {
		addToTest(scp.recordGifButton, "recordGifButton", -1)
	}
	if scp.streamEnableButton != nil {
		addToTest(scp.streamEnableButton, "streamEnableButton", -1)
	}
	if scp.timeZoomButton != nil {
		addToTest(scp.timeZoomButton, "timeZoomButton", -1)
	}
	addToTest(fullScreen, fullScreenId, -1)
	addToTest(restoreScreen, restoreScreenId, -1)
	addToTest(changeSide, changeSideId, -1)
	logout = widget.NewButtonWithIcon("", theme.LogoutIcon(), func() {
		if scp.psControl != nil {
			scp.psControl.Shutdown()
		}
		scp.stopStatus()
		scp.App.Quit()
	})
	addToTest(logout, "logout", -1)
	if scp.Settings.Window.LeftControl {
		scp.toolbar = container.New(layout.NewHBoxLayout())
		if disconnectButton != nil {
			scp.toolbar.Add(disconnectButton)
		}
		scp.toolbar.Add(scp.runblockButton)
		scp.toolbar.Add(scp.triggerStatusLabel)
		scp.toolbar.Add(scp.streamEnableButton)
		scp.toolbar.Add(scp.timeZoomButton)
		if scp.GifEnabled {
			scp.toolbar.Add(scp.recordGifButton)
		}

		scp.toolbar.Add(saveRasterButton)
		scp.toolbar.Add(saveWindowButton)
		scp.toolbar.Add(fullScreen)
		scp.toolbar.Add(restoreScreen)
		scp.toolbar.Add(changeSide)
		scp.toolbar.Add(themeChangeAction)
		scp.toolbar.Add(logout)
		scp.toolbar.Add(layout.NewSpacer())
		scp.toolbar.Add(scp.status.label)
		content = container.NewBorder(wrapTopBar(scp.toolbar), nil, scp.controlTab, left, scp.mainSplit)
	} else {
		scp.toolbar = container.New(layout.NewHBoxLayout(), scp.status.label, layout.NewSpacer())
		if disconnectButton != nil {
			scp.toolbar.Add(disconnectButton)
		}
		scp.toolbar.Add(scp.runblockButton)
		scp.toolbar.Add(scp.triggerStatusLabel)
		scp.toolbar.Add(scp.streamEnableButton)
		scp.toolbar.Add(scp.timeZoomButton)
		if scp.GifEnabled {
			scp.toolbar.Add(scp.recordGifButton)
		}

		scp.toolbar.Add(saveRasterButton)
		scp.toolbar.Add(saveWindowButton)
		scp.toolbar.Add(fullScreen)
		scp.toolbar.Add(restoreScreen)
		scp.toolbar.Add(changeSide)
		scp.toolbar.Add(themeChangeAction)
		scp.toolbar.Add(logout)
		content = container.NewBorder(wrapTopBar(scp.toolbar), nil, left, scp.controlTab, scp.mainSplit)
	}

	scp.updateStreamButtonVisibility()

	scp.psControl.SetBufferCallback(func(size int) {
		for i := range scp.displayBuffers {
			if size != len(scp.displayBuffers[i]) {
				if cap(scp.displayBuffers[i]) >= size {
					scp.displayBuffers[i] = scp.displayBuffers[i][:size]
				} else {
					scp.displayBuffers[i] = make([]float32, size)
				}
			}
			if len(scp.displayBuffersMin) > i {
				if size != len(scp.displayBuffersMin[i]) {
					if cap(scp.displayBuffersMin[i]) >= size {
						scp.displayBuffersMin[i] = scp.displayBuffersMin[i][:size]
					} else {
						scp.displayBuffersMin[i] = make([]float32, size)
					}
				}
			}
		}
	})

	scp.psControl.SetEtsBufferCallback(func(size int) {
		scp.psControl.CallBufferCallback(size)
		if size > len(scp.etsBuffer) {
			if cap(scp.etsBuffer) >= size {
				scp.etsBuffer = scp.etsBuffer[:size]
			} else {
				scp.etsBuffer = make([]int64, size)
			}
		} else {
			scp.etsBuffer = scp.etsBuffer[:size]
		}
	})

	scp.psControl.SetRefreshEtsCallback(func(buffers [][]int16, etsInBuffer []int64, xRoundError float64, samplingTimeInterval float64) {
		if len(scp.etsBuffer) != len(etsInBuffer) {
			if cap(scp.etsBuffer) >= len(etsInBuffer) {
				scp.etsBuffer = scp.etsBuffer[:len(etsInBuffer)]
			} else {
				scp.etsBuffer = make([]int64, len(etsInBuffer))
			}
		}
		copy(scp.etsBuffer, etsInBuffer)
		scp.psControl.CallRefreshCallback(buffers, nil, nil, 0, xRoundError, samplingTimeInterval)
	})

	if scp.psControl != nil {
		scp.psControl.SetTriggerStateCallback(func(triggered bool) {
			scp.updateTriggerState(triggered)
		})
	}

	scp.psControl.SetRefreshCallback(func(buffers [][]int16, buffersMin [][]int16, digitalBuffers [][]int16, triggerTimeOffset int64,
		xRoundError, samplingTimeInterval float64) {
		scp.controlXRoundError = xRoundError
		scp.controlTriggerTimeOffset = triggerTimeOffset

		if scp.triggerSettingMsg.Mode == control.ETS && scp.etsSamplingRateDisp != nil && samplingTimeInterval > 0 {
			rateGSs := (1.0 / samplingTimeInterval) / 1e9
			scp.etsSamplingRateDisp.SilentSetValue(int(math.Round(rateGSs * 10)))
		}

		for i := range digitalBuffers {
			if len(scp.digitalDisplayBuffer) > i {
				if len(scp.digitalDisplayBuffer[i]) != len(digitalBuffers[i]) {
					if cap(scp.digitalDisplayBuffer[i]) >= len(digitalBuffers[i]) {
						scp.digitalDisplayBuffer[i] = scp.digitalDisplayBuffer[i][:len(digitalBuffers[i])]
					} else {
						scp.digitalDisplayBuffer[i] = make([]uint8, len(digitalBuffers[i]))
					}
				}
				for j := range digitalBuffers[i] {
					scp.digitalDisplayBuffer[i][j] = uint8(digitalBuffers[i][j])
				}
			}
		}

		var newDecodeState control.DecoderState
		if scp.Settings.Decode.Enabled {
			ch1 := scp.Settings.Decode.Channel1
			ch2 := scp.Settings.Decode.Channel2
			if scp.Settings.Decode.Protocol == "UART" {
				if ch1 >= 0 && ch1 < len(buffers) {
					newDecodeState = control.DecodeUART(buffers[ch1], samplingTimeInterval,
						triggerTimeOffset, scp.Settings.Decode.BaudRate, scp.Settings.Decode.DataBits,
						scp.Settings.Decode.StopBits, scp.Settings.Decode.Parity, scp.Settings.Decode.BitOrder,
						scp.Settings.Decode.Threshold, scp.Settings.Decode.Hysteresis, scp.Settings.Decode.Invert)
				}
			} else if scp.Settings.Decode.Protocol == "SPI" {
				if ch1 >= 0 && ch1 < len(buffers) && ch2 >= 0 && ch2 < len(buffers) {
					ch3 := scp.Settings.Decode.Channel3
					ch4 := scp.Settings.Decode.Channel4
					var misoBuffer []int16
					var csBuffer []int16
					if ch3 >= 0 && ch3 < len(buffers) {
						misoBuffer = buffers[ch3]
					}
					if ch4 >= 0 && ch4 < len(buffers) {
						csBuffer = buffers[ch4]
					}
					newDecodeState = control.DecodeSPI(buffers[ch1], buffers[ch2], misoBuffer, csBuffer,
						scp.Settings.Decode.CSActiveHigh, samplingTimeInterval, triggerTimeOffset,
						scp.Settings.Decode.Threshold, scp.Settings.Decode.Hysteresis, scp.Settings.Decode.Invert)
				}
			} else if scp.Settings.Decode.Protocol == "I2C" {
				if ch1 >= 0 && ch1 < len(buffers) && ch2 >= 0 && ch2 < len(buffers) {
					newDecodeState = control.DecodeI2C(buffers[ch1], buffers[ch2],
						samplingTimeInterval, triggerTimeOffset, scp.Settings.Decode.Threshold,
						scp.Settings.Decode.Hysteresis, scp.Settings.Decode.Invert)
				}
			}
		}

		scp.screenLocker.Lock()
		samplingIntervalChanged := scp.controlSamplingTimeInterval != samplingTimeInterval
		scp.controlSamplingTimeInterval = samplingTimeInterval
		scp.DecodeState = newDecodeState
		scp.UpdateMeasurements(buffers, buffersMin, samplingTimeInterval)
		if samplingIntervalChanged && scp.dftBottomLabelViewer != nil {
			scp.dftBottomLabelViewer.enableRefresh()
		}
		scp.sendClientWaveforms()
		scp.screenLocker.Unlock()
		if samplingIntervalChanged {
			scp.updateBinWidth()
			scp.updateDftDataCollectionTime()
		}

		isSingle := scp.triggerSettingMsg.Mode == control.Single
		if isSingle || !scp.isMobileLayout() {
			if isSingle || atomic.CompareAndSwapInt32(&scp.refreshPending, 0, 1) {
				fyne.Do(func() {
					atomic.StoreInt32(&scp.refreshPending, 0)
					scp.refreshRastersDirect()
					if isSingle {
						scp.runblockButton.SetIcon(theme.MediaPlayIcon())
						scp.running = false
						scp.updateTriggerStateStopped()
					}
				})
			}
			return
		}

		const mobileMinRefreshInterval = 33 * time.Millisecond
		if atomic.CompareAndSwapInt32(&scp.refreshPending, 0, 1) {
			elapsed := time.Duration(time.Now().UnixNano() - scp.lastAutoRefreshNs.Load())
			doRefresh := func() {
				scp.lastAutoRefreshNs.Store(time.Now().UnixNano())
				atomic.StoreInt32(&scp.refreshPending, 0)
				scp.refreshRastersDirect()
			}
			if elapsed >= mobileMinRefreshInterval {
				fyne.Do(doRefresh)
			} else {
				time.AfterFunc(mobileMinRefreshInterval-elapsed, func() {
					fyne.Do(doRefresh)
				})
			}
		}
	})

	for i := range scp.channelViewers {
		if scp.Settings.Channels[i].Enabled {
			scp.channelViewers[i].enableCheckbox.Set()
			if scp.channelViewers[i].dftCheckbox != nil {
				scp.channelViewers[i].dftCheckbox.SetChecked(true)
			}
			scp.channelViewers[i].triggerCheckbox.SetChecked(scp.Settings.Channels[i].TriggerSource)
			scp.channelViewers[i].displayOffsetInt = scp.Settings.Channels[i].DisplayVOffset
			scp.channelViewers[i].dftDisplayOffsetInt = scp.Settings.Channels[i].DftDisplayVOffset
		}
	}
	scp.Window.SetContent(content)
}

// updateDigitalSplit shows the analog/digital vertical split on MSO units when
// a digital port is enabled, otherwise the analog raster alone.
func (scp *ScpDesc) updateDigitalSplit() {
	if scp.mainSplit == nil {
		return
	}
	if scp.IsMSO && (scp.Settings.Digital.Ports[0].Enabled || scp.Settings.Digital.Ports[1].Enabled) {
		// Show the VSplit (analog top + digital bottom, mouse-draggable divider).
		if scp.digitalVSplit.Offset <= 0 || scp.digitalVSplit.Offset >= 1.0 {
			scp.digitalVSplit.Offset = 0.7
		}
		scp.mainSplit.Objects = []fyne.CanvasObject{scp.digitalVSplit}
	} else {
		// Digital off: analog container fills the entire area, no divider.
		scp.mainSplit.Objects = []fyne.CanvasObject{scp.activeRasterContainer}
	}
	scp.mainSplit.Layout = layout.NewMaxLayout()
	scp.mainSplit.Refresh()
	if scp.digitalRaster != nil {
		scp.digitalRaster.refresh()
	}
	if scp.Window != nil && scp.Window.Canvas() != nil {
		scp.Window.Canvas().Refresh(scp.mainSplit)
	}
}

// StartRunning starts the capture or sweep operation and synchronizes with connected Multiscope clients.
func (scp *ScpDesc) StartRunning() {
	if scp.running {
		return
	}
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	if scp.status != nil && scp.status.Code() == StatusFrequencyCannotBeDetected {
		scp.psControl.ShowDisplayStatus("", control.Info)
	}
	if isFreqSweepFunction(scp.getActiveFunctionIndex()) {
		if scp.Settings.Trigger.Type == settings.TriggerTypeInterval || scp.Settings.Trigger.Type == settings.TriggerTypePulseWidth || scp.Settings.Trigger.Type == settings.TriggerTypeDropout || scp.Settings.Trigger.Type == settings.TriggerTypeWindowDropout {
			scp.psControl.ShowDisplayStatus(ErrWrongFfTrigger, control.Warning)
		}
		if scp.Settings.Ff.PtsScreen <= 0 {
			scp.psControl.ShowDisplayStatus("Error: Points per screen cannot be 0", control.Warning)
			return
		}
		// Set up the generator in non-sweep mode; the app controls stepping.
		scp.restartActiveFfGenerator()
	} else {
		if scp.Settings.GenPanel.On {
			scp.applyInternalGenSettings(true)
		}
		for i := 0; i < int(scp.channelCount); i++ {
			scp.applyDemoGenSettings(genericps.ChannelId(i), &scp.Settings.DemoGenPanel[i])
		}
	}
	if scp.Settings.Ff.UseExternalGen && scp.extGen.Connected() {
		// External generator frequency will be set via setGeneratorFreq during the sweep.
	}

	if isFreqSweepFunction(scp.getActiveFunctionIndex()) {
		scp.ResetFfSweep()
		// User requirement: When f(f) or Nyquist is selected then the run button starts the generators that are checked on.
		// Start the application-controlled logarithmic frequency sweep.
		scp.startFfSweep()
	}

	// Ensure acquisition parameters (screen time, sample width) match the
	// currently selected tab before starting the capture.
	scp.updateAcquisitionParameters()

	var err error
	scp.running = true
	scp.runblockButton.SetIcon(theme.MediaPauseIcon())
	scp.updateTriggerStateRunning()

	// Force re-apply trigger settings so the device is synchronized on run.
	triggerCopy := scp.triggerSettingMsg
	triggerCopy.Done = make(chan struct{}, 1)
	scp.psControl.SetTrigger(&triggerCopy)
	<-triggerCopy.Done

	switch scp.triggerSettingMsg.Mode {
	case control.ETS:
		err = scp.psControl.SetETSMode()
	default: // Auto, Repeat, Single, and our forced Auto for f(v)
		err = scp.psControl.SetBlockMode()
	}
	if err == nil {
		scp.broadcastMultiStart()
	} else {
		scp.runblockButton.SetIcon(theme.MediaPlayIcon())
		scp.running = false
		scp.updateTriggerStateStopped()
		slog.Error("", "run error:", err)
	}
}

// IsRunning reports whether acquisition is currently running.
func (scp *ScpDesc) IsRunning() bool {
	return scp.running
}

// StopRunning stops any f(f) sweep and the acquisition, then notifies
// connected Multiscope clients.
func (scp *ScpDesc) StopRunning() {
	scp.stopFfSweep() // stop any running Bode sweep
	err := scp.psControl.Stop()
	if err == nil {
		scp.runblockButton.SetIcon(theme.MediaPlayIcon())
		scp.running = false
		scp.updateTriggerStateStopped()
		scp.broadcastMultiStop()
	} else {
		slog.Error("", "Stop returned", err)
	}
}

func (scp *ScpDesc) isAutoTriggerSupported() bool {
	if scp.Settings == nil || scp.Settings.Trigger.Mode != settings.TriggerModeAuto {
		return false
	}
	switch scp.Settings.Trigger.Type {
	case settings.TriggerTypeWindowPulseWidth,
		settings.TriggerTypeWindowDropout,
		settings.TriggerTypeInterval,
		settings.TriggerTypePulseWidth,
		settings.TriggerTypeDropout,
		settings.TriggerTypeRunt,
		settings.TriggerTypeRiseFall:
		return false
	default:
		return true
	}
}

func (scp *ScpDesc) updateTriggerState(triggered bool) {
	if scp.triggerStatusLabel == nil {
		return
	}
	fyne.Do(func() {
		if !scp.running {
			scp.triggerStatusLabel.Text = triggerStopStat
			scp.triggerStatusLabel.Importance = widget.DangerImportance
			scp.triggerStatusLabel.Refresh()
			return
		}
		if triggered {
			scp.triggerStatusLabel.Text = triggeredStat
			scp.triggerStatusLabel.Importance = widget.SuccessImportance
		} else {
			if scp.isAutoTriggerSupported() {
				scp.triggerStatusLabel.Text = triggerAutoStat
			} else {
				scp.triggerStatusLabel.Text = triggerWaitStat
			}
			scp.triggerStatusLabel.Importance = widget.WarningImportance
		}
		scp.triggerStatusLabel.Refresh()
	})
}

func (scp *ScpDesc) updateTriggerStateStopped() {
	if scp.triggerStatusLabel == nil {
		return
	}
	fyne.Do(func() {
		scp.triggerStatusLabel.Text = triggerStopStat
		scp.triggerStatusLabel.Importance = widget.DangerImportance
		scp.triggerStatusLabel.Refresh()
	})
}

func (scp *ScpDesc) updateTriggerStateRunning() {
	if scp.triggerStatusLabel == nil {
		return
	}
	fyne.Do(func() {
		if !scp.running {
			return
		}
		if scp.isAutoTriggerSupported() {
			scp.triggerStatusLabel.Text = triggerAutoStat
		} else {
			scp.triggerStatusLabel.Text = triggerWaitStat
		}
		scp.triggerStatusLabel.Importance = widget.WarningImportance
		scp.triggerStatusLabel.Refresh()
	})
}

// build2407Gui builds the GUI for units with an internal generator.
func (scp *ScpDesc) build2407Gui() {
	scp.build2000Gui()

	scp.newGenPanel(scp.genLayout)
}

// build2000DemoGui builds the GUI for the demo (simulated) scope.
func (scp *ScpDesc) build2000DemoGui() {

	scp.build2000Gui()
	scp.newDemoGenPanel(scp.genLayout, !scp.isMobileLayout())
	// Re-apply saved DigGen settings so the demo backend starts up with the
	// correct frequency / port-enable state without requiring the user to
	// touch a control first.
	scp.applyDemoDigitalGenSettings()

}

// SetVariant queries the unit variant, disables digital features on non-MSO
// units, and configures channels, sampling rate and the matching GUI builder.
func (scp *ScpDesc) SetVariant() (info string, err error) {
	info, err = scp.psControl.UnitVariantInfo()
	scp.psControl.SetInfo(info)
	scp.psControl.SetScopeModel(control.StringToScopeType(info))
	slog.Debug("scope ", "info string", info)
	scp.IsMSO = strings.Contains(info, "MSO") || info == demo.ScopeDemoVariantInfo
	if !scp.IsMSO {
		scp.Settings.Digital.Ports[0].Enabled = false
		scp.Settings.Digital.Ports[1].Enabled = false
		scp.Settings.Digital.Trigger.Enabled = false
		for i := range scp.Settings.Digital.ChannelsEnabled {
			scp.Settings.Digital.ChannelsEnabled[i] = false
		}
		for i := range scp.Settings.Digital.Trigger.Directions {
			scp.Settings.Digital.Trigger.Directions[i] = genericps.DigitalDontCare
		}
		scp.triggerSettingMsg.DigitalTriggerEnabled = false
		scp.triggerSettingMsg.DigitalDirections = nil
		if scp.psControl != nil {
			scp.psControl.SetDigitalPortEnabled(0, false)
			scp.psControl.SetDigitalPortEnabled(1, false)
		}
	}
	// TODO select preconfigured gui description, including
	// channel count
	// e.g. ETS mode is available, voltage, frequency ranges
	// add refresh rate setting
	if err != nil {
		return
	}
	switch string(info[1]) {
	case "1":
		scp.MaxChannel = genericps.ChA
		scp.channelCount = 1
		scp.triggerSources = []string{"ChA", "None"}
	case "2":
		scp.MaxChannel = genericps.ChB
		scp.channelCount = 2
		scp.triggerSources = []string{"ChA", "ChB", "EXT", "None"}
	case "3":
		scp.MaxChannel = genericps.ChC
		scp.channelCount = 3
		scp.triggerSources = []string{"ChA", "ChB", "ChC", "None"}
	case "4":
		scp.channelCount = 4
		scp.MaxChannel = genericps.ChD
		scp.triggerSources = []string{"ChA", "ChB", "ChC", "ChD", "None"}
	default:
		scp.triggerSources = []string{"ChA", "ChB", "EXT", "None"}
		err = fmt.Errorf("getInfo: unknown variant info %s", info)
		return
	}
	scp.displayBuffers = make([][]float32, scp.channelCount+genericps.NumOfChannelEnum(len(scp.Settings.VirtualChannels)))
	scp.displayBuffersMin = make([][]float32, scp.channelCount+genericps.NumOfChannelEnum(len(scp.Settings.VirtualChannels)))
	scp.bodeBuffers = make([][]bodePoint, scp.channelCount+genericps.NumOfChannelEnum(len(scp.Settings.VirtualChannels)))
	scp.digitalDisplayBuffer = make([][]uint8, 2)
	scp.channelViewers = make([]channelViewerDesc, scp.channelCount)

	scp.virtualChannelEngines = make([]*VirtualChannelEngine, len(scp.Settings.VirtualChannels))
	for i, vch := range scp.Settings.VirtualChannels {
		eng, err := CompileVirtualChannel(vch.Expression)
		if err == nil {
			scp.virtualChannelEngines[i] = eng
		}
	}

	scp.ftPersistentLayers = make([]*image.RGBA, scp.channelCount+genericps.NumOfChannelEnum(len(scp.Settings.VirtualChannels)))
	scp.dftPersistentLayers = make([]*image.RGBA, scp.channelCount+genericps.NumOfChannelEnum(len(scp.Settings.VirtualChannels)))
	scp.MinValue, scp.MaxValue, err = scp.psControl.MinMaxValues()

	switch info {
	case demo.ScopeSimVariantInfo:
		scp.runningMode = genericps.SimMode
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case demo.ScopeDemoVariantInfo:
		scp.runningMode = genericps.DemoMode
		scp.maxSamplingRate = maxSampling1G
		scp.build2000DemoGui()
	case "2206B":
		slog.Warn("2206B not tested")
		scp.maxSamplingRate = maxSampling500M
		scp.build2407Gui()
	case "2207B":
		slog.Warn("2207B not tested")
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "2208B":
		slog.Warn("2208B not tested")
		scp.maxSamplingRate = maxSampling1G
	case "2405A":
		slog.Warn("2405A not tested")
		scp.maxSamplingRate = maxSampling500M
		scp.build2407Gui()
	case "2406B":
		slog.Warn("2406B not tested")
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "2407B":
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "2408B":
		slog.Warn("2408B not tested")
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "24EMU":
		slog.Warn("EMU via PS2000 driver")
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "34EMU":
		slog.Warn("PS2407B via PS3000 driver")
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "44EMU":
		slog.Warn("PS2407B via PS4000 driver")
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "44AEM":
		slog.Warn("PS2407B via PS4000a driver")
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "54AEM":
		slog.Warn("PS2407B via PS5000a driver")
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "64AEM":
		slog.Warn("PS2407B via PS6000a driver")
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "34AEM":
		slog.Warn("PS2407B via PS3000a driver")
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "2206BMSO":
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "2207BMSO":
		slog.Warn("2207BMSO not tested")
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	case "2208BMSO":
		slog.Warn("2208BMSO not tested")
		scp.maxSamplingRate = maxSampling1G
		scp.build2407Gui()
	default:
		err = fmt.Errorf("getInfo: unknown variant info %s cannot set maximum sample rate", info)
		return
	}
	return
}

// setRangeMargin computes the label width margin from a sample label string.
func (scp *ScpDesc) setRangeMargin() {
	left, _, right, _ := scp.boundString("-500.0")
	scp.rangeMargin = right - left + 10.0
}

// MenuWithController is like Menu but uses a pre-built ScopeController (e.g. a
// netcontrol.Client for the remote GUI build) instead of creating a local one
// from a *genericps.Connection. The caller owns the controller lifecycle.
func (scp *ScpDesc) MenuWithController(ctrl control.ScopeController, cfg *settings.PsSettings, fileName string) (err error) {
	scp.SettingFileName = fileName
	scp.triggerSettingMsg.Done = make(chan struct{})
	scp.psControl = ctrl
	scp.Settings = cfg
	if scp.Settings.StreamEnabled != nil {
		scp.psControl.SetStreamEnabled(*scp.Settings.StreamEnabled)
	}
	GlobalScreenScale = scp.getScreenScale()
	return scp.menuInit()
}

// Menu initializes the GUI for a local hardware connection and shows the window.
func (scp *ScpDesc) Menu(con *genericps.Connection, cfg *settings.PsSettings, fileName string) (err error) {
	scp.SettingFileName = fileName
	scp.triggerSettingMsg.Done = make(chan struct{})
	scp.psControl = control.NewControl(con)
	scp.Settings = cfg
	if scp.Settings.StreamEnabled != nil {
		scp.psControl.SetStreamEnabled(*scp.Settings.StreamEnabled)
	}
	GlobalScreenScale = scp.getScreenScale()
	return scp.menuInit()
}

// menuInit creates the window, rasters and signal flags, detects the variant
// (building the GUI), sizes the window and shows it.
func (scp *ScpDesc) menuInit() (err error) {
	scp.theme = Theme(scp.Settings.Theme)
	fyne.CurrentApp().Settings().SetTheme(scp.theme)
	if scp.Window == nil {
		scp.Window = scp.App.NewWindow("")
		scp.Window.SetMaster()
	}
	scp.ftScopeFullScreen = scp.newScopeScreen(image.Point{1024, 768})
	scp.dftScopeFullScreen = scp.newScopeScreen(image.Point{1024, 768})
	scp.fvScopeFullScreen = scp.newScopeScreen(image.Point{1024, 768})
	scp.ffScopeFullScreen = scp.newScopeScreen(image.Point{1024, 768})
	scp.nyquistScopeFullScreen = scp.newScopeScreen(image.Point{1024, 768})
	scp.setRangeMargin()
	scp.ftRaster = scp.newScreenRaster(scp.ftRasterGenerator, scp.Window, false, false, false, false)
	scp.dftRaster = scp.newScreenRaster(scp.dftRasterGenerator, scp.Window, true, false, false, false)
	scp.fvRaster = scp.newScreenRaster(scp.fvRasterGenerator, scp.Window, false, true, false, false)
	scp.ffRaster = scp.newScreenRaster(scp.ffRasterGenerator, scp.Window, false, false, true, false)
	scp.nyquistRaster = scp.newNyquistScreenRaster(scp.nyquistRasterGenerator, scp.Window)
	scp.fvViewer = newFvViewer(scp.fvScopeFullScreen, image.Rect(0, 0, 1024, 768), scp)
	scp.addFvDrawer(scp.fvViewer)
	addToTest(scp.ftRaster, ftRasterId, ftTabIndex)
	addToTest(scp.dftRaster, dftRasterId, dftTabIndex)
	addToTest(scp.fvRaster, fvRasterId, fvTabIndex)
	addToTest(scp.ffRaster, ffRasterId, ffTabIndex)
	addToTest(scp.nyquistRaster, nyquistRasterId, nyquistTabIndex)
	scp.themeChanged = createFlag()
	scp.repartition = createFlag()
	scp.tzRepartition = createFlag()
	scp.ffBufferDone = make(chan struct{}, 1)

	var info string
	info, err = scp.SetVariant()
	if err != nil {
		slog.Error("", "Menu GetInfo err=", err)
		return
	}
	scp.Window.SetTitle(info)

	sw, sh := scp.getScreenDimensions()
	winW := float32(scp.Settings.Window.Width)
	winH := float32(scp.Settings.Window.Height)
	if winW > sw {
		winW = sw
	}
	if winH > sh {
		winH = sh
	}
	scp.Window.Resize(fyne.NewSize(winW, winH))

	if scp.Settings.Window.Fullscreen {
		scp.Window.SetFullScreen(true)
	}
	scp.Window.Show()
	scp.hookWindowMouseLeave(scp.Window)
	return
}

// numericalEntry is a customized Fyne entry widget designed to input numerical values only.
type numericalEntry struct {
	widget.Entry
}

// newNumericalEntry creates a numericalEntry.
func newNumericalEntry() *numericalEntry {
	e := &numericalEntry{}
	e.ExtendBaseWidget(e)
	return e
}

// TypedRune accepts only digits and characters valid in a decimal/exponent number.
func (e *numericalEntry) TypedRune(r rune) {
	if (r >= '0' && r <= '9') || r == '.' || r == '-' || r == 'e' || r == 'E' || r == '+' {
		e.Entry.TypedRune(r)
	}
}

// getFunctionIndex maps a tab item to its function index (default f(t)).
func (scp *ScpDesc) getFunctionIndex(tab *container.TabItem) int {
	if tab == nil {
		return ftTabIndex
	}
	switch tab {
	case scp.ftTab:
		return ftTabIndex
	case scp.fvTab:
		return fvTabIndex
	case scp.dftTab:
		return dftTabIndex
	case scp.ffTab:
		return ffTabIndex
	case scp.nyquistTab:
		return nyquistTabIndex
	case scp.rlcTab:
		return rlcTabIndex
	case scp.genTab:
		return genTabIndex
	case scp.filterTab:
		return filterTabIndex
	case scp.extgenTab:
		return extgenTabIndex
	case scp.digGenTab:
		return digGenTabIndex
	case scp.digPortTab:
		return digPortTabIndex
	case scp.vchTab:
		return vchTabIndex
	case scp.decodeTab:
		return decodeTabIndex
	case scp.corrTab:
		return corrTabIndex
	case scp.multiTab:
		return multiTabIndex
	default:
		return ftTabIndex
	}
}

// getTabItem is the inverse of getFunctionIndex (default f(t) tab).
func (scp *ScpDesc) getTabItem(funcIndex int) *container.TabItem {
	switch funcIndex {
	case ftTabIndex:
		return scp.ftTab
	case fvTabIndex:
		return scp.fvTab
	case dftTabIndex:
		return scp.dftTab
	case ffTabIndex:
		return scp.ffTab
	case nyquistTabIndex:
		return scp.nyquistTab
	case rlcTabIndex:
		return scp.rlcTab
	case genTabIndex:
		return scp.genTab
	case filterTabIndex:
		return scp.filterTab
	case extgenTabIndex:
		return scp.extgenTab
	case digGenTabIndex:
		return scp.digGenTab
	case digPortTabIndex:
		return scp.digPortTab
	case vchTabIndex:
		return scp.vchTab
	case decodeTabIndex:
		return scp.decodeTab
	case corrTabIndex:
		return scp.corrTab
	case multiTabIndex:
		return scp.multiTab
	default:
		return scp.ftTab
	}
}

// getActiveFunctionIndex returns the function index of the selected tab.
func (scp *ScpDesc) getActiveFunctionIndex() int {
	if scp.controlTab == nil {
		return ftTabIndex
	}
	return scp.getFunctionIndex(scp.controlTab.Selected())
}

// sendTriggerUpdate serializes and coalesces trigger updates sent to the hardware.
// At most one update is in flight at a time; subsequent updates while in flight are
// coalesced so that the hardware always receives the latest trigger state without
// flooding SetTriggerCh with concurrent goroutines.
func (scp *ScpDesc) sendTriggerUpdate(msg control.TriggerDescMsg) {
	if scp == nil || scp.psControl == nil {
		return
	}
	scp.triggerUpdateMu.Lock()
	if scp.triggerUpdateActive {
		msgCopy := msg
		scp.triggerUpdatePending = &msgCopy
		scp.triggerUpdateMu.Unlock()
		return
	}
	scp.triggerUpdateActive = true
	scp.triggerUpdatePending = nil
	scp.triggerUpdateMu.Unlock()

	go func(initialMsg control.TriggerDescMsg) {
		currentMsg := initialMsg
		for {
			currentMsg.Done = make(chan struct{}, 1)
			scp.psControl.SetTrigger(&currentMsg)
			<-currentMsg.Done

			// Rate limit hardware updates: wait 80ms before sending the next update.
			// This prevents slider dragging from spamming the scope USB driver with 50+ restarts/sec.
			time.Sleep(80 * time.Millisecond)

			scp.triggerUpdateMu.Lock()
			if scp.triggerUpdatePending == nil {
				scp.triggerUpdateActive = false
				scp.triggerUpdateMu.Unlock()
				return
			}
			currentMsg = *scp.triggerUpdatePending
			scp.triggerUpdatePending = nil
			scp.triggerUpdateMu.Unlock()
		}
	}(msg)
}
