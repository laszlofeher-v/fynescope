package gui

import (
	"fynescope/genericps"
	"fynescope/settings"
	"image"
	"image/draw"
	"log/slog"
	"math"
	"strings"

	"fynescope/control"
	"fynescope/disp7"
	"fynescope/selectscroll"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	nsUsMssubSetIndex = 3
	picoSec           = "ps"
	nanoSec           = "ns"
	microSec          = "µs"
	milliSec          = "ms"
	sec               = "s"
	min               = "min"
	div               = "/div"
	dot               = "Dot"
	raw               = "Raw"
	linear            = "Linear"
	sinc              = "Sinc"
	autoTriggerMs     = 1000 // TODO make it adjustable
)

// Interval type option string constants.
const (
	IntervalTypeLessThan    = "Less Than"
	IntervalTypeGreaterThan = "Greater Than"
	IntervalTypeInRange     = "In Range"
	IntervalTypeOutOfRange  = "Out Of Range"
)

type (
	timeLabelViewer struct {
		rasterPartition
		scp        *ScpDesc
		selected   bool
		isTimeZoom bool
	}
)

var (
	times = []string{"5000", "2000", "1000", "500", "200", "100",
		"50", "20", "10", "5", "2", "1"}
	nsUsMsTimesSubset = times[nsUsMssubSetIndex:]
	units             []string
	etsUnits          []string
	tu                map[string]int

	triggerModeOptions = []string{settings.TriggerModeAuto, settings.TriggerModeETS, settings.TriggerModeRepeat, settings.TriggerModeSingle}
	triggerModes       = map[string]control.TriggerModes{
		triggerModeOptions[0]: control.Auto,
		triggerModeOptions[1]: control.ETS,
		triggerModeOptions[2]: control.Repeat,
		triggerModeOptions[3]: control.Single,
	}
	triggerTypeOptions = []string{settings.TriggerTypeSimple, settings.TriggerTypeAdvanced,
		settings.TriggerTypeWindow, settings.TriggerTypeInterval, settings.TriggerTypePulseWidth,
		settings.TriggerTypeWindowPulseWidth, settings.TriggerTypeDropout,
		settings.TriggerTypeWindowDropout, settings.TriggerTypeRunt, settings.TriggerTypeRiseFall}
	triggerTypes = map[string]control.TriggerTypes{
		triggerTypeOptions[0]: control.Simple,
		triggerTypeOptions[1]: control.Advanced,
		triggerTypeOptions[2]: control.Window,
		triggerTypeOptions[3]: control.Interval,
		triggerTypeOptions[4]: control.PulseWidth,
		triggerTypeOptions[5]: control.WindowPulseWidth,
		triggerTypeOptions[6]: control.Dropout,
		triggerTypeOptions[7]: control.WindowDropout,
		triggerTypeOptions[8]: control.Runt,
		triggerTypeOptions[9]: control.RiseFall,
	}
	sampleRates = []string{"900", "800", "700", "600", "500", "400", "300", "200", "100",
		"90", "80", "70", "60", "50", "40", "30", "20", "10",
		"9", "8", "7", "6", "5", "4", "3", "2", "1"}
	sampleUnits = []string{selectscroll.UnitGSps, selectscroll.UnitMSps,
		selectscroll.UnitKSps, selectscroll.UnitSps}
	interpolationModeOptions = []string{dot, raw, linear, sinc}
	interpolationModes       = map[string]settings.InterpolationType{
		interpolationModeOptions[settings.Sinc]:   settings.Sinc,
		interpolationModeOptions[settings.Linear]: settings.Linear,
		interpolationModeOptions[settings.Raw]:    settings.Raw,
		interpolationModeOptions[settings.Dot]:    settings.Dot,
	}
	resolutionModeOptions = []string{"Normal", "High-Res", "ED", "Decimate"}
	intervalTypeOptions   = []string{IntervalTypeLessThan, IntervalTypeGreaterThan,
		IntervalTypeInRange, IntervalTypeOutOfRange}
	intervalTypes      map[string]genericps.PulseWidthType
	intervalTypeRevMap map[genericps.PulseWidthType]string
	// intervalSingleModeTypes are interval types that use a single ΔT value
	// (only one horizontal trigger point handle and one time disp7 widget).
	intervalSingleModeTypes map[genericps.PulseWidthType]bool

	resolutionModes map[string]genericps.RatioMode
)

func initTimeMaps() {
	resolutionModes = map[string]genericps.RatioMode{
		"Normal":   genericps.RatioModeNone,
		"High-Res": genericps.RatioModeAverage,
		"ED":       genericps.RatioModeAggregate,
		"Decimate": genericps.RatioModeDecimate,
	}
	intervalTypes = map[string]genericps.PulseWidthType{
		intervalTypeOptions[0]: genericps.PwTypeLessThan,
		intervalTypeOptions[1]: genericps.PwTypeGreaterThan,
		intervalTypeOptions[2]: genericps.PwTypeInRange,
		intervalTypeOptions[3]: genericps.PwTypeOutOfRange,
	}
	intervalTypeRevMap = map[genericps.PulseWidthType]string{
		genericps.PwTypeLessThan:    intervalTypeOptions[0],
		genericps.PwTypeGreaterThan: intervalTypeOptions[1],
		genericps.PwTypeInRange:     intervalTypeOptions[2],
		genericps.PwTypeOutOfRange:  intervalTypeOptions[3],
	}
	intervalSingleModeTypes = map[genericps.PulseWidthType]bool{
		genericps.PwTypeLessThan:    true,
		genericps.PwTypeGreaterThan: true,
		genericps.PwTypeInRange:     false,
		genericps.PwTypeOutOfRange:  false,
	}
}

var (
	_ mouser     = (*timeLabelViewer)(nil)
	_ dragger    = (*timeLabelViewer)(nil)
	_ scroller   = (*timeLabelViewer)(nil)
	_ keyer      = (*timeLabelViewer)(nil)
	_ cursorable = (*timeLabelViewer)(nil)
	_ drawer     = (*timeLabelViewer)(nil)
)

func (tl *timeLabelViewer) cursor(x, y float32) (desktop.Cursor, bool) {
	if tl.mousIn(x, y) {
		return desktop.PointerCursor, true
	}
	return desktop.DefaultCursor, false
}

func (tl *timeLabelViewer) mouseMoved(x, y float32) {
}
func (tl *timeLabelViewer) mousIn(x, y float32) bool {
	p := image.Point{X: int(math.Round(float64(x))), Y: int(math.Round(float64(y)))}
	if p.In(tl.rect()) {
		return true
	}
	return false
}
func (tl *timeLabelViewer) mouseDown(button desktop.MouseButton, modifier fyne.KeyModifier,
	x, y float32) {
	tl.selected = tl.mousIn(x, y)
	if tl.isTimeZoom && button == desktop.LeftMouseButton && tl.selected {
		bounds := tl.scp.timeZoomScopeSignalScreen.Bounds()
		w := float64(bounds.Dx() - 1)
		if w <= 0 {
			w = 1
		}
		ratio := tl.scp.maxScreenTime / tl.scp.timeZoomMaxScreenTime
		if ratio < 1.0 {
			pixelOffset := w * tl.scp.timeZoomBoxOffset / tl.scp.timeZoomMaxScreenTime
			leftEdge := float32(float64(bounds.Min.X) + pixelOffset)
			rightEdge := float32(float64(bounds.Min.X) + pixelOffset + w*ratio)

			margin := float32(10.0)
			if !(x >= leftEdge-margin && x <= rightEdge+margin) {
				// Center box on click
				boxCenterPixel := (leftEdge + rightEdge) / 2
				dt := float64(x-boxCenterPixel) * tl.scp.timeZoomMaxScreenTime / w
				tl.scp.addTimeZoomBoxOffset(dt)
				tl.scp.clearAllFtPersistentLayers()
				tl.scp.clearAllDftPersistentLayers()
				if tl.scp.ftBottomLabelViewer != nil {
					tl.scp.ftBottomLabelViewer.enableRefresh()
				}
				tl.scp.refreshRasters()
			}
		}
	}
}
func (tl *timeLabelViewer) mouseUp(button desktop.MouseButton, modifier fyne.KeyModifier, x, y float32) {
	tl.selected = false
}

func (tl *timeLabelViewer) setDtDispXOffset(dx, x, y float32) {
	p := image.Point{X: int(x), Y: int(y)}
	if p.In(tl.rect()) {
		if !tl.isTimeZoom && tl.scp.timeZoomWindow != nil {
			// Only move the zoom box; grid slides via setFtHDivsX (uses TriggerTimeOffset - timeZoomBoxOffset)
			dt := float64(dx) * tl.scp.maxScreenTime / float64(tl.scp.ftScopeSignalScreen.Bounds().Dx()-1)
			tl.scp.addTimeZoomBoxOffset(dt)
		} else {
			tl.scp.addFtXOffset(float64(dx))
			tl.scp.setTriggerTime(tl.scp.Settings.Time.TriggerTimeOffset)
		}
		tl.enableRefresh()
		if tl.scp.ftBottomLabelViewer != nil {
			tl.scp.ftBottomLabelViewer.enableRefresh()
		}
		tl.scp.clearAllFtPersistentLayers()
		tl.scp.clearAllDftPersistentLayers()
		tl.scp.refreshRasters()
	}
}
func (tl *timeLabelViewer) dragged(dx, dy, x, y float32) {
	if tl.selected {
		tl.setDtDispXOffset(dx, x, y)
	}
}

func (tl *timeLabelViewer) scrolled(delta, x, y float32) {
	nX := float32(tl.scp.ftScopeSignalScreen.Bounds().Dx()-1) / float32(numberOfDivs)
	if delta < 0 {
		tl.setDtDispXOffset(-nX, x, y)
	} else if delta > 0 {
		tl.setDtDispXOffset(nX, x, y)
	}
}

func (tl *timeLabelViewer) typedKey(x, y float32, keyName fyne.KeyName) {
	switch keyName {
	case fyne.KeyLeft:
		tl.scrolled(-scrollDelta, x, y)
	case fyne.KeyRight:
		tl.scrolled(scrollDelta, x, y)
	}
}
func newTimelLabelViewer(img rasterImage, imgRect image.Rectangle, scp *ScpDesc,
	isTimeZoom bool) *timeLabelViewer {
	tl := &timeLabelViewer{rasterPartition: rasterPartition{img: img, imgRect: imgRect,
		refreshFlag: true},
		scp: scp, isTimeZoom: isTimeZoom}
	return tl
}

func switchUpTimeUnit(dt float32, timeUnit int) (newDt float32, unitName string) {
	switch timeUnit {
	case -12:
		newDt = dt / 1000
		unitName = nanoSec
	case -9:
		newDt = dt / 1000
		unitName = microSec
	case -6:
		newDt = dt / 1000
		unitName = milliSec
	case -3:
		newDt = dt / 1000
		unitName = sec
	case 0:
		newDt = dt / 60
		unitName = min
	default:
		slog.Error("switchUpTimeUnit", "timeUnit", timeUnit)
		newDt = dt
		unitName = "?"
	}
	return
}

func getTimeUnitName(timeUnit int) (unitName string) {
	switch timeUnit {
	case -12:
		unitName = picoSec
	case -9:
		unitName = nanoSec
	case -6:
		unitName = microSec
	case -3:
		unitName = milliSec
	case 0:
		unitName = sec
	default:
		slog.Error("getTimeUnitName", "timeUnit", timeUnit)
		unitName = "S"
	}
	return
}

