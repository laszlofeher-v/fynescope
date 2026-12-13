////go:build test

package gui

import (
	"encoding/json"
	"fmt"
	"fynescope/disp7"
	"fynescope/selectscroll"
	"fynescope/sliderscroll"
	"io"
	"log"
	"log/slog"
	"math"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"fynescope/settings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

const (
	maxLoggedErrors = 256
)
const (
	ftFuncId                       = "ftFunc"
	fvFuncId                       = "fvFunc"
	dftFuncId                      = "dftFunc"
	genFuncId                      = "genFunc"
	filterFuncId                   = "filterFunc"
	ffFuncId                       = "ffFunc"
	nyquistFuncId                  = "nyquistFunc"
	runblockButtonId               = "runblockButton"
	triggerStatusLabelId           = "triggerStatusLabel"
	themeChangeActionId            = "themeChangeAction"
	genAmpdSetId                   = "genAmpSet"
	genFreqSetId                   = "genFreqSet"
	genFreqId                      = "genFreq"
	genShowId                      = "genShow"
	genCheckId                     = "genCheck"
	chEnableId                     = "chEnable"
	vRangeId                       = "vRange"
	invertId                       = "invert"
	x10Id                          = "x10"
	triggerCheckId                 = "triggerCheck"
	persId                         = "pers"
	timeSelectId                   = "timeSelect"
	unitSelectId                   = "unitSelect"
	acdcId                         = "acdc"
	genMinFrqId                    = "genLowerLimit"
	genStepFreqId                  = "genStepFreq"
	genMaxFrqId                    = "genUpperLimit"
	genAmpId                       = "genAmp"
	genOffsetId                    = "genOffset"
	genSweepId                     = "genSweepId"
	ftRasterId                     = "ftRaster"
	dftRasterId                    = "dftRaster"
	fvRasterId                     = "fvRaster"
	fvEnableId                     = "fvEnable"
	fvXCheckId                     = "fvXCheck"
	fvVRangeId                     = "fvVRange"
	fvX10Id                        = "fvX10"
	ffRasterId                     = "ffRaster"
	digitalRasterId                = "digitalRaster"
	fullScreenId                   = "fullScreen"
	restoreScreenId                = "restoreScreen"
	changeSideId                   = "changeSide"
	helpButtonId                   = "helpButton"
	triggerThresholdDispId         = "triggerThresholdDisp"
	triggerHysteresisDispId        = "triggerHysteresisDisp"
	triggerModeSelectId            = "triggerModeSelect"
	triggerTypeSelectId            = "triggerTypeSelect"
	triggerCalculationModeSelectId = "triggerCalculationModeSelect"
	intervalTypeSelectId           = "intervalTypeSelect"
	intervalTimeLowerDispId        = "intervalTimeLowerDisp"
	intervalTimeUpperDispId        = "intervalTimeUpperDisp"
	intervalTimeSingleDispId       = "intervalTimeSingleDisp"
	etsInterleaveDispId            = "etsInterleaveDisp"
	etsCyclesDispId                = "etsCyclesDisp"
	dftEnableId                    = "dftEnable"
	dftPersId                      = "dftPers"
	dftVRangeId                    = "dftVRange"
	dftX10Id                       = "dftX10"
	dftWindowId                    = "dftWindow"
	dftModeId                      = "dftMode"
	dftMaxFreqValId                = "dftMaxFreqVal"
	dftBinId                       = "dftBin"
	dftSampleRateId                = "dftSampleRate"
	dftSampleUnitId                = "dftSampleUnit"
	extGenOnOffId                  = "extGenOnOff"
	extGenWaveTypeId               = "extGenWaveType"
	extGenFreqId                   = "extGenFreq"
	extGenAmpId                    = "extGenAmp"
	extGenOffsetId                 = "extGenOffset"
	extGenPhaseId                  = "extGenPhase"
	extGenImpOhmsId                = "extGenImpOhms"
	ipmId                          = "ipm"
	resSelectId                    = "resSelect"
	triggerDirectionId             = "triggerDirection"
	chOffsetId                     = "chOffsetId"
	genRiseFallTimeId              = "genRiseFallTime"
	genNoiseAmpId                  = "genNoiseAmp"
	genPhaseNoiseId                = "genPhaseNoise"
	genPhaseId                     = "genPhase"
	genDwellTimeId                 = "genDwellTime"
	genWaveTypeId                  = "genWaveType"
	genOperationId                 = "genOperation"
	ffMinFreqId                    = "ffMinFreq"
	ffMaxFreqId                    = "ffMaxFreq"
	ffDeltaTId                     = "ffDeltaT"
	ffCyclesId                     = "ffCycles"
	ffPtsScreenId                  = "ffPtsScreen"
	ffAmpId                        = "ffAmp"
	ffOffsetId                     = "ffOffset"
	ffExtGenSelectId               = "ffExtGenSelect"
	ffDispUnitSelectId             = "ffDispModeSelect"
	ffPhaseCheckId                 = "ffPhaseCheck"
	ffRefCheckId                   = "ffRefCheck"
	ffEnableId                     = "ffEnable"
	ffX10Id                        = "ffX10"
	ffVRangeId                     = "ffVRange"
	nyquistRasterId                = "nyquistRaster"
	nyquistMinFreqId               = "nyquistMinFreq"
	nyquistMaxFreqId               = "nyquistMaxFreq"
	nyquistDeltaTId                = "nyquistDeltaT"
	nyquistCyclesId                = "nyquistCycles"
	nyquistPtsScreenId             = "nyquistPtsScreen"
	nyquistAmpId                   = "nyquistAmp"
	nyquistOffsetId                = "nyquistOffset"
	nyquistExtGenSelectId          = "nyquistExtGenSelect"
	nyquistUnitSelectId            = "nyquistUnitSelect"
	nyquistRefCheckId              = "nyquistRefCheck"
	nyquistEnableId                = "nyquistEnable"
	nyquistX10Id                   = "nyquistX10"
	nyquistVRangeId                = "nyquistVRange"
	nyquistAutoScaleId             = "nyquistAutoScale"
	nyquistUnitCircleId            = "nyquistUnitCircle"
	nyquistMirrorId                = "nyquistMirror"
	nyquistMarkersId               = "nyquistMarkers"
	nyquistMarginsId               = "nyquistMargins"
	nyquistResetViewId             = "nyquistResetView"
	nyquistLogXId                  = "nyquistLogX"
	rlcFuncId                      = "rlcFunc"
	extgenFuncId                   = "extgenFunc"
	digPortFuncId                  = "digPortFunc"
	digGenFuncId                   = "digGenFunc"
	vchFuncId                      = "vchFunc"
	decodeFuncId                   = "decodeFunc"
	corrFuncId                     = "corrFunc"
	corrUndockBtn                  = "corrUndockBtn"
	multiUndockBtn                 = "multiUndockBtn"
	rlcTypeId                      = "rlcType"
	rlcRId                         = "rlcR"
	rlcRUnitId                     = "rlcRUnit"
	rlcLId                         = "rlcL"
	rlcLUnitId                     = "rlcLUnit"
	rlcCId                         = "rlcC"
	rlcCUnitId                     = "rlcCUnit"
	rlcQId                         = "rlcQ"
	vchNameEntryId                 = "vchNameEntry"
	vchExprEntryId                 = "vchExprEntry"
	vchAcceptBtnId                 = "vchAcceptBtn"
	vchDeleteBtnId                 = "vchDeleteBtn"
	vchNewBtnId                    = "vchNewBtn"
	timeout                        = time.Duration(30) * time.Second
)

type (
	testCase struct {
		cmd             string
		resultImageName string
	}
)

// TestControl holds a reference to a UI widget and its parent tab.
// This is used by the fuzzer to interact with components regardless of their layout hierarchy.
type TestControl struct {
	Obj fyne.CanvasObject
	Tab int
}

var (
	sleepTime    = 100 * time.Millisecond
	sleepTimeMu  sync.RWMutex
	activeScp    *ScpDesc
	controls     map[string]TestControl
	tabValidKeys map[int][]string
	controlsMtx  sync.RWMutex
	// fuzzerEventMtx guards fyne.Do event dispatches against concurrent window
	// destruction. All rand* event helpers hold a read lock; randCloseWindow
	// holds a write lock so no new events reach GLFW while a window is torn down.
	fuzzerEventMtx     sync.RWMutex
	FuzzerCommitID     string
	minFuzzerSleepTime = 150 * time.Millisecond
	minFuzzerSleepMu   sync.RWMutex
)

// GetSleepTime returns the current dynamically calculated sleep duration,
// adjusting for full-screen mode if currently active.
func GetSleepTime() time.Duration {
	sleepTimeMu.RLock()
	d := sleepTime
	scp := activeScp
	sleepTimeMu.RUnlock()

	if IsFuzzer() {
		minFuzzerSleepMu.RLock()
		minSleep := minFuzzerSleepTime
		minFuzzerSleepMu.RUnlock()
		if d < minSleep {
			d = minSleep
		}
	}

	if scp != nil && scp.Window != nil {
		if scp.Window.FullScreen() || (scp.Settings != nil && scp.Settings.Window.Fullscreen) {
			// In full screen, raster rendering, buffer reallocation, and compositing
			// takes significantly longer. Scale sleep time to prevent UI event queue
			// starvation and screen jamming.
			fsSleep := time.Duration(float64(d) * 2.5)
			if fsSleep < 150*time.Millisecond {
				fsSleep = 150 * time.Millisecond
			}
			return fsSleep
		}
	}
	return d
}

// SetSleepTime safely updates the sleep duration.
func SetSleepTime(d time.Duration) {
	if IsFuzzer() {
		minFuzzerSleepMu.RLock()
		minSleep := minFuzzerSleepTime
		minFuzzerSleepMu.RUnlock()
		if d < minSleep {
			d = minSleep
		}
	}
	sleepTimeMu.Lock()
	defer sleepTimeMu.Unlock()
	sleepTime = d
}

// CalibrateSleepTime calculates the optimal sleepTime based on CPU and Video speed.
// It benchmarks CPU computation latency and UI thread event dispatch latency,
// measures OpenGL window canvas rendering/capture time, and computes a sleepTime
// that allows the GUI to reliably process commands without lagging or freezing.
func (scp *ScpDesc) CalibrateSleepTime() time.Duration {
	if IsFuzzer() {
		return 150 * time.Millisecond
	}
	sleepTimeMu.Lock()
	activeScp = scp
	sleepTimeMu.Unlock()

	// 1. Measure CPU performance (realistic waveform math & raster calculation latency)
	cpuBenchStart := time.Now()
	const iters = 200_000
	var acc float64
	for i := 0; i < iters; i++ {
		acc += math.Sin(float64(i)*0.01) * math.Cos(float64(i)*0.02)
	}
	_ = acc
	cpuBenchTime := time.Since(cpuBenchStart)

	// Measure UI event queue round-trip latency
	var cpuEventLatency time.Duration
	eventQueueCh := make(chan struct{})
	eventStart := time.Now()
	fyne.Do(func() {
		close(eventQueueCh)
	})
	select {
	case <-eventQueueCh:
		cpuEventLatency = time.Since(eventStart)
	case <-time.After(2 * time.Second):
		cpuEventLatency = 50 * time.Millisecond
	}
	tCPU := cpuBenchTime + cpuEventLatency

	// 2. Measure Video / GPU rendering performance
	tVideo := 16 * time.Millisecond // Default baseline (60Hz VSync)
	if scp != nil && scp.Window != nil && scp.Window.Canvas() != nil {
		videoCh := make(chan time.Duration, 1)
		fyne.Do(func() {
			start := time.Now()
			_ = scp.Window.Canvas().Capture()
			videoCh <- time.Since(start)
		})
		select {
		case dur := <-videoCh:
			tVideo = dur
		case <-time.After(3 * time.Second):
			tVideo = 50 * time.Millisecond
		}
	}

	// Ensure video time accounts for standard 60Hz display refresh (16.6ms)
	if tVideo < 16*time.Millisecond {
		tVideo = 16 * time.Millisecond
	}

	// 3. Resolution scaling factor
	resFactor := 1.0
	if scp != nil && scp.Window != nil && scp.Window.Canvas() != nil {
		sz := scp.Window.Canvas().Size()
		if sz.Width > 0 && sz.Height > 0 {
			area := float64(sz.Width * sz.Height)
			baseArea := 1024.0 * 768.0
			if area > baseArea {
				resFactor = math.Sqrt(area / baseArea)
			}
		}
		if scp.Window.FullScreen() || (scp.Settings != nil && scp.Settings.Window.Fullscreen) {
			if resFactor < 2.0 {
				resFactor = 2.0
			}
		}
	}

	// 4. Compute conservative sleepTime:
	// A single GUI event triggers UI dispatch, control state changes,
	// raster repartition/redraw, and OpenGL frame presentation.
	// Use 3x CPU + 3x Video, scaled by resolution factor.
	calculated := time.Duration(float64((3*tCPU)+(3*tVideo)) * resFactor)

	// Clamp between safe minimum (60ms windowed, 150ms full-screen) and maximum (500ms)
	minSleep := 60 * time.Millisecond
	if scp != nil && scp.Window != nil && (scp.Window.FullScreen() || (scp.Settings != nil && scp.Settings.Window.Fullscreen)) {
		minSleep = 150 * time.Millisecond
	}
	const maxSleep = 500 * time.Millisecond

	if calculated < minSleep {
		calculated = minSleep
	} else if calculated > maxSleep {
		calculated = maxSleep
	}

	SetSleepTime(calculated)
	log.Printf("Calibrated sleepTime: %v (CPU: %v, Video: %v, ResFactor: %.2f)", calculated, tCPU, tVideo, resFactor)
	return calculated
}

func IsFuzzer() bool {
	return FuzzerCommitID != "" || os.Getenv("FUZZER_COMMIT_ID") != ""
}

func init() {
	controls = make(map[string]TestControl)
	tabValidKeys = make(map[int][]string)
}

var (
	objToName    = make(map[fyne.CanvasObject]string)
	objToNameMtx sync.RWMutex
)

// addToTest registers a Fyne canvas object to the global controls map,
// making it available for programmatic interactions by the fuzzer.
func addToTest(obj fyne.CanvasObject, name string, tabID int) {
	controlsMtx.Lock()
	if _, exists := controls[name]; !exists {
		tabValidKeys[tabID] = append(tabValidKeys[tabID], name)
	}
	controls[name] = TestControl{Obj: obj, Tab: tabID}
	controlsMtx.Unlock()

	if obj != nil {
		objToNameMtx.Lock()
		objToName[obj] = name
		objToNameMtx.Unlock()
	}
}

func getControlNameByObject(obj fyne.CanvasObject) (string, bool) {
	if obj == nil {
		return "", false
	}
	objToNameMtx.RLock()
	defer objToNameMtx.RUnlock()
	name, ok := objToName[obj]
	return name, ok
}

// wait pauses execution for a short predefined duration to allow GUI operations,
// animations, and state changes to settle before the next automated interaction.
func wait() {
	time.Sleep(GetSleepTime())
}

// doEvent is the safe wrapper for all fuzzer event dispatches.
// It executes fn on the UI thread, waits for it to finish, and then sleeps
// for the calibrated duration to allow GUI operations, animations, and raster
// rendering to settle before dispatching the next automated interaction.
// It returns true if the event executed successfully, or false if it timed out.
func doEvent(fn func()) bool {
	fuzzerEventMtx.RLock()
	defer fuzzerEventMtx.RUnlock()
	return doEventUnlocked(fn)
}

var uiTimedOut atomic.Bool

// doEventUnlocked is doEvent for callers that already hold fuzzerEventMtx.
func doEventUnlocked(fn func()) bool {
	done := make(chan struct{})
	fyne.Do(func() {
		defer close(done)
		fn()
	})
	select {
	case <-done:
		wait()
		return true
	case <-time.After(10 * time.Second):
		uiTimedOut.Store(true)
		log.Println("ERROR: doEvent timed out waiting for UI thread")
		buf := make([]byte, 1<<20)
		n := runtime.Stack(buf, true)
		log.Println(string(buf[:n]))
		return false
	}
}

var keyNames = []fyne.KeyName{
	fyne.KeyUp, fyne.KeyDown, fyne.KeyLeft,
	fyne.KeyRight, fyne.KeyDelete, fyne.KeyBackspace,
	fyne.Key0, fyne.Key1, fyne.Key2,
	fyne.Key3, fyne.Key4, fyne.Key5,
	fyne.Key6, fyne.Key7, fyne.Key8, fyne.Key9}

// randKey simulates a random keyboard interaction on the target widget.
// It returns true if an event was successfully dispatched to a visible control.
func randKey(name string) bool {
	controlsMtx.RLock()
	ctrl, ok := controls[name]
	controlsMtx.RUnlock()
	c := ctrl.Obj
	if !ok || c == nil || !c.Visible() {
		return false
	}
	switch c := c.(type) {
	case *disp7.DigitArray:
		slog.Debug("randKey", "name", name)
		key := keyNames[rand.Intn(len(keyNames))]
		return doEvent(func() {
			c.TypedKey(&fyne.KeyEvent{Name: key})
		})
	case *digitEntry:
		slog.Debug("randKey", "name", name)
		return doEvent(func() {
			if rand.Float32() < 0.2 && len(c.Text) > 0 {
				c.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
			} else {
				key := keyNames[rand.Intn(len(keyNames))]
				c.TypedKey(&fyne.KeyEvent{Name: key})
			}
		})
	case *widget.Entry:
		slog.Debug("randKey", "name", name)
		return doEvent(func() {
			if rand.Float32() < 0.2 && len(c.Text) > 0 {
				c.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
			} else {
				key := keyNames[rand.Intn(len(keyNames))]
				c.TypedKey(&fyne.KeyEvent{Name: key})
			}
		})
	case *framelessEntry:
		slog.Debug("randKey", "name", name)
		return doEvent(func() {
			if rand.Float32() < 0.2 && len(c.Text) > 0 {
				c.TypedKey(&fyne.KeyEvent{Name: fyne.KeyBackspace})
			} else {
				key := keyNames[rand.Intn(len(keyNames))]
				c.TypedKey(&fyne.KeyEvent{Name: key})
			}
		})
	case fyne.Focusable:
		slog.Debug("randKey", "name", name)
		key := keyNames[rand.Intn(len(keyNames))]
		return doEvent(func() {
			c.TypedKey(&fyne.KeyEvent{Name: key})
		})
	case keyer:
		slog.Debug("randKey", "name", name)
		key := keyNames[rand.Intn(len(keyNames))]
		return doEvent(func() {
			c.typedKey(0, 0, key)
		})
	default:
		return false
	}
}
func isWindowOpenControl(name string) bool {
	switch name {
	case "timeZoomButton", "genAwgEditorBtn", "demoAwgEditorBtn", "awgPatternGenBtn", "demoGenUndockBtnMain":
		return true
	default:
		return strings.HasSuffix(name, "UndockBtn")
	}
}

func internalTap(name string, isFuzzer bool) bool {
	controlsMtx.RLock()
	ctrl, ok := controls[name]
	controlsMtx.RUnlock()
	c := ctrl.Obj
	if !ok || c == nil {
		if !isFuzzer {
			log.Printf("%s cannot use type <nil>\n", name)
		}
		return false
	}
	if isFuzzer && !c.Visible() {
		return false
	}

	switch c := c.(type) {
	case *container.AppTabs:
		if isFuzzer {
			slog.Debug("randTap", "name", name)
		}
		return doEvent(func() {
			var targetText string
			switch name {
			case ftFuncId:
				targetText = "f(t)"
			case fvFuncId:
				targetText = "f(v)"
			case dftFuncId:
				targetText = "FFT"
			case ffFuncId:
				targetText = "f(f)"
			case nyquistFuncId:
				targetText = "Nyquist"
			case rlcFuncId:
				targetText = "RLC"
			case digPortFuncId:
				targetText = "digital"
			case genFuncId:
				targetText = "gen"
			case extgenFuncId:
				targetText = "extgen"
			case digGenFuncId:
				targetText = "digGen"
			case vchFuncId:
				targetText = "vch"
			case decodeFuncId:
				targetText = "decode"
			case filterFuncId:
				targetText = "filter"
			case corrFuncId:
				targetText = "corr"
			default:
				if len(c.Items) > 0 {
					c.SelectIndex(rand.Intn(len(c.Items)))
				}
				return
			}
			if targetText != "" {
				for idx, item := range c.Items {
					if item.Text == targetText {
						c.SelectIndex(idx)
						break
					}
				}
			}
		})
	case *selectscroll.SelectScroll:
		if isFuzzer {
			slog.Debug("randTap", "name", name)
			n := rand.Intn(len(c.Options))
			return doEvent(func() {
				c.SetSelectedIndex(n)
			})
		} else {
			if !isFuzzer {
				log.Printf("%s cannot use type %T\n", name, c)
			}
			return false
		}

	case *widget.Check:
		if isFuzzer {
			slog.Debug("randTap", "name", name)
		}
		return doEvent(func() {
			c.SetChecked(!c.Checked)
		})

	case fyne.Tappable:
		if isFuzzer && name == "logout" {
			return false
		}
		if isFuzzer {
			slog.Debug("randTap", "name", name)
		}
		tapFn := func() {
			c.Tapped(&fyne.PointEvent{AbsolutePosition: fyne.Position{X: 0, Y: 0}, Position: fyne.Position{X: 0, Y: 0}})
		}
		var res bool
		if isFuzzer && isWindowOpenControl(name) {
			// Opening a window must not overlap any other fuzzer event.
			fuzzerEventMtx.Lock()
			res = doEventUnlocked(tapFn)
			time.Sleep(300 * time.Millisecond)
			fuzzerEventMtx.Unlock()
		} else {
			res = doEvent(tapFn)
		}
		if isFuzzer && (name == fullScreenId || name == restoreScreenId) {
			time.Sleep(300 * time.Millisecond)
		}
		return res
	default:
		if !isFuzzer {
			log.Printf("%s cannot use type %T\n", name, c)
		}
		return false
	}
}

// randTap simulates a random tap (click) event on the target widget.
// It returns true if the widget was successfully tapped.
func randTap(name string) bool {
	return internalTap(name, true)
}
func internalScroll(name string, n int, isFuzzer bool) bool {
	controlsMtx.RLock()
	ctrl, ok := controls[name]
	controlsMtx.RUnlock()
	c := ctrl.Obj
	if !ok || c == nil {
		return false
	}
	if isFuzzer && !c.Visible() {
		return false
	}

	delta := float32(n)
	if n < 0 {
		n = -n
	}

	allOk := true
	switch c := c.(type) {
	case *screenRaster:
		if isFuzzer {
			slog.Debug("randScroll", "name", name)
		}
		if isFuzzer && n > 2 {
			n = 2
		}
		for ; n > 0; n-- {
			if !doEvent(func() {
				if isFuzzer && (int(c.Size().Width) <= 0 || int(c.Size().Height) <= 0) {
					return
				}
				ap := c.Position()
				var x, y int
				if isFuzzer {
					x = rand.Intn(int(c.Size().Width))
					y = rand.Intn(int(c.Size().Height))
				}
				p := fyne.Position{X: float32(x), Y: float32(y)}
				e := &fyne.ScrollEvent{
					Scrolled: fyne.Delta{DX: 0, DY: delta},
					PointEvent: fyne.PointEvent{
						AbsolutePosition: ap,
						Position:         p,
					},
				}
				c.Scrolled(e)
			}) {
				allOk = false
			}
		}
	case *sliderscroll.SliderScroll:
		if isFuzzer {
			slog.Debug("randScroll", "name", name)
		}
		e := &fyne.ScrollEvent{Scrolled: fyne.Delta{DX: delta, DY: delta}}
		allOk = doEvent(func() {
			c.Scrolled(e)
		})
	case *selectscroll.SelectScroll:
		if isFuzzer {
			slog.Debug("randScroll", "name", name)
		}
		if isFuzzer && n > 2 {
			n = 2
		}
		for ; n > 0; n-- {
			e := &fyne.ScrollEvent{Scrolled: fyne.Delta{DX: delta, DY: delta}}
			if !doEvent(func() {
				c.Scrolled(e)
			}) {
				allOk = false
			}
		}
	case *disp7.DigitArray:
		if isFuzzer {
			slog.Debug("randScroll", "name", name)
		}
		if isFuzzer && n > 2 {
			n = 2
		}
		for ; n > 0; n-- {
			if !doEvent(func() {
				if int(c.Size().Width) <= 0 {
					return
				}
				ap := c.Position()
				digit := rand.Intn(int(c.Size().Width))
				p := fyne.Position{X: float32(digit), Y: 1}
				e := &fyne.ScrollEvent{
					Scrolled: fyne.Delta{DX: 0, DY: delta},
					PointEvent: fyne.PointEvent{
						AbsolutePosition: ap,
						Position:         p,
					},
				}
				c.Scrolled(e)
			}) {
				allOk = false
			}
		}
	default:
		return false
	}
	return allOk
}

// randScroll simulates a random scrolling event on the target widget.
// It scrolls 'n' times by the defined delta. Returns true if executed.
func randScroll(name string, n int) bool {
	return internalScroll(name, n, true)
}
func internalDrag(name string, delta float32, isFuzzer bool) bool {
	controlsMtx.RLock()
	ctrl, ok := controls[name]
	controlsMtx.RUnlock()
	c := ctrl.Obj
	if !ok || c == nil {
		return false
	}
	if isFuzzer && !c.Visible() {
		return false
	}

	switch c := c.(type) {
	case *screenRaster:
		if isFuzzer {
			slog.Debug("randDrag", "name", name)
		}
		return doEvent(func() {
			if isFuzzer && (int(c.Size().Width) <= 0 || int(c.Size().Height) <= 0) {
				return
			}
			ap := c.Position()
			var x, y int
			if isFuzzer {
				x = rand.Intn(int(c.Size().Width))
				y = rand.Intn(int(c.Size().Height))
			}
			p := fyne.Position{X: float32(x), Y: float32(y)}
			e := fyne.PointEvent{AbsolutePosition: ap, Position: p}
			c.Dragged(&fyne.DragEvent{PointEvent: e, Dragged: fyne.NewDelta(delta, delta)})
		})
	case *sliderscroll.SliderScroll:
		if isFuzzer {
			slog.Debug("randDrag", "name", name)
		}
		return doEvent(func() {
			c.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(delta, delta)})
		})
	case *disp7.DigitArray:
		if isFuzzer {
			slog.Debug("randDrag", "name", name)
		}
		return doEvent(func() {
			c.Dragged(&fyne.DragEvent{Dragged: fyne.NewDelta(delta, delta)})
		})
	default:
		return false
	}
}

