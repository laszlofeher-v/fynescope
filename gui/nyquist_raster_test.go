package gui

import (
	"fynescope/genericps"
	"fynescope/settings"
	"image"
	"image/color"
	"math"
	"math/cmplx"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/test"
	"github.com/stretchr/testify/assert"
)

func TestNyquistPointConversionAndMargins(t *testing.T) {
	// Fallback conversion from amp & refPts
	refPts := []bodePoint{{freq: 1000, amp: 1000, phase: 0}}
	pt := bodePoint{freq: 1000, amp: 500, phase: -45}

	ratioPt, ok := nyquistPointFromBode(pt, refPts, settings.NyquistModeRatio)
	assert.True(t, ok)
	assert.InDelta(t, 0.5*math.Cos(-math.Pi/4), ratioPt.re, 1e-6)
	assert.InDelta(t, 0.5*math.Sin(-math.Pi/4), ratioPt.im, 1e-6)

	voltPt, ok := nyquistPointFromBode(pt, refPts, settings.NyquistModeVoltage)
	assert.True(t, ok)
	assert.InDelta(t, 500.0*math.Cos(-math.Pi/4), voltPt.re, 1e-6)
	assert.InDelta(t, 500.0*math.Sin(-math.Pi/4), voltPt.im, 1e-6)

	// Analytical 3rd-order system: H(s) = 1.5 / (1 + s)^3
	// Phase crossover at w = sqrt(3): H(j*sqrt(3)) = -0.1875 -> GM = 1/0.1875 = 16/3 (+14.54 dB)
	// Gain crossover: 1.5 / (1+w^2)^(3/2) = 1 -> w ~ 0.5571 -> PM ~ +92.63 deg
	pts := make([]nyquistPoint, 0, 400)
	for i := 0; i <= 400; i++ {
		w := 0.05 * math.Pow(1000, float64(i)/400.0)
		denom := complex(1, w)
		h := 1.5 / (denom * denom * denom)
		pts = append(pts, nyquistPoint{
			freq:     w / (2 * math.Pi),
			re:       real(h),
			im:       imag(h),
			mag:      cmplx.Abs(h),
			phaseDeg: cmplx.Phase(h) * 180 / math.Pi,
		})
	}
	m := computeNyquistMargins(pts)
	assert.True(t, m.hasPhaseMargin)
	assert.InDelta(t, 92.63, m.phaseMarginDeg, 0.6)
	assert.True(t, m.hasGainMargin)
	assert.InDelta(t, -0.1875, m.phaseCrossRe, 0.005)
	assert.InDelta(t, 14.54, m.gainMarginDb, 0.25)
}