func (tl *timeLabelViewer) draw() {
	if !tl.refreshFlag {
		return
	}
	if tl.scp.getActiveFunctionIndex() == dftTabIndex {
		return
	}
	tl.clear()
	var unitName string
	var dt float32
	var maxScreenTime float64
	var signalScreen draw.RGBA64Image
	var divsX *[numberOfDivs + 1]float32
	var fullScreen rasterImage

	if tl.isTimeZoom {
		dt = float32(tl.scp.timeZoomTimeDiv)
		if tl.scp.timeZoomTimeDiv < 100 {
			unitName = getTimeUnitName(tl.scp.timeZoomTimeUnit)
		} else {
			dt, unitName = switchUpTimeUnit(dt, tl.scp.timeZoomTimeUnit)
		}
		maxScreenTime = tl.scp.timeZoomMaxScreenTime
		signalScreen = tl.scp.timeZoomScopeSignalScreen
		divsX = &tl.scp.timeZoomDivsX
		fullScreen = tl.scp.timeZoomScopeFullScreen
	} else {
		dt = float32(tl.scp.timeDiv)
		if tl.scp.timeDiv < 100 {
			unitName = getTimeUnitName(tl.scp.timeUnit)
		} else {
			dt, unitName = switchUpTimeUnit(dt, tl.scp.timeUnit)
		}
		maxScreenTime = tl.scp.maxScreenTime
		signalScreen = tl.scp.ftScopeSignalScreen
		divsX = &tl.scp.ftDivsX
		fullScreen = tl.scp.ftScopeFullScreen
	}

	bounds := tl.rect()
	y := bounds.Max.Y - fontSize
	w := float64(signalScreen.Bounds().Dx() - 1)
	v := float32(dt)
	triggerTimeOffset := tl.scp.Settings.Time.TriggerTimeOffset
	if !tl.isTimeZoom {
		triggerTimeOffset -= tl.scp.timeZoomBoxOffset
	}
	zeroAt := w*triggerTimeOffset/maxScreenTime + float64(signalScreen.Bounds().Min.X)
	gridSpacing := w / float64(numberOfDivs)
	v0 := float32(math.Round(float64(divsX[0]-float32(zeroAt))/gridSpacing)) * float32(dt)

	// Measure sample label with unit to pick an optimal stride
	sampleStr := strconv.FormatFloat(float64(v0), 'f', 1, 32) + " " + unitName
	l0, _, r0, _ := tl.scp.boundString(sampleStr)
	maxSampleWidth := float64(r0-l0) + 12.0

	stride := 1
	if gridSpacing < maxSampleWidth {
		if 2*gridSpacing >= maxSampleWidth {
			stride = 2
		} else {
			stride = 5
		}
	}

	lastDrawnRight := -100000.0
	firstDrawn := true

	for i, x := range divsX {
		v = v0 + float32(i)*dt
		if v > -dt/8 && v < dt/8 { // avoid -0.0
			v = 0
		}
		if i%stride != 0 && i != 0 && i != len(divsX)-1 {
			continue
		}
		vstr := strconv.FormatFloat(float64(v), 'f', 1, 32)
		if firstDrawn {
			vstr = vstr + " " + unitName
		}
		left, _, right, _ := tl.scp.boundString(vstr)
		lblW := float64(right - left)
		drawX := float64(x) - lblW/2.0

		// Ensure no overlap with previous label
		if drawX < lastDrawnRight+6.0 {
			continue
		}

		tl.scp.addLabel(fullScreen, int(math.Round(drawX)),
			y, vstr, theme.ForegroundColor())
		lastDrawnRight = drawX + lblW
		firstDrawn = false
	}
	tl.disableRefresh()
}

func (tl *timeLabelViewer) clear() {
	draw.Draw(tl.img, tl.rect(), &image.Uniform{theme.BackgroundColor()}, image.ZP, draw.Src)
}

func (scp *ScpDesc) newUnitList() {
	if units == nil {
		units = []string{sec + div, milliSec + div, microSec + div, nanoSec + div, picoSec + div}
		etsUnits = units[3:]
		tu = map[string]int{
			sec + div:      0,
			milliSec + div: -3,
			microSec + div: -6,
			nanoSec + div:  -9,
			picoSec + div:  -12,
		}
	}
}

func (scp *ScpDesc) setMaxScreenTime() {
	scp.updateAcquisitionParameters()
}

func (scp *ScpDesc) setTrigger(enable bool, source genericps.ChannelId, mv int32,
	direction genericps.ThresholdDirection,
	autoTriggerMs int16, xOffset float64) {
	vRange := scp.Settings.Channels[genericps.ChA].VRange
	if scp.triggerSource != dontCare && int(scp.triggerSource) < len(scp.Settings.Channels) {
		vRange = scp.Settings.Channels[scp.triggerSource].VRange
	}

	var upperHysteresis int32
	var lowerMv int32
	var lowerHysteresis int32
	var thresholdMode genericps.ThresholdModeId

	if source != dontCare && int(source) < len(scp.Settings.Channels) {
		trig := scp.Settings.Channels[source].Trigger
		if scp.Settings.Trigger.Type == settings.TriggerTypeDropout {
			upperHysteresis = trig.DropoutHysteresis
			lowerHysteresis = trig.DropoutHysteresis
		} else if scp.Settings.Trigger.Type == settings.TriggerTypeWindowDropout {
			upperHysteresis = trig.Hysteresis
			lowerHysteresis = trig.LowerHysteresis
		} else {
			upperHysteresis = trig.Hysteresis
			lowerHysteresis = trig.LowerHysteresis
		}
		lowerMv = trig.LowerMv
		thresholdMode = trig.ThresholdMode
		//TODO Remove this if if it is possible
		if scp.triggerSettingMsg.Type == control.Window ||
			scp.triggerSettingMsg.Type == control.WindowPulseWidth ||
			scp.triggerSettingMsg.Type == control.WindowDropout ||
			scp.triggerSettingMsg.Type == control.Runt {
			thresholdMode = genericps.Window
		}
	} else {
		upperHysteresis = scp.triggerSettingMsg.UpperHysteresis
		lowerMv = scp.triggerSettingMsg.LowerMv
		lowerHysteresis = scp.triggerSettingMsg.LowerHysteresis
		thresholdMode = scp.triggerSettingMsg.ThresholdMode
	}

	hysteresisADC := uint16(scp.mvToUAdc(upperHysteresis, vRange))
	triggerADC := int16(scp.mvToAdc(mv, vRange))
	lowerTriggerADC := int16(scp.mvToAdc(lowerMv, vRange))
	lowerHysteresisADC := uint16(scp.mvToUAdc(lowerHysteresis, vRange))

	if scp.triggerSettingMsg.Enabled != enable ||
		scp.triggerSettingMsg.Source != source ||
		scp.triggerSettingMsg.Mv != mv ||
		scp.triggerSettingMsg.AutoTriggerMs != autoTriggerMs ||
		scp.triggerSettingMsg.XOffset != xOffset ||
		scp.triggerSettingMsg.ThresholdDirection != direction ||
		scp.triggerSettingMsg.HysteresisADC != hysteresisADC ||
		scp.triggerSettingMsg.TriggerADC != triggerADC ||
		scp.triggerSettingMsg.UpperHysteresis != upperHysteresis ||
		scp.triggerSettingMsg.LowerMv != lowerMv ||
		scp.triggerSettingMsg.LowerHysteresis != lowerHysteresis ||
		scp.triggerSettingMsg.LowerHysteresisADC != lowerHysteresisADC ||
		scp.triggerSettingMsg.LowerTriggerADC != lowerTriggerADC ||
		scp.triggerSettingMsg.ThresholdMode != thresholdMode {
		scp.triggerSettingMsg.Enabled = enable
		scp.triggerSettingMsg.Source = source
		scp.triggerSettingMsg.Mv = mv
		scp.triggerSettingMsg.UpperHysteresis = upperHysteresis
		scp.triggerSettingMsg.HysteresisADC = hysteresisADC
		scp.triggerSettingMsg.TriggerADC = triggerADC
		scp.triggerSettingMsg.AutoTriggerMs = autoTriggerMs
		scp.triggerSettingMsg.XOffset = xOffset
		scp.triggerSettingMsg.ThresholdDirection = direction
		scp.triggerSettingMsg.LowerMv = lowerMv
		scp.triggerSettingMsg.LowerHysteresis = lowerHysteresis
		scp.triggerSettingMsg.LowerHysteresisADC = lowerHysteresisADC
		scp.triggerSettingMsg.LowerTriggerADC = lowerTriggerADC
		scp.triggerSettingMsg.ThresholdMode = thresholdMode
		if source != dontCare && int(source) < len(scp.Settings.Channels) {
			trig := scp.Settings.Channels[source].Trigger
			scp.triggerSettingMsg.IntervalType = trig.IntervalType
			scp.triggerSettingMsg.IntervalTimeLower = trig.IntervalTimeLower
			scp.triggerSettingMsg.IntervalTimeUpper = trig.IntervalTimeUpper
		}
		scp.sendTriggerUpdate(scp.triggerSettingMsg)
	} else {
		slog.Debug("not new trigger")
	}
}

func (scp *ScpDesc) setTimeSelectOptions(unitOption string) {
	if unitOption == "S/div" {
		if scp.timeSelect.Options[0] != times[0] {
			scp.timeSelect.Options = times
			index := scp.timeSelect.SelectedIndex()
			scp.timeSelect.SetSelectedIndex(index)
			scp.Settings.Time.TimeDiv = scp.timeSelect.Selected
		}
	} else {
		if scp.timeSelect.Options[0] == times[0] {
			scp.timeSelect.Options = nsUsMsTimesSubset
			index := scp.timeSelect.SelectedIndex()
			if index <= nsUsMssubSetIndex {
				scp.timeSelect.SilentSetSelectedIndex(0)
				scp.Settings.Time.TimeDiv = times[0]
			}
		}
	}
}

func (scp *ScpDesc) timeUnitUp() {
	if scp.timeUnitSelect.Selected == units[0] {
		scp.timeSelect.Options = times
	} else {
		if scp.triggerSettingMsg.Mode != control.ETS ||
			scp.timeUnitSelect.Selected == picoSec+div {
			scp.timeSelect.SilentSetSelectedIndex(len(scp.timeSelect.Options) - 1)
			scp.Settings.Time.TimeDiv = times[scp.timeSelect.SelectedIndex()]
			index := scp.timeUnitSelect.SelectedIndex()
			scp.timeUnitSelect.SilentSetSelectedIndex(index - 1)
			scp.Settings.Time.Unit = scp.timeUnitSelect.Selected
		}
	}
}

func (scp *ScpDesc) timeUnitDown() {
	if scp.timeUnitSelect.Selected == units[0] {
		scp.timeSelect.Options = nsUsMsTimesSubset
	}
	index := scp.timeUnitSelect.SelectedIndex()
	if index < len(scp.timeUnitSelect.Options)-1 {
		scp.timeSelect.SilentSetSelectedIndex(0)
		scp.Settings.Time.TimeDiv = times[scp.timeSelect.SelectedIndex()]
		scp.timeUnitSelect.SilentSetSelectedIndex(index + 1)
		scp.Settings.Time.Unit = scp.timeUnitSelect.Selected
	}
}

func (scp *ScpDesc) checkTimeZoomConstraint(proposedTimeDiv int, proposedTimeUnit int) bool {
	if scp.timeZoomWindow != nil {
		proposedMaxScreenTime := float64(proposedTimeDiv) * math.Pow(10,
			float64(proposedTimeUnit)) * 10
		// We allow a small epsilon for float comparison
		if proposedMaxScreenTime > scp.timeZoomMaxScreenTime*1.01 {
			return false
		}
	}
	return true
}

func (scp *ScpDesc) onTimeUnitChange(option string, ex selectscroll.Exception) {
	prevTimeUnitStr := scp.Settings.Time.Unit
	prevTimeDivStr := scp.Settings.Time.TimeDiv
	prevOptions := scp.timeSelect.Options
	prevTimeUnit := scp.timeUnit

	scp.setTimeSelectOptions(option)
	proposedUnit := tu[scp.timeUnitSelect.Selected]
	intTimeDiv, _ := strconv.Atoi(scp.timeSelect.Selected)

	if !scp.checkTimeZoomConstraint(intTimeDiv, proposedUnit) {
		scp.timeSelect.Options = prevOptions
		scp.timeSelect.SilentSetSelected(prevTimeDivStr)
		scp.timeUnitSelect.SilentSetSelected(prevTimeUnitStr)
		if scp.status != nil && scp.status.statusChan != nil {
			select {
			case scp.status.statusChan <- statusMessage{text: "Cannot zoom out beyond Time Zoom snapshot", code: StatusCannotZoomOut}:
			default:
			}
		}
		return
	}

	scp.timeUnit = proposedUnit
	scp.Settings.Time.Unit = scp.timeUnitSelect.Selected
	scp.timeDiv = intTimeDiv
	scp.Settings.Time.TimeDiv = scp.timeSelect.Selected
	scp.setMaxScreenTime()
	scp.syncDftToTimeDiv()
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	scp.timeSelect.Refresh()
	scp.timeUnitSelect.Refresh()
	mul := math.Pow(10, float64(scp.timeUnit)) / math.Pow(10, float64(prevTimeUnit))
	scp.Settings.Time.TriggerTimeOffset *= mul
	scp.setTriggerTime(scp.Settings.Time.TriggerTimeOffset)
	scp.updateIntervalTimeGUI()
	scp.refreshRasters()
	scp.SaveSettings()
}