// randDrag simulates a random dragging event on the target widget
// with the specified float delta value. Returns true if executed.
func randDrag(name string, delta float32) bool {
	return internalDrag(name, delta, true)
}

// tap performs a deterministic tap on the specified control without randomness.
// This is used for hardcoded GUI operations in standard testing.
func tap(name string) {
	internalTap(name, false)
}

// scroll performs a deterministic scroll on the specified control without randomness.
// It scrolls 'n' times by the predefined delta.
func scroll(name string, n int) {
	internalScroll(name, n, false)
}

// drag performs a deterministic drag on the specified control.
func drag(name string, delta float32) {
	internalDrag(name, delta, false)
}

// Test runs a predefined sequence of deterministic hardcoded GUI operations.
// It is intended to verify standard logic flow without the randomness of the fuzzer.
func (scp *ScpDesc) Test() {
	scp.CalibrateSleepTime()
	log.Println("Test started")
	tap(ftFuncId)
	tap(genFuncId)
	scroll(genMinFrqId, 5)
	scroll(genMaxFrqId, 5)
	scroll(genStepFreqId, 5)
	for i := 0; i < 2; i++ {
		tap(runblockButtonId)
		tap(themeChangeActionId)
		drag(genFreqSetId, 100000)
		tap(genCheckId)
		scroll(acdcId+"A", -1)
		tap(themeChangeActionId)
		scroll(acdcId+"B", 1)
		scroll(genFreqSetId, 1000)
		tap(chEnableId + "A")
		scroll(genFreqSetId, 1000)
		tap(chEnableId + "B")
		tap(chEnableId + "C")
		tap(chEnableId + "D")
		scroll(vRangeId+"A", 1)
		scroll(vRangeId+"B", 2)
		scroll(vRangeId+"C", 3)
		wait()
		scroll(genFreqSetId, -1000)
		wait()
		tap(chEnableId + "C")
		tap(chEnableId + "B")
		scroll(genFreqSetId, -500)
		scroll(vRangeId+"A", -1)
		scroll(vRangeId+"B", -2)
		scroll(vRangeId+"C", -3)
		scroll(genFreqSetId, -500)
		tap(chEnableId + "A")
		tap(runblockButtonId)
		wait()
		wait()
		wait()
		wait()
		tap(changeSideId)
		tap(changeSideId)
		tap(runblockButtonId)

		wait()
	}

	tap(digPortFuncId)
	tap("digPort0EnableCheck")
	tap("digPort1EnableCheck")
	tap("digPortDnLabel_0")
	tap("digPortNegCheck_0")
	tap("digPortTrigEnable")
	scroll("digPortOperandSelect", 1)
	tap("digPortCheckColorPick_0")
	scroll("digPortTrigSelect_0", 1)
	tap("digPortCheckColorPick_1")
	scroll("digPortTrigSelect_1", 2)
	tap(digGenFuncId)
	tap("digGenPort0Check")
	tap("digGenPort1Check")
	scroll("digGenDirSelect", 1)
	scroll("digGenEncSelect", 1)
	scroll("digGenModeSelect", 1)
	wait()

	fyne.Do(func() {
		// Ensure Channels A and B are enabled and Signal Generator is ON for Bode plot sweep and signal drawing
		scp.Settings.Channels[0].Enabled = true
		scp.Settings.Channels[1].Enabled = true
		if scp.psControl != nil && true {
			c0 := scp.Settings.Channels[0]
			c1 := scp.Settings.Channels[1]
			scp.psControl.SetChannel(&c0)
			scp.psControl.SetChannel(&c1)
		}
		scp.Settings.GenPanel.On = true
		scp.Settings.FfGen.On = true
		if scp.psControl != nil && scp.psControl.IsDemo() {
			scp.applyDemoGenSettings(0, &scp.Settings.DemoGenPanel[0])
			scp.applyDemoGenSettings(1, &scp.Settings.DemoGenPanel[1])
			scp.applyFfDemoGenSettings(true)
		} else {
			scp.applyInternalGenSettings(true)
			scp.applyFfGenSettings(true)
		}

		// Set time division to 10 ms/div so that low frequency signals (10Hz-1000Hz) have enough periods on screen to measure frequency
		scp.timeUnitSelect.SilentSetSelected("ms/div")
		scp.timeSelect.SilentSetSelected("10")
		scp.onTimeUnitChange("ms/div", selectscroll.None)
		scp.triggerModeSelect.SetSelected("Auto")
	})
	tap(ffFuncId)
	scroll(ffMinFreqId, 100)
	wait()

	if !scp.running {
		tap(runblockButtonId) // Start the sweep
		for !scp.running {
			wait()
		}
	}
	// Wait for a few frequency steps to complete
	for i := 0; i < 200 && len(scp.bodeBuffers[0]) == 0; i++ {
		wait()
	}

	log.Printf("BODE BUFFER SIZE: %d", len(scp.bodeBuffers[0]))
	if len(scp.bodeBuffers[0]) == 0 {
		log.Fatalf("FAIL: expected bode buffers to have data before clear")
	}
	// Pause the run if it hasn't automatically finished
	fyne.Do(func() {
		if scp.running {
			scp.StopRunning()
		}
	})
	wait()
	time.Sleep(2 * time.Second)
	fyne.Do(func() {
		scp.ResetFfSweep()
	})
	wait()
	scp.ffLocker.Lock()
	bufLen := len(scp.bodeBuffers[0])
	scp.ffLocker.Unlock()
	if bufLen != 0 {
		log.Fatalf("FAIL: expected bode buffers to be empty after clear, got: %d", bufLen)
	}
}

