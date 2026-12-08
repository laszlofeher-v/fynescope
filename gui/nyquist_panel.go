package gui

import (
	"fynescope/genericps"
	"fynescope/selectscroll"
	"fynescope/settings"
	"log/slog"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

func (scp *ScpDesc) ensureNyquistDefaults() {
	if scp.Settings.Nyquist.UnitMode == "" {
		scp.Settings.Nyquist = settings.DefaultNyquistSettings()
	} else if scp.Settings.Nyquist.Zoom <= 0 {
		scp.Settings.Nyquist.Zoom = 1.0
	}
}

func (scp *ScpDesc) syncNyquistViewControls() {
	if scp.nyquistAutoScaleCheck != nil {
		setCheckSilent(scp.nyquistAutoScaleCheck, scp.Settings.Nyquist.AutoScale)
	}
}

// resetNyquistView restores default pan, zoom, and auto-scaling for the Nyquist complex plane.
func (scp *ScpDesc) resetNyquistView() {
	scp.ensureNyquistDefaults()
	scp.Settings.Nyquist.AutoScale = true
	scp.Settings.Nyquist.Zoom = 1.0
	scp.Settings.Nyquist.PanRe = 0
	scp.Settings.Nyquist.PanIm = 0
	scp.syncNyquistViewControls()
	scp.nyquistFullRefresh = true
	scp.refreshRasters()
	go scp.SaveSettings()
}

// newNyquistPanel initializes the graphical control panel container for the Nyquist tab.
// It shares frequency sweep controls with the f(f) Bode analyzer and adds Nyquist complex-plane
// controls (quantity mode, stability markers, conjugate mirror, direction arrows, margins, auto-scale/reset).
func (scp *ScpDesc) newNyquistPanel(panel *fyne.Container) {
	maxPossibleFreq := scp.normalizeFfSettings()
	scp.ensureNyquistDefaults()
	slog.Debug("newNyquistPanel", "maxPossibleFreq", maxPossibleFreq)

	chVBox, refChecks := scp.buildFreqSweepChannelList(
		false, nyquistTabIndex,
		nyquistEnableId, "", nyquistRefCheckId, nyquistVRangeId, nyquistX10Id,
		func(ch genericps.ChannelId, lbl *canvas.Text) {
			scp.channelViewers[ch].nyquistNameLabel = lbl
		},
	)
	scp.nyquistRefChecks = refChecks
	panel.Add(chVBox)

	ctrl := scp.buildFreqSweepControls(maxPossibleFreq, "Log sweep")
	scp.nyquistMinFreqDisp = ctrl.minFreq
	scp.nyquistMaxFreqDisp = ctrl.maxFreq
	scp.nyquistCurrentFreqDisp = ctrl.currentFreq
	scp.nyquistStepFreqDisp = ctrl.stepFreq
	scp.nyquistDeltaTDisp = ctrl.deltaT
	scp.nyquistCyclesDisp = ctrl.cycles
	scp.nyquistLogXCheck = ctrl.logX
	scp.nyquistGenOnCheck = ctrl.genOn
	scp.nyquistAmpDisp = ctrl.amp
	scp.nyquistOffsetDisp = ctrl.offset
	scp.nyquistUseExtGenCheck = ctrl.useExtGen

	unitSelect := selectscroll.NewSelectScroll(
		[]string{settings.NyquistModeRatio, settings.NyquistModeVoltage},
		func(opt string, ex selectscroll.Exception) {
			scp.Settings.Nyquist.UnitMode = opt
			scp.Settings.Nyquist.AutoScale = true
			scp.Settings.Nyquist.Zoom = 1.0
			scp.Settings.Nyquist.PanRe = 0
			scp.Settings.Nyquist.PanIm = 0
			scp.syncNyquistViewControls()
			scp.nyquistFullRefresh = true
			scp.refreshRasters()
			scp.SaveSettings()
		}, settings.NyquistModeRatio)
	unitSelect.SilentSetSelected(scp.Settings.Nyquist.UnitMode)
	scp.nyquistUnitSelect = unitSelect

	autoScaleCheck := widget.NewCheck("Auto", func(b bool) {
		scp.Settings.Nyquist.AutoScale = b
		if b {
			scp.Settings.Nyquist.Zoom = 1.0
			scp.Settings.Nyquist.PanRe = 0
			scp.Settings.Nyquist.PanIm = 0
		}
		scp.nyquistFullRefresh = true
		scp.refreshRasters()
		scp.SaveSettings()
	})
	autoScaleCheck.Checked = scp.Settings.Nyquist.AutoScale
	scp.nyquistAutoScaleCheck = autoScaleCheck

	resetBtn := widget.NewButton("Reset", func() {
		scp.resetNyquistView()
	})

	unitCircleCheck := widget.NewCheck("|H|=1 / -1", func(b bool) {
		scp.Settings.Nyquist.ShowUnitCircle = b
		scp.nyquistFullRefresh = true
		scp.refreshRasters()
		scp.SaveSettings()
	})
	unitCircleCheck.Checked = scp.Settings.Nyquist.ShowUnitCircle

	mirrorCheck := widget.NewCheck("Conj (-ω)", func(b bool) {
		scp.Settings.Nyquist.ShowNegFreqMirror = b
		scp.nyquistFullRefresh = true
		scp.refreshRasters()
		scp.SaveSettings()
	})
	mirrorCheck.Checked = scp.Settings.Nyquist.ShowNegFreqMirror

	markersCheck := widget.NewCheck("Arrows/Freq", func(b bool) {
		scp.Settings.Nyquist.ShowFreqMarkers = b
		scp.nyquistFullRefresh = true
		scp.refreshRasters()
		scp.SaveSettings()
	})
	markersCheck.Checked = scp.Settings.Nyquist.ShowFreqMarkers

	marginsCheck := widget.NewCheck("Margins", func(b bool) {
		scp.Settings.Nyquist.ShowMargins = b
		scp.nyquistFullRefresh = true
		scp.refreshRasters()
		scp.SaveSettings()
	})
	marginsCheck.Checked = scp.Settings.Nyquist.ShowMargins

	nyquistRow1 := container.NewHBox(widget.NewLabel("Plot:"), unitSelect, ctrl.logX)
	nyquistRow2 := container.NewHBox(autoScaleCheck, resetBtn, unitCircleCheck)
	nyquistRow3 := container.NewHBox(mirrorCheck, markersCheck, marginsCheck)

	genHeader := widget.NewLabelWithStyle("Generator Settings", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	genVBox := container.NewVBox(
		layout.NewSpacer(),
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

	sweepBox := container.New(layout.NewVBoxLayout(),
		ctrl.minFreq, ctrl.maxFreq, ctrl.deltaT, ctrl.cycles, ctrl.stepFreq,
		nyquistRow1, nyquistRow2, nyquistRow3, genVBox)
	panel.Add(sweepBox)

	addToTest(scp.nyquistMinFreqDisp, nyquistMinFreqId, nyquistTabIndex)
	addToTest(scp.nyquistMaxFreqDisp, nyquistMaxFreqId, nyquistTabIndex)
	addToTest(scp.nyquistDeltaTDisp, nyquistDeltaTId, nyquistTabIndex)
	addToTest(ctrl.cycles, nyquistCyclesId, nyquistTabIndex)
	addToTest(scp.nyquistStepFreqDisp, nyquistPtsScreenId, nyquistTabIndex)
	if scp.nyquistAmpDisp != nil {
		addToTest(scp.nyquistAmpDisp, nyquistAmpId, nyquistTabIndex)
	}
	if scp.nyquistOffsetDisp != nil {
		addToTest(scp.nyquistOffsetDisp, nyquistOffsetId, nyquistTabIndex)
	}
	addToTest(unitSelect, nyquistUnitSelectId, nyquistTabIndex)
	addToTest(ctrl.logX, nyquistLogXId, nyquistTabIndex)
	addToTest(autoScaleCheck, nyquistAutoScaleId, nyquistTabIndex)
	addToTest(resetBtn, nyquistResetViewId, nyquistTabIndex)
	addToTest(unitCircleCheck, nyquistUnitCircleId, nyquistTabIndex)
	addToTest(mirrorCheck, nyquistMirrorId, nyquistTabIndex)
	addToTest(markersCheck, nyquistMarkersId, nyquistTabIndex)
	addToTest(marginsCheck, nyquistMarginsId, nyquistTabIndex)
	addToTest(scp.nyquistUseExtGenCheck, nyquistExtGenSelectId, nyquistTabIndex)
	scp.updateFfWidgetLimits()
}
