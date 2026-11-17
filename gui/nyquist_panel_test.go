package gui

import (
	"fynescope/checkcolorpick"
	"fynescope/control"
	"fynescope/disp7"
	"fynescope/genericps"
	"fynescope/settings"
	"image/color"
	"testing"

	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
	"github.com/stretchr/testify/assert"
)

func newTestFreqPanelScp(t *testing.T) (*ScpDesc, chan genericps.Message) {
	t.Helper()
	app := test.NewApp()
	t.Cleanup(app.Quit)

	reqCh := make(chan genericps.Message)
	go func() {
		for msg := range reqCh {
			if getInfoMsg, ok := msg.(*genericps.GetChannelInformationMsg); ok {
				rsp := getInfoMsg.Rsp().(*genericps.GetChannelInformationRsp)
				rsp.LengthOfRanges = 0
			}
			if ch := msg.RspCh(); ch != nil {
				close(ch)
			}
		}
	}()
	t.Cleanup(func() { close(reqCh) })

	scp := &ScpDesc{
		App:   app,
		theme: Theme(settings.DarkTheme),
		Settings: &settings.PsSettings{
			Theme: settings.DarkTheme,
			Ff: settings.FfSettings{
				UseExternalGen:   false,
				MinFreq:          100,
				MaxFreq:          10000,
				DeltaT:           0.5,
				Amplitude:        1500000,
				ReferenceChannel: 0,
				PtsScreen:        25,
				TargetCycles:     20,
				XAxisLog:         true,
			},
			FfGen: settings.GeneratorSettings{
				On:            false,
				Amplitude:     1000000,
				OffsetVoltage: 0,
			},
			Dft: settings.DftSettings{
				DisplayUnit: settings.UnitVoltage,
			},
			Nyquist: settings.DefaultNyquistSettings(),
			Channels: []settings.ChSettings{
				{Enabled: true, Col: [2]color.NRGBA{{R: 255, G: 255, B: 0, A: 255}, {R: 255, G: 255, B: 0, A: 255}}},
				{Enabled: true, Col: [2]color.NRGBA{{R: 0, G: 255, B: 255, A: 255}, {R: 0, G: 255, B: 255, A: 255}}},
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
	return scp, reqCh
}

func TestNewNyquistPanelAndSync(t *testing.T) {
	scp, _ := newTestFreqPanelScp(t)

	ffLayout := container.NewVBox()
	nyquistLayout := container.NewVBox()
	scp.newFfPanel(ffLayout)
	scp.newNyquistPanel(nyquistLayout)

	assert.NotNil(t, scp.nyquistMinFreqDisp)
	assert.NotNil(t, scp.nyquistMaxFreqDisp)
	assert.NotNil(t, scp.nyquistCurrentFreqDisp)
	assert.NotNil(t, scp.nyquistStepFreqDisp)
	assert.NotNil(t, scp.nyquistDeltaTDisp)
	assert.NotNil(t, scp.nyquistAmpDisp)
	assert.NotNil(t, scp.nyquistOffsetDisp)
	assert.NotNil(t, scp.nyquistGenOnCheck)
	assert.NotNil(t, scp.nyquistLogXCheck)
	assert.NotNil(t, scp.nyquistUnitSelect)
	assert.NotNil(t, scp.nyquistAutoScaleCheck)
	assert.Len(t, scp.nyquistRefChecks, 2)

	for i := 0; i < int(scp.channelCount); i++ {
		assert.NotNil(t, scp.channelViewers[i].nyquistNameLabel)
	}

	// Updating reference channel on Nyquist updates shared setting & f(f) Ref check.
	scp.selectReferenceChannel(1)
	assert.Equal(t, 1, scp.Settings.Ff.ReferenceChannel)
	assert.True(t, scp.nyquistRefChecks[1].Checked)
	assert.False(t, scp.nyquistRefChecks[0].Checked)
	assert.True(t, scp.ffRefChecks[1].Checked)
	assert.False(t, scp.ffRefChecks[0].Checked)

	// Changing sweep parameters syncs across f(f) and Nyquist panels.
	scp.Settings.Ff.MinFreq = 250
	scp.Settings.Ff.MaxFreq = 25000
	scp.Settings.Ff.PtsScreen = 80
	scp.Settings.FfGen.Amplitude = 750000
	scp.syncFreqSweepWidgets()
	assert.Equal(t, 25000, scp.nyquistMinFreqDisp.Value)
	assert.Equal(t, 25000, scp.ffMinFreqDisp.Value)
	assert.Equal(t, 80, scp.nyquistStepFreqDisp.Value)
	assert.Equal(t, 80, scp.ffStepFreqDisp.Value)
	assert.Equal(t, 750000, scp.nyquistAmpDisp.Value)
	assert.Equal(t, 750000, scp.ffAmpDisp.Value)

	// Resetting Nyquist view restores AutoScale, Zoom=1, Pan=(0,0).
	scp.Settings.Nyquist.AutoScale = false
	scp.Settings.Nyquist.Zoom = 4.0
	scp.Settings.Nyquist.PanRe = -0.5
	scp.Settings.Nyquist.PanIm = -0.25
	scp.resetNyquistView()
	assert.True(t, scp.Settings.Nyquist.AutoScale)
	assert.Equal(t, 1.0, scp.Settings.Nyquist.Zoom)
	assert.Equal(t, 0.0, scp.Settings.Nyquist.PanRe)
	assert.Equal(t, 0.0, scp.Settings.Nyquist.PanIm)
	assert.True(t, scp.nyquistAutoScaleCheck.Checked)
}