type logEntry struct {
	ts  time.Time
	msg string
}

// errorCountingWriter is a custom io.Writer that proxies log outputs.
// It specifically intercepts lines containing "level=ERROR", increments an atomic
// error counter, and saves the first set of errors for the final report.
type errorCountingWriter struct {
	target      io.Writer
	count       *uint64
	errorsMutex sync.Mutex
	firstErrors []string
	logFifo     []logEntry
}

func (w *errorCountingWriter) Write(p []byte) (n int, err error) {
	str := string(p)
	s := strings.ToLower(str)
	now := time.Now()

	w.errorsMutex.Lock()
	if strings.Contains(s, "level=error") {
		atomic.AddUint64(w.count, 1)
		if len(w.firstErrors) < maxLoggedErrors {
			var sb strings.Builder
			for _, entry := range w.logFifo {
				sb.WriteString(entry.msg)
			}
			sb.WriteString(str)
			w.firstErrors = append(w.firstErrors, sb.String())
		}
	}

	w.logFifo = append(w.logFifo, logEntry{ts: now, msg: str})

	// Prune logs older than 6 seconds
	cutoff := now.Add(-6 * time.Second)
	var pruneIdx int
	for i, entry := range w.logFifo {
		if entry.ts.After(cutoff) {
			pruneIdx = i
			break
		}
	}
	if pruneIdx > 0 {
		w.logFifo = w.logFifo[pruneIdx:]
	}
	w.errorsMutex.Unlock()

	return w.target.Write(p)
}