func (scp *ScpDesc) onTimeDivChange(option string, ex selectscroll.Exception) {
	prevTimeUnitStr := scp.Settings.Time.Unit
	prevTimeDivStr := scp.Settings.Time.TimeDiv
	prevOptions := scp.timeSelect.Options

	switch {
	case ex == selectscroll.Over:
		scp.timeUnitDown()
	case ex == selectscroll.Under:
		scp.timeUnitUp()
	default:
	}

	proposedUnit := tu[scp.timeUnitSelect.Selected]
	intTimeDiv, _ := strconv.Atoi(scp.timeSelect.Selected)

	if !scp.checkTimeZoomConstraint(intTimeDiv, proposedUnit) {
		scp.timeSelect.Options = prevOptions
		scp.timeSelect.SilentSetSelected(prevTimeDivStr)
		scp.timeUnitSelect.SilentSetSelected(prevTimeUnitStr)
		if scp.status != nil && scp.status.statusChan != nil {
			select {
			case scp.status.statusChan <- statusMessage{text: "Cannot zoom out beyond Time Zoom snapshot", code: StatusCannotZoomOut}:
			default:
			}
		}
		return
	}

	prevTimeUnit := scp.timeUnit
	scp.timeUnit = proposedUnit
	mul := math.Pow(10, float64(scp.timeUnit)) / math.Pow(10, float64(prevTimeUnit))
	prevTime := scp.timeDiv
	scp.timeDiv = intTimeDiv
	scp.Settings.Time.TimeDiv = scp.timeSelect.Selected
	if scp.ftBottomLabelViewer != nil {
		scp.ftBottomLabelViewer.enableRefresh()
	}
	scp.setMaxScreenTime()
	scp.syncDftToTimeDiv()
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	scp.timeSelect.Refresh()
	mul *= float64(scp.timeDiv) / float64(prevTime)
	scp.Settings.Time.TriggerTimeOffset *= mul
	scp.setTriggerTime(scp.Settings.Time.TriggerTimeOffset)
	if triggerTypes[scp.Settings.Trigger.Type] == control.Interval ||
		triggerTypes[scp.Settings.Trigger.Type] == control.PulseWidth ||
		triggerTypes[scp.Settings.Trigger.Type] == control.Dropout ||
		triggerTypes[scp.Settings.Trigger.Type] == control.WindowDropout {
		scp.updateIntervalTimeGUI()
	}
	scp.refreshRasters()
	scp.SaveSettings()
}

func (scp *ScpDesc) onInterpolationModeChange(option string, e selectscroll.Exception) {
	scp.psControl.SetInterpolationMode(interpolationModes[option])
	scp.Settings.Time.Interpolation = interpolationModes[option]
	setFlag(scp.repartition)
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	scp.refreshRasters()
	scp.SaveSettings()
}

// isSincAllowed reports whether Sinc interpolation may be offered. Sinc is only
// meaningful on raw (non-downsampled) data, so it is restricted to the Normal
// sampling mode, and it is never available in ETS trigger mode.
func (scp *ScpDesc) isSincAllowed() bool {
	if triggerModes[scp.Settings.Trigger.Mode] == control.ETS {
		return false
	}
	mode, ok := resolutionModes[scp.Settings.Time.ResolutionMode]
	return !ok || mode == genericps.RatioModeNone
}

// availableInterpolationOptions returns the interpolation options valid for the
// current trigger and sampling mode.
func (scp *ScpDesc) availableInterpolationOptions() []string {
	if scp.isSincAllowed() {
		return interpolationModeOptions
	}
	return interpolationModeOptions[:3]
}

// updateInterpolationOptions refreshes the interpolation selector options and
// falls back from Sinc to Linear when Sinc is no longer allowed.
func (scp *ScpDesc) updateInterpolationOptions() {
	if scp.ipmSelect == nil {
		return
	}
	scp.ipmSelect.SetOptions(scp.availableInterpolationOptions())
	if !scp.isSincAllowed() && scp.ipmSelect.Selected == sinc {
		scp.ipmSelect.SetSelected(linear)
	}
	scp.ipmSelect.Refresh()
}

func (scp *ScpDesc) onResolutionModeChange(option string, e selectscroll.Exception) {
	scp.Settings.Time.ResolutionMode = option
	mode := resolutionModes[option]
	scp.psControl.SetResolutionMode(mode)
	scp.updateInterpolationOptions()
	scp.SaveSettings()
	if scp.running {
		scp.psControl.RequestRestart()
	}
}

func (scp *ScpDesc) sampleUnitUp() {
	scp.sampleRateSelect.SilentSetSelectedIndex(len(scp.sampleRateSelect.Options) - 1)
	index := scp.sampleUnitSelect.SelectedIndex()
	scp.sampleUnitSelect.SilentSetSelectedIndex(index - 1)
}

func (scp *ScpDesc) sampleUnitDown() {
	index := scp.sampleUnitSelect.SelectedIndex()
	if index < len(scp.sampleUnitSelect.Options)-1 {
		scp.sampleRateSelect.SilentSetSelectedIndex(0)
		scp.sampleUnitSelect.SilentSetSelectedIndex(index + 1)
	}
}

func (scp *ScpDesc) onSampleRateChange(_ string, ex selectscroll.Exception) {
	switch {
	case ex == selectscroll.Over:
		scp.sampleUnitDown()
	case ex == selectscroll.Under:
		if scp.sampleUnitSelect.SelectedIndex() > 0 {
			scp.sampleUnitUp()
		}
	default:
	}
}

func (scp *ScpDesc) onSampleUnitChange(_ string, _ selectscroll.Exception) {
}

func (scp *ScpDesc) setETSTimeDiv() {
	scp.updateInterpolationOptions()
	if scp.timeUnitSelect != nil {
		scp.timeUnitSelect.SetOptions(etsUnits)
		if scp.timeUnitSelect.Selected != nanoSec+div &&
			scp.timeUnitSelect.Selected != picoSec+div {
			scp.timeUnitSelect.SetSelected(nanoSec + div)
		}
		scp.timeUnitSelect.Refresh()
	}
}

func (scp *ScpDesc) setNotETSTimeDiv() {
	scp.updateInterpolationOptions()
	if scp.timeUnitSelect != nil {
		scp.timeUnitSelect.SetOptions(units)
	}
}

func (scp *ScpDesc) onTriggerModeChange(option string, ex selectscroll.Exception) {
	prev := scp.triggerSettingMsg.Mode
	scp.Settings.Trigger.Mode = option
	newMode := triggerModes[option]

	wasRunning := scp.running
	scp.triggerSettingMsg.Mode = newMode

	if newMode == control.ETS {
		if prev != control.ETS {
			if wasRunning {
				scp.updateTriggerStateRunning()
			}
			scp.setETSTimeDiv()
			if scp.boxEtsSettings != nil {
				scp.boxEtsSettings.Show()
				if scp.etsInterleaveDisp != nil {
					scp.etsInterleaveDisp.Show()
				}
				if scp.etsCyclesDisp != nil {
					scp.etsCyclesDisp.Show()
				}
			}
			if scp.etsSamplingRateDisp != nil {
				scp.etsSamplingRateDisp.Show()
			}
			for i := range scp.channelViewers { // Uncheck and disable all channels
				if scp.channelViewers[i].triggerCheckbox != nil {
					scp.channelViewers[i].triggerCheckbox.SetChecked(false)
					scp.channelViewers[i].triggerCheckbox.Disable()
				}
			}
			if scp.triggerTypeSelect != nil {
				scp.triggerTypeSelect.SetOptions([]string{settings.TriggerTypeSimple,
					settings.TriggerTypeAdvanced})
				if scp.Settings.Trigger.Type != settings.TriggerTypeSimple &&
					scp.Settings.Trigger.Type != settings.TriggerTypeAdvanced {
					scp.triggerTypeSelect.SetSelected(settings.TriggerTypeAdvanced)
				}
				scp.triggerTypeSelect.Refresh()
			}
			scp.triggerSource = genericps.ChA // only channel A is allowed
			if int(genericps.ChA) < len(scp.channelViewers) {
				channelViewer := &scp.channelViewers[genericps.ChA]
				channel := &scp.Settings.Channels[genericps.ChA]
				if channelViewer.enableCheckbox != nil {
					channelViewer.enableCheckbox.Set()
				}
				if channelViewer.triggerCheckbox != nil {
					channelViewer.triggerCheckbox.Enable()
					channelViewer.triggerCheckbox.SetChecked(true)
				}
				scp.setTrigger(true, genericps.ChA, channel.Trigger.Mv,
					channel.Trigger.TriggerDirection, autoTriggerMs,
					float64(scp.Settings.Time.TriggerTimeOffset))
			}
		}
	} else {
		if prev == control.ETS {
			if wasRunning {
				scp.updateTriggerStateRunning()
			}
			scp.setNotETSTimeDiv()
			if scp.boxEtsSettings != nil {
				scp.boxEtsSettings.Hide()
				if scp.etsInterleaveDisp != nil {
					scp.etsInterleaveDisp.Hide()
				}
				if scp.etsCyclesDisp != nil {
					scp.etsCyclesDisp.Hide()
				}
			}
			if scp.etsSamplingRateDisp != nil {
				scp.etsSamplingRateDisp.Hide()
			}
			if scp.triggerTypeSelect != nil {
				scp.triggerTypeSelect.SetOptions([]string{settings.TriggerTypeSimple,
					settings.TriggerTypeAdvanced, settings.TriggerTypeWindow,
					settings.TriggerTypeWindowPulseWidth, settings.TriggerTypeWindowDropout,
					settings.TriggerTypeInterval,
					settings.TriggerTypePulseWidth, settings.TriggerTypeDropout,
					settings.TriggerTypeRunt, settings.TriggerTypeRiseFall})
				scp.triggerTypeSelect.Refresh()
			}
			for i := range scp.channelViewers {
				if scp.channelViewers[i].triggerCheckbox != nil {
					scp.channelViewers[i].triggerCheckbox.Enable()
				}
			}
		}
		if newMode == control.Single {
			if scp.running {
				scp.runblockButton.SetIcon(theme.MediaPlayIcon())
				scp.running = false
				scp.updateTriggerStateStopped()
			}
		} else if scp.running {
			fyne.Do(func() {
				if scp.triggerStatusLabel != nil && scp.triggerStatusLabel.Text != triggeredStat {
					if scp.isAutoTriggerSupported() {
						scp.triggerStatusLabel.Text = triggerAutoStat
					} else {
						scp.triggerStatusLabel.Text = triggerWaitStat
					}
					scp.triggerStatusLabel.Importance = widget.WarningImportance
					scp.triggerStatusLabel.Refresh()
				}
			})
		}
	}

	triggerCopy := scp.triggerSettingMsg
	triggerCopy.Done = make(chan struct{}, 1)

	go func(t control.TriggerDescMsg, mode control.TriggerModes, p control.TriggerModes, running bool) {
		scp.psControl.SetTrigger(&t)
		<-t.Done

		if mode == control.ETS {
			if p != control.ETS && running {
				err := scp.psControl.Stop()
				if err == nil {
					err = scp.psControl.SetETSMode()
				}
				if err != nil {
					slog.Error("onTriggerModeChange", "ETS error:", err)
				}
			}
		} else {
			if p == control.ETS && running {
				err := scp.psControl.Stop()
				if err == nil {
					err = scp.psControl.SetBlockMode()
				}
				if err != nil {
					slog.Error("onTriggerModeChange", "BlockMode error:", err)
				}
			} else if mode == control.Single && running {
				err := scp.psControl.Stop()
				if err != nil {
					slog.Error("onTriggerModeChange", "stop error:", err)
				}
			}
		}
	}(triggerCopy, newMode, prev, wasRunning)

	setFlag(scp.repartition)
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	scp.refreshRasters()
	scp.SaveSettings()
}

func (scp *ScpDesc) updateTriggerModeOptions() {
	if scp.triggerModeSelect == nil {
		return
	}

	isEtsCapable := false
	if scp.psControl != nil {
		isEtsCapable = scp.psControl.GetScopeModel().IsETSCapable()
		if isEtsCapable && (scp.IsMSO || scp.psControl.GetScopeModel().IsMSO()) {
			if scp.Settings != nil && len(scp.Settings.Digital.Ports) >= 2 {
				if scp.Settings.Digital.Ports[0].Enabled || scp.Settings.Digital.Ports[1].Enabled {
					isEtsCapable = false
				}
			}
		}
	}

	var activeTriggerModes []string
	if isEtsCapable {
		activeTriggerModes = triggerModeOptions
	} else {
		activeTriggerModes = []string{settings.TriggerModeAuto, settings.TriggerModeRepeat, settings.TriggerModeSingle}
	}

	scp.triggerModeSelect.SetOptions(activeTriggerModes)

	if !isEtsCapable && scp.Settings.Trigger.Mode == settings.TriggerModeETS {
		scp.triggerModeSelect.SetSelected(settings.TriggerModeRepeat)
	}
}

