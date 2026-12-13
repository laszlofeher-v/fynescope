package gui

import (
	"fynescope/settings"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type genericDrawImage struct {
	inner *image.RGBA
}

func (g *genericDrawImage) ColorModel() color.Model { return g.inner.ColorModel() }
func (g *genericDrawImage) Bounds() image.Rectangle { return g.inner.Bounds() }
func (g *genericDrawImage) At(x, y int) color.Color { return g.inner.At(x, y) }
func (g *genericDrawImage) Set(x, y int, c color.Color) {
	g.inner.Set(x, y, c)
}

var _ draw.Image = (*genericDrawImage)(nil)

func TestDrawLineFastPathMatchesFallback(t *testing.T) {
	rect := image.Rect(10, 5, 110, 85)
	cases := []struct {
		name           string
		x0, y0, x1, y1 float32
		col            color.Color
	}{
		{"horizontal", 20, 25, 95, 25, color.NRGBA{R: 255, G: 120, B: 30, A: 255}},
		{"horizontal_rev", 95, 30, 20, 30, color.RGBA{R: 10, G: 200, B: 40, A: 255}},
		{"vertical", 40, 10, 40, 75, color.RGBA{R: 80, G: 90, B: 250, A: 255}},
		{"vertical_rev", 45, 75, 45, 10, color.RGBA{R: 80, G: 90, B: 250, A: 255}},
		{"diagonal", 12, 8, 98, 79, color.NRGBA{R: 200, G: 50, B: 180, A: 180}},
		{"clipped", -20, -10, 140, 100, color.RGBA{R: 255, G: 255, B: 0, A: 255}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fast := image.NewRGBA(rect)
			slow := &genericDrawImage{inner: image.NewRGBA(rect)}

			require.NoError(t, drawLine(fast, tc.x0, tc.y0, tc.x1, tc.y1, tc.col))
			require.NoError(t, drawLine(slow, tc.x0, tc.y0, tc.x1, tc.y1, tc.col))

			assert.Equal(t, slow.inner.Pix, fast.Pix)
		})
	}
}

func TestDrawFtDivisionsPreservesReferenceGrid(t *testing.T) {
	full := image.NewRGBA(image.Rect(0, 0, 200, 120))
	sigBounds := image.Rect(30, 10, 170, 90)
	sig := full.SubImage(sigBounds).(draw.RGBA64Image)

	cfg := settings.NewDefaultSettings()
	scp := &ScpDesc{
		Settings:            cfg,
		theme:               Theme(settings.DarkTheme),
		ftScopeFullScreen:   full,
		ftScopeSignalScreen: sig,
		channelCount:        2,
		channelViewers:      make([]channelViewerDesc, 2),
		displayMovedDivs:    1, // dragging ChA
	}
	scp.channelViewers[0].displayOffsetInt = 2
	scp.setFtVDivsY()
	scp.setFtHDivsX()

	scp.drawFtDivisions()

	// Reference gray horizontal center line (index 5) must still exist even with moved offset!
	refY := int(math.Round(float64(scp.ftDivsY[5])))
	hasGray := false
	for x := sigBounds.Min.X; x < sigBounds.Max.X; x++ {
		if full.RGBAAt(x, refY) == gray {
			hasGray = true
			break
		}
	}
	assert.True(t, hasGray, "expected gray reference grid to remain visible while dragging channel offset")

	// Shifted channel-colored line must also be drawn.
	shiftedY := int(math.Round(float64(scp.ftDivsY[5]) + scp.offsetNToFtY(2)))
	chCol := color.RGBAModel.Convert(cfg.Channels[0].Col[cfg.ChannelColorIndex]).(color.RGBA)
	hasChCol := false
	for x := sigBounds.Min.X; x < sigBounds.Max.X; x++ {
		if full.RGBAAt(x, shiftedY) == chCol {
			hasChCol = true
			break
		}
	}
	assert.True(t, hasChCol, "expected shifted channel-colored grid line to be drawn")
}

func TestSaveSettingsDebounceAndNow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	cfg := settings.NewDefaultSettings()
	scp := &ScpDesc{
		Settings:        cfg,
		SettingFileName: path,
	}

	scp.SaveSettings()
	cfg.Time.TimeDiv = "5"
	scp.SaveSettings()

	// Immediate flush should stop debounce timer and persist latest value right away.
	scp.SaveSettingsNow()
	_, err := os.Stat(path)
	require.NoError(t, err)

	loaded, err := settings.Load(path)
	require.NoError(t, err)
	assert.Equal(t, "5", loaded.Time.TimeDiv)

	// Wait past debounce window to ensure no race/error from stopped timer.
	time.Sleep(50 * time.Millisecond)
}

func TestFtTargetScreenWidthMobile(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("test")
	defer w.Close()

	// High-DPI mobile signal image (2100 px wide)
	sig := image.NewRGBA(image.Rect(0, 0, 2101, 600))
	scp := &ScpDesc{
		Window:              w,
		Settings:            settings.NewDefaultSettings(),
		ftScopeSignalScreen: sig,
		MobileMode:          true,
	}
	mobWidth := scp.ftTargetScreenWidth(1.0)
	assert.LessOrEqual(t, mobWidth, 900.0)
	assert.GreaterOrEqual(t, mobWidth, 640.0)

	scp.MobileMode = false
	deskWidth := scp.ftTargetScreenWidth(1.0)
	if !scp.isMobileLayout() {
		assert.Equal(t, 2100.0, deskWidth)
	}
}

func TestIsWindowOpenControl(t *testing.T) {
	windowControls := []string{
		"timeZoomButton",
		"extGenUndockBtn",
		"filterUndockBtn",
		"awgPatternGenBtn",
		"demoGenUndockBtnMain",
	}
	for _, name := range windowControls {
		assert.True(t, isWindowOpenControl(name), "expected %q to be treated as window-opening control", name)
	}

	regularControls := []string{"ftFunc", "runblockButton", "extGenFreqId", ""}
	for _, name := range regularControls {
		assert.False(t, isWindowOpenControl(name), "did not expect %q to be treated as window-opening control", name)
	}
}