func (w *errorCountingWriter) dumpFifo() {
	w.errorsMutex.Lock()
	defer w.errorsMutex.Unlock()
	if len(w.logFifo) > 0 {
		var sb strings.Builder
		sb.WriteString("=== BEGIN HANG LOG DUMP (LAST 6 SECONDS) ===\n")
		for _, entry := range w.logFifo {
			sb.WriteString(entry.msg)
		}
		sb.WriteString("=== END HANG LOG DUMP ===\n")
		w.logFifo = nil // Clear after dump to prevent repeated dumps for the same hang

		fmt.Fprint(w.target, sb.String())
	}
}

// randCloseWindow randomly selects a non-main window and closes it.
// It returns true if a window was successfully selected and closed.
//
// Safety: closing a Fyne/GLFW window while another goroutine is dispatching
// a mouse event on it causes a nil-pointer dereference inside GetCursorPos.
// We prevent this by holding fuzzerEventMtx as a writer while the close
// (and a short drain wait) is in progress. All other rand* helpers hold a
// read lock around their fyne.Do calls, so they block until the close is done.
func randCloseWindow(scp *ScpDesc) bool {
	windows := scp.App.Driver().AllWindows()
	if len(windows) <= 1 {
		return false
	}

	var candidates []fyne.Window
	for _, w := range windows {
		if w != scp.Window && w.Title() != "Fuzzer Status" {
			candidates = append(candidates, w)
		}
	}

	if len(candidates) == 0 {
		return false
	}

	target := candidates[rand.Intn(len(candidates))]
	slog.Debug("randCloseWindow", "title", target.Title())

	// Acquire write lock: quiesces all pending fyne.Do event dispatches so that
	// no mouse/key event can reach GLFW while we destroy the window handle.
	fuzzerEventMtx.Lock()
	defer fuzzerEventMtx.Unlock()

	wait() // let any in-flight event already submitted to fyne.Do finish
	closeDone := make(chan struct{})
	fyne.Do(func() {
		defer close(closeDone)
		target.Close()
	})
	select {
	case <-closeDone:
	case <-time.After(3 * time.Second):
	}
	wait() // allow GLFW to process the window-destroyed notification
	return true
}