func (scp *ScpDesc) updateTriggerSourceState(option string) {
	if scp.triggerSource == dontCare || int(scp.triggerSource) >= len(scp.Settings.Channels) {
		return
	}
	scp.Settings.Channels[scp.triggerSource].Trigger.ThresholdMode =
		scp.triggerSettingMsg.ThresholdMode
	scp.Settings.Channels[scp.triggerSource].Trigger.Type = option
	if scp.channelViewers[scp.triggerSource].triggerDirectionSelect != nil {
		var activeOpts []string
		if option == settings.TriggerTypeWindow || option == settings.TriggerTypeWindowPulseWidth || option == settings.TriggerTypeWindowDropout {
			activeOpts = triggerWindowDirectionOptions
		} else if option == settings.TriggerTypeRunt {
			activeOpts = triggerRuntDirectionOptions
		} else {
			activeOpts = triggerDirectionOptions
		}
		scp.channelViewers[scp.triggerSource].triggerDirectionSelect.SetOptions(activeOpts)
		// Keep the stored direction if it maps to one of the new options (by value,
		// since drivers may alias e.g. Falling and Exit); otherwise reset it.
		if name, ok := triggerDirectionOption(
			scp.Settings.Channels[scp.triggerSource].Trigger.TriggerDirection, activeOpts); ok {
			scp.channelViewers[scp.triggerSource].triggerDirectionSelect.SilentSetSelected(name)
		} else if len(activeOpts) > 0 {
			scp.channelViewers[scp.triggerSource].triggerDirectionSelect.SilentSetSelected(activeOpts[0])
			scp.Settings.Channels[scp.triggerSource].Trigger.TriggerDirection = triggerDirections[activeOpts[0]]
			scp.triggerSettingMsg.ThresholdDirection = triggerDirections[activeOpts[0]]
		}
	}

	if scp.Settings.Channels[scp.triggerSource].Trigger.IntervalType == genericps.PwTypeNone {
		scp.Settings.Channels[scp.triggerSource].Trigger.IntervalType = genericps.PwTypeOutOfRange
	}
	scp.triggerSettingMsg.IntervalType = scp.Settings.Channels[scp.triggerSource].Trigger.IntervalType
	scp.triggerSettingMsg.IntervalTimeLower = scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeLower
	scp.triggerSettingMsg.IntervalTimeUpper = scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeUpper
}

func (scp *ScpDesc) updateTriggerUIForType() {
	if scp.boxTriggerHysteresisDisp == nil {
		return
	}

	if scp.triggerSettingMsg.Mode == control.ETS {
		if scp.boxEtsSettings != nil {
			scp.boxEtsSettings.Show()
			if scp.etsInterleaveDisp != nil {
				scp.etsInterleaveDisp.Show()
			}
			if scp.etsCyclesDisp != nil {
				scp.etsCyclesDisp.Show()
			}
		}
		if scp.etsSamplingRateDisp != nil {
			scp.etsSamplingRateDisp.Show()
		}
	} else {
		if scp.boxEtsSettings != nil {
			scp.boxEtsSettings.Hide()
			if scp.etsInterleaveDisp != nil {
				scp.etsInterleaveDisp.Hide()
			}
			if scp.etsCyclesDisp != nil {
				scp.etsCyclesDisp.Hide()
			}
		}
		if scp.etsSamplingRateDisp != nil {
			scp.etsSamplingRateDisp.Hide()
		}
	}

	// Show/hide channel condition selectors for complex trigger
	isComplex := scp.triggerSettingMsg.Type == control.Complex
	isDropout := scp.triggerSettingMsg.Type == control.Dropout || scp.triggerSettingMsg.Type == control.WindowDropout
	for i := range scp.channelViewers {
		if scp.channelViewers[i].triggerConditionSelect != nil {
			if isComplex {
				scp.channelViewers[i].triggerConditionSelect.Show()
			} else {
				scp.channelViewers[i].triggerConditionSelect.Hide()
			}
		}
		if scp.channelViewers[i].triggerDirectionSelect != nil {
			if isDropout {
				scp.channelViewers[i].triggerDirectionSelect.Hide()
			} else {
				scp.channelViewers[i].triggerDirectionSelect.Show()
			}
		}
	}

	switch triggerTypes[scp.Settings.Trigger.Type] {
	case control.Simple:
		scp.boxTriggerHysteresisDisp.Hide()
		if scp.triggerHysteresisDisp != nil {
			scp.triggerHysteresisDisp.Hide()
		}
		if scp.triggerLowerThresholdDisp != nil {
			scp.triggerLowerThresholdDisp.Hide()
		}
		if scp.triggerLowerHysteresisDisp != nil {
			scp.triggerLowerHysteresisDisp.Hide()
		}
		if scp.boxTriggerIntervalDisp != nil {
			scp.boxTriggerIntervalDisp.Hide()
		}
		if scp.intervalTypeSelect != nil {
			scp.intervalTypeSelect.Hide()
		}
		if scp.intervalTimeLowerDisp != nil {
			scp.intervalTimeLowerDisp.Hide()
		}
		if scp.intervalTimeUpperDisp != nil {
			scp.intervalTimeUpperDisp.Hide()
		}
		if scp.intervalTimeSingleDisp != nil {
			scp.intervalTimeSingleDisp.Hide()
		}
	case control.Advanced:
		scp.boxTriggerHysteresisDisp.Show()
		if scp.triggerHysteresisDisp != nil {
			scp.triggerHysteresisDisp.Show()
		}
		if scp.triggerLowerThresholdDisp != nil {
			scp.triggerLowerThresholdDisp.Hide()
		}
		if scp.triggerLowerHysteresisDisp != nil {
			scp.triggerLowerHysteresisDisp.Hide()
		}
		if scp.boxTriggerIntervalDisp != nil {
			scp.boxTriggerIntervalDisp.Hide()
		}
		if scp.intervalTypeSelect != nil {
			scp.intervalTypeSelect.Hide()
		}
		if scp.intervalTimeLowerDisp != nil {
			scp.intervalTimeLowerDisp.Hide()
		}
		if scp.intervalTimeUpperDisp != nil {
			scp.intervalTimeUpperDisp.Hide()
		}
		if scp.intervalTimeSingleDisp != nil {
			scp.intervalTimeSingleDisp.Hide()
		}
	case control.Window:
		scp.boxTriggerHysteresisDisp.Show()
		if scp.triggerHysteresisDisp != nil {
			scp.triggerHysteresisDisp.Show()
		}
		if scp.triggerLowerThresholdDisp != nil {
			scp.triggerLowerThresholdDisp.Show()
		}
		if scp.triggerLowerHysteresisDisp != nil {
			scp.triggerLowerHysteresisDisp.Show()
		}
		if scp.boxTriggerIntervalDisp != nil {
			scp.boxTriggerIntervalDisp.Hide()
		}
		if scp.intervalTypeSelect != nil {
			scp.intervalTypeSelect.Hide()
		}
		if scp.intervalTimeLowerDisp != nil {
			scp.intervalTimeLowerDisp.Hide()
		}
		if scp.intervalTimeUpperDisp != nil {
			scp.intervalTimeUpperDisp.Hide()
		}
		if scp.intervalTimeSingleDisp != nil {
			scp.intervalTimeSingleDisp.Hide()
		}
	case control.WindowPulseWidth, control.RiseFall:
		scp.boxTriggerHysteresisDisp.Show()
		if scp.triggerHysteresisDisp != nil {
			scp.triggerHysteresisDisp.Show()
		}
		if scp.triggerLowerThresholdDisp != nil {
			scp.triggerLowerThresholdDisp.Show()
		}
		if scp.triggerLowerHysteresisDisp != nil {
			scp.triggerLowerHysteresisDisp.Show()
		}
		if scp.boxTriggerIntervalDisp != nil {
			scp.boxTriggerIntervalDisp.Show()
		}
		if scp.intervalTypeSelect != nil {
			scp.intervalTypeSelect.Show()
			scp.intervalTypeSelect.SetOptions(intervalTypeOptions)
			scp.intervalTypeSelect.Refresh()
		}
		scp.updateIntervalTimeGUI()
	case control.Interval, control.PulseWidth:
		scp.boxTriggerHysteresisDisp.Show()
		if scp.triggerHysteresisDisp != nil {
			scp.triggerHysteresisDisp.Show()
		}
		if scp.triggerLowerThresholdDisp != nil {
			scp.triggerLowerThresholdDisp.Hide()
		}
		if scp.triggerLowerHysteresisDisp != nil {
			scp.triggerLowerHysteresisDisp.Hide()
		}
		if scp.boxTriggerIntervalDisp != nil {
			scp.boxTriggerIntervalDisp.Show()
		}
		if scp.intervalTypeSelect != nil {
			scp.intervalTypeSelect.Show()
			scp.intervalTypeSelect.SetOptions(intervalTypeOptions)
			scp.intervalTypeSelect.Refresh()
		}
		scp.updateIntervalTimeGUI()
	case control.Dropout:
		scp.boxTriggerHysteresisDisp.Show()
		if scp.triggerHysteresisDisp != nil {
			scp.triggerHysteresisDisp.Show()
		}
		if scp.triggerLowerThresholdDisp != nil {
			scp.triggerLowerThresholdDisp.Hide()
		}
		if scp.triggerLowerHysteresisDisp != nil {
			scp.triggerLowerHysteresisDisp.Hide()
		}
		if scp.boxTriggerIntervalDisp != nil {
			scp.boxTriggerIntervalDisp.Show()
		}
		if scp.intervalTypeSelect != nil {
			scp.intervalTypeSelect.Show()
			scp.intervalTypeSelect.SetOptions([]string{IntervalTypeGreaterThan})
			if scp.intervalTypeSelect.Selected != IntervalTypeGreaterThan {
				scp.intervalTypeSelect.SetSelected(IntervalTypeGreaterThan)
			}
			scp.intervalTypeSelect.Refresh()
		}
		scp.updateIntervalTimeGUI()
	case control.WindowDropout:
		scp.boxTriggerHysteresisDisp.Show()
		if scp.triggerHysteresisDisp != nil {
			scp.triggerHysteresisDisp.Show()
		}
		if scp.triggerLowerThresholdDisp != nil {
			scp.triggerLowerThresholdDisp.Show()
		}
		if scp.triggerLowerHysteresisDisp != nil {
			scp.triggerLowerHysteresisDisp.Show()
		}
		if scp.boxTriggerIntervalDisp != nil {
			scp.boxTriggerIntervalDisp.Show()
		}
		if scp.intervalTypeSelect != nil {
			scp.intervalTypeSelect.Show()
			scp.intervalTypeSelect.SetOptions([]string{IntervalTypeGreaterThan})
			if scp.intervalTypeSelect.Selected != IntervalTypeGreaterThan {
				scp.intervalTypeSelect.SetSelected(IntervalTypeGreaterThan)
			}
			scp.intervalTypeSelect.Refresh()
		}
		scp.updateIntervalTimeGUI()
	case control.Runt:
		scp.boxTriggerHysteresisDisp.Show()
		if scp.triggerHysteresisDisp != nil {
			scp.triggerHysteresisDisp.Show()
		}
		if scp.triggerLowerThresholdDisp != nil {
			scp.triggerLowerThresholdDisp.Show()
		}
		if scp.triggerLowerHysteresisDisp != nil {
			scp.triggerLowerHysteresisDisp.Show()
		}
		if scp.boxTriggerIntervalDisp != nil {
			scp.boxTriggerIntervalDisp.Hide()
		}
		if scp.intervalTypeSelect != nil {
			scp.intervalTypeSelect.Hide()
		}
		if scp.intervalTimeLowerDisp != nil {
			scp.intervalTimeLowerDisp.Hide()
		}
		if scp.intervalTimeUpperDisp != nil {
			scp.intervalTimeUpperDisp.Hide()
		}
		if scp.intervalTimeSingleDisp != nil {
			scp.intervalTimeSingleDisp.Hide()
		}
	}
}