func TestNyquistRasterRenderAndInteraction(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	scp := &ScpDesc{
		App:          app,
		theme:        Theme(settings.DarkTheme),
		Settings:     settings.NewDefaultSettings(),
		channelCount: 2,
		bodeBuffers:  make([][]bodePoint, 2),
	}
	scp.nyquistTab = container.NewTabItem(tabNames[nyquistTabIndex], container.NewVBox())
	scp.controlTab = container.NewAppTabs(scp.nyquistTab)
	scp.nyquistRaster = scp.newNyquistScreenRaster(scp.nyquistRasterGenerator, nil)
	scp.nyquistRaster.Resize(fyne.NewSize(900, 700))

	// Populate ChA reference and ChB 1st-order RC lowpass circle (fc = 1 kHz)
	const fc = 1000.0
	for i := 0; i <= 60; i++ {
		f := 50.0 * math.Pow(400.0, float64(i)/60.0)
		h := complex(1, 0) / complex(1, f/fc)
		angDeg := cmplx.Phase(h) * 180.0 / math.Pi
		mag := cmplx.Abs(h)
		scp.bodeBuffers[0] = append(scp.bodeBuffers[0], bodePoint{
			targetFreq: f, freq: f, amp: 1000, refAmp: 1000, re: 1, im: 0, phase: 0, count: 1,
		})
		scp.bodeBuffers[1] = append(scp.bodeBuffers[1], bodePoint{
			targetFreq: f, freq: f, amp: 1000 * mag, refAmp: 1000, re: real(h), im: imag(h), phase: angDeg, count: 1,
		})
	}
	scp.Settings.Channels[0].Enabled = true
	scp.Settings.Channels[1].Enabled = true
	scp.Settings.Nyquist.ShowNegFreqMirror = true
	scp.Settings.Nyquist.ShowFreqMarkers = true
	scp.Settings.Nyquist.ShowUnitCircle = true
	scp.Settings.Nyquist.ShowMargins = true

	img := scp.nyquistRasterGenerator(900, 700)
	assert.NotNil(t, img)
	assert.NotNil(t, scp.nyquistScopeSignalScreen)

	// In DarkTheme, outer margin must be opaque black (not transparent).
	outerDark := color.RGBAModel.Convert(img.At(5, 5)).(color.RGBA)
	assert.Equal(t, color.RGBA{0, 0, 0, 255}, outerDark)

	// Verify ChB trace pixels appear inside signal screen bounds, and ChA (Ref) dot is excluded.
	sigBounds := scp.nyquistScopeSignalScreen.Bounds()
	refCol := scp.Settings.Channels[0].Col[scp.Settings.ChannelColorIndex]
	chCol := scp.Settings.Channels[1].Col[scp.Settings.ChannelColorIndex]
	foundRefPixels := 0
	foundChPixels := 0
	for y := sigBounds.Min.Y; y < sigBounds.Max.Y; y++ {
		for x := sigBounds.Min.X; x < sigBounds.Max.X; x++ {
			c := color.NRGBAModel.Convert(scp.nyquistScopeSignalScreen.At(x, y)).(color.NRGBA)
			if c == refCol {
				foundRefPixels++
			}
			if c == chCol {
				foundChPixels++
			}
		}
	}
	assert.Equal(t, 0, foundRefPixels, "expected reference channel (ChA) to be excluded in Ratio mode")
	assert.Greater(t, foundChPixels, 20, "expected Nyquist locus pixels for ChB on signal screen")

	// Test cursor, zoom scroll, pan drag, inspector, and reset
	nv := scp.nyquistViewer.(*nyquistViewer)
	nv.scrolled(scrollDelta, 450, 350)
	assert.False(t, scp.Settings.Nyquist.AutoScale)
	assert.Greater(t, scp.Settings.Nyquist.Zoom, 1.0)

	prevPanRe := scp.Settings.Nyquist.PanRe
	nv.mouseDown(desktop.LeftMouseButton, 0, 450, 350)
	nv.dragged(40, -25, 490, 325)
	nv.mouseUp(desktop.LeftMouseButton, 0, 490, 325)
	assert.NotEqual(t, prevPanRe, scp.Settings.Nyquist.PanRe)

	nv.mouseDown(desktop.RightMouseButton, 0, 450, 350)
	assert.True(t, nv.showInspector)
	imgInsp := scp.nyquistRasterGenerator(900, 700)
	assert.NotNil(t, imgInsp)
	nv.mouseUp(desktop.RightMouseButton, 0, 450, 350)
	assert.False(t, nv.showInspector)

	// Switch to LightTheme and verify opaque white background, trace rendering, and inspector.
	scp.theme = Theme(settings.LightTheme)
	scp.Settings.Theme = settings.LightTheme
	scp.Settings.ChannelColorIndex = settings.LightChannel
	scp.resetNyquistView()
	nv.mouseDown(desktop.RightMouseButton, 0, 450, 350)
	imgLight := scp.nyquistRasterGenerator(900, 700)
	assert.NotNil(t, imgLight)
	outerLight := color.RGBAModel.Convert(imgLight.At(5, 5)).(color.RGBA)
	assert.Equal(t, color.RGBA{255, 255, 255, 255}, outerLight)
	chColLight := scp.Settings.Channels[1].Col[settings.LightChannel]
	foundChLightPixels := 0
	sigBoundsLight := scp.nyquistScopeSignalScreen.Bounds()
	for y := sigBoundsLight.Min.Y; y < sigBoundsLight.Max.Y; y++ {
		for x := sigBoundsLight.Min.X; x < sigBoundsLight.Max.X; x++ {
			c := color.NRGBAModel.Convert(scp.nyquistScopeSignalScreen.At(x, y)).(color.NRGBA)
			if c == chColLight {
				foundChLightPixels++
			}
		}
	}
	assert.Greater(t, foundChLightPixels, 20, "expected Nyquist locus pixels for ChB in LightTheme")
	nv.mouseUp(desktop.RightMouseButton, 0, 450, 350)

	// Voltage mode render check
	scp.Settings.Nyquist.UnitMode = settings.NyquistModeVoltage
	scp.resetNyquistView()
	imgVolt := scp.nyquistRasterGenerator(900, 700)
	assert.NotNil(t, imgVolt)
	assert.Equal(t, image.Rect(0, 0, 900, 700), imgVolt.Bounds())
}