// randClosePopup searches across all active windows for an open popup (overlay)
// and hides it, returning true if one was successfully dismissed.
func randClosePopup(scp *ScpDesc) bool {
	windows := scp.App.Driver().AllWindows()
	for _, w := range windows {
		if w.Canvas() != nil && w.Canvas().Overlays() != nil {
			top := w.Canvas().Overlays().Top()
			if top != nil {
				if isFuzzer := true; isFuzzer {
					slog.Debug("randClosePopup")
				}
				return doEvent(func() {
					top.Hide()
				})
			}
		}
	}
	return false
}

type fuzzerOpType int

const (
	fuzzerOpTap fuzzerOpType = iota
	fuzzerOpKey
	fuzzerOpScroll
	fuzzerOpDrag
)

func getSupportedOps(c fyne.CanvasObject) []fuzzerOpType {
	if c == nil || !c.Visible() {
		return nil
	}
	switch c.(type) {
	case *screenRaster:
		return []fuzzerOpType{fuzzerOpTap, fuzzerOpDrag, fuzzerOpScroll}
	case *sliderscroll.SliderScroll:
		return []fuzzerOpType{fuzzerOpDrag, fuzzerOpScroll}
	case *disp7.DigitArray:
		return []fuzzerOpType{fuzzerOpKey, fuzzerOpScroll, fuzzerOpDrag}
	case *selectscroll.SelectScroll:
		return []fuzzerOpType{fuzzerOpTap, fuzzerOpScroll}
	case *container.Scroll:
		return []fuzzerOpType{fuzzerOpScroll}
	case *widget.Select:
		return []fuzzerOpType{fuzzerOpScroll, fuzzerOpTap}
	case *digitEntry, *widget.Entry, *framelessEntry:
		return []fuzzerOpType{fuzzerOpKey, fuzzerOpTap}
	case *container.AppTabs:
		return []fuzzerOpType{fuzzerOpTap}
	case *widget.Check:
		return []fuzzerOpType{fuzzerOpTap}
	case *widget.Button, fyne.Tappable:
		return []fuzzerOpType{fuzzerOpTap}
	case fyne.Focusable, keyer:
		return []fuzzerOpType{fuzzerOpKey, fuzzerOpTap}
	default:
		return []fuzzerOpType{fuzzerOpTap}
	}
}

