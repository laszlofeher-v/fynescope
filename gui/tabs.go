package gui

import (
	"fynescope/control"
	"fynescope/genericps"

	"fyne.io/fyne/v2/container"
)

func isFreqSweepFunction(tabIndex int) bool {
	return tabIndex == ffTabIndex || tabIndex == nyquistTabIndex
}

func (scp *ScpDesc) handleTabTransition(prevTab, newTab int) {
	if prevTab == newTab {
		return
	}

	// Keep f(f) and Nyquist control panels synchronized whenever switching between them.
	if isFreqSweepFunction(newTab) {
		scp.syncFreqSweepWidgets()
		if isFreqSweepFunction(prevTab) && scp.psControl != nil && scp.psControl.IsDemo() {
			_ = scp.resolveDemoFfActiveGens(scp.Settings.FfGen.On)
		}
	}

	// Transitioning from non-frequency-sweep tab to f(f) or Nyquist
	if !isFreqSweepFunction(prevTab) && isFreqSweepFunction(newTab) {
		// Force Sine wave for frequency response plots across all generator configurations
		scp.Settings.GenPanel.WaveType = genericps.Sine
		for i := 0; i < len(scp.Settings.ExtGen); i++ {
			scp.Settings.ExtGen[i].WaveType = genericps.Sine
		}
		for i := 0; i < len(scp.Settings.DemoGenPanel); i++ {
			scp.Settings.DemoGenPanel[i].WaveType = genericps.Sine
		}

		scp.SaveSettings()

		// Refresh generator panels to reflect Sine wave selection in UI without
		// sending time-domain generator configs that would clobber the sweep.
		if scp.genLayout != nil {
			scp.suppressGenPanelApply = true
			scp.genLayout.RemoveAll()
			if scp.psControl != nil && scp.psControl.IsDemo() {
				scp.newDemoGenPanel(scp.genLayout, !scp.isMobileLayout())
			} else {
				scp.newGenPanel(scp.genLayout)
			}
			scp.suppressGenPanelApply = false
		}

		if scp.extgenLayout != nil && scp.ExtGenEnabled && scp.extgenWindow == nil {
			scp.extgenLayout.RemoveAll()
			scp.extgenLayout.Add(scp.newExtGenTab(!scp.isMobileLayout()))
		}

		scp.syncFreqSweepWidgets()

		if scp.psControl != nil {
			if scp.Settings.Ff.UseExternalGen && scp.extGen.Connected() {
				scp.syncExtGenSettings()
			} else {
				scp.restartActiveFfGenerator()
			}
		}
		if scp.running {
			scp.ResetFfSweep()
			scp.startFfSweep()
		}
	}

	// Transitioning from f(f)/Nyquist to non-frequency-sweep tab
	if isFreqSweepFunction(prevTab) && !isFreqSweepFunction(newTab) {
		if scp.status != nil && (scp.status.Code() == StatusWrongFfTrigger ||
			scp.status.Code() == StatusDemoFfGenOff ||
			scp.status.Code() == StatusChannelNoActiveGen) {
			scp.psControl.ShowDisplayStatus("", control.Info)
		}
		scp.stopFfSweep() // stop any running frequency sweep
		if scp.psControl != nil && scp.psControl.IsDemo() {
			for i := 0; i < int(scp.channelCount); i++ {
				scp.applyDemoGenSettings(genericps.ChannelId(i), &scp.Settings.DemoGenPanel[i])
			}
		} else {
			scp.applyInternalGenSettings(scp.Settings.GenPanel.On)
		}
	}
}

func (scp *ScpDesc) shouldDrawRaster(targetTabIndex int) bool {
	if scp.controlTab == nil {
		return false
	}
	sel := scp.controlTab.Selected()
	var targetTab *container.TabItem
	switch targetTabIndex {
	case ftTabIndex:
		targetTab = scp.ftTab
	case fvTabIndex:
		targetTab = scp.fvTab
	case dftTabIndex:
		targetTab = scp.dftTab
	case ffTabIndex:
		targetTab = scp.ffTab
	case nyquistTabIndex:
		targetTab = scp.nyquistTab
	}
	if sel == targetTab {
		return true
	}
	if targetTab == scp.ftTab && (sel == scp.rlcTab || sel == scp.decodeTab || sel == scp.digGenTab || sel == scp.digPortTab) {
		return true
	}
	if scp.Settings.Window.LastDispFunction == targetTabIndex {
		if sel == scp.genTab || sel == scp.filterTab || sel == scp.extgenTab || sel == scp.vchTab || sel == scp.digPortTab || sel == scp.corrTab || sel == scp.multiTab {
			return true
		}
	}
	return false
}

func (scp *ScpDesc) dockTab(tab *container.TabItem) {
	if tab == nil || scp.controlTab == nil {
		return
	}
	if tab == scp.multiTab && !scp.MultiEnabled {
		return
	}
	// ensure tab is not already in Items
	for _, t := range scp.controlTab.Items {
		if t == tab {
			return
		}
	}
	// Global ordered list of all possible tabs
	allTabs := []*container.TabItem{
		scp.ftTab, scp.fvTab, scp.dftTab, scp.ffTab, scp.nyquistTab, scp.rlcTab, scp.digPortTab, scp.genTab, scp.extgenTab, scp.digGenTab, scp.vchTab, scp.decodeTab, scp.filterTab, scp.corrTab, scp.multiTab,
	}

	var newItems []*container.TabItem
	for _, t := range allTabs {
		if t == nil {
			continue
		}
		if t == tab {
			newItems = append(newItems, t)
			continue
		}
		for _, existing := range scp.controlTab.Items {
			if existing == t {
				newItems = append(newItems, t)
				break
			}
		}
	}

	scp.controlTab.Items = newItems
	scp.controlTab.Refresh()
}