func (scp *ScpDesc) onComplexTriggerChange(checked bool) {
	if scp.complexTriggerFocus != nil {
		if scp.Window != nil && scp.Window.Canvas() != nil {
			scp.Window.Canvas().Focus(scp.complexTriggerFocus)
		}
	}
	scp.Settings.Trigger.ComplexEnabled = checked

	if checked {
		scp.triggerSettingMsg.Type = control.Complex
	} else {
		scp.triggerSettingMsg.Type = triggerTypes[scp.Settings.Trigger.Type]
	}

	if scp.triggerSettingMsg.Type == control.Window ||
		scp.triggerSettingMsg.Type == control.WindowPulseWidth ||
		scp.triggerSettingMsg.Type == control.WindowDropout ||
		scp.triggerSettingMsg.Type == control.Runt {
		scp.triggerSettingMsg.ThresholdMode = genericps.Window
	} else {
		scp.triggerSettingMsg.ThresholdMode = genericps.Level
	}

	scp.updateTriggerSourceState(scp.Settings.Trigger.Type)

	if checked {
		scp.buildComplexTriggerMessage()
	}

	triggerCopy := scp.triggerSettingMsg
	triggerCopy.Done = make(chan struct{}, 1)
	go func(t control.TriggerDescMsg) {
		scp.psControl.SetTrigger(&t)
		<-t.Done
	}(triggerCopy)

	scp.updateTriggerUIForType()
	setFlag(scp.repartition)
	scp.clearAllFtPersistentLayers()
	scp.refreshRasters()
	scp.SaveSettings()
}

func (scp *ScpDesc) onTriggerTypeChange(option string, ex selectscroll.Exception) {
	if isFreqSweepFunction(scp.getActiveFunctionIndex()) && (option == settings.TriggerTypeInterval ||
		option == settings.TriggerTypePulseWidth || option == settings.TriggerTypeDropout || option == settings.TriggerTypeWindowDropout) {
		scp.psControl.ShowDisplayStatus(ErrWrongFfTrigger, control.Warning)
	} else if scp.status != nil && scp.status.Code() == StatusWrongFfTrigger {
		scp.psControl.ShowDisplayStatus("", control.Info)
	}

	scp.Settings.Trigger.Type = option

	if scp.Settings.Trigger.ComplexEnabled {
		scp.triggerSettingMsg.Type = control.Complex
	} else {
		scp.triggerSettingMsg.Type = triggerTypes[option]
	}

	if scp.triggerSettingMsg.Type == control.Window ||
		scp.triggerSettingMsg.Type == control.WindowPulseWidth ||
		scp.triggerSettingMsg.Type == control.WindowDropout ||
		scp.triggerSettingMsg.Type == control.Runt {
		scp.triggerSettingMsg.ThresholdMode = genericps.Window
	} else {
		scp.triggerSettingMsg.ThresholdMode = genericps.Level
	}

	scp.updateTriggerSourceState(option)

	if scp.triggerSource != dontCare && int(scp.triggerSource) < len(scp.Settings.Channels) {
		trig := scp.Settings.Channels[scp.triggerSource].Trigger
		vRange := scp.Settings.Channels[scp.triggerSource].VRange
		var upperHyst, lowerHyst int32
		if option == settings.TriggerTypeDropout {
			upperHyst = trig.DropoutHysteresis
			lowerHyst = trig.DropoutHysteresis
		} else {
			upperHyst = trig.Hysteresis
			lowerHyst = trig.LowerHysteresis
		}
		slog.Debug("onTriggerTypeChange", "upperHyst", upperHyst, "lowerHyst", lowerHyst)
		scp.triggerSettingMsg.UpperHysteresis = upperHyst
		scp.triggerSettingMsg.LowerHysteresis = lowerHyst
		scp.triggerSettingMsg.HysteresisADC = uint16(scp.mvToUAdc(upperHyst, vRange))
		scp.triggerSettingMsg.LowerHysteresisADC = uint16(scp.mvToUAdc(lowerHyst, vRange))
		scp.triggerSettingMsg.Mv = trig.Mv
		scp.triggerSettingMsg.TriggerADC = int16(scp.mvToAdc(trig.Mv, vRange))
		scp.triggerSettingMsg.LowerMv = trig.LowerMv
		scp.triggerSettingMsg.LowerTriggerADC = int16(scp.mvToAdc(trig.LowerMv, vRange))
		scp.triggerSettingMsg.ThresholdDirection = trig.TriggerDirection
		scp.triggerSettingMsg.IntervalType = trig.IntervalType
		scp.triggerSettingMsg.IntervalTimeLower = trig.IntervalTimeLower
		scp.triggerSettingMsg.IntervalTimeUpper = trig.IntervalTimeUpper
		scp.triggerSettingMsg.Source = scp.triggerSource
		scp.triggerSettingMsg.Enabled = scp.Settings.Channels[scp.triggerSource].TriggerSource
		scp.triggerSettingMsg.XOffset = scp.Settings.Time.TriggerTimeOffset

		// Update display widgets synchronously – we are already on the main goroutine
		// (UI callback), so fyne.Do would defer the update until after updateTriggerUIForType
		// shows the widgets, causing the old stale value to flash.
		if scp.triggerHysteresisDisp != nil {
			slog.Debug("scp.triggerHysteresisDisp != nil")
			scp.triggerHysteresisDisp.SilentSetValue(int(upperHyst))
			scp.triggerHysteresisDisp.Refresh()
		}
		if scp.triggerLowerHysteresisDisp != nil {
			slog.Debug("scp.triggerLowerHysteresisDisp != nil")
			scp.triggerLowerHysteresisDisp.SilentSetValue(int(lowerHyst))
			scp.triggerLowerHysteresisDisp.Refresh()
		}
	}

	if scp.Settings.Trigger.ComplexEnabled {
		scp.buildComplexTriggerMessage()
	}

	triggerCopy := scp.triggerSettingMsg
	triggerCopy.Done = make(chan struct{}, 1)
	go func(t control.TriggerDescMsg) {
		scp.psControl.SetTrigger(&t)
		<-t.Done
	}(triggerCopy)

	scp.updateTriggerUIForType()

	if scp.running {
		fyne.Do(func() {
			if scp.triggerStatusLabel != nil && scp.triggerStatusLabel.Text != triggeredStat {
				if scp.isAutoTriggerSupported() {
					scp.triggerStatusLabel.Text = triggerAutoStat
				} else {
					scp.triggerStatusLabel.Text = triggerWaitStat
				}
				scp.triggerStatusLabel.Importance = widget.WarningImportance
				scp.triggerStatusLabel.Refresh()
			}
		})
	}

	setFlag(scp.repartition)
	scp.refreshRasters()
	scp.SaveSettings()
}

func (scp *ScpDesc) onThresholdChange(v float64) {
	if scp.triggerSource == dontCare {
		return
	}
	intV := int32(math.Round(v))
	if scp.Settings.Trigger.Type == settings.TriggerTypeWindow ||
		scp.Settings.Trigger.Type == settings.TriggerTypeWindowPulseWidth ||
		scp.Settings.Trigger.Type == settings.TriggerTypeWindowDropout ||
		scp.Settings.Trigger.Type == settings.TriggerTypeRunt ||
		scp.Settings.Trigger.Type == settings.TriggerTypeRiseFall {
		lowerMv := scp.Settings.Channels[scp.triggerSource].Trigger.LowerMv
		minThresholdDiff := genericps.GetMinThresholdDiff(scp.Settings.Channels[scp.triggerSource].VRange)
		if intV < lowerMv+minThresholdDiff {
			intV = lowerMv + minThresholdDiff
			fyne.Do(func() {
				scp.triggerThresholdDisp.SilentSetValue(int(intV))
				scp.triggerThresholdDisp.Refresh()
			})
		}
	}
	scp.Settings.Channels[scp.triggerSource].Trigger.Mv = intV
	scp.triggerSettingMsg.Mv = intV
	scp.triggerSettingMsg.TriggerADC = int16(scp.mvToAdc(intV,
		scp.Settings.Channels[scp.triggerSource].VRange))
	triggerCopy := scp.triggerSettingMsg
	triggerCopy.Done = make(chan struct{}, 1)
	go func(t control.TriggerDescMsg) {
		scp.psControl.SetTrigger(&t)
		<-t.Done
	}(triggerCopy)
	setFlag(scp.repartition)
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	scp.refreshRasters()
	scp.SaveSettings()
}

func (scp *ScpDesc) onHysteresisChange(v float64) {
	if scp.triggerSource == dontCare {
		return
	}
	intV := int32(math.Round(v))

	if scp.Settings.Trigger.Type == settings.TriggerTypeWindow ||
		scp.Settings.Trigger.Type == settings.TriggerTypeWindowPulseWidth ||
		scp.Settings.Trigger.Type == settings.TriggerTypeWindowDropout ||
		scp.Settings.Trigger.Type == settings.TriggerTypeRunt ||
		scp.Settings.Trigger.Type == settings.TriggerTypeRiseFall {
		upperMv := scp.Settings.Channels[scp.triggerSource].Trigger.Mv
		lowerMv := scp.Settings.Channels[scp.triggerSource].Trigger.LowerMv
		maxHyst := (upperMv - lowerMv) / 2
		if maxHyst < 0 {
			maxHyst = 0
		}
		if intV > maxHyst {
			intV = maxHyst
			fyne.Do(func() {
				if scp.triggerHysteresisDisp != nil {
					scp.triggerHysteresisDisp.SilentSetValue(int(intV))
					scp.triggerHysteresisDisp.Refresh()
				}
			})
		}
	}

	if scp.triggerSettingMsg.Type == control.Dropout {
		scp.Settings.Channels[scp.triggerSource].Trigger.DropoutHysteresis = intV
		scp.SetTriggerUpperHysteresis(intV)
		scp.SetTriggerLowerHysteresis(intV)
		fyne.Do(func() {
			if scp.triggerLowerHysteresisDisp != nil {
				scp.triggerLowerHysteresisDisp.SilentSetValue(int(intV))
				scp.triggerLowerHysteresisDisp.Refresh()
			}
		})
	} else {
		scp.Settings.Channels[scp.triggerSource].Trigger.Hysteresis = intV
		scp.SetTriggerUpperHysteresis(intV)
	}
	setFlag(scp.repartition)
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	scp.refreshRasters()
	scp.SaveSettings()
}

func (scp *ScpDesc) onLowerThresholdChange(v float64) {
	if scp.triggerSource == dontCare {
		return
	}
	intV := int32(math.Round(v))
	if scp.Settings.Trigger.Type == settings.TriggerTypeWindow ||
		scp.Settings.Trigger.Type == settings.TriggerTypeWindowPulseWidth ||
		scp.Settings.Trigger.Type == settings.TriggerTypeWindowDropout ||
		scp.Settings.Trigger.Type == settings.TriggerTypeRunt ||
		scp.Settings.Trigger.Type == settings.TriggerTypeRiseFall {
		upperMv := scp.Settings.Channels[scp.triggerSource].Trigger.Mv
		minThresholdDiff := genericps.GetMinThresholdDiff(scp.Settings.Channels[scp.triggerSource].VRange)
		if intV > upperMv-minThresholdDiff {
			intV = upperMv - minThresholdDiff
			fyne.Do(func() {
				scp.triggerLowerThresholdDisp.SilentSetValue(int(intV))
				scp.triggerLowerThresholdDisp.Refresh()
			})
		}
	}
	scp.Settings.Channels[scp.triggerSource].Trigger.LowerMv = intV
	scp.triggerSettingMsg.LowerMv = intV
	scp.triggerSettingMsg.LowerTriggerADC = int16(scp.mvToAdc(intV,
		scp.Settings.Channels[scp.triggerSource].VRange))
	triggerCopy := scp.triggerSettingMsg
	triggerCopy.Done = make(chan struct{}, 1)
	go func(t control.TriggerDescMsg) {
		scp.psControl.SetTrigger(&t)
		<-t.Done
	}(triggerCopy)
	setFlag(scp.repartition)
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	scp.refreshRasters()
	scp.SaveSettings()
}