// Random is the primary entry point for the Automated UI Fuzzer.
// It rapidly injects randomized GUI events into the Fyne event loop to
// aggressively test application stability, race conditions, and thread safety.
// Final test statistics and encountered errors are logged to a file on completion.
func (scp *ScpDesc) Random(duration time.Duration, programVersion string, buildDate string, webport string, settingsFileName string) {
	commitID := FuzzerCommitID
	if commitID == "" {
		commitID = os.Getenv("FUZZER_COMMIT_ID")
	}

	if commitID == "" {
		fmt.Println("Error: Fuzzer requires a specified commit id.")
		fmt.Println("Please run with the required command, for example:")
		fmt.Println("FUZZER_COMMIT_ID=$(git rev-parse HEAD) go test -v -run Test0 -timeout 105m")
		os.Exit(1)
	}

	scp.CalibrateSleepTime()
	uiTimedOut.Store(false)

	var errorCount uint64
	var eventCount uint64
	var lastEventTimeUnix int64 = time.Now().UnixNano()
	startTime := time.Now()
	completed := false

	origLogWriter := log.Writer()
	customWriter := &errorCountingWriter{target: origLogWriter, count: &errorCount}
	log.SetOutput(customWriter)

	// Also configure slog if it was using the default handler
	origSlogHandler := slog.Default().Handler()
	slog.SetDefault(slog.New(slog.NewTextHandler(customWriter, &slog.HandlerOptions{Level: slog.LevelDebug, AddSource: true})))

	defer func() {
		log.SetOutput(origLogWriter)
		slog.SetDefault(slog.New(origSlogHandler))
	}()

	// startFuzzerStatusServer starts a plain HTTP server on an available port and
	// serves fuzzer statistics without touching the Fyne UI thread.
	// It returns the chosen port (0 if startup failed) and a stop function.
	startFuzzerStatusServer := func() (port int, stop func()) {
		const statusHTML = `<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <title>Fuzzer Status</title>
  <style>
    body{font-family:monospace;background:#111;color:#ccc;margin:2em;}
    h1{color:#7bf;margin-bottom:.5em;}
    table{border-collapse:collapse;min-width:280px;}
    td{padding:6px 14px;border-bottom:1px solid #333;}
    td:first-child{color:#888;}
    td:last-child{color:#fff;font-weight:bold;}
    #dot{display:inline-block;width:10px;height:10px;border-radius:50%;
         background:#4f4;margin-right:6px;}
    .blink{animation:blink 1s step-start infinite;}
    @keyframes blink{50%{opacity:0;}}
  </style>
</head>
<body>
  <h1><span id="dot"></span>Fuzzer Status</h1>
  <table id="tbl">
    <tr><td>Uptime</td><td id="uptime">-</td></tr>
    <tr><td>Remaining</td><td id="remaining">-</td></tr>
    <tr><td>Events</td><td id="events">-</td></tr>
    <tr><td>Errors</td><td id="errors">-</td></tr>
    <tr><td>Sleep Time</td><td id="sleepTime">-</td></tr>
    <tr><td>Last Event</td><td id="lastEvent">-</td></tr>
  </table>
  <script>
    async function refresh() {
      try {
        const r = await fetch('/fuzzer/status');
        if (!r.ok) return;
        const d = await r.json();
        document.getElementById('uptime').textContent    = d.uptime    || '-';
        document.getElementById('remaining').textContent = d.remaining || '-';
        document.getElementById('events').textContent    = d.events    || '-';
        document.getElementById('errors').textContent    = d.errors    || '-';
        document.getElementById('sleepTime').textContent = d.sleepTime || '-';
        let le = document.getElementById('lastEvent');
        le.textContent = d.lastEvent || '-';
        if (d.errorTime) {
            le.style.color = '#f55';
        } else {
            le.style.color = '';
        }
        
        let dot = document.getElementById('dot');
        if (parseInt(d.errors) > 0) {
            dot.style.background = '#f44';
        } else {
            dot.style.background = '#4f4';
        }
        
        if (d.remaining === '0s') {
            dot.classList.remove('blink');
        } else {
            dot.classList.add('blink');
        }
      } catch(e) {}
    }
    refresh();
    setInterval(refresh, 1000);
  </script>
</body>
</html>`

		mux := http.NewServeMux()
		mux.HandleFunc("/fuzzer/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, statusHTML)
		})
		mux.HandleFunc("/fuzzer/status", func(w http.ResponseWriter, r *http.Request) {
			uptime := time.Since(startTime)
			remaining := duration - uptime
			if completed || remaining < 0 {
				remaining = 0
			}
			lastEvT := time.Unix(0, atomic.LoadInt64(&lastEventTimeUnix))
			timeAgo := time.Since(lastEvT).Round(time.Millisecond)
			isError := timeAgo > 5*time.Second

			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"uptime":    uptime.Round(time.Second).String(),
				"remaining": remaining.Round(time.Second).String(),
				"events":    fmt.Sprintf("%d", atomic.LoadUint64(&eventCount)),
				"errors":    fmt.Sprintf("%d", atomic.LoadUint64(&errorCount)),
				"sleepTime": GetSleepTime().String(),
				"lastEvent": timeAgo.String(),
				"errorTime": isError,
			})
		})

		host := os.Getenv("FUZZER_HOST")
		if host == "" {
			host = "127.0.0.1"
		}
		portStr := os.Getenv("FUZZER_PORT")
		if portStr == "" {
			portStr = "0"
		}
		ln, err := net.Listen("tcp", host+":"+portStr)
		if err != nil && portStr != "0" {
			ln, err = net.Listen("tcp", host+":0")
		}
		if err != nil {
			log.Printf("Fuzzer status server: failed to listen: %v", err)
			return 0, func() {}
		}
		srv := &http.Server{Handler: mux}
		go func() {
			if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
				log.Printf("Fuzzer status server error: %v", err)
			}
		}()
		port = ln.Addr().(*net.TCPAddr).Port
		u := fmt.Sprintf("http://127.0.0.1:%d/fuzzer/", port)
		log.Printf("Fuzzer status: %s", u)
		if scp.App != nil {
			if parsedURL, err := url.Parse(u); err == nil {
				scp.App.OpenURL(parsedURL)
			}
		}
		return port, func() { _ = srv.Close() }
	}

	statusPort, stopStatusServer := startFuzzerStatusServer()
	_ = statusPort
	defer stopStatusServer()

	// writeFuzzerRecord writes a snapshot of the current fuzzer state to path.
	// completed indicates whether the fuzzer ran to its full deadline.
	// It returns the settings file path that was saved alongside the log, so the
	// caller can include it in the tarball.
	writeFuzzerRecord := func(path string, completed bool) {
		f, err := os.Create(path)
		if err != nil {
			log.Printf("Failed to create fuzzer record %s: %v", path, err)
			return
		}
		defer f.Close()

		uptime := time.Since(startTime)
		stopTime := time.Now()

		logBuildDate := buildDate
		if logBuildDate == "" {
			logBuildDate = startTime.Format("2006-01-02")
		}

		fmt.Fprintf(f, "Start Time: %s\n", startTime.Format(time.RFC3339))
		fmt.Fprintf(f, "Stop Time: %s\n", stopTime.Format(time.RFC3339))
		osStr, cpuStr, memStr, gpuStr := getSystemConfig()
		fmt.Fprintf(f, "Configuration: OS: %s, CPU: %s, Memory: %s, Video Card: %s\n", osStr, cpuStr, memStr, gpuStr)

		fmt.Fprintf(f, "Commit ID: %s\n", commitID)
		fmt.Fprintf(f, "Version: %s\n", programVersion)
		fmt.Fprintf(f, "Build Date: %s\n", logBuildDate)
		if webport != "" {
			fmt.Fprintf(f, "Webport: %s\n", webport)
		}
		fmt.Fprintf(f, "Settings File: %s\n", settingsFileName)
		fmt.Fprintf(f, "Sleep Time: %v\n", GetSleepTime())

		tags := "none"
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, s := range info.Settings {
				if s.Key == "-tags" {
					tags = s.Value
					break
				}
			}
		}
		fmt.Fprintf(f, "Build Tags: %s\n", tags)

		remaining := duration - uptime
		if remaining < 0 {
			remaining = 0
		}
		fmt.Fprintf(f, "Uptime: %v\n", uptime.Round(time.Second))
		fmt.Fprintf(f, "Remaining: %v\n", remaining.Round(time.Second))
		fmt.Fprintf(f, "Events: %d\n", atomic.LoadUint64(&eventCount))
		fmt.Fprintf(f, "Errors: %d\n", atomic.LoadUint64(&errorCount))
		if !completed {
			fmt.Fprintf(f, "Status: interrupted\n")
		}

		customWriter.errorsMutex.Lock()
		if len(customWriter.firstErrors) > 0 {
			fmt.Fprintf(f, "\n--- First %d Errors ---\n", len(customWriter.firstErrors))
			for _, errStr := range customWriter.firstErrors {
				fmt.Fprint(f, errStr)
				if !strings.HasSuffix(errStr, "\n") {
					fmt.Fprintln(f)
				}
			}
			totalErrors := atomic.LoadUint64(&errorCount)
			if totalErrors > maxLoggedErrors {
				fmt.Fprintf(f, "\n... and %d more uncollected errors.\n", totalErrors-maxLoggedErrors)
			}
		}
		customWriter.errorsMutex.Unlock()
	}

	// inProgressPath is written every 60 seconds so that even an OS SIGKILL
	// (which bypasses all deferred functions) leaves the latest snapshot on disk.
	inProgressPath := fmt.Sprintf("fuzzer_inprogress_%s.log", startTime.Format("200601021504"))
	flushStop := make(chan struct{})
	flushDone := make(chan struct{})
	go func() {
		defer close(flushDone)
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		hangTicker := time.NewTicker(1 * time.Second)
		defer hangTicker.Stop()

		var lastHangEventUnix int64

		for {
			select {
			case <-ticker.C:
				writeFuzzerRecord(inProgressPath, false)
			case <-hangTicker.C:
				evTs := atomic.LoadInt64(&lastEventTimeUnix)
				lastEvT := time.Unix(0, evTs)
				if time.Since(lastEvT) > 5*time.Second {
					if evTs != lastHangEventUnix {
						lastHangEventUnix = evTs
						// Hang detected
						log.Printf("level=ERROR Hang detected: no event for %v. Dumping 6s log...", time.Since(lastEvT).Round(time.Millisecond))
						customWriter.dumpFifo()

						// Save all goroutine stacks so the blocking call site can be identified.
						stackBuf := make([]byte, 8<<20)
						stackLen := runtime.Stack(stackBuf, true)
						stackFile := fmt.Sprintf("fuzzer_hang_%s.txt", time.Now().Format("20060102_150405.000"))
						if err := os.WriteFile(stackFile, stackBuf[:stackLen], 0o644); err != nil {
							log.Printf("Failed to write hang stack dump: %v", err)
						} else {
							log.Printf("level=WARN Hang goroutine dump written to %s", stackFile)
						}

						// Increase the minimum fuzzer sleep time, capping at 1000ms
						minFuzzerSleepMu.Lock()
						minFuzzerSleepTime += 50 * time.Millisecond
						if minFuzzerSleepTime > 1000*time.Millisecond {
							minFuzzerSleepTime = 1000 * time.Millisecond
						}
						newSleep := minFuzzerSleepTime
						minFuzzerSleepMu.Unlock()

						SetSleepTime(newSleep)
						log.Printf("level=WARN Increased fuzzer sleepTime to %v to prevent further hangs", newSleep)
					}
				}
			case <-flushStop:
				return
			}
		}
	}()

	defer func() {
		// Stop the periodic flush goroutine and wait for it to exit.
		close(flushStop)
		<-flushDone

		fileName := fmt.Sprintf("fuzzer_%s.log", startTime.Format("200601021504"))
		if !completed {
			fileName = fmt.Sprintf("fuzzer_interrupted_%s.log", startTime.Format("200601021504"))
		}
		writeFuzzerRecord(fileName, completed)

		// Remove the in-progress snapshot now that the final record is written.
		os.Remove(inProgressPath)

		if scp.settingsLocker.TryLock() {
			_ = settings.Save(settingsFileName, scp.Settings)
			scp.SettingFileName = ""
			scp.settingsLocker.Unlock()
		} else {
			_ = settings.Save(settingsFileName, scp.Settings)
		}

		tarFileName := fmt.Sprintf("fuzzer_report_%s.tar.gz", startTime.Format("200601021504"))
		cmd := exec.Command("tar", "-czf", tarFileName, fileName, settingsFileName)
		if err := cmd.Run(); err != nil {
			log.Printf("Failed to create fuzzer report tarball: %v", err)
		} else {
			log.Printf("Created fuzzer report tarball: %s", tarFileName)
			os.Remove(fileName)
			os.Remove(settingsFileName)
		}
	}()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigChan)

	deadline := time.Now().Add(duration)
	for time.Now().Before(deadline) {
		// Periodically close open subwindows or overlays if any exist
		windows := scp.App.Driver().AllWindows()
		var subWindows []fyne.Window
		for _, w := range windows {
			if w != scp.Window && w.Title() != "Fuzzer Status" {
				subWindows = append(subWindows, w)
			}
		}

		hasPopup := false
		for _, w := range windows {
			if w.Canvas() != nil && w.Canvas().Overlays() != nil && w.Canvas().Overlays().Top() != nil {
				hasPopup = true
				break
			}
		}

		if hasPopup && rand.Intn(100) < 5 {
			ready := make(chan bool, 1)
			go func() {
				ready <- randClosePopup(scp)
			}()
			select {
			case <-sigChan:
				log.Println("Interrupted by signal")
				return
			case executed := <-ready:
				if uiTimedOut.Load() {
					log.Println("Stopping fuzzer: UI thread timed out")
					return
				}
				if executed {
					atomic.AddUint64(&eventCount, 1)
					atomic.StoreInt64(&lastEventTimeUnix, time.Now().UnixNano())
				}
				continue
			case <-time.After(timeout):
				log.Println("Timed out randClosePopup")
				return
			}
		}

		const maxFuzzerSubWindows = 3
		if len(subWindows) >= maxFuzzerSubWindows || (len(subWindows) > 0 && rand.Intn(100) < 5) {
			ready := make(chan bool, 1)
			go func() {
				ready <- randCloseWindow(scp)
			}()
			select {
			case <-sigChan:
				log.Println("Interrupted by signal")
				return
			case executed := <-ready:
				if uiTimedOut.Load() {
					log.Println("Stopping fuzzer: UI thread timed out")
					return
				}
				if executed {
					atomic.AddUint64(&eventCount, 1)
					atomic.StoreInt64(&lastEventTimeUnix, time.Now().UnixNano())
				}
				continue
			case <-time.After(timeout):
				log.Println("Timed out randCloseWindow")
				return
			}
		}

		currentTab := scp.getActiveFunctionIndex()
		controlsMtx.RLock()
		candidateKeys := make([]string, 0, len(tabValidKeys[-1])+len(tabValidKeys[currentTab]))
		candidateKeys = append(candidateKeys, tabValidKeys[-1]...)
		if currentTab != -1 {
			candidateKeys = append(candidateKeys, tabValidKeys[currentTab]...)
		}

		validKeys := make([]string, 0, len(candidateKeys))
		for _, k := range candidateKeys {
			if ctrl, ok := controls[k]; ok && ctrl.Obj != nil && ctrl.Obj.Visible() {
				validKeys = append(validKeys, k)
			}
		}
		controlsMtx.RUnlock()

		if len(validKeys) == 0 {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		selectedKey := validKeys[rand.Intn(len(validKeys))]

		controlsMtx.RLock()
		ctrl, ok := controls[selectedKey]
		controlsMtx.RUnlock()
		if !ok || ctrl.Obj == nil || !ctrl.Obj.Visible() {
			continue
		}

		ops := getSupportedOps(ctrl.Obj)
		if len(ops) == 0 {
			continue
		}
		selectedOp := ops[rand.Intn(len(ops))]

		ready := make(chan bool, 1)
		go func() {
			executed := false
			switch selectedOp {
			case fuzzerOpDrag:
				n := rand.Intn(32) - 16
				executed = randDrag(selectedKey, float32(n))
			case fuzzerOpScroll:
				n := rand.Intn(10) - 5
				executed = randScroll(selectedKey, n)
			case fuzzerOpKey:
				executed = randKey(selectedKey)
			default:
				executed = randTap(selectedKey)
			}
			ready <- executed
		}()

		select {
		case <-sigChan:
			log.Println("Interrupted by signal")
			return
		case executed := <-ready:
			if uiTimedOut.Load() {
				log.Println("Stopping fuzzer: UI thread timed out")
				return
			}
			if !executed {
				time.Sleep(5 * time.Millisecond)
				continue
			}
			atomic.AddUint64(&eventCount, 1)
			atomic.StoreInt64(&lastEventTimeUnix, time.Now().UnixNano())
		case <-time.After(timeout):
			log.Println("Timed out ", selectedKey, selectedOp)
			buf := make([]byte, 1<<20)
			n := runtime.Stack(buf, true)
			log.Println(string(buf[:n]))
			panic(7)
		}
	}
	completed = true
}

