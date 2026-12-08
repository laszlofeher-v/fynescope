package gui

import (
	"fynescope/checkcolorpick"
	"fynescope/control"
	"fynescope/disp7"
	"fynescope/genericps"
	"fynescope/selectscroll"
	"fynescope/settings"
	"image/color"
	"log/slog"
	"math"
	"sort"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

const (
	checkColorPickMinSize = 24
)

type (
	ipModeType int
)

type (
	channelViewerDesc struct {
		displayOffsetInt         int
		displayOffsetFraction    float64
		dftDisplayOffsetInt      int
		dftDisplayOffsetFraction float64
		ffDisplayOffsetFraction  float64
		label                    ftChannelLabelViewer
		dftLabel                 dftChannelLabelViewer
		tzLabel                  *ftChannelLabelViewer
		leftLabel                bool
		hasScreenPartition       bool
		enableCheckbox           *checkcolorpick.CheckColorPick
		enableChecks             []*widget.Check
		dftCheckbox              *widget.Check
		triggerCheckbox          *widget.Check
		persistenceCheckbox      *widget.Check
		invertCheckbox           *widget.Check
		dftPersistenceCheckbox   *widget.Check
		minV                     *disp7.DigitArray
		maxV                     *disp7.DigitArray
		offset                   *disp7.DigitArray
		frq                      *disp7.DigitArray
		period                   *disp7.DigitArray
		vRangeSelects            []*selectscroll.SelectScroll
		x10Checkboxes            []*widget.Check
		fvNameLabel              *canvas.Text
		dftNameLabel             *canvas.Text
		ffNameLabel              *canvas.Text
		nyquistNameLabel         *canvas.Text
		rlcNameLabel             *canvas.Text
		demoGenNameLabel         *canvas.Text
		filterWarning            *canvas.Text
		demoGenDisplays          []*disp7.DigitArray
		triggerDirectionSelect   *selectscroll.SelectScroll
		triggerConditionSelect   *selectscroll.SelectScroll
		acdcSelect               *selectscroll.SelectScroll
	}
)

const (
	rising  = "Rising"
	failing = "Falling"
	enter   = "Enter"
	exit    = "Exit"
	either  = "Either"
	ac      = "AC"
	dc      = "DC"
)

// Trigger condition selector option strings.
const (
	condDontCare = "Don't Care"
	condTrue     = "True"
	condFalse    = "False"
)

// errDisp7NewArray is the panic message for a failed disp7 array construction.
const errDisp7NewArray = "error from disp7.NewCustomDisp7Array"

var (
	channelNames                  = []string{"A", "B", "C", "D"}
	triggerDirectionOptions       = []string{rising, failing}
	triggerWindowDirectionOptions = []string{enter, exit, either}
	triggerRuntDirectionOptions   = []string{"Positive Runt", "Negative Runt"}
	triggerDirections             map[string]genericps.ThresholdDirection
	triggerDirectionNames         map[genericps.ThresholdDirection]string
	coupleTypeNames               = []string{ac, dc}
	coupleTypes                   map[string]genericps.Coupling
	vRanges                       map[string]genericps.RangeEnum
	x10vRanges                    map[string]genericps.RangeEnum
	inputRanges                   []string
	x10InputRanges                []string
	rangeEnumToString             map[genericps.RangeEnum]string
)

func init() {
	initMaps()
	sortInputRanges()
}

func initMaps() {
	if genericps.TriggerRising == 0 && genericps.TriggerFalling == 0 {
		genericps.TriggerRising = 2
		genericps.TriggerFalling = 3
	}
	coupleTypes = make(map[string]genericps.Coupling)
	coupleTypes[ac] = genericps.Ac
	coupleTypes[dc] = genericps.Dc
	triggerDirectionNames = make(map[genericps.ThresholdDirection]string)
	triggerDirectionNames[genericps.TriggerFalling] = failing
	triggerDirectionNames[genericps.TriggerRising] = rising
	triggerDirectionNames[genericps.TriggerEnter] = enter
	triggerDirectionNames[genericps.TriggerExit] = exit
	triggerDirectionNames[genericps.TriggerEnterOrExit] = either
	triggerDirectionNames[genericps.TriggerPositiveRunt] = "Positive Runt"
	triggerDirectionNames[genericps.TriggerNegativeRunt] = "Negative Runt"
	triggerDirections = make(map[string]genericps.ThresholdDirection)
	triggerDirections[failing] = genericps.TriggerFalling
	triggerDirections[rising] = genericps.TriggerRising
	triggerDirections[enter] = genericps.TriggerEnter
	triggerDirections[exit] = genericps.TriggerExit
	triggerDirections[either] = genericps.TriggerEnterOrExit
	triggerDirections["Positive Runt"] = genericps.TriggerPositiveRunt
	triggerDirections["Negative Runt"] = genericps.TriggerNegativeRunt
}
// triggerDirectionOption returns the option from opts whose direction value
// equals dir. The lookup is done by value against the given option list
// because some drivers alias direction constants (e.g. PS2000A_ENTER ==
// PS2000A_RISING and PS2000A_EXIT == PS2000A_FALLING), which makes a plain
// value -> name map ambiguous.
func triggerDirectionOption(dir genericps.ThresholdDirection, opts []string) (string, bool) {
	for _, opt := range opts {
		if d, ok := triggerDirections[opt]; ok && d == dir {
			return opt, true
		}
	}
	return "", false
}

func sortInputRanges() {
	vRanges = map[string]genericps.RangeEnum{
		"±10mV":  (genericps.Range_10mv),
		"±20mV":  genericps.Range_20mv,
		"±50mV":  genericps.Range_50mv,
		"±100mV": genericps.Range_100mv,
		"±200mV": genericps.Range_200mv,
		"±500mV": genericps.Range_500mv,
		"±1V":    genericps.Range_1v,
		"±2V":    genericps.Range_2v,
		"±5V":    genericps.Range_5v,
		"±10V":   genericps.Range_10v,
		"±20V":   genericps.Range_20v,
		"±50V":   (genericps.Range_50v),
	}
	x10vRanges = map[string]genericps.RangeEnum{
		"±100mV": genericps.Range_10mv,
		"±200mV": genericps.Range_20mv,
		"±500mV": genericps.Range_50mv,
		"±1V":    genericps.Range_100mv,
		"±2V":    genericps.Range_200mv,
		"±5V":    genericps.Range_500mv,
		"±10V":   genericps.Range_1v,
		"±20V":   genericps.Range_2v,
		"±50V":   (genericps.Range_5v),
	}
	inputRanges = sortMapString(vRanges)
	if genericps.RangeValuesMv == nil {
		genericps.RangeValuesMv = make(map[genericps.RangeEnum]float64)
	}
	genericps.RangeValuesMv[genericps.Range_10mv] = 10.0
	genericps.RangeValuesMv[genericps.Range_20mv] = 20.0
	genericps.RangeValuesMv[genericps.Range_50mv] = 50.0
	genericps.RangeValuesMv[genericps.Range_100mv] = 100.0
	genericps.RangeValuesMv[genericps.Range_200mv] = 200.0
	genericps.RangeValuesMv[genericps.Range_500mv] = 500.0
	genericps.RangeValuesMv[genericps.Range_1v] = 1000.0
	genericps.RangeValuesMv[genericps.Range_2v] = 2000.0
	genericps.RangeValuesMv[genericps.Range_5v] = 5000.0
	genericps.RangeValuesMv[genericps.Range_10v] = 10000.0
	genericps.RangeValuesMv[genericps.Range_20v] = 20000.0
	genericps.RangeValuesMv[genericps.Range_50v] = 50000.0

	rangeEnumToString = make(map[genericps.RangeEnum]string)
	for s, enum := range vRanges {
		rangeEnumToString[enum] = s
	}
	slog.Debug("sortInputRanges", "inputRanges", inputRanges)
}

func sortMapString(strInt map[string]genericps.RangeEnum) []string {
	type keyValDesc struct {
		key string
		val genericps.RangeEnum
	}
	var keyVal []keyValDesc
	for key, val := range strInt {
		keyVal = append(keyVal, keyValDesc{key, val})
	}
	sort.Slice(keyVal, func(i, j int) bool {
		return keyVal[i].val > keyVal[j].val
	})
	sorted := make([]string, len(strInt))
	for i, kv := range keyVal {
		sorted[i] = kv.key
	}
	return sorted
}

func (scp *ScpDesc) numberOfEnabledChannels() (n int, set uint64) {
	n = 0
	pos := uint64(1)
	set = 0
	for i := 0; i < int(scp.channelCount); i++ {
		channel := scp.Settings.Channels[i]
		if channel.Enabled {
			set |= pos
			n++
		}
		pos += pos
	}
	return
}

func (scp *ScpDesc) numberOfAllEnabledChannels() int {
	n, _ := scp.numberOfEnabledChannels()
	if scp.Settings != nil {
		for _, vch := range scp.Settings.VirtualChannels {
			if vch.Enabled {
				n++
			}
		}
	}
	scp.remoteChannelsMu.RLock()
	for _, rch := range scp.remoteChannels {
		if rch.Enabled {
			n++
		}
	}
	scp.remoteChannelsMu.RUnlock()
	return n
}

func (scp *ScpDesc) nthEnabledChannels(n int) (ch int) {
	ch = 0
	for i := 0; i < int(scp.channelCount); i++ {
		channel := scp.Settings.Channels[i]
		if channel.Enabled {
			if n == 0 {
				ch = i
				return
			}
			n--
		}
	}
	ch = -1
	return
}

func RemoveIndex(s []string, index int) []string {
	return append(s[:index], s[index+1:]...)
}

func (scp *ScpDesc) isDigitalFilterEnabled(chIndex genericps.ChannelId) bool {
	if int(chIndex) >= len(scp.Settings.Channels) {
		return false
	}
	f := &scp.Settings.Channels[chIndex].DigitalFilter
	return f.LowpassEnabled || f.HighpassEnabled || f.BandpassEnabled || f.BandstopEnabled
}

func (scp *ScpDesc) refreshFilterWarning(chIndex genericps.ChannelId) {
	fyne.Do(func() {
		if int(chIndex) >= len(scp.channelViewers) {
			return
		}
		cv := &scp.channelViewers[chIndex]
		filtered := scp.isDigitalFilterEnabled(chIndex)

		if cv.filterWarning != nil {
			if filtered {
				cv.filterWarning.Show()
			} else {
				cv.filterWarning.Hide()
			}
			cv.filterWarning.Refresh()
		}

		chName := channelNames[chIndex]
		textBase := "Ch " + chName + ":"
		warnText := textBase + " ⚠️"

		if cv.fvNameLabel != nil {
			if filtered {
				cv.fvNameLabel.Text = warnText
			} else {
				cv.fvNameLabel.Text = textBase
			}
			cv.fvNameLabel.Refresh()
		}
		if cv.dftNameLabel != nil {
			if filtered {
				cv.dftNameLabel.Text = warnText
			} else {
				cv.dftNameLabel.Text = textBase
			}
			cv.dftNameLabel.Refresh()
		}
		if cv.ffNameLabel != nil {
			if filtered {
				cv.ffNameLabel.Text = warnText
			} else {
				cv.ffNameLabel.Text = textBase
			}
			cv.ffNameLabel.Refresh()
		}
		if cv.nyquistNameLabel != nil {
			if filtered {
				cv.nyquistNameLabel.Text = warnText
			} else {
				cv.nyquistNameLabel.Text = textBase
			}
			cv.nyquistNameLabel.Refresh()
		}
		if cv.rlcNameLabel != nil {
			if filtered {
				cv.rlcNameLabel.Text = warnText
			} else {
				cv.rlcNameLabel.Text = textBase
			}
			cv.rlcNameLabel.Refresh()
		}
	})
}

func (scp *ScpDesc) frqPeriodDisp(chIndex genericps.ChannelId) (
	frqPeriodBox *fyne.Container) {
	var err error
	fontScale := float32(0.7) * scp.getScreenScale()
	scp.channelViewers[chIndex].frq, err = disp7.NewCustomDisp7Array(4, 2,
		maxFrqDisp, 0, disp7.UnSigned, disp7.NoTrailingZeroes,
		scp.Window, scp.Settings.Channels[chIndex].Col[scp.Settings.ChannelColorIndex],
		disp7.ReadOnly, fontScale*disp7.DefaultDigitWidth,
		fontScale*disp7.DeafultDigitHeight, 1,
		fontScale*disp7.DefaultVCursorSpace, "Frq:", " MHz")
	if err != nil {
		panic(errDisp7NewArray)
	}
	scp.channelViewers[chIndex].period, err = disp7.NewCustomDisp7Array(4, 2,
		maxPeriodDisp, 0, disp7.UnSigned, disp7.NoTrailingZeroes,
		scp.Window, scp.Settings.Channels[chIndex].Col[scp.Settings.ChannelColorIndex],
		disp7.ReadOnly, fontScale*disp7.DefaultDigitWidth,
		fontScale*disp7.DeafultDigitHeight, 1, fontScale*disp7.DefaultVCursorSpace, "  T:", " ms")
	if err != nil {
		panic(errDisp7NewArray)
	}
	scp.channelViewers[chIndex].period.SetValue(0)
	frqPeriodBox = container.New(layout.NewVBoxLayout(),
		scp.channelViewers[chIndex].frq, scp.channelViewers[chIndex].period)
	return
}

func (scp *ScpDesc) minMaxDisp(chIndex genericps.ChannelId) (
	vfBox *fyne.Container) {
	var err error
	fontScale := float32(0.7) * scp.getScreenScale()
	scp.channelViewers[chIndex].maxV, err = disp7.NewCustomDisp7Array(5, 3,
		20000, -20000, disp7.Signed, disp7.NoTrailingZeroes, scp.Window,
		scp.Settings.Channels[chIndex].Col[scp.Settings.ChannelColorIndex],
		disp7.ReadOnly, fontScale*disp7.DefaultDigitWidth,
		fontScale*disp7.DeafultDigitHeight, 1,
		fontScale*disp7.DefaultVCursorSpace, " Max:", " V ")
	if err != nil {
		panic(errDisp7NewArray)
	}
	scp.channelViewers[chIndex].minV, err = disp7.NewCustomDisp7Array(5, 3,
		20000, -20000, disp7.Signed, disp7.NoTrailingZeroes, scp.Window,
		scp.Settings.Channels[chIndex].Col[scp.Settings.ChannelColorIndex],
		disp7.ReadOnly, fontScale*disp7.DefaultDigitWidth,
		fontScale*disp7.DeafultDigitHeight, 1,
		fontScale*disp7.DefaultVCursorSpace, " Min:", " V ")
	if err != nil {
		panic(errDisp7NewArray)
	}

	scp.channelViewers[chIndex].triggerConditionSelect = selectscroll.NewSelectScroll([]string{condDontCare, condTrue, condFalse}, func(s string, e selectscroll.Exception) {
		switch s {
		case condTrue:
			scp.Settings.Channels[chIndex].Trigger.Condition = genericps.CondTrue
		case condFalse:
			scp.Settings.Channels[chIndex].Trigger.Condition = genericps.CondFalse
		default:
			scp.Settings.Channels[chIndex].Trigger.Condition = genericps.CondDontCare
		}
		if scp.Settings.Trigger.ComplexEnabled {
			scp.buildComplexTriggerMessage()
			triggerCopy := scp.triggerSettingMsg
			triggerCopy.Done = make(chan struct{}, 1)
			go func(t control.TriggerDescMsg) {
				scp.psControl.SetTrigger(&t)
				<-t.Done
			}(triggerCopy)
			scp.clearAllFtPersistentLayers()
			scp.refreshRasters()
			scp.SaveSettings()
		}
	}, condDontCare)

	switch scp.Settings.Channels[chIndex].Trigger.Condition {
	case genericps.CondTrue:
		scp.channelViewers[chIndex].triggerConditionSelect.SilentSetSelected(condTrue)
	case genericps.CondFalse:
		scp.channelViewers[chIndex].triggerConditionSelect.SilentSetSelected(condFalse)
	default:
		scp.channelViewers[chIndex].triggerConditionSelect.SilentSetSelected(condDontCare)
	}

	if !scp.Settings.Trigger.ComplexEnabled {
		scp.channelViewers[chIndex].triggerConditionSelect.Hide()
	}

	vfBox = container.New(layout.NewVBoxLayout(),
		scp.channelViewers[chIndex].maxV,
		scp.channelViewers[chIndex].minV)
	return
}

func (scp *ScpDesc) newChannel(chIndex genericps.ChannelId) *fyne.Container {
	var (
		invertTriggerIpm *fyne.Container
		invert           *widget.Check
		x10              *widget.Check
		vRange           *selectscroll.SelectScroll
		trigger          *widget.Check

		channelViewer *channelViewerDesc
		channel       *settings.ChSettings
		ranges        []string
	)
	channelViewer = &scp.channelViewers[chIndex]
	channel = &scp.Settings.Channels[chIndex]
	chId := channelNames[chIndex]
	setChannel := func() {
		/*defer*/ setFlag(scp.repartition)
		channel.ID = chIndex
		channelCopy := scp.Settings.Channels[chIndex]
		go func(c settings.ChSettings) {
			scp.psControl.SetChannel(&c)
		}(channelCopy)
		if channelViewer.enableCheckbox.Val &&
			channelViewer.triggerCheckbox.Checked {
			triggerCopy := scp.triggerSettingMsg
			triggerCopy.Done = make(chan struct{}, 1)
			go func(t control.TriggerDescMsg) {
				scp.psControl.SetTrigger(&t)
				<-t.Done
			}(triggerCopy)
		}
		scp.ffFullRefresh = true
		scp.refreshRasters()
		scp.clearAllFtPersistentLayers()
		scp.clearAllDftPersistentLayers()
		scp.SaveSettings()
	}
	cChanged := func(option string, e selectscroll.Exception) {
		switch option {
		case "AC":
			scp.Settings.Channels[chIndex].CoupleType = genericps.Ac
		case "DC":
			scp.Settings.Channels[chIndex].CoupleType = genericps.Dc
		default:
		}
		scp.ftRaster.Refresh()
		setChannel()
	}
	vChanged := func(option string, e selectscroll.Exception) {
		scp.changeChannelRange(chIndex, option)
	}
	enableChanged := func(c bool, col color.Color) {
		scp.SetChannelColors(col, chIndex)
		scp.EnableChannel(chIndex, c)
	}
	inverted := func(c bool) {
		if scp.Window != nil && scp.Window.Canvas() != nil {
			scp.Window.Canvas().Focus(invert)
		}
		scp.Settings.Channels[chIndex].Inverted = c
		scp.ffFullRefresh = true
		scp.refreshRasters()
		scp.clearAllFtPersistentLayers()
		scp.clearAllDftPersistentLayers()
		scp.SaveSettings()
	}
	x10Changed := func(c bool) {
		if scp.Window != nil && scp.Window.Canvas() != nil {
			scp.Window.Canvas().Focus(x10)
		}
		scp.changeChannelX10(chIndex, c)
	}

	triggerTypeChanged := func(option string, e selectscroll.Exception) {
		direction, ok := triggerDirections[option]
		if !ok {
			return
		}
		channel.Trigger.TriggerDirection = direction
		scp.Settings.Channels[chIndex].Trigger.TriggerDirection = direction
		if scp.Settings.Trigger.ComplexEnabled {
			scp.buildComplexTriggerMessage()
			triggerCopy := scp.triggerSettingMsg
			triggerCopy.Done = make(chan struct{}, 1)
			go func(t control.TriggerDescMsg) {
				scp.psControl.SetTrigger(&t)
				<-t.Done
			}(triggerCopy)
			scp.clearAllFtPersistentLayers()
			scp.clearAllDftPersistentLayers()
			scp.SaveSettings()
		} else if scp.triggerSource == chIndex && channelViewer.triggerCheckbox.Checked {
			scp.setTrigger(true, chIndex, channel.Trigger.Mv, direction, 1000,
				scp.Settings.Time.TriggerTimeOffset)
		}
		scp.refreshRasters()
		setChannel()
	}
	triggerSelected := func(checked bool) {
		if scp.Window != nil && scp.Window.Canvas() != nil {
			scp.Window.Canvas().Focus(trigger)
		}
		if !channel.Enabled { // TODO is it impossible?

			channel.TriggerSource = false
			scp.triggerCheck[chIndex].Checked = false
			return
		}
		scp.Settings.Channels[chIndex].TriggerSource = checked
		if checked {
			for i, v := range scp.triggerCheck {
				if i != int(chIndex) {
					v.Checked = false
					scp.Settings.Channels[i].TriggerSource = false
					v.Refresh()
				}
			}
			scp.triggerSource = chIndex
			channel.TriggerSource = true
			if scp.triggerDisplays != nil {
				if !scp.inStreamMode() {
					scp.triggerDisplays.Show()
				} else {
					scp.triggerDisplays.Hide()
				}
				col := channel.Col[scp.Settings.ChannelColorIndex]
				scp.triggerThresholdDisp.SetOncolor(col)
				scp.triggerHysteresisDisp.SetOncolor(col)
				if scp.triggerLowerThresholdDisp != nil {
					scp.triggerLowerThresholdDisp.SetOncolor(col)
				}
				if scp.triggerLowerHysteresisDisp != nil {
					scp.triggerLowerHysteresisDisp.SetOncolor(col)
				}
				if scp.intervalTimeLowerDisp != nil {
					scp.intervalTimeLowerDisp.SetOncolor(col)
				}
				if scp.intervalTimeUpperDisp != nil {
					scp.intervalTimeUpperDisp.SetOncolor(col)
				}
			}
		} else {
			scp.triggerSource = dontCare
			scp.triggerDisplays.Hide()
			channel.TriggerSource = false
		}
		if checked {
			if scp.triggerThresholdDisp.Value != int(channel.Trigger.Mv) {
				scp.triggerThresholdDisp.SilentSetValue(int(channel.Trigger.Mv))
			}
			scp.triggerThresholdDisp.Refresh()

			var currentHysteresis, currentLowerHysteresis int
			if scp.Settings.Trigger.Type == settings.TriggerTypeDropout {
				currentHysteresis = int(channel.Trigger.DropoutHysteresis)
				currentLowerHysteresis = int(channel.Trigger.DropoutHysteresis)
			} else {
				currentHysteresis = int(channel.Trigger.Hysteresis)
				currentLowerHysteresis = int(channel.Trigger.LowerHysteresis)
			}

			if scp.triggerHysteresisDisp.Value != currentHysteresis {
				scp.triggerHysteresisDisp.SilentSetValue(currentHysteresis)
			}
			scp.triggerHysteresisDisp.Refresh()

			if scp.triggerLowerThresholdDisp != nil {
				if scp.triggerLowerThresholdDisp.Value != int(channel.Trigger.LowerMv) {
					scp.triggerLowerThresholdDisp.SilentSetValue(int(channel.Trigger.LowerMv))
				}
				scp.triggerLowerThresholdDisp.Refresh()
			}

			if scp.triggerLowerHysteresisDisp != nil {
				if scp.triggerLowerHysteresisDisp.Value != currentLowerHysteresis {
					scp.triggerLowerHysteresisDisp.SilentSetValue(currentLowerHysteresis)
				}
				scp.triggerLowerHysteresisDisp.Refresh()
			}

			if scp.intervalTypeSelect != nil {
				invTypeStr := intervalTypeRevMap[channel.Trigger.IntervalType]
				if invTypeStr == "" {
					invTypeStr = IntervalTypeOutOfRange
					channel.Trigger.IntervalType = genericps.PwTypeOutOfRange
				}
				if scp.intervalTypeSelect.Selected != invTypeStr {
					scp.intervalTypeSelect.SilentSetSelected(invTypeStr)
				}
			}

			if scp.intervalTimeLowerDisp != nil {
				unit := getBaseTimeUnit(scp.Settings.Time.Unit)
				multiplier := getIntervalUnitMultiplier(unit)
				scp.intervalTimeLowerDisp.SetUnit(unit)
				scp.intervalTimeLowerDisp.SilentSetValue(int(math.Round(channel.Trigger.IntervalTimeLower / multiplier)))
				scp.intervalTimeLowerDisp.Refresh()
			}

			if scp.intervalTimeUpperDisp != nil {
				unit := getBaseTimeUnit(scp.Settings.Time.Unit)
				multiplier := getIntervalUnitMultiplier(unit)
				scp.intervalTimeUpperDisp.SetUnit(unit)
				scp.intervalTimeUpperDisp.SilentSetValue(int(math.Round(channel.Trigger.IntervalTimeUpper / multiplier)))
				scp.intervalTimeUpperDisp.Refresh()
			}

			triggerType := channel.Trigger.Type
			if triggerType == "" {
				if channel.Trigger.ThresholdMode == genericps.Window {
					triggerType = settings.TriggerTypeWindow
				} else {
					triggerType = settings.TriggerTypeSimple
				}
			}
			if scp.Settings.Trigger.Type != triggerType {
				scp.triggerTypeSelect.SetSelected(triggerType)
			}
		} else {
			scp.triggerThresholdDisp.Refresh()
			scp.triggerHysteresisDisp.Refresh()
		}

		scp.SetTriggerUpperHysteresis(channel.Trigger.Hysteresis)
		scp.setTrigger(checked, chIndex, channel.Trigger.Mv,
			channel.Trigger.TriggerDirection,
			1000, scp.Settings.Time.TriggerTimeOffset)

		scp.refreshRasters()
		setChannel()
	}
	channelOffset := func(chIndex genericps.ChannelId) (
		channelOffsetBox *fyne.Container) {
		var err error
		fontScale := float32(0.7) * scp.getScreenScale()
		scp.channelViewers[chIndex].offset, err =
			disp7.NewCustomDisp7Array(5, 3, 20000, -20000, disp7.Signed,
				disp7.NoTrailingZeroes, scp.Window,
				scp.Settings.Channels[chIndex].Col[scp.Settings.ChannelColorIndex],
				disp7.ReadWrite,
				fontScale*disp7.DefaultDigitWidth,
				fontScale*disp7.DeafultDigitHeight, 1, fontScale*disp7.DefaultVCursorSpace,
				"Offs:", " V")
		if err != nil {
			panic(err.Error() + " error from disp7.NewCustomDisp7Array")
		}
		scp.channelViewers[chIndex].offset.SetFloatValue(float64(channel.Offset),
			3)
		scp.channelViewers[chIndex].offset.OnChanged = func(v float64) {
			channel.Offset = float32(v) / 1000.0
			setChannel()
		}
		channelOffsetBox = container.New(layout.NewHBoxLayout(),
			scp.channelViewers[chIndex].offset)
		addToTest(scp.channelViewers[chIndex].offset, chOffsetId+chId, ftTabIndex)
		return
	}

	idLabel := widget.NewLabel(chId)
	channelViewer.filterWarning = canvas.NewText("⚠️", color.NRGBA{255, 0, 0, 255})
	channelViewer.filterWarning.TextStyle.Bold = true
	if scp.isDigitalFilterEnabled(chIndex) {
		channelViewer.filterWarning.Show()
	} else {
		channelViewer.filterWarning.Hide()
	}

	channelViewer.enableCheckbox = checkcolorpick.NewCheckColorPick(scp.Window,
		enableChanged, scp.Settings.Channels[chIndex].Col[scp.Settings.ChannelColorIndex],
		fyne.Size{Width: checkColorPickMinSize, Height: checkColorPickMinSize})
	addToTest(channelViewer.enableCheckbox, chEnableId+chId, ftTabIndex)
	enableCh := container.New(layout.NewHBoxLayout(),
		channelViewer.enableCheckbox, idLabel, container.NewCenter(channelViewer.filterWarning))
	invert = widget.NewCheck("Inv", inverted)
	invert.SetChecked(scp.Settings.Channels[chIndex].Inverted)
	channelViewer.invertCheckbox = invert
	addToTest(invert, invertId+chId, ftTabIndex)
	trigger = widget.NewCheck("Trig", triggerSelected)
	channelViewer.triggerCheckbox = trigger
	scp.triggerCheck = append(scp.triggerCheck, trigger)
	addToTest(trigger, triggerCheckId+chId, ftTabIndex)
	var pers *widget.Check
	persSelected := func(checked bool) {
		if pers != nil {
			if scp.Window != nil && scp.Window.Canvas() != nil {
				scp.Window.Canvas().Focus(pers)
			}
		}
		channel.Persistence = checked
		scp.Settings.Channels[chIndex].Persistence = checked
		if !checked {
			scp.clearFtPersistentLayer(chIndex)
		}
		scp.refreshRasters()
		scp.SaveSettings()
	}
	pers = widget.NewCheck("Pers", persSelected)
	pers.SetChecked(scp.Settings.Channels[chIndex].Persistence)
	channelViewer.persistenceCheckbox = pers
	addToTest(pers, persId+chId, ftTabIndex)
	rangesEnum, err := scp.psControl.ChannelRanges(chIndex)
	switch {
	case err != nil:
		slog.Error("ChannelRanges", "error", err)
	default:
		for i := range rangesEnum {
			ranges = append(ranges, inputRanges[rangesEnum[i]])
		}
	}
	offsetBox := channelOffset(chIndex)
	vRange = selectscroll.NewSelectScroll(ranges, vChanged, "+500m")
	vr := scp.Settings.Channels[chIndex].VRange
	if s, ok := rangeEnumToString[vr]; ok {
		vRange.SetSelected(s)
	}
	x10 = widget.NewCheck("X10", x10Changed)
	x10.SetChecked(scp.Settings.Channels[chIndex].X10)
	addToTest(x10, x10Id+chId, ftTabIndex)
	channelViewer.x10Checkboxes = append(channelViewer.x10Checkboxes, x10)

	channelViewer.vRangeSelects = append(channelViewer.vRangeSelects, vRange)
	addToTest(vRange, vRangeId+chId, ftTabIndex)
	acdc := selectscroll.NewSelectScroll([]string{"AC", "DC"}, cChanged, "AC")
	acdc.SetSelected(coupleTypeNames[scp.Settings.Channels[chIndex].CoupleType])
	channelViewer.acdcSelect = acdc
	addToTest(acdc, acdcId+chId, ftTabIndex)
	var activeTriggerDirectionOptions []string
	tType := scp.Settings.Trigger.Type
	if tType == settings.TriggerTypeWindow || tType == settings.TriggerTypeWindowPulseWidth || tType == settings.TriggerTypeWindowDropout {
		activeTriggerDirectionOptions = triggerWindowDirectionOptions
	} else if tType == settings.TriggerTypeRunt {
		activeTriggerDirectionOptions = triggerRuntDirectionOptions
	} else {
		activeTriggerDirectionOptions = triggerDirectionOptions
	}
	var defaultDir string
	if len(activeTriggerDirectionOptions) > 0 {
		defaultDir = activeTriggerDirectionOptions[0]
	} else {
		defaultDir = "Rising"
	}
	triggerDirection := selectscroll.NewSelectScroll(activeTriggerDirectionOptions,
		triggerTypeChanged, defaultDir)
	channelViewer.triggerDirectionSelect = triggerDirection
	addToTest(triggerDirection, triggerDirectionId, ftTabIndex)
	// Validate that the saved setting is valid for the current options
	savedName, valid := triggerDirectionOption(
		scp.Settings.Channels[chIndex].Trigger.TriggerDirection, activeTriggerDirectionOptions)
	if valid {
		triggerDirection.SetSelected(savedName)
	} else if len(activeTriggerDirectionOptions) > 0 {
		// Force update settings to valid default
		triggerDirection.SetSelected(activeTriggerDirectionOptions[0])
		scp.Settings.Channels[chIndex].Trigger.TriggerDirection = triggerDirections[activeTriggerDirectionOptions[0]]
	}
	minMaxBox := scp.minMaxDisp(chIndex)
	frqPeriodBox := scp.frqPeriodDisp(chIndex)

	invertTriggerIpm = container.New(layout.NewHBoxLayout(), invert, trigger,
		triggerDirection, scp.channelViewers[chIndex].triggerConditionSelect, pers)
	enableCouplingRange := container.New(layout.NewHBoxLayout(), enableCh, acdc,
		vRange, x10)
	voltageBox := container.New(layout.NewVBoxLayout(), offsetBox, minMaxBox)
	vfBox := container.New(layout.NewCustomPaddedHBoxLayout(-20), voltageBox, frqPeriodBox)
	setChannel()
	box := container.New(layout.NewVBoxLayout(), enableCouplingRange,
		invertTriggerIpm, vfBox)
	return box
}

func (scp *ScpDesc) SetChannelColors(col color.Color,
	chIndex genericps.ChannelId) {
	channelViewer := scp.channelViewers[chIndex]
	cfg := &scp.Settings.Channels[chIndex]
	cfg.Col[scp.Settings.ChannelColorIndex] = col.(color.NRGBA)
	if channelViewer.enableCheckbox != nil && channelViewer.enableCheckbox.Val &&
		channelViewer.triggerCheckbox != nil && channelViewer.triggerCheckbox.Checked {
		if scp.triggerThresholdDisp != nil {
			scp.triggerThresholdDisp.SetOncolor(
				cfg.Col[scp.Settings.ChannelColorIndex])
		}
		if scp.triggerHysteresisDisp != nil {
			scp.triggerHysteresisDisp.SetOncolor(
				cfg.Col[scp.Settings.ChannelColorIndex])
		}
		if scp.triggerLowerThresholdDisp != nil {
			scp.triggerLowerThresholdDisp.SetOncolor(cfg.Col[scp.Settings.ChannelColorIndex])
		}
		if scp.triggerLowerHysteresisDisp != nil {
			scp.triggerLowerHysteresisDisp.SetOncolor(cfg.Col[scp.Settings.ChannelColorIndex])
		}
		if scp.intervalTimeLowerDisp != nil {
			scp.intervalTimeLowerDisp.SetOncolor(cfg.Col[scp.Settings.ChannelColorIndex])
		}
		if scp.intervalTimeUpperDisp != nil {
			scp.intervalTimeUpperDisp.SetOncolor(cfg.Col[scp.Settings.ChannelColorIndex])
		}
	}
	if channelViewer.minV != nil {
		channelViewer.minV.SetOncolor(
			cfg.Col[scp.Settings.ChannelColorIndex])
	}
	if channelViewer.maxV != nil {
		channelViewer.maxV.SetOncolor(
			cfg.Col[scp.Settings.ChannelColorIndex])
	}
	if channelViewer.offset != nil {
		channelViewer.offset.SetOncolor(
			cfg.Col[scp.Settings.ChannelColorIndex])
	}
	if channelViewer.frq != nil {
		channelViewer.frq.SetOncolor(
			cfg.Col[scp.Settings.ChannelColorIndex])
	}
	if channelViewer.period != nil {
		channelViewer.period.SetOncolor(
			cfg.Col[scp.Settings.ChannelColorIndex])
	}
	if channelViewer.fvNameLabel != nil {
		channelViewer.fvNameLabel.Color =
			cfg.Col[scp.Settings.ChannelColorIndex]
		channelViewer.fvNameLabel.Refresh()
	}
	if channelViewer.dftNameLabel != nil {
		channelViewer.dftNameLabel.Color =
			cfg.Col[scp.Settings.ChannelColorIndex]
		channelViewer.dftNameLabel.Refresh()
	}
	if channelViewer.ffNameLabel != nil {
		channelViewer.ffNameLabel.Color =
			cfg.Col[scp.Settings.ChannelColorIndex]
		channelViewer.ffNameLabel.Refresh()
	}
	if channelViewer.nyquistNameLabel != nil {
		channelViewer.nyquistNameLabel.Color =
			cfg.Col[scp.Settings.ChannelColorIndex]
		channelViewer.nyquistNameLabel.Refresh()
	}
	if channelViewer.rlcNameLabel != nil {
		channelViewer.rlcNameLabel.Color =
			cfg.Col[scp.Settings.ChannelColorIndex]
		channelViewer.rlcNameLabel.Refresh()
	}
	if channelViewer.demoGenNameLabel != nil {
		channelViewer.demoGenNameLabel.Color =
			cfg.Col[scp.Settings.ChannelColorIndex]
		channelViewer.demoGenNameLabel.Refresh()
	}
	for _, d := range channelViewer.demoGenDisplays {
		if d != nil {
			d.SetOncolor(cfg.Col[scp.Settings.ChannelColorIndex])
		}
	}
	if scp.Settings != nil && int(chIndex) == scp.Settings.Ff.ReferenceChannel {
		scp.updateFreqSweepDispColors()
	}
	scp.SaveSettings()
}

func (scp *ScpDesc) changeChannelRange(chIndex genericps.ChannelId, option string) {
	channelViewer := &scp.channelViewers[chIndex]
	channel := &scp.Settings.Channels[chIndex]

	channelViewer.label.enableRefresh()
	channelViewer.dftLabel.enableRefresh()
	scp.Settings.Channels[chIndex].VRange = vRanges[option]
	if scp.Settings.Channels[chIndex].VRange < 0 {
		panic("<0")
	}
	// Synchronize all range selectors for this channel
	for _, vSel := range channelViewer.vRangeSelects {
		if vSel.Selected != option {
			vSel.SilentSetSelected(option)
		}
	}

	if chIndex == scp.triggerSource &&
		scp.triggerCheck[chIndex].Checked {
		slog.Debug("vRange -> trigger")
		scp.setTrigger(true, chIndex, channel.Trigger.Mv,
			channel.Trigger.TriggerDirection, 1000, scp.Settings.Time.TriggerTimeOffset)
	}
	if scp.psControl != nil {
		max, min, err := scp.psControl.GetAnalogueOffset(int(
			scp.Settings.Channels[chIndex].VRange),
			scp.Settings.Channels[chIndex].CoupleType)
		if int(chIndex) < len(scp.channelViewers) && scp.channelViewers[chIndex].offset != nil {
			scp.channelViewers[chIndex].offset.SetMinMax(int(min*1000),
				int(max*1000))
		}
		slog.Debug("AnalogueOffset", "max", max, "min", min, "err", err)
	}
	scp.ffFullRefresh = true
	scp.refreshRasters()
	scp.clearAllFtPersistentLayers()
	scp.clearAllDftPersistentLayers()

	// Update the device
	channelCopy := scp.Settings.Channels[chIndex]
	if scp.psControl != nil && true {
		go func(c settings.ChSettings) {
			scp.psControl.SetChannel(&c)
		}(channelCopy)
	}
	if channelViewer.enableCheckbox != nil && channelViewer.enableCheckbox.Val &&
		channelViewer.triggerCheckbox != nil && channelViewer.triggerCheckbox.Checked {
		if scp.psControl != nil && true {
			triggerCopy := scp.triggerSettingMsg
			triggerCopy.Done = make(chan struct{}, 1)
			go func(t control.TriggerDescMsg) {
				scp.psControl.SetTrigger(&t)
				<-t.Done
			}(triggerCopy)
		}
	}
	scp.SaveSettings()
}

func (scp *ScpDesc) changeChannelX10(chIndex genericps.ChannelId, c bool) {
	channelViewer := &scp.channelViewers[chIndex]
	channel := &scp.Settings.Channels[chIndex]

	if scp.Settings.Channels[chIndex].X10 != c {
		scp.Settings.Channels[chIndex].X10 = c
		scp.ffFullRefresh = true
		scp.refreshRasters()
		scp.clearAllFtPersistentLayers()
	}
	scp.clearAllDftPersistentLayers()

	var ranges []string
	if scp.psControl != nil {
		rangesEnum, _ := scp.psControl.ChannelRanges(chIndex)
		for _, r := range rangesEnum {
			if int(r) < len(inputRanges) {
				ranges = append(ranges, inputRanges[r])
			}
		}
	}

	indexChanged := false
	var newOption string

	// Update all vRange selects
	for _, vRange := range channelViewer.vRangeSelects {
		p := vRange.SelectedIndex()
		if c {
			end := len(ranges) - 3
			if end < 1 {
				end = len(ranges)
			}
			if end < 0 {
				end = 0
			}
			vRange.SetOptions(ranges[:end])
			if p >= end {
				p = end - 1
				indexChanged = true
			}
			if p < 0 {
				p = 0
			}
			if len(ranges[:end]) > 0 {
				vRange.SetSelectedIndex(p)
			} else {
				vRange.ClearSelected()
			}
			canvas.Refresh(vRange)
		} else {
			vRange.SetOptions(ranges)
			vRange.SetSelectedIndex(p)
			canvas.Refresh(vRange)
		}
		if p >= 0 && p < len(vRange.Options) {
			newOption = vRange.Options[p]
		}
	}

	// Synchronize all X10 checkboxes
	for _, x10Check := range channelViewer.x10Checkboxes {
		if x10Check.Checked != c {
			x10Check.Checked = c
			x10Check.Refresh()
		}
	}

	if indexChanged && newOption != "" {
		scp.changeChannelRange(chIndex, newOption)
	} else {
		// Just send channel update since X10 state changed
		channel.ID = chIndex
		channelCopy := scp.Settings.Channels[chIndex]
		if scp.psControl != nil && true {
			go func(c settings.ChSettings) {
				scp.psControl.SetChannel(&c)
			}(channelCopy)
		}
		if channelViewer.enableCheckbox != nil && channelViewer.enableCheckbox.Val &&
			channelViewer.triggerCheckbox != nil && channelViewer.triggerCheckbox.Checked {
			if scp.psControl != nil && true {
				triggerCopy := scp.triggerSettingMsg
				triggerCopy.Done = make(chan struct{}, 1)
				go func(t control.TriggerDescMsg) {
					scp.psControl.SetTrigger(&t)
					<-t.Done
				}(triggerCopy)
			}
		}
		scp.ffFullRefresh = true
		scp.refreshRasters()
		scp.SaveSettings()
	}
}

func (scp *ScpDesc) EnableChannel(chIndex genericps.ChannelId, c bool) {
	setFlag(scp.repartition)
	channel := &scp.Settings.Channels[chIndex]
	channelViewer := &scp.channelViewers[chIndex]

	if !c {
		if int(chIndex) < len(scp.triggerCheck) && scp.triggerCheck[chIndex] != nil && scp.triggerCheck[chIndex].Checked {
			scp.triggerCheck[chIndex].Checked = false
			scp.triggerCheck[chIndex].Refresh()
			channel.TriggerSource = false
			scp.triggerSource = dontCare
			if scp.triggerDisplays != nil {
				scp.triggerDisplays.Hide()
			}
			scp.setTrigger(c, chIndex, 0, channel.Trigger.TriggerDirection,
				1000, scp.Settings.Time.TriggerTimeOffset)
		}
	}
	col := channel.Col[scp.Settings.ChannelColorIndex]
	scp.SetChannelColors(col, chIndex)
	channelViewer.label.channelIndex = int(chIndex)
	channel.Enabled = c

	// Synchronize checkboxes
	if channelViewer.enableCheckbox != nil && channelViewer.enableCheckbox.Val != c {
		channelViewer.enableCheckbox.Val = c
		canvas.Refresh(channelViewer.enableCheckbox)
	}
	if channelViewer.dftCheckbox != nil && channelViewer.dftCheckbox.Checked != c {
		channelViewer.dftCheckbox.Checked = c
		channelViewer.dftCheckbox.Refresh()
	}
	for _, chk := range channelViewer.enableChecks {
		if chk != nil && chk.Checked != c {
			chk.Checked = c
			chk.Refresh()
		}
	}

	scp.ffFullRefresh = true
	scp.refreshRasters()

	// Update device
	channel.ID = chIndex
	channelCopy := *channel
	if scp.psControl != nil && true {
		go func(c settings.ChSettings) {
			scp.psControl.SetChannel(&c)
		}(channelCopy)
	}
	if channel.Enabled && channel.TriggerSource {
		if scp.psControl != nil && true {
			triggerCopy := scp.triggerSettingMsg
			triggerCopy.Done = make(chan struct{}, 1)
			go func(t control.TriggerDescMsg) {
				scp.psControl.SetTrigger(&t)
				<-t.Done
			}(triggerCopy)
		}
	}
}

func (scp *ScpDesc) newChannelPanels(container *fyne.Container) {
	initMaps()
	sortInputRanges()
	slog.Debug("newChannelPanels")
	scp.psControl.NewChannels(int(scp.channelCount))
	for i := range scp.channelViewers {
		container.Add(scp.newChannel(genericps.ChannelId(i)))
	}
}