func (scp *ScpDesc) onLowerHysteresisChange(v float64) {
	if scp.triggerSource == dontCare {
		return
	}
	intV := int32(math.Round(v))

	if scp.Settings.Trigger.Type == settings.TriggerTypeWindow ||
		scp.Settings.Trigger.Type == settings.TriggerTypeWindowPulseWidth ||
		scp.Settings.Trigger.Type == settings.TriggerTypeWindowDropout ||
		scp.Settings.Trigger.Type == settings.TriggerTypeRunt ||
		scp.Settings.Trigger.Type == settings.TriggerTypeRiseFall {
		upperMv := scp.Settings.Channels[scp.triggerSource].Trigger.Mv
		lowerMv := scp.Settings.Channels[scp.triggerSource].Trigger.LowerMv
		maxHyst := (upperMv - lowerMv) / 2
		if maxHyst < 0 {
			maxHyst = 0
		}
		if intV > maxHyst {
			intV = maxHyst
			fyne.Do(func() {
				if scp.triggerLowerHysteresisDisp != nil {
					scp.triggerLowerHysteresisDisp.SilentSetValue(int(intV))
					scp.triggerLowerHysteresisDisp.Refresh()
				}
			})
		}
	}

	if scp.triggerSettingMsg.Type == control.Dropout {
		scp.Settings.Channels[scp.triggerSource].Trigger.DropoutHysteresis = intV
		scp.SetTriggerLowerHysteresis(intV)
		scp.SetTriggerUpperHysteresis(intV)
		fyne.Do(func() {
			if scp.triggerHysteresisDisp != nil {
				scp.triggerHysteresisDisp.SilentSetValue(int(intV))
				scp.triggerHysteresisDisp.Refresh()
			}
		})
	} else {
		scp.Settings.Channels[scp.triggerSource].Trigger.LowerHysteresis = intV
		scp.SetTriggerLowerHysteresis(intV)
	}
	setFlag(scp.repartition)
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	scp.refreshRasters()
	scp.SaveSettings()
}

func (scp *ScpDesc) onIntervalTypeChange(option string, ex selectscroll.Exception) {
	if scp.triggerSource == dontCare {
		return
	}
	pwType := intervalTypes[option]
	channel := &scp.Settings.Channels[scp.triggerSource]
	channel.Trigger.IntervalType = pwType
	// Prevent invalid 0 values when switching modes by syncing the active time parameter
	if pwType == genericps.PwTypeLessThan && channel.Trigger.IntervalTimeUpper <= 0 {
		channel.Trigger.IntervalTimeUpper = channel.Trigger.IntervalTimeLower
	} else if pwType == genericps.PwTypeGreaterThan && channel.Trigger.IntervalTimeLower <= 0 {
		channel.Trigger.IntervalTimeLower = channel.Trigger.IntervalTimeUpper
	} else if pwType == genericps.PwTypeInRange || pwType == genericps.PwTypeOutOfRange {
		if channel.Trigger.IntervalTimeLower <= 0 {
			channel.Trigger.IntervalTimeLower = channel.Trigger.IntervalTimeUpper
		}
		if channel.Trigger.IntervalTimeUpper <= channel.Trigger.IntervalTimeLower {
			// Ensure upper is greater than lower for range modes
			channel.Trigger.IntervalTimeUpper = channel.Trigger.IntervalTimeLower + 1e-6 // add 1us nominal
		}
	}

	scp.triggerSettingMsg.IntervalType = pwType
	scp.triggerSettingMsg.IntervalTimeLower = channel.Trigger.IntervalTimeLower
	scp.triggerSettingMsg.IntervalTimeUpper = channel.Trigger.IntervalTimeUpper

	scp.updateIntervalTimeGUI()

	triggerCopy := scp.triggerSettingMsg
	triggerCopy.Done = make(chan struct{}, 1)
	go func(t control.TriggerDescMsg) {
		scp.psControl.SetTrigger(&t)
		<-t.Done
	}(triggerCopy)
	setFlag(scp.repartition)
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	scp.refreshRasters()
	scp.SaveSettings()
}

// updateIntervalTimeGUI switches between single-ΔT mode (for Greater Than / Less Than)
// and dual-time range mode (for In Range / Out Of Range).
func (scp *ScpDesc) updateIntervalTimeGUI() {
	if scp.triggerSource == dontCare {
		return
	}
	// Interval and PulseWidth modes only use one voltage threshold.
	// WindowPulseWidth and WindowDropout use two, so don't hide them here.
	if scp.Settings.Trigger.Type != settings.TriggerTypeWindowPulseWidth && scp.Settings.Trigger.Type != settings.TriggerTypeWindowDropout && scp.Settings.Trigger.Type != settings.TriggerTypeRiseFall {
		if scp.triggerLowerThresholdDisp != nil {
			scp.triggerLowerThresholdDisp.Hide()
		}
		if scp.triggerLowerHysteresisDisp != nil {
			scp.triggerLowerHysteresisDisp.Hide()
		}
	}

	pwType := scp.Settings.Channels[scp.triggerSource].Trigger.IntervalType
	if intervalSingleModeTypes[pwType] {
		slog.Debug("Single mode: show only one ΔT widget, hide range pair")
		// Single mode: show only one ΔT widget, hide range pair
		if scp.boxIntervalTimeRange != nil {
			scp.boxIntervalTimeRange.Hide()
			if scp.intervalTimeLowerDisp != nil {
				scp.intervalTimeLowerDisp.Hide()
			}
			if scp.intervalTimeUpperDisp != nil {
				scp.intervalTimeUpperDisp.Hide()
			}
		}
		if scp.boxIntervalTimeSingle != nil {
			scp.boxIntervalTimeSingle.Show()
			if scp.intervalTimeSingleDisp != nil {
				scp.intervalTimeSingleDisp.Show()
			}
			unit := getBaseTimeUnit(scp.Settings.Time.Unit)
			multiplier := getIntervalUnitMultiplier(unit)
			var timeVal float64
			if pwType == genericps.PwTypeLessThan {
				timeVal = scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeUpper
			} else { // GreaterThan
				timeVal = scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeLower
			}
			scp.intervalTimeSingleDisp.SetUnit(unit)
			scp.intervalTimeSingleDisp.SilentSetValue(int(math.Round(timeVal / multiplier)))
			scp.intervalTimeSingleDisp.Refresh()
		}
	} else {
		// Range mode: show both lower/upper times, hide single ΔT widget
		slog.Debug(" Range mode: show both lower/upper times, hide single ΔT widget")
		if scp.boxIntervalTimeSingle != nil {
			scp.boxIntervalTimeSingle.Hide()
			if scp.intervalTimeSingleDisp != nil {
				scp.intervalTimeSingleDisp.Hide()
			}
		}
		if scp.boxIntervalTimeRange != nil {
			scp.boxIntervalTimeRange.Show()
			if scp.intervalTimeLowerDisp != nil {
				scp.intervalTimeLowerDisp.Show()
			}
			if scp.intervalTimeUpperDisp != nil {
				scp.intervalTimeUpperDisp.Show()
			}
			unit := getBaseTimeUnit(scp.Settings.Time.Unit)
			multiplier := getIntervalUnitMultiplier(unit)
			scp.intervalTimeLowerDisp.SetUnit(unit)
			scp.intervalTimeUpperDisp.SetUnit(unit)
			scp.intervalTimeLowerDisp.SilentSetValue(int(math.Round(scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeLower / multiplier)))
			scp.intervalTimeUpperDisp.SilentSetValue(int(math.Round(scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeUpper / multiplier)))
			scp.intervalTimeLowerDisp.Refresh()
			scp.intervalTimeUpperDisp.Refresh()
		}
	}

	if scp.triggerDisplays != nil {
		scp.triggerDisplays.Refresh()
	}
}
func getBaseTimeUnit(timeUnitStr string) string {
	if strings.HasPrefix(timeUnitStr, "ns") {
		return " ns"
	}
	if strings.HasPrefix(timeUnitStr, "us") || strings.HasPrefix(timeUnitStr, "\u00B5s") {
		return " us"
	}
	if strings.HasPrefix(timeUnitStr, "ms") {
		return " ms"
	}
	if strings.HasPrefix(timeUnitStr, "s") {
		return " s"
	}
	return " us"
}

func getIntervalUnitMultiplier(unit string) float64 {
	switch unit {
	case " ns":
		return 1e-10
	case " us":
		return 1e-7
	case " ms":
		return 1e-4
	case " s":
		return 1e-1
	}
	return 1e-7 // default to us
}

func (scp *ScpDesc) onIntervalTimeLowerChange(v float64) {
	if scp.triggerSource == dontCare {
		return
	}
	unit := getBaseTimeUnit(scp.Settings.Time.Unit)
	valInSeconds := math.Round(v) * getIntervalUnitMultiplier(unit)

	minTime, maxTime := scp.getScreenTimeLimits()
	if valInSeconds < minTime {
		valInSeconds = minTime
		fyne.Do(func() {
			scp.intervalTimeLowerDisp.SilentSetValue(int(math.Round(valInSeconds / getIntervalUnitMultiplier(unit))))
			scp.intervalTimeLowerDisp.Refresh()
		})
	}
	if valInSeconds > maxTime {
		valInSeconds = maxTime
		fyne.Do(func() {
			scp.intervalTimeLowerDisp.SilentSetValue(int(math.Round(valInSeconds / getIntervalUnitMultiplier(unit))))
			scp.intervalTimeLowerDisp.Refresh()
		})
	}

	if valInSeconds > scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeUpper {
		valInSeconds = scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeUpper
		scp.intervalTimeLowerDisp.SilentSetValue(int(math.Round(valInSeconds / getIntervalUnitMultiplier(unit))))
		scp.intervalTimeLowerDisp.Refresh()
	}
	scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeLower = valInSeconds
	scp.triggerSettingMsg.IntervalTimeLower = valInSeconds
	triggerCopy := scp.triggerSettingMsg
	triggerCopy.Done = make(chan struct{}, 1)
	go func(t control.TriggerDescMsg) {
		scp.psControl.SetTrigger(&t)
		<-t.Done
	}(triggerCopy)
	setFlag(scp.repartition)
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	scp.refreshRasters()
	scp.SaveSettings()
}

func (scp *ScpDesc) onIntervalTimeUpperChange(v float64) {
	if scp.triggerSource == dontCare {
		return
	}
	unit := getBaseTimeUnit(scp.Settings.Time.Unit)
	valInSeconds := math.Round(v) * getIntervalUnitMultiplier(unit)

	minTime, maxTime := scp.getScreenTimeLimits()
	if valInSeconds < minTime {
		valInSeconds = minTime
		fyne.Do(func() {
			scp.intervalTimeUpperDisp.SilentSetValue(int(math.Round(valInSeconds / getIntervalUnitMultiplier(unit))))
			scp.intervalTimeUpperDisp.Refresh()
		})
	}
	if valInSeconds > maxTime {
		valInSeconds = maxTime
		fyne.Do(func() {
			scp.intervalTimeUpperDisp.SilentSetValue(int(math.Round(valInSeconds / getIntervalUnitMultiplier(unit))))
			scp.intervalTimeUpperDisp.Refresh()
		})
	}

	if valInSeconds < scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeLower {
		valInSeconds = scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeLower
		scp.intervalTimeUpperDisp.SilentSetValue(int(math.Round(valInSeconds / getIntervalUnitMultiplier(unit))))
		scp.intervalTimeUpperDisp.Refresh()
	}
	scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeUpper = valInSeconds
	scp.triggerSettingMsg.IntervalTimeUpper = valInSeconds
	triggerCopy := scp.triggerSettingMsg
	triggerCopy.Done = make(chan struct{}, 1)
	go func(t control.TriggerDescMsg) {
		scp.psControl.SetTrigger(&t)
		<-t.Done
	}(triggerCopy)
	setFlag(scp.repartition)
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	scp.refreshRasters()
	scp.SaveSettings()
}

// onIntervalTimeSingleChange handles the single ΔT disp7 for Greater Than / Less Than modes.
func (scp *ScpDesc) onIntervalTimeSingleChange(v float64) {
	if scp.triggerSource == dontCare {
		return
	}
	unit := getBaseTimeUnit(scp.Settings.Time.Unit)
	valInSeconds := math.Round(v) * getIntervalUnitMultiplier(unit)

	minTime, maxTime := scp.getScreenTimeLimits()
	if valInSeconds < minTime {
		valInSeconds = minTime
		fyne.Do(func() {
			scp.intervalTimeSingleDisp.SilentSetValue(int(math.Round(valInSeconds / getIntervalUnitMultiplier(unit))))
			scp.intervalTimeSingleDisp.Refresh()
		})
	}
	if valInSeconds > maxTime {
		valInSeconds = maxTime
		fyne.Do(func() {
			scp.intervalTimeSingleDisp.SilentSetValue(int(math.Round(valInSeconds / getIntervalUnitMultiplier(unit))))
			scp.intervalTimeSingleDisp.Refresh()
		})
	}

	pwType := scp.Settings.Channels[scp.triggerSource].Trigger.IntervalType
	if pwType == genericps.PwTypeLessThan {
		scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeUpper = valInSeconds
		scp.triggerSettingMsg.IntervalTimeUpper = valInSeconds
	} else { // GreaterThan
		scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeLower = valInSeconds
		scp.triggerSettingMsg.IntervalTimeLower = valInSeconds
	}
	triggerCopy := scp.triggerSettingMsg
	triggerCopy.Done = make(chan struct{}, 1)
	go func(t control.TriggerDescMsg) {
		scp.psControl.SetTrigger(&t)
		<-t.Done
	}(triggerCopy)
	setFlag(scp.repartition)
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()
	scp.refreshRasters()
	scp.SaveSettings()
}

