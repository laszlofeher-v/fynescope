package gui

import (
	"image/color"
	"path/filepath"
	"testing"
	"time"

	"fynescope/checkcolorpick"
	"fynescope/control"
	"fynescope/disp7"
	"fynescope/genericps"
	"fynescope/settings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/stretchr/testify/assert"
)

func TestNewFfPanel(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	reqCh := make(chan genericps.Message)
	scp := &ScpDesc{
		App:   app,
		theme: Theme(settings.DarkTheme),
		Settings: &settings.PsSettings{
			Theme: settings.DarkTheme,
			Ff: settings.FfSettings{
				UseExternalGen:   false,
				MinFreq:          100,
				MaxFreq:          10000,
				DeltaT:           1.0,
				Amplitude:        2000000,
				ReferenceChannel: 0,
				PtsScreen:        5,
			},
			FfGen: settings.GeneratorSettings{
				On:            false,
				Amplitude:     1000000,
				OffsetVoltage: 0,
			},
			Dft: settings.DftSettings{
				DisplayUnit: settings.UnitVoltage,
			},
			Channels: []settings.ChSettings{
				{Enabled: true, Col: [2]color.NRGBA{{R: 255, G: 255, B: 255, A: 255}, {R: 255, G: 255, B: 255, A: 255}}},
				{Enabled: false, Col: [2]color.NRGBA{{R: 255, G: 255, B: 255, A: 255}, {R: 255, G: 255, B: 255, A: 255}}},
			},
		},
		channelCount: 2,
		channelViewers: []channelViewerDesc{
			{
				enableCheckbox:  &checkcolorpick.CheckColorPick{},
				triggerCheckbox: &widget.Check{},
				minV:            &disp7.DigitArray{},
				maxV:            &disp7.DigitArray{},
				offset:          &disp7.DigitArray{},
				frq:             &disp7.DigitArray{},
				period:          &disp7.DigitArray{},
			},
			{
				enableCheckbox:  &checkcolorpick.CheckColorPick{},
				triggerCheckbox: &widget.Check{},
				minV:            &disp7.DigitArray{},
				maxV:            &disp7.DigitArray{},
				offset:          &disp7.DigitArray{},
				frq:             &disp7.DigitArray{},
				period:          &disp7.DigitArray{},
			},
		},
		psControl: &control.PscDesc{
			Con: &genericps.Connection{
				MsgCh: reqCh,
				ID:    "",
			},
		},
	}

	// Mock the scope control so ChannelRanges doesn't block forever
	go func() {
		for {
			msg, ok := <-reqCh
			if !ok {
				break
			}
			if getInfoMsg, ok := msg.(*genericps.GetChannelInformationMsg); ok {
				rsp := getInfoMsg.Rsp().(*genericps.GetChannelInformationRsp)
				rsp.LengthOfRanges = 0
			}

			ch := msg.RspCh()
			if ch != nil {
				close(ch)
			}
		}
	}()
	defer close(reqCh)

	layout := container.NewVBox()

	// Call the function under test
	scp.newFfPanel(layout)

	// Verify that key UI components have been initialized
	assert.NotNil(t, scp.ffMinFreqDisp, "ffMinFreqDisp should be initialized")
	assert.NotNil(t, scp.ffMaxFreqDisp, "ffMaxFreqDisp should be initialized")
	assert.NotNil(t, scp.ffCurrentFreqDisp, "ffCurrentFreqDisp should be initialized")
	assert.NotNil(t, scp.ffStepFreqDisp, "ffStepFreqDisp should be initialized")
	assert.NotNil(t, scp.ffDeltaTDisp, "ffDeltaTDisp should be initialized")
	assert.NotNil(t, scp.ffAmpDisp, "ffAmpDisp should be initialized")
	assert.NotNil(t, scp.ffOffsetDisp, "ffOffsetDisp should be initialized")
	assert.NotNil(t, scp.useExtGenCheck, "useExtGenCheck should be initialized")

	for i := 0; i < int(scp.channelCount); i++ {
		assert.NotNil(t, scp.channelViewers[i].ffNameLabel, "ffNameLabel should be initialized for channel %d", i)
		assert.Greater(t, len(scp.channelViewers[i].enableChecks), 0, "enableChecks should be populated")
		assert.Greater(t, len(scp.channelViewers[i].vRangeSelects), 0, "vRangeSelects should be populated")
		assert.Greater(t, len(scp.channelViewers[i].x10Checkboxes), 0, "x10Checkboxes should be populated")
	}
}