func getSystemConfig() (osStr, cpuStr, memStr, gpuStr string) {
	osStr = runtime.GOOS
	cpuStr = "Unknown CPU"
	memStr = "Unknown Memory"
	gpuStr = "Unknown GPU"

	switch runtime.GOOS {
	case "linux":
		if out, err := exec.Command("sh", "-c", "grep 'model name' /proc/cpuinfo | head -n 1").Output(); err == nil {
			cpuStr = strings.TrimSpace(strings.TrimPrefix(string(out), "model name\t: "))
		}
		if out, err := exec.Command("sh", "-c", "grep 'MemTotal' /proc/meminfo").Output(); err == nil {
			memStr = strings.TrimSpace(strings.TrimPrefix(string(out), "MemTotal:       "))
		}
		if out, err := exec.Command("sh", "-c", "lspci | grep -i 'vga\\|3d\\|display' | head -n 1").Output(); err == nil && len(out) > 0 {
			gpuStr = strings.TrimSpace(string(out))
		}
	case "darwin":
		if out, err := exec.Command("sysctl", "-n", "machdep.cpu.brand_string").Output(); err == nil {
			cpuStr = strings.TrimSpace(string(out))
		}
		if out, err := exec.Command("sysctl", "-n", "hw.memsize").Output(); err == nil {
			memStr = strings.TrimSpace(string(out))
		}
		if out, err := exec.Command("sh", "-c", "system_profiler SPDisplaysDataType | grep 'Chipset Model' | head -n 1").Output(); err == nil && len(out) > 0 {
			gpuStr = strings.TrimSpace(strings.TrimPrefix(string(out), "      Chipset Model: "))
		}
	case "windows":
		if out, err := exec.Command("wmic", "cpu", "get", "name").Output(); err == nil {
			lines := strings.Split(string(out), "\n")
			if len(lines) > 1 {
				cpuStr = strings.TrimSpace(lines[1])
			}
		}
		if out, err := exec.Command("wmic", "computersystem", "get", "totalphysicalmemory").Output(); err == nil {
			lines := strings.Split(string(out), "\n")
			if len(lines) > 1 {
				memStr = strings.TrimSpace(lines[1])
			}
		}
		if out, err := exec.Command("wmic", "path", "win32_VideoController", "get", "name").Output(); err == nil {
			lines := strings.Split(string(out), "\n")
			if len(lines) > 1 {
				gpuStr = strings.TrimSpace(lines[1])
			}
		}
	}
	return
}