func (scp *ScpDesc) newTimeSelectionUI() *fyne.Container {
	initTimeMaps()
	scp.timeUnitSelect = selectscroll.NewSelectScroll(units, scp.onTimeUnitChange, milliSec+div)
	scp.timeUnitSelect.SilentSetSelected(scp.Settings.Time.Unit)
	scp.timeUnit = tu[scp.timeUnitSelect.Selected]
	addToTest(scp.timeUnitSelect, unitSelectId, ftTabIndex)
	tOption := nsUsMsTimesSubset
	if scp.timeUnitSelect.Selected == sec+div {
		tOption = times
	}
	scp.timeSelect = selectscroll.NewSelectScroll(tOption, scp.onTimeDivChange, strconv.Itoa(500))
	addToTest(scp.timeSelect, timeSelectId, ftTabIndex)
	scp.timeSelect.SilentSetSelected(scp.Settings.Time.TimeDiv)
	intTimeDiv, _ := strconv.Atoi(scp.timeSelect.Selected)
	scp.timeDiv = intTimeDiv
	scp.ipmSelect = selectscroll.NewSelectScroll(scp.availableInterpolationOptions(),
		scp.onInterpolationModeChange, linear)

	selected := interpolationModeOptions[scp.Settings.Time.Interpolation]
	if selected == sinc && !scp.isSincAllowed() {
		selected = linear
		scp.Settings.Time.Interpolation = settings.Linear
	}
	scp.ipmSelect.SetSelected(selected)
	addToTest(scp.ipmSelect, ipmId, ftTabIndex)
	scp.resSelect = selectscroll.NewSelectScroll(resolutionModeOptions, scp.onResolutionModeChange, "Normal")
	scp.resSelect.SetSelected(scp.Settings.Time.ResolutionMode)
	addToTest(scp.resSelect, resSelectId, ftTabIndex)
	hbox := container.New(layout.NewHBoxLayout(), scp.timeSelect, scp.timeUnitSelect, scp.ipmSelect)

	return hbox
}

