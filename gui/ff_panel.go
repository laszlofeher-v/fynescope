package gui

import (
	"fynescope/control/scpi"
	"fynescope/disp7"
	"fynescope/genericps"
	"fynescope/selectscroll"
	"fynescope/settings"
	"log/slog"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type freqSweepControls struct {
	minFreq     *disp7.DigitArray
	maxFreq     *disp7.DigitArray
	currentFreq *disp7.DigitArray
	stepFreq    *disp7.DigitArray
	deltaT      *disp7.DigitArray
	cycles      *disp7.DigitArray
	logX        *widget.Check
	useExtGen   *widget.Check
	genOn       *widget.Check
	amp         *disp7.DigitArray
	offset      *disp7.DigitArray
	genPanel    *fyne.Container
}

func (scp *ScpDesc) normalizeFfSettings() float64 {
	if scp.Settings.Ff.ReferenceChannel < 0 || scp.Settings.Ff.ReferenceChannel >= int(scp.channelCount) {
		scp.Settings.Ff.ReferenceChannel = 0
	}

	maxPossibleFreq := 100000000.0 // 100 MHz upper limit covers external generators too
	if scp.Settings.Ff.MinFreq < genericps.MinFrequency {
		scp.Settings.Ff.MinFreq = genericps.MinFrequency
	}
	if scp.Settings.Ff.MaxFreq > maxPossibleFreq {
		scp.Settings.Ff.MaxFreq = maxPossibleFreq
	}
	if scp.Settings.Ff.MinFreq > scp.Settings.Ff.MaxFreq {
		scp.Settings.Ff.MinFreq = scp.Settings.Ff.MaxFreq
	}
	if scp.Settings.Ff.DeltaT < 0.001 {
		scp.Settings.Ff.DeltaT = 1.0
	}
	const maxGenAmp = 2000000 // 2V amplitude
	if scp.Settings.Ff.Amplitude <= 0 {
		scp.Settings.Ff.Amplitude = maxGenAmp
	} else if scp.Settings.Ff.Amplitude > maxGenAmp {
		scp.Settings.Ff.Amplitude = maxGenAmp
	}
	if scp.Settings.Ff.PtsScreen < 5 {
		scp.Settings.Ff.PtsScreen = 5
	} else if scp.Settings.Ff.PtsScreen > 2000 {
		scp.Settings.Ff.PtsScreen = 2000
	}
	if scp.Settings.Ff.TargetCycles < 20 {
		scp.Settings.Ff.TargetCycles = 20
	} else if scp.Settings.Ff.TargetCycles > 100 {
		scp.Settings.Ff.TargetCycles = 100
	}
	return maxPossibleFreq
}

func (scp *ScpDesc) applyActiveFfGenerator(on bool) {
	if scp.psControl != nil && scp.psControl.IsDemo() {
		scp.applyFfDemoGenSettings(on)
	} else {
		scp.applyFfGenSettings(on)
	}
}

func (scp *ScpDesc) syncGenStartStopAndStep() {
	scp.Settings.FfGen.StartFrequency = scp.Settings.Ff.MinFreq
	scp.Settings.FfGen.StopFrequency = scp.Settings.Ff.MaxFreq
	scp.Settings.FfGen.Frequency = scp.Settings.Ff.MinFreq
	scp.Settings.FfGen.Dwelltime = scp.Settings.Ff.DeltaT
	scp.SaveSettings()

	scp.restartActiveFfGenerator()
}

func setCheckSilent(chk *widget.Check, checked bool) {
	if chk == nil || chk.Checked == checked {
		return
	}
	chk.Checked = checked
	chk.Refresh()
}

// syncFreqSweepWidgets keeps shared sweep controls in sync between the f(f) Bode
// panel and the Nyquist panel without re-triggering change callbacks.
func (scp *ScpDesc) syncFreqSweepWidgets() {
	if scp.Settings == nil {
		return
	}
	syncGroup := func(minD, maxD, stepD, dtD, ampD, offD *disp7.DigitArray, onChk, logChk, extChk *widget.Check, refs []*widget.Check) {
		if minD != nil {
			minD.SilentSetFloatValue(scp.Settings.Ff.MinFreq, 2)
		}
		if maxD != nil {
			maxD.SilentSetFloatValue(scp.Settings.Ff.MaxFreq, 2)
		}
		if stepD != nil {
			stepD.SilentSetValue(int(scp.Settings.Ff.PtsScreen))
		}
		if dtD != nil {
			dtD.SilentSetFloatValue(scp.Settings.Ff.DeltaT, 3)
		}
		if ampD != nil {
			ampD.SilentSetValue(int(scp.Settings.FfGen.Amplitude))
			ampD.Refresh()
		}
		if offD != nil {
			offD.SilentSetValue(int(scp.Settings.FfGen.OffsetVoltage))
		}
		setCheckSilent(onChk, scp.Settings.FfGen.On)
		setCheckSilent(logChk, scp.Settings.Ff.XAxisLog)
		setCheckSilent(extChk, scp.Settings.Ff.UseExternalGen)
		for idx, rc := range refs {
			setCheckSilent(rc, idx == scp.Settings.Ff.ReferenceChannel)
		}
	}

	syncGroup(scp.ffMinFreqDisp, scp.ffMaxFreqDisp, scp.ffStepFreqDisp, scp.ffDeltaTDisp,
		scp.ffAmpDisp, scp.ffOffsetDisp, scp.ffGenOnCheck, scp.ffLogXCheck, scp.useExtGenCheck, scp.ffRefChecks)
	syncGroup(scp.nyquistMinFreqDisp, scp.nyquistMaxFreqDisp, scp.nyquistStepFreqDisp, scp.nyquistDeltaTDisp,
		scp.nyquistAmpDisp, scp.nyquistOffsetDisp, scp.nyquistGenOnCheck, scp.nyquistLogXCheck, scp.nyquistUseExtGenCheck, scp.nyquistRefChecks)
}

func (scp *ScpDesc) updateFreqSweepDispColors() {
	if scp.Settings == nil || int(scp.channelCount) == 0 {
		return
	}
	idx := scp.Settings.Ff.ReferenceChannel
	if idx < 0 || idx >= int(scp.channelCount) {
		idx = 0
	}
	refCol := scp.Settings.Channels[idx].Col[scp.Settings.ChannelColorIndex]
	for _, d := range []*disp7.DigitArray{
		scp.ffMinFreqDisp, scp.ffMaxFreqDisp, scp.ffCurrentFreqDisp,
		scp.ffStepFreqDisp, scp.ffDeltaTDisp, scp.ffCyclesDisp,
		scp.ffAmpDisp, scp.ffOffsetDisp,
		scp.nyquistMinFreqDisp, scp.nyquistMaxFreqDisp, scp.nyquistCurrentFreqDisp,
		scp.nyquistStepFreqDisp, scp.nyquistDeltaTDisp, scp.nyquistCyclesDisp,
		scp.nyquistAmpDisp, scp.nyquistOffsetDisp,
	} {
		if d != nil {
			d.SetOncolor(refCol)
		}
	}
}

func (scp *ScpDesc) selectReferenceChannel(idx int) {
	scp.Settings.Ff.ReferenceChannel = idx
	scp.syncFreqSweepWidgets()
	scp.updateFreqSweepDispColors()

	scp.ffFullRefresh = true
	scp.nyquistFullRefresh = true
	scp.refreshRasters()
}

func (scp *ScpDesc) buildFreqSweepChannelList(
	includePhase bool,
	tabIndex int,
	enableID, phaseID, refID, vRangeID, x10ID string,
	storeLabel func(genericps.ChannelId, *canvas.Text),
) (*fyne.Container, []*widget.Check) {
	vbox := container.New(layout.NewVBoxLayout())
	var refChecks []*widget.Check

	for i := 0; i < int(scp.channelCount); i++ {
		chIndex := genericps.ChannelId(i)
		chName := channelNames[i]

		text := "Ch " + chName + ":"
		if scp.isDigitalFilterEnabled(chIndex) {
			text += " ⚠️"
		}
		label := canvas.NewText(text, scp.Settings.Channels[chIndex].Col[scp.Settings.ChannelColorIndex])
		label.TextStyle = fyne.TextStyle{Bold: true}
		label.TextSize = theme.TextSize()
		if storeLabel != nil {
			storeLabel(chIndex, label)
		}

		enabledCheck := widget.NewCheck("Enabled", func(b bool) {
			scp.EnableChannel(chIndex, b)
		})
		enabledCheck.SetChecked(scp.Settings.Channels[chIndex].Enabled)
		scp.channelViewers[chIndex].enableChecks = append(scp.channelViewers[chIndex].enableChecks, enabledCheck)

		refCheck := widget.NewCheck("Ref", nil)
		refChecks = append(refChecks, refCheck)

		var row1Items []fyne.CanvasObject
		row1Items = append(row1Items, label, enabledCheck)
		var phaseCheck *widget.Check
		if includePhase {
			phaseCheck = widget.NewCheck("Phase", func(b bool) {
				scp.Settings.Channels[chIndex].FfPhaseEnabled = b
				scp.ffFullRefresh = true
				scp.refreshRasters()
			})
			phaseCheck.SetChecked(scp.Settings.Channels[chIndex].FfPhaseEnabled)
			row1Items = append(row1Items, phaseCheck)
		}
		row1Items = append(row1Items, refCheck)

		rangesEnum, _ := scp.psControl.ChannelRanges(chIndex)
		var ranges []string
		for _, r := range rangesEnum {
			ranges = append(ranges, inputRanges[r])
		}
		vRange := selectscroll.NewSelectScroll(ranges, func(opt string, ex selectscroll.Exception) {
			scp.changeChannelRange(chIndex, opt)
		}, "+500m")
		scp.channelViewers[chIndex].vRangeSelects = append(scp.channelViewers[chIndex].vRangeSelects, vRange)
		vr := scp.Settings.Channels[chIndex].VRange
		if s, ok := rangeEnumToString[vr]; ok {
			vRange.SetSelected(s)
		}

		x10Check := widget.NewCheck("X10", func(c bool) {
			scp.changeChannelX10(chIndex, c)
		})
		x10Check.SetChecked(scp.Settings.Channels[chIndex].X10)
		scp.channelViewers[chIndex].x10Checkboxes = append(scp.channelViewers[chIndex].x10Checkboxes, x10Check)

		row1 := container.New(layout.NewHBoxLayout(), row1Items...)
		row2 := container.New(layout.NewHBoxLayout(), widget.NewLabel("Range:"), vRange, x10Check)

		chBox := container.New(layout.NewVBoxLayout(), row1, row2)
		if i > 0 {
			vbox.Add(layout.NewSpacer())
		}
		vbox.Add(chBox)

		addToTest(enabledCheck, enableID+chName, tabIndex)
		if phaseCheck != nil && phaseID != "" {
			addToTest(phaseCheck, phaseID+chName, tabIndex)
		}
		addToTest(refCheck, refID+chName, tabIndex)
		addToTest(vRange, vRangeID+chName, tabIndex)
		addToTest(x10Check, x10ID+chName, tabIndex)
	}

	for i := range refChecks {
		idx := i
		refChecks[idx].OnChanged = func(b bool) {
			if b {
				scp.selectReferenceChannel(idx)
			} else if scp.Settings.Ff.ReferenceChannel == idx {
				// Keep exactly one reference channel active.
				setCheckSilent(refChecks[idx], true)
			}
		}
		if scp.Settings.Ff.ReferenceChannel == i {
			setCheckSilent(refChecks[i], true)
		}
	}

	return vbox, refChecks
}

func (scp *ScpDesc) buildFreqSweepGenBox(isDemo bool) (box *fyne.Container, onCheck *widget.Check, ampDisp, offsetDisp *disp7.DigitArray, err error) {
	checked := func(c bool) {
		scp.Settings.FfGen.On = c
		if isDemo {
			scp.applyFfDemoGenSettings(c)
		} else {
			scp.applyFfGenSettings(c)
		}
		scp.syncFreqSweepWidgets()
		scp.SaveSettings()
	}
	onCheck = widget.NewCheck("On", checked)
	onCheck.Checked = scp.Settings.FfGen.On

	size := float32(0.8)
	colIdx := scp.Settings.Ff.ReferenceChannel
	if colIdx < 0 || colIdx >= int(scp.channelCount) {
		colIdx = 0
	}
	dispCol := scp.Settings.Channels[colIdx].Col[scp.Settings.ChannelColorIndex]
	const maxV = 2000000

	ampLabel := "Amp  :"
	if isDemo {
		ampLabel = "Amplitude:"
	}
	ampDisp, err = disp7.NewCustomDisp7Array(7, 6, maxV, 0,
		disp7.SignedHidden, disp7.NoTrailingZeroes, scp.Window,
		dispCol,
		disp7.ReadWrite, size*disp7.DefaultDigitWidth,
		disp7.DeafultDigitHeight, 1,
		disp7.DefaultVCursorSpace, ampLabel, " V")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	ampDisp.SetValue(int(scp.Settings.FfGen.Amplitude))
	ampDisp.OnChanged = func(v float64) {
		scp.Settings.FfGen.Amplitude = uint32(v)
		scp.Settings.Ff.Amplitude = scp.Settings.FfGen.Amplitude
		scp.syncFreqSweepWidgets()
		go scp.SaveSettings()
		if scp.ExtGenEnabled && scp.Settings.Ff.UseExternalGen && scp.extGen.Connected() {
			scp.extGen.SetAmplitude(scpi.Ch1, float64(scp.Settings.FfGen.Amplitude)/1000000.0)
		} else if isDemo {
			scp.applyFfDemoGenSettings(onCheck.Checked)
		} else if scp.running {
			scp.applyFfGenSettings(onCheck.Checked)
		}
	}

	offsetDisp, err = disp7.NewCustomDisp7Array(7, 6,
		maxV, -maxV,
		disp7.Signed, disp7.NoTrailingZeroes, scp.Window,
		dispCol,
		disp7.ReadWrite, size*disp7.DefaultDigitWidth,
		disp7.DeafultDigitHeight, 1,
		disp7.DefaultVCursorSpace, "Offset   :", " V")
	if err != nil {
		return nil, nil, nil, nil, err
	}
	offsetDisp.SetValue(int(scp.Settings.FfGen.OffsetVoltage))
	offsetDisp.OnChanged = func(v float64) {
		scp.Settings.FfGen.OffsetVoltage = int32(v)
		scp.syncFreqSweepWidgets()
		go scp.SaveSettings()
		if scp.ExtGenEnabled && scp.Settings.Ff.UseExternalGen && scp.extGen.Connected() {
			scp.extGen.SetOffset(scpi.Ch1, float64(scp.Settings.FfGen.OffsetVoltage)/1000000.0)
		} else if isDemo {
			scp.applyFfDemoGenSettings(onCheck.Checked)
		} else if scp.running {
			scp.applyFfGenSettings(onCheck.Checked)
		}
	}

	var thirdLabel *widget.Label
	if isDemo {
		thirdLabel = widget.NewLabel("Channel: Ch A")
	} else {
		thirdLabel = widget.NewLabel("Sweep: Up")
	}
	top := container.NewHBox(onCheck, widget.NewLabel("Wave: Sine"), thirdLabel)
	box = container.NewVBox(top, ampDisp, offsetDisp)
	return box, onCheck, ampDisp, offsetDisp, nil
}

func (scp *ScpDesc) buildFreqSweepControls(maxPossibleFreq float64, logLabel string) freqSweepControls {
	var ctrl freqSweepControls

	numOfFractionDigits := 2
	numOfDigits := numOfFractionDigits
	f := int(math.Round(maxPossibleFreq))
	for f > 0 {
		f /= 10
		numOfDigits++
	}
	size := float32(0.8)
	refCol := scp.Settings.Channels[scp.Settings.Ff.ReferenceChannel].Col[scp.Settings.ChannelColorIndex]

	ctrl.minFreq, _ = disp7.NewCustomDisp7Array(numOfDigits, numOfFractionDigits,
		int(maxPossibleFreq)*pow10tab[numOfFractionDigits],
		int(genericps.MinFrequency)*pow10tab[numOfFractionDigits],
		disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window,
		refCol,
		disp7.ReadWrite, size*disp7.DefaultDigitWidth,
		disp7.DeafultDigitHeight, 1,
		disp7.DefaultVCursorSpace, "Start:", " Hz")

	ctrl.maxFreq, _ = disp7.NewCustomDisp7Array(numOfDigits, numOfFractionDigits,
		int(maxPossibleFreq)*100, int(genericps.MinFrequency)*pow10tab[numOfFractionDigits],
		disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window,
		refCol,
		disp7.ReadWrite, size*disp7.DefaultDigitWidth,
		disp7.DeafultDigitHeight, 1,
		disp7.DefaultVCursorSpace, "Stop :", " Hz")

	ctrl.minFreq.SetFloatValue(scp.Settings.Ff.MinFreq, 2)
	ctrl.maxFreq.SetFloatValue(scp.Settings.Ff.MaxFreq, 2)

	ctrl.currentFreq, _ = disp7.NewCustomDisp7Array(numOfDigits, numOfFractionDigits,
		int(maxPossibleFreq)*pow10tab[numOfFractionDigits],
		int(genericps.MinFrequency)*pow10tab[numOfFractionDigits],
		disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window,
		refCol,
		disp7.ReadOnly, size*disp7.DefaultDigitWidth,
		disp7.DeafultDigitHeight, 1,
		disp7.DefaultVCursorSpace, "Freq :", " Hz")
	curF := scp.measuredFfFreq
	if curF < 0 {
		curF = 0
	}
	ctrl.currentFreq.SilentSetFloatValue(curF, 2)

	ctrl.stepFreq, _ = disp7.NewCustomDisp7Array(4, 0,
		2000,
		5,
		disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window,
		refCol,
		disp7.ReadWrite, size*disp7.DefaultDigitWidth,
		disp7.DeafultDigitHeight, 1,
		disp7.DefaultVCursorSpace, "Pts/screen:", "")
	ctrl.stepFreq.OnChanged = func(v float64) {
		scp.Settings.Ff.PtsScreen = v
		scp.syncFreqSweepWidgets()
		go scp.SaveSettings()
	}
	ctrl.stepFreq.SetValue(int(scp.Settings.Ff.PtsScreen))

	ctrl.deltaT, _ = disp7.NewCustomDisp7Array(5, 3,
		10000, 0,
		disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window,
		refCol,
		disp7.ReadWrite, size*disp7.DefaultDigitWidth,
		disp7.DeafultDigitHeight, 1,
		disp7.DefaultVCursorSpace, "ΔT:", " s")
	ctrl.deltaT.SetFloatValue(scp.Settings.Ff.DeltaT, 3)

	ctrl.deltaT.OnChanged = func(v float64) {
		scp.Settings.Ff.DeltaT = v / 1000.0
		scp.ffFullRefresh = true
		scp.nyquistFullRefresh = true
		scp.syncFreqSweepWidgets()
		scp.refreshRasters()
		scp.syncGenStartStopAndStep()
	}

	ctrl.minFreq.OnChanged = func(v float64) {
		scp.Settings.Ff.MinFreq = v / 100.0
		if scp.Settings.Ff.MinFreq > scp.Settings.Ff.MaxFreq {
			scp.Settings.Ff.MaxFreq = scp.Settings.Ff.MinFreq
		}
		scp.ffFullRefresh = true
		scp.nyquistFullRefresh = true
		scp.syncFreqSweepWidgets()
		scp.refreshRasters()
		scp.syncGenStartStopAndStep()
	}

	ctrl.maxFreq.OnChanged = func(v float64) {
		scp.Settings.Ff.MaxFreq = v / 100.0
		if scp.Settings.Ff.MaxFreq < scp.Settings.Ff.MinFreq {
			scp.Settings.Ff.MinFreq = scp.Settings.Ff.MaxFreq
		}
		scp.ffFullRefresh = true
		scp.nyquistFullRefresh = true
		scp.syncFreqSweepWidgets()
		scp.refreshRasters()
		scp.syncGenStartStopAndStep()
	}

	ctrl.cycles, _ = disp7.NewCustomDisp7Array(3, 0,
		100,
		20,
		disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window,
		refCol,
		disp7.ReadWrite, size*disp7.DefaultDigitWidth,
		disp7.DeafultDigitHeight, 1,
		disp7.DefaultVCursorSpace, "Cycles:", "")
	ctrl.cycles.OnChanged = func(v float64) {
		scp.Settings.Ff.TargetCycles = v
		go scp.SaveSettings()
	}
	ctrl.cycles.SetValue(int(scp.Settings.Ff.TargetCycles))

	ctrl.logX = widget.NewCheck(logLabel, func(b bool) {
		scp.Settings.Ff.XAxisLog = b
		scp.ffFullRefresh = true
		scp.nyquistFullRefresh = true
		scp.syncFreqSweepWidgets()
		scp.refreshRasters()
		scp.SaveSettings()
	})
	ctrl.logX.Checked = scp.Settings.Ff.XAxisLog

	isDemo := scp.runningMode == genericps.DemoMode
	var genErr error
	ctrl.genPanel, ctrl.genOn, ctrl.amp, ctrl.offset, genErr = scp.buildFreqSweepGenBox(isDemo)
	if genErr != nil {
		slog.Error("Failed to create generator panel", "err", genErr)
	}

	ctrl.useExtGen = widget.NewCheck("Use external generator", func(checked bool) {
		scp.Settings.Ff.UseExternalGen = checked
		scp.updateFfWidgetLimits()
		scp.syncFreqSweepWidgets()
		scp.SaveSettings()
		scp.applyActiveFfGenerator(scp.Settings.FfGen.On)
	})
	ctrl.useExtGen.SetChecked(scp.Settings.Ff.UseExternalGen)
	if !scp.ExtGenEnabled || !scp.extGen.Connected() {
		ctrl.useExtGen.Hide()
	}

	return ctrl
}

// newFfPanel initializes the graphical control panel container for the F(f) tab.
// It constructs channel checkboxes (Enabled, Phase, Reference), voltage range dropdowns,
// digit displays (Start/Stop frequency, Step, Delta T), and binds state updates
// to sweep calculations and generator registers.
func (scp *ScpDesc) newFfPanel(panel *fyne.Container) {
	maxPossibleFreq := scp.normalizeFfSettings()
	slog.Debug("newFfPanel", "maxPossibleFreq", maxPossibleFreq)

	chVBox, refChecks := scp.buildFreqSweepChannelList(
		true, ffTabIndex,
		ffEnableId, ffPhaseCheckId, ffRefCheckId, ffVRangeId, ffX10Id,
		func(ch genericps.ChannelId, lbl *canvas.Text) {
			scp.channelViewers[ch].ffNameLabel = lbl
		},
	)
	scp.ffRefChecks = refChecks
	panel.Add(chVBox)

	ctrl := scp.buildFreqSweepControls(maxPossibleFreq, "Log X")
	scp.ffMinFreqDisp = ctrl.minFreq
	scp.ffMaxFreqDisp = ctrl.maxFreq
	scp.ffCurrentFreqDisp = ctrl.currentFreq
	scp.ffStepFreqDisp = ctrl.stepFreq
	scp.ffDeltaTDisp = ctrl.deltaT
	scp.ffCyclesDisp = ctrl.cycles
	scp.ffLogXCheck = ctrl.logX
	scp.ffGenOnCheck = ctrl.genOn
	scp.ffAmpDisp = ctrl.amp
	scp.ffOffsetDisp = ctrl.offset
	scp.useExtGenCheck = ctrl.useExtGen

	arbDbRefDisp, _ := disp7.NewCustomDisp7Array(5, 3, 20000, 1, disp7.UnSigned, disp7.NoTrailingZeroes, scp.Window,
		scp.theme.Color(ColorNameGeneratorDisp, 0), disp7.ReadWrite, disp7.DefaultDigitWidth, disp7.DeafultDigitHeight,
		disp7.DefaultSkew, disp7.DefaultVCursorSpace, "0dB Ref: ", " V")
	arbDbRefDisp.SetFloatValue(scp.Settings.Ff.ArbitraryDbRefV, 3)
	arbDbRefDisp.OnChanged = func(val float64) {
		scp.Settings.Ff.ArbitraryDbRefV = val / math.Pow(10, float64(arbDbRefDisp.DpPos()))
		scp.ffFullRefresh = true
		scp.refreshRasters()
		scp.SaveSettings()
	}

	arbDbRefContainer := container.NewVBox(arbDbRefDisp)
	if scp.Settings.Dft.DisplayUnit != settings.UnitArbitraryDB {
		arbDbRefContainer.Hide()
	}
	addToTest(arbDbRefDisp, ffFuncId+"ArbRef", ffTabIndex)
	if scp.Settings.Dft.DisplayUnit == "" {
		scp.Settings.Dft.DisplayUnit = settings.UnitDBFS
	}
	dispUnitSelect := selectscroll.NewSelectScroll(
		[]string{settings.UnitDBFS, settings.UnitVoltage, settings.UnitDBV, settings.UnitDBU, settings.UnitDBM, settings.UnitArbitraryDB},
		func(opt string, ex selectscroll.Exception) {
			scp.Settings.Dft.DisplayUnit = opt
			if opt == settings.UnitArbitraryDB {
				arbDbRefContainer.Show()
			} else {
				arbDbRefContainer.Hide()
			}
			scp.ffFullRefresh = true
			scp.refreshRasters()
			scp.SaveSettings()
		}, settings.UnitVoltage)
	dispUnitSelect.SilentSetSelected(scp.Settings.Dft.DisplayUnit)

	addToTest(ctrl.logX, ffFuncId+"LogX", ffTabIndex)
	dispUnitControls := container.NewHBox(widget.NewLabel(" Unit:"), dispUnitSelect, ctrl.logX)

	genHeader := widget.NewLabelWithStyle("Generator Settings", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	genVBox := container.NewVBox(
		layout.NewSpacer(),
		arbDbRefContainer,
		genHeader,
		ctrl.useExtGen,
	)
	if ctrl.genPanel != nil {
		genVBox.Add(ctrl.genPanel)
	}

	infoHead := widget.NewLabelWithStyle("Status / Info", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	genVBox.Add(layout.NewSpacer())
	genVBox.Add(infoHead)
	genVBox.Add(ctrl.currentFreq)

	genSettings := container.New(layout.NewVBoxLayout(),
		ctrl.minFreq, ctrl.maxFreq, ctrl.deltaT, ctrl.cycles, ctrl.stepFreq,
		dispUnitControls, genVBox)
	panel.Add(genSettings)

	addToTest(scp.ffMinFreqDisp, ffMinFreqId, ffTabIndex)
	addToTest(scp.ffMaxFreqDisp, ffMaxFreqId, ffTabIndex)
	addToTest(scp.ffDeltaTDisp, ffDeltaTId, ffTabIndex)
	addToTest(ctrl.cycles, ffCyclesId, ffTabIndex)
	addToTest(scp.ffStepFreqDisp, ffPtsScreenId, ffTabIndex)
	if scp.ffAmpDisp != nil {
		addToTest(scp.ffAmpDisp, ffAmpId, ffTabIndex)
	}
	if scp.ffOffsetDisp != nil {
		addToTest(scp.ffOffsetDisp, ffOffsetId, ffTabIndex)
	}
	addToTest(dispUnitSelect, ffDispUnitSelectId, ffTabIndex)
	addToTest(scp.useExtGenCheck, ffExtGenSelectId, ffTabIndex)
	scp.updateFfWidgetLimits()
}

func updateFreqDisplayGroupLimits(minD, maxD, curD *disp7.DigitArray, minFreq, maxFreq float64, minLimitVal, maxLimitVal, scale int) {
	if minD == nil || maxD == nil || curD == nil {
		return
	}
	minD.Value = int(minFreq * float64(scale))
	maxD.Value = int(maxFreq * float64(scale))
	minD.SetMinMax(minLimitVal, maxLimitVal)
	maxD.SetMinMax(minLimitVal, maxLimitVal)
	curD.SetMinMax(minLimitVal, maxLimitVal)
}

// updateFfWidgetLimits adjusts the min/max limits of the frequency display widgets
// to match the selected generator (internal scope generator or external USB device).
// It also clamps any stored settings values that fall outside the new limits.
func (scp *ScpDesc) updateFfWidgetLimits() {
	var minF, maxF float64
	if scp.Settings.Ff.UseExternalGen {
		minF = 0.01        // 10 mHz
		maxF = 100000000.0 // 100 MHz
	} else {
		minF = genericps.MinFrequency
		maxF = genericps.SineMaxFrequency
	}

	const fractionWidth = 2
	scale := int(math.Pow10(fractionWidth))
	minLimitVal := int(minF * float64(scale))
	maxLimitVal := int(maxF * float64(scale))

	updateFreqDisplayGroupLimits(scp.ffMinFreqDisp, scp.ffMaxFreqDisp, scp.ffCurrentFreqDisp,
		scp.Settings.Ff.MinFreq, scp.Settings.Ff.MaxFreq, minLimitVal, maxLimitVal, scale)
	updateFreqDisplayGroupLimits(scp.nyquistMinFreqDisp, scp.nyquistMaxFreqDisp, scp.nyquistCurrentFreqDisp,
		scp.Settings.Ff.MinFreq, scp.Settings.Ff.MaxFreq, minLimitVal, maxLimitVal, scale)

	if scp.ffMinFreqDisp != nil && scp.ffMaxFreqDisp != nil {
		scp.Settings.Ff.MinFreq = float64(scp.ffMinFreqDisp.Value) / float64(scale)
		scp.Settings.Ff.MaxFreq = float64(scp.ffMaxFreqDisp.Value) / float64(scale)
	} else if scp.nyquistMinFreqDisp != nil && scp.nyquistMaxFreqDisp != nil {
		scp.Settings.Ff.MinFreq = float64(scp.nyquistMinFreqDisp.Value) / float64(scale)
		scp.Settings.Ff.MaxFreq = float64(scp.nyquistMaxFreqDisp.Value) / float64(scale)
	}
}

func (scp *ScpDesc) newFfGenPanel() (box *fyne.Container, err error) {
	box, check, ampDisp, offsetDisp, err := scp.buildFreqSweepGenBox(false)
	scp.ffGenOnCheck = check
	scp.ffAmpDisp = ampDisp
	scp.ffOffsetDisp = offsetDisp
	return box, err
}

func (scp *ScpDesc) newFfDemoGenPanel() (box *fyne.Container, err error) {
	box, check, ampDisp, offsetDisp, err := scp.buildFreqSweepGenBox(true)
	scp.ffGenOnCheck = check
	scp.ffAmpDisp = ampDisp
	scp.ffOffsetDisp = offsetDisp
	return box, err
}
