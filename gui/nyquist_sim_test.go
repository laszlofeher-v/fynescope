//go:build sim

package gui

import (
	"fynescope/demo"
	"fynescope/genericps"
	_ "fynescope/ps2000a"
	"fynescope/settings"
	"image/color"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"github.com/stretchr/testify/assert"
)

func TestNyquistEndToEnd_Sim2207BMSO(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	w := app.NewWindow("NyquistSimTest")
	w.Resize(fyne.NewSize(1280, 800))

	demo.ScopeSimVariantInfo = "2207BMSOSIM"
	con := genericps.NewConnection()
	var err error
	con.Handle, err = genericps.OpenUnit(con, "ps2000a", "2207BMSOSIM", 0)
	if err != nil {
		t.Fatalf("OpenUnit sim failed: %v", err)
	}
	con.ID = "ps2000a"

	cfg := settings.NewDefaultSettings()
	cfg.Window.Function = ftTabIndex
	cfg.Channels[0].Enabled = true
	cfg.Channels[1].Enabled = true
	// Apply a causal digital lowpass filter on ChB so it exhibits magnitude roll-off and phase lag relative to ChA.
	cfg.Channels[1].DigitalFilter.LowpassEnabled = true
	cfg.Channels[1].DigitalFilter.LowpassFc = 2000
	cfg.Channels[1].DigitalFilter.ZeroPhaseEnabled = false

	cfg.Ff.ReferenceChannel = 0
	cfg.Ff.MinFreq = 500
	cfg.Ff.MaxFreq = 5000
	cfg.Ff.DeltaT = 0.02
	cfg.Ff.PtsScreen = 6
	cfg.Ff.XAxisLog = true
	cfg.FfGen.On = true
	cfg.FfGen.Amplitude = 1000000

	scp := &ScpDesc{App: app, Window: w}
	if err := scp.Menu(con, cfg, filepath.Join(t.TempDir(), "settings.yaml")); err != nil {
		t.Fatalf("Menu failed: %v", err)
	}
	defer func() {
		if scp.running {
			scp.StopRunning()
		}
		scp.stopStatus()
		if scp.psControl != nil {
			scp.psControl.Shutdown()
		}
	}()

	scp.nyquistRasterGenerator(900, 700)
	scp.controlTab.Select(scp.nyquistTab)
	scp.StartRunning()

	deadline := time.Now().Add(4 * time.Second)
	var chBPts []nyquistPoint
	for time.Now().Before(deadline) {
		scp.ffLocker.Lock()
		var refCopy, chBCopy []bodePoint
		if len(scp.bodeBuffers) > 1 {
			refCopy = append(refCopy, scp.bodeBuffers[0]...)
			chBCopy = append(chBCopy, scp.bodeBuffers[1]...)
		}
		scp.ffLocker.Unlock()
		if len(chBCopy) >= 2 {
			chBPts = nyquistSeriesComplexPts(chBCopy, refCopy, settings.NyquistModeRatio)
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	assert.GreaterOrEqual(t, len(chBPts), 2, "expected 2207BMSO simulator Nyquist sweep to record ChB complex points")

	img := scp.nyquistRasterGenerator(900, 700)
	assert.NotNil(t, img)
	assert.NotNil(t, scp.nyquistScopeSignalScreen)

	sigBounds := scp.nyquistScopeSignalScreen.Bounds()
	chCol := scp.Settings.Channels[1].Col[scp.Settings.ChannelColorIndex]
	foundChPixels := 0
	for y := sigBounds.Min.Y; y < sigBounds.Max.Y; y++ {
		for x := sigBounds.Min.X; x < sigBounds.Max.X; x++ {
			c := color.NRGBAModel.Convert(scp.nyquistScopeSignalScreen.At(x, y)).(color.NRGBA)
			if c == chCol {
				foundChPixels++
			}
		}
	}
	assert.Greater(t, foundChPixels, 0, "expected Nyquist trace pixels in sim mode")
}