func (scp *ScpDesc) newTriggerSelectionUI() (*fyne.Container, error) {
	triggerColor := scp.theme.Color(ColorNameGeneratorDisp, 0)
	for i := 0; i < int(scp.channelCount); i++ {
		if scp.Settings.Channels[i].TriggerSource {
			triggerColor = scp.Settings.Channels[i].Col[scp.Settings.ChannelColorIndex]
			break
		}
	}

	fontScale := float32(0.7) * scp.getScreenScale()
	var err error
	scp.triggerThresholdDisp, err = disp7.NewCustomDisp7Array(5, 3, 20000, -20000,
		disp7.Signed, disp7.NoTrailingZeroes, scp.Window, triggerColor, disp7.ReadWrite,
		fontScale*disp7.DefaultDigitWidth, fontScale*disp7.DeafultDigitHeight,
		1, disp7.DefaultVCursorSpace, "Thrs:", " V ")
	if err != nil {
		return nil, err
	}
	addToTest(scp.triggerThresholdDisp, triggerThresholdDispId, ftTabIndex)
	scp.triggerThresholdDisp.OnChanged = func(v float64) {
		go scp.onThresholdChange(v)
	}

	scp.triggerLowerThresholdDisp, err = disp7.NewCustomDisp7Array(5, 3, 20000, -20000,
		disp7.Signed, disp7.NoTrailingZeroes, scp.Window, triggerColor, disp7.ReadWrite,
		fontScale*disp7.DefaultDigitWidth, fontScale*disp7.DeafultDigitHeight,
		1, disp7.DefaultVCursorSpace, "", " V")
	if err != nil {
		return nil, err
	}
	scp.triggerLowerThresholdDisp.OnChanged = func(v float64) {
		go scp.onLowerThresholdChange(v)
	}

	scp.triggerHysteresisDisp, err = disp7.NewCustomDisp7Array(5, 3, 20000, 0,
		disp7.SignedHidden, disp7.NoTrailingZeroes, scp.Window, triggerColor, disp7.ReadWrite,
		fontScale*disp7.DefaultDigitWidth, fontScale*disp7.DeafultDigitHeight,
		1, disp7.DefaultVCursorSpace, "Hyst:", " V ")
	if err != nil {
		return nil, err
	}
	addToTest(scp.triggerHysteresisDisp, triggerHysteresisDispId, ftTabIndex)
	scp.triggerHysteresisDisp.OnChanged = func(v float64) {
		go scp.onHysteresisChange(v)
	}

	scp.triggerLowerHysteresisDisp, err = disp7.NewCustomDisp7Array(5, 3, 20000, 0,
		disp7.SignedHidden, disp7.NoTrailingZeroes, scp.Window, triggerColor, disp7.ReadWrite,
		fontScale*disp7.DefaultDigitWidth, fontScale*disp7.DeafultDigitHeight,
		1, disp7.DefaultVCursorSpace, "", " V")
	if err != nil {
		return nil, err
	}
	scp.triggerLowerHysteresisDisp.OnChanged = func(v float64) {
		go scp.onLowerHysteresisChange(v)
	}

	scp.boxTriggerHysteresisDisp = container.New(&tightHBoxLayout{gap: -25},
		scp.triggerHysteresisDisp, scp.triggerLowerHysteresisDisp)
	scp.boxTriggerHysteresisDisp.MinSize() // pre-measure before any hide
	if triggerTypes[scp.Settings.Trigger.Type] == control.Simple {
		scp.boxTriggerHysteresisDisp.Hide()
		if scp.triggerHysteresisDisp != nil {
			scp.triggerHysteresisDisp.Hide()
		}
	}

	tType := triggerTypes[scp.Settings.Trigger.Type]
	if tType != control.Window && tType != control.Interval &&
		tType != control.WindowPulseWidth && tType != control.WindowDropout &&
		tType != control.Runt && tType != control.RiseFall {
		scp.triggerLowerThresholdDisp.Hide()
		scp.triggerLowerHysteresisDisp.Hide()
	}

	var activeTriggerModes []string
	isEtsCapable := false
	if scp.psControl != nil {
		isEtsCapable = scp.psControl.GetScopeModel().IsETSCapable()
		if isEtsCapable && (scp.IsMSO || scp.psControl.GetScopeModel().IsMSO()) {
			if scp.Settings != nil && len(scp.Settings.Digital.Ports) >= 2 {
				if scp.Settings.Digital.Ports[0].Enabled || scp.Settings.Digital.Ports[1].Enabled {
					isEtsCapable = false
				}
			}
		}
	}

	if isEtsCapable {
		activeTriggerModes = triggerModeOptions
	} else {
		activeTriggerModes = []string{settings.TriggerModeAuto, settings.TriggerModeRepeat, settings.TriggerModeSingle}
	}

	scp.triggerModeSelect = selectscroll.NewSelectScroll(activeTriggerModes,
		scp.onTriggerModeChange, settings.TriggerModeRepeat)
	addToTest(scp.triggerModeSelect, triggerModeSelectId, ftTabIndex)
	scp.triggerModeSelect.SilentSetSelected(scp.Settings.Trigger.Mode)
	scp.triggerSettingMsg.Mode = triggerModes[scp.Settings.Trigger.Mode]

	// Build trigger type options
	activeTypeOptions := []string{settings.TriggerTypeSimple,
		settings.TriggerTypeAdvanced, settings.TriggerTypeWindow,
		settings.TriggerTypeInterval, settings.TriggerTypePulseWidth,
		settings.TriggerTypeWindowPulseWidth, settings.TriggerTypeDropout,
		settings.TriggerTypeWindowDropout, settings.TriggerTypeRunt, settings.TriggerTypeRiseFall}
	if triggerModes[scp.Settings.Trigger.Mode] == control.ETS {
		activeTypeOptions = []string{settings.TriggerTypeSimple, settings.TriggerTypeAdvanced}
		if scp.Settings.Trigger.Type != settings.TriggerTypeSimple &&
			scp.Settings.Trigger.Type != settings.TriggerTypeAdvanced {
			scp.Settings.Trigger.Type = settings.TriggerTypeAdvanced
		}
	}
	triggerTypes[settings.TriggerTypeComplex] = control.Complex
	triggerTypes[settings.TriggerTypeInterval] = control.Interval
	scp.triggerTypeSelect = selectscroll.NewSelectScroll(activeTypeOptions,
		scp.onTriggerTypeChange, settings.TriggerTypeWindowPulseWidth)
	addToTest(scp.triggerTypeSelect, triggerTypeSelectId, ftTabIndex)
	scp.triggerTypeSelect.SilentSetSelected(scp.Settings.Trigger.Type)

	if scp.Settings.Trigger.ComplexEnabled {
		scp.triggerSettingMsg.Type = control.Complex
	} else {
		scp.triggerSettingMsg.Type = triggerTypes[scp.Settings.Trigger.Type]
	}

	if scp.triggerSettingMsg.Type == control.Window ||
		scp.triggerSettingMsg.Type == control.WindowPulseWidth ||
		scp.triggerSettingMsg.Type == control.WindowDropout ||
		scp.triggerSettingMsg.Type == control.Runt {
		scp.triggerSettingMsg.ThresholdMode = genericps.Window
	} else {
		scp.triggerSettingMsg.ThresholdMode = genericps.Level
	}

	scp.complexTriggerFocus = widget.NewCheck("Cmpx", scp.onComplexTriggerChange)
	scp.complexTriggerFocus.SetChecked(scp.Settings.Trigger.ComplexEnabled)
	scp.complexTriggerCheck = scp.complexTriggerFocus
	addToTest(scp.complexTriggerFocus, "complexTriggerCheck", ftTabIndex)
	if scp.Settings.Trigger.ComplexEnabled {
		scp.buildComplexTriggerMessage()
	}

	scp.intervalTypeSelect = selectscroll.NewSelectScroll(intervalTypeOptions,
		scp.onIntervalTypeChange, IntervalTypeOutOfRange)
	addToTest(scp.intervalTypeSelect, intervalTypeSelectId, ftTabIndex)
	// Convert pulse width type enum back to string
	pwTypeStr := intervalTypeRevMap[scp.Settings.Channels[scp.triggerSource].Trigger.IntervalType]
	if pwTypeStr == "" {
		pwTypeStr = IntervalTypeOutOfRange
		if scp.triggerSource != dontCare && int(scp.triggerSource) < len(scp.Settings.Channels) {
			scp.Settings.Channels[scp.triggerSource].Trigger.IntervalType = genericps.PwTypeOutOfRange
		}
	}
	scp.intervalTypeSelect.SilentSetSelected(pwTypeStr)
	if scp.triggerSource != dontCare && int(scp.triggerSource) < len(scp.Settings.Channels) {
		trig := scp.Settings.Channels[scp.triggerSource].Trigger
		scp.triggerSettingMsg.IntervalType = trig.IntervalType
		scp.triggerSettingMsg.IntervalTimeLower = trig.IntervalTimeLower
		scp.triggerSettingMsg.IntervalTimeUpper = trig.IntervalTimeUpper

		// Full trigger initialization for startup
		scp.triggerSettingMsg.ThresholdDirection = trig.TriggerDirection
		scp.triggerSettingMsg.UpperHysteresis = trig.Hysteresis
		scp.triggerSettingMsg.LowerMv = trig.LowerMv
		scp.triggerSettingMsg.LowerHysteresis = trig.LowerHysteresis
		scp.triggerSettingMsg.Mv = trig.Mv
		scp.triggerSettingMsg.XOffset = scp.Settings.Time.TriggerTimeOffset
		scp.triggerSettingMsg.Source = scp.triggerSource
		scp.triggerSettingMsg.Enabled = scp.Settings.Channels[scp.triggerSource].TriggerSource
		scp.triggerSettingMsg.AutoTriggerMs = 1000

		vRange := scp.Settings.Channels[scp.triggerSource].VRange
		scp.triggerSettingMsg.HysteresisADC = uint16(scp.mvToUAdc(trig.Hysteresis, vRange))
		scp.triggerSettingMsg.TriggerADC = int16(scp.mvToAdc(trig.Mv, vRange))
		scp.triggerSettingMsg.LowerHysteresisADC = uint16(scp.mvToUAdc(trig.LowerHysteresis, vRange))
		scp.triggerSettingMsg.LowerTriggerADC = int16(scp.mvToAdc(trig.LowerMv, vRange))
	}

	unitStr := getBaseTimeUnit(scp.Settings.Time.Unit)
	multiplier := getIntervalUnitMultiplier(unitStr)

	scp.intervalTimeLowerDisp, err = disp7.NewCustomDisp7Array(5, 1, 99999, 0,
		disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window, triggerColor, disp7.ReadWrite,
		fontScale*disp7.DefaultDigitWidth, fontScale*disp7.DeafultDigitHeight,
		1, disp7.DefaultVCursorSpace, "Intrvl Low:", unitStr)
	if err != nil {
		return nil, err
	}
	scp.intervalTimeLowerDisp.OnChanged = func(v float64) {
		go scp.onIntervalTimeLowerChange(v)
	}
	scp.intervalTimeLowerDisp.SilentSetValue(int(math.Round(scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeLower / multiplier)))
	addToTest(scp.intervalTimeLowerDisp, intervalTimeLowerDispId, ftTabIndex)
	scp.intervalTimeUpperDisp, err = disp7.NewCustomDisp7Array(5, 1, 99999, 0,
		disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window, triggerColor, disp7.ReadWrite,
		fontScale*disp7.DefaultDigitWidth, fontScale*disp7.DeafultDigitHeight,
		1, disp7.DefaultVCursorSpace, "Intrvl Up :", unitStr)
	if err != nil {
		return nil, err
	}
	scp.intervalTimeUpperDisp.OnChanged = func(v float64) {
		go scp.onIntervalTimeUpperChange(v)
	}
	scp.intervalTimeUpperDisp.SilentSetValue(int(math.Round(scp.Settings.Channels[scp.triggerSource].Trigger.IntervalTimeUpper / multiplier)))
	addToTest(scp.intervalTimeUpperDisp, intervalTimeUpperDispId, ftTabIndex)
	// Single ΔT display for Greater Than / Less Than modes
	scp.intervalTimeSingleDisp, err = disp7.NewCustomDisp7Array(5, 1, 99999, 0,
		disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window, triggerColor, disp7.ReadWrite,
		fontScale*disp7.DefaultDigitWidth, fontScale*disp7.DeafultDigitHeight,
		1, disp7.DefaultVCursorSpace, "\u0394T:", unitStr)
	if err != nil {
		return nil, err
	}
	scp.intervalTimeSingleDisp.OnChanged = func(v float64) {
		go scp.onIntervalTimeSingleChange(v)
	}
	addToTest(scp.intervalTimeSingleDisp, intervalTimeSingleDispId, ftTabIndex)
	boxIntervalTypeUnit := container.New(layout.NewHBoxLayout(), scp.intervalTypeSelect)
	scp.boxIntervalTimeRange = container.New(layout.NewVBoxLayout(), scp.intervalTimeLowerDisp, scp.intervalTimeUpperDisp)
	scp.boxIntervalTimeSingle = container.New(layout.NewVBoxLayout(), scp.intervalTimeSingleDisp)
	boxIntervalTimeValues := container.New(&fixedMaxLayout{}, scp.boxIntervalTimeSingle, scp.boxIntervalTimeRange)
	scp.boxTriggerIntervalDisp = container.New(layout.NewVBoxLayout(), boxIntervalTypeUnit, boxIntervalTimeValues)
	scp.boxTriggerIntervalDisp.MinSize() // pre-measure before any hide
	if triggerTypes[scp.Settings.Trigger.Type] != control.Interval && triggerTypes[scp.Settings.Trigger.Type] != control.PulseWidth && triggerTypes[scp.Settings.Trigger.Type] != control.Dropout && triggerTypes[scp.Settings.Trigger.Type] != control.WindowDropout {
		scp.boxTriggerIntervalDisp.Hide()
	} else {
		scp.updateIntervalTimeGUI()
	}

	maxInterleave, maxCycles := scp.psControl.GetEtsLimits()

	// ETS Settings
	scp.etsInterleaveDisp, err = disp7.NewCustomDisp7Array(4, 0, int(maxInterleave), 1,
		disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window, triggerColor, disp7.ReadWrite,
		fontScale*disp7.DefaultDigitWidth, fontScale*disp7.DeafultDigitHeight,
		1, disp7.DefaultVCursorSpace, "Intlv:", "")
	if err != nil {
		return nil, err
	}
	scp.etsInterleaveDisp.OnChanged = func(v float64) {
		if v < 1 {
			v = 1
			scp.etsInterleaveDisp.SilentSetValue(1)
		}
		scp.Settings.Time.EtsInterleave = int16(v)
		scp.triggerSettingMsg.EtsInterleave = int16(v)

		minC := int(2 * v)
		maxC := int(5 * v)
		if maxC > int(maxCycles) {
			maxC = int(maxCycles)
		}
		scp.etsCyclesDisp.SetMinMax(minC, maxC)

		cycles := int(scp.Settings.Time.EtsCycles)
		if cycles < minC {
			cycles = minC
			scp.Settings.Time.EtsCycles = int16(cycles)
			scp.triggerSettingMsg.EtsCycles = int16(cycles)
			scp.etsCyclesDisp.SilentSetValue(cycles)
		} else if cycles > maxC {
			cycles = maxC
			scp.Settings.Time.EtsCycles = int16(cycles)
			scp.triggerSettingMsg.EtsCycles = int16(cycles)
			scp.etsCyclesDisp.SilentSetValue(cycles)
		}

		// Update Effective Sampling Rate Display
		if scp.etsSamplingRateDisp != nil {
			rateGSs := v * float64(scp.psControl.GetMaxSamplingRate()) / 1e9
			scp.etsSamplingRateDisp.SilentSetValue(int(math.Round(rateGSs * 10)))
		}

		triggerCopy := scp.triggerSettingMsg
		triggerCopy.Done = make(chan struct{}, 1)
		go func(t control.TriggerDescMsg) {
			if scp.psControl != nil && true {
				scp.psControl.SetTrigger(&t)
				<-t.Done
				scp.psControl.RequestRestart()
			}
		}(triggerCopy)
		scp.SaveSettings()
	}
	scp.triggerSettingMsg.EtsInterleave = scp.Settings.Time.EtsInterleave
	scp.etsInterleaveDisp.SilentSetValue(int(scp.Settings.Time.EtsInterleave))
	addToTest(scp.etsInterleaveDisp, etsInterleaveDispId, ftTabIndex)
	scp.etsCyclesDisp, err = disp7.NewCustomDisp7Array(4, 0, int(maxCycles), 1,
		disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window, triggerColor, disp7.ReadWrite,
		fontScale*disp7.DefaultDigitWidth, fontScale*disp7.DeafultDigitHeight,
		1, disp7.DefaultVCursorSpace, "Cycls:", "")
	if err != nil {
		return nil, err
	}
	scp.etsCyclesDisp.OnChanged = func(v float64) {
		scp.Settings.Time.EtsCycles = int16(v)
		scp.triggerSettingMsg.EtsCycles = int16(v)

		triggerCopy := scp.triggerSettingMsg
		triggerCopy.Done = make(chan struct{}, 1)
		go func(t control.TriggerDescMsg) {
			if scp.psControl != nil && true {
				scp.psControl.SetTrigger(&t)
				<-t.Done
				scp.psControl.RequestRestart()
			}
		}(triggerCopy)
		scp.SaveSettings()
	}
	scp.triggerSettingMsg.EtsCycles = scp.Settings.Time.EtsCycles
	scp.etsCyclesDisp.SilentSetValue(int(scp.Settings.Time.EtsCycles))
	addToTest(scp.etsCyclesDisp, etsCyclesDispId, ftTabIndex)
	scp.etsSamplingRateDisp, err = disp7.NewCustomDisp7Array(4, 1, 9999, 0,
		disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window, triggerColor, disp7.ReadOnly,
		fontScale*disp7.DefaultDigitWidth, fontScale*disp7.DeafultDigitHeight,
		1, disp7.DefaultVCursorSpace, "Eff:", " GS/s")
	if err != nil {
		return nil, err
	}
	rateGSs := float64(scp.Settings.Time.EtsInterleave) * float64(scp.psControl.GetMaxSamplingRate()) / 1e9
	scp.etsSamplingRateDisp.SilentSetValue(int(math.Round(rateGSs * 10)))

	boxMode := container.New(layout.NewHBoxLayout(), scp.triggerModeSelect, scp.triggerTypeSelect, scp.complexTriggerFocus)

	boxThresh := container.New(&tightHBoxLayout{gap: -25}, scp.triggerThresholdDisp, scp.triggerLowerThresholdDisp, scp.etsSamplingRateDisp)
	scp.boxEtsSettings = container.New(layout.NewHBoxLayout(), scp.etsInterleaveDisp, scp.etsCyclesDisp)

	// Build the stable container with ALL rows visible so that MinSize() is
	// called while every child can report its full height. The ratchet in
	// stableVBoxLayout will capture those heights before we hide any rows.
	scp.triggerDisplays = container.New(&stableVBoxLayout{}, boxMode, scp.boxEtsSettings, boxThresh, scp.boxTriggerHysteresisDisp, scp.boxTriggerIntervalDisp)

	// Temporarily show all optional rows, call MinSize to pre-populate the
	// ratchet, then hide them all. The caller (newTimeDivSettings) invokes
	// updateTriggerUIForType() which will set the correct visibility state.
	scp.boxEtsSettings.Show()
	scp.boxTriggerHysteresisDisp.Show()
	scp.boxTriggerIntervalDisp.Show()
	scp.triggerDisplays.MinSize() // seed ratchet while all rows are visible
	scp.boxEtsSettings.Hide()
	if scp.etsInterleaveDisp != nil {
		scp.etsInterleaveDisp.Hide()
	}
	if scp.etsCyclesDisp != nil {
		scp.etsCyclesDisp.Hide()
	}
	scp.etsSamplingRateDisp.Hide()
	scp.boxTriggerHysteresisDisp.Hide()
	if scp.triggerHysteresisDisp != nil {
		scp.triggerHysteresisDisp.Hide()
	}
	scp.boxTriggerIntervalDisp.Hide()
	if scp.intervalTypeSelect != nil {
		scp.intervalTypeSelect.Hide()
	}
	if scp.intervalTimeLowerDisp != nil {
		scp.intervalTimeLowerDisp.Hide()
	}
	if scp.intervalTimeUpperDisp != nil {
		scp.intervalTimeUpperDisp.Hide()
	}
	if scp.intervalTimeSingleDisp != nil {
		scp.intervalTimeSingleDisp.Hide()
	}
	return scp.triggerDisplays, nil
}

func (scp *ScpDesc) newTimeDivSettings() (box *fyne.Container, err error) {
	scp.newUnitList()
	box0 := scp.newTimeSelectionUI()
	// box1 := scp.newSamplingUI()
	triggerUI, err := scp.newTriggerSelectionUI()
	if err != nil {
		return nil, err
	}
	box = container.New(layout.NewVBoxLayout(), scp.resSelect, box0, triggerUI)
	scp.setMaxScreenTime()
	return box, nil
}

func (scp *ScpDesc) newSetTimeDivPanel(cnt *fyne.Container) (err error) {
	var timeDivPanel *fyne.Container
	timeDivPanel, err = scp.newTimeDivSettings()

	// resBox := container.New(layout.NewHBoxLayout(), layout.NewSpacer(), scp.resSelect)
	// resBox := container.New(layout.NewHBoxLayout(),  scp.resSelect)
	// timeDivPanel.Add(scp.resSelect)
	cnt.Add(timeDivPanel)
	// cnt.Add(resBox)
	// cnt.Add(layout.NewSpacer())
	return
}

func (scp *ScpDesc) getScreenTimeLimits() (minTime, maxTime float64) {
	maxTime = scp.Settings.Time.TriggerTimeOffset
	if maxTime < 0 {
		maxTime = 0
	}
	minTime = 0
	return minTime, maxTime
}