func runDemoSweepGuiCase(t *testing.T, cfg *settings.PsSettings) (fyne.App, *ScpDesc, func()) {
	t.Helper()
	app := test.NewApp()
	var w fyne.Window
	fyne.DoAndWait(func() {
		w = app.NewWindow(t.Name())
		w.Resize(fyne.NewSize(1280, 800))
	})

	con := genericps.NewConnection()
	var err error
	con.Handle, err = genericps.OpenDemo(con, genericps.DemoId)
	if err != nil {
		app.Quit()
		t.Fatalf("OpenDemo failed: %v", err)
	}
	con.ID = genericps.DemoId

	scp := &ScpDesc{App: app, Window: w}
	fyne.DoAndWait(func() {
		err = scp.Menu(con, cfg, filepath.Join(t.TempDir(), "settings.yaml"))
	})
	if err != nil {
		app.Quit()
		t.Fatalf("Menu failed: %v", err)
	}

	cleanup := func() {
		fyne.DoAndWait(func() {
			if scp.running {
				scp.StopRunning()
			}
		})
		scp.stopStatus()
		if scp.psControl != nil {
			scp.psControl.Shutdown()
		}
		app.Quit()
	}
	return app, scp, cleanup
}

func makeDemoRcSweepCfg(startFunc int, ffGenOn bool) *settings.PsSettings {
	cfg := settings.NewDefaultSettings()
	cfg.Window.Function = startFunc
	cfg.Channels[0].Enabled = true
	cfg.Channels[0].VRange = genericps.Range_1v
	cfg.Channels[1].Enabled = true
	cfg.Channels[1].VRange = genericps.Range_1v
	cfg.Channels[1].RlcFilter.Enabled = true
	cfg.Channels[1].RlcFilter.GeneratorSource = genericps.ChA
	cfg.Channels[1].RlcFilter.Type = "Lowpass RC"
	cfg.Channels[1].RlcFilter.R = 1
	cfg.Channels[1].RlcFilter.RUnit = "kΩ"
	cfg.Channels[1].RlcFilter.C = 1
	cfg.Channels[1].RlcFilter.CUnit = "µF"
	cfg.DemoGenPanel[0].On = true
	cfg.Ff.MinFreq = 1000
	cfg.Ff.MaxFreq = 10000
	cfg.Ff.DeltaT = 0.02
	cfg.Ff.PtsScreen = 6
	cfg.FfGen.On = ffGenOn
	cfg.FfGen.Amplitude = 1000000
	cfg.Dft.DisplayUnit = settings.UnitVoltage
	return cfg
}

func TestDemoFfSweep_InitWithoutRasterAndRunningTransition(t *testing.T) {
	t.Run("InitNyquist_WarnOnOff_SwitchToFf_LowpassRC", func(t *testing.T) {
		cfg := makeDemoRcSweepCfg(nyquistTabIndex, false)
		_, scp, cleanup := runDemoSweepGuiCase(t, cfg)
		defer cleanup()

		fyne.DoAndWait(func() {
			scp.controlTab.Select(scp.ffTab)
		})
		time.Sleep(50 * time.Millisecond)
		assert.Equal(t, StatusDemoFfGenOff, scp.status.Code())

		fyne.DoAndWait(func() {
			scp.ffGenOnCheck.SetChecked(true)
			scp.StartRunning()
		})
		time.Sleep(550 * time.Millisecond)

		scp.ffLocker.Lock()
		pts0 := append([]bodePoint(nil), scp.bodeBuffers[0]...)
		pts1 := append([]bodePoint(nil), scp.bodeBuffers[1]...)
		scp.ffLocker.Unlock()

		assert.GreaterOrEqual(t, len(pts0), 2)
		assert.GreaterOrEqual(t, len(pts1), 2)
		assert.InDelta(t, 1000.0, pts0[0].amp, 10.0)
		assert.InDelta(t, 157.0, pts1[0].amp, 15.0)
		assert.Less(t, scp.controlSamplingTimeInterval, 1e-4)

		scp.ffFullRefresh = true
		img := scp.ffRasterGenerator(1000, 600)
		assert.NotNil(t, img)
	})

	t.Run("FtToFf_WhileRunning_AndAmpUpdate", func(t *testing.T) {
		cfg := makeDemoRcSweepCfg(ftTabIndex, true)
		_, scp, cleanup := runDemoSweepGuiCase(t, cfg)
		defer cleanup()

		fyne.DoAndWait(func() {
			scp.StartRunning()
		})
		time.Sleep(150 * time.Millisecond)

		fyne.DoAndWait(func() {
			scp.controlTab.Select(scp.ffTab)
			scp.ffAmpDisp.SetValue(500000) // 500 mV
		})
		time.Sleep(550 * time.Millisecond)

		scp.ffLocker.Lock()
		pts0 := append([]bodePoint(nil), scp.bodeBuffers[0]...)
		pts1 := append([]bodePoint(nil), scp.bodeBuffers[1]...)
		scp.ffLocker.Unlock()

		assert.GreaterOrEqual(t, len(pts0), 2)
		assert.GreaterOrEqual(t, len(pts1), 2)
		// Last recorded point should reflect updated 500 mV amplitude (and attenuated ChB > 0)
		lastIdx := len(pts0) - 1
		assert.InDelta(t, 500.0, pts0[lastIdx].amp, 15.0)
		assert.Greater(t, pts1[lastIdx].amp, 5.0)
	})
}