func TestNyquistAutoScaleAndManualTransition(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()

	scp := &ScpDesc{
		App:          app,
		theme:        Theme(settings.DarkTheme),
		Settings:     settings.NewDefaultSettings(),
		channelCount: 2,
		bodeBuffers:  make([][]bodePoint, 2),
	}
	scp.nyquistTab = container.NewTabItem(tabNames[nyquistTabIndex], container.NewVBox())
	scp.controlTab = container.NewAppTabs(scp.nyquistTab)
	scp.nyquistRaster = scp.newNyquistScreenRaster(scp.nyquistRasterGenerator, nil)
	scp.Settings.Channels[0].Enabled = true
	scp.Settings.Channels[1].Enabled = true
	scp.nyquistRasterGenerator(900, 700)

	nv := scp.nyquistViewer.(*nyquistViewer)
	bounds := scp.nyquistScopeSignalScreen.Bounds()

	// 1. Attenuated curve auto-scaling: ChA (Ref) at 1+0j must not widen viewport to [-1, 1].
	scp.bodeBuffers[0] = []bodePoint{
		{targetFreq: 1000, freq: 1000, amp: 1000, refAmp: 1000, re: 1, im: 0, count: 1},
		{targetFreq: 5000, freq: 5000, amp: 1000, refAmp: 1000, re: 1, im: 0, count: 1},
	}
	scp.bodeBuffers[1] = []bodePoint{
		{targetFreq: 1000, freq: 1000, amp: 150, refAmp: 1000, re: 0.025, im: -0.15, count: 1},
		{targetFreq: 5000, freq: 5000, amp: 15, refAmp: 1000, re: 0.002, im: -0.015, count: 1},
	}
	series, _, unitMode := nv.collectSeries()
	vpAtten := nv.activeViewport(bounds, series, unitMode)
	assert.Greater(t, vpAtten.pxPerUnit, 1500.0, "expected attenuated curve to auto-scale tightly instead of [-1, 1]")

	// 2. Narrowband curve far from origin: center around (~0.50, ~-0.50) without including (0, 0).
	scp.bodeBuffers[1] = []bodePoint{
		{targetFreq: 1000, freq: 1000, amp: 700, refAmp: 1000, re: 0.48, im: -0.51, count: 1},
		{targetFreq: 1100, freq: 1100, amp: 700, refAmp: 1000, re: 0.52, im: -0.49, count: 1},
	}
	seriesNB, _, unitModeNB := nv.collectSeries()
	vpNB := nv.activeViewport(bounds, seriesNB, unitModeNB)
	assert.InDelta(t, 0.50, vpNB.centerRe, 0.03)
	assert.InDelta(t, -0.50, vpNB.centerIm, 0.03)

	// 3. Zero-jump manual viewport materialization.
	pxBefore, pyBefore := vpNB.toPixel(0.5, -0.5)
	nv.materializeManualViewport(bounds)
	assert.False(t, scp.Settings.Nyquist.AutoScale)
	vpManual := nv.activeViewport(bounds, seriesNB, unitModeNB)
	pxAfter, pyAfter := vpManual.toPixel(0.5, -0.5)
	assert.InDelta(t, float64(pxBefore), float64(pxAfter), 0.5)
	assert.InDelta(t, float64(pyBefore), float64(pyAfter), 0.5)
}

func TestNyquistEndToEnd_DemoMode(t *testing.T) {
	app := test.NewApp()
	defer app.Quit()
	w := app.NewWindow("NyquistDemoTest")
	w.Resize(fyne.NewSize(1280, 800))

	con := genericps.NewConnection()
	var err error
	con.Handle, err = genericps.OpenDemo(con, genericps.DemoId)
	if err != nil {
		t.Fatalf("OpenDemo failed: %v", err)
	}
	con.ID = genericps.DemoId

	cfg := settings.NewDefaultSettings()
	cfg.Window.Function = ftTabIndex
	cfg.Channels[0].Enabled = true
	cfg.Channels[1].Enabled = true
	cfg.Channels[1].RlcFilter.Enabled = true
	cfg.Channels[1].RlcFilter.GeneratorSource = genericps.ChA
	cfg.Channels[1].RlcFilter.Type = "Lowpass RC"
	cfg.Channels[1].RlcFilter.R = 1
	cfg.Channels[1].RlcFilter.RUnit = "kΩ"
	cfg.Channels[1].RlcFilter.C = 100
	cfg.Channels[1].RlcFilter.CUnit = "nF"
	cfg.DemoGenPanel[0].On = true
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

	_ = scp.psControl.SetDemoRlcFilter(genericps.ChB, genericps.ChA, true, "Lowpass RC", 1, "kΩ", 0, "mH", 100, "nF", 1.0)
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

	assert.GreaterOrEqual(t, len(chBPts), 2, "expected demo Nyquist sweep to record ChB complex points")
	if len(chBPts) > 0 {
		// RC lowpass phase lag lies in Quadrant IV (re > 0, im < 0, mag <= 1.05).
		last := chBPts[len(chBPts)-1]
		assert.Greater(t, last.re, 0.0)
		assert.Less(t, last.im, 0.0)
		assert.LessOrEqual(t, last.mag, 1.05)
	}

	img := scp.nyquistRasterGenerator(900, 700)
	assert.NotNil(t, img)
}
