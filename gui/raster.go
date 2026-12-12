package gui

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

const (
	scrollDelta = 10
	xSnapValue  = 100
)

var (
	chaColor   = color.RGBA{100, 180, 255, 255}
	blue       = color.RGBA{0, 0, 255, 255}
	green      = color.RGBA{0, 255, 0, 255}
	red        = color.RGBA{255, 0, 0, 255}
	yellow     = color.RGBA{255, 255, 0, 255}
	cyan       = color.RGBA{0, 255, 255, 255}
	lightGreen = color.RGBA{64, 200, 64, 255}
	background = color.RGBA{5, 5, 5, 255}
	white      = color.RGBA{255, 255, 255, 255}
	black      = color.RGBA{0, 0, 0, 255}
	gray       = color.RGBA{50, 50, 50, 255}
)

const (
	fontSize            = 20
	defaultLeftMargin   = 30.0
	defaultTopMargin    = 10.0
	defaultRightMargin  = 32.0
	defaultBottomMargin = 50.0
	defaultTimeMargin   = defaultBottomMargin - 8
	numberOfDivs        = 10
	minOffset           = -1e-32
)

type (
	rasterImage draw.RGBA64Image
	// the screen widget contains drawable elements
	rasterPartition struct {
		img         rasterImage
		imgRect     image.Rectangle
		refreshFlag bool
	}
	drawer interface {
		setRect(imgRect image.Rectangle)
		rect() (imgRect image.Rectangle)
		enableRefresh()
		disableRefresh()
		refresh() bool
		draw()
	}
	cursorable interface {
		cursor(x, y float32) (desktop.Cursor, bool)
	}
	mouser interface {
		mouseDown(button desktop.MouseButton, modifier fyne.KeyModifier, x, y float32)
		mouseUp(button desktop.MouseButton, modifier fyne.KeyModifier, x, y float32)
		mouseMoved(x, y float32)
	}
	scroller interface {
		scrolled(delta, x, y float32)
	}
	dragger interface {
		dragged(dx, dy, x, y float32)
	}
	keyer interface {
		typedKey(x, y float32, keyName fyne.KeyName)
	}
	screenRaster struct {
		mouseIn        bool
		dragging       bool
		mouseX, mouseY float32
		disableInput   bool
		widget.BaseWidget
		Window     fyne.Window
		raster     *canvas.Raster
		min        fyne.Size
		scp        *ScpDesc
		isDft      bool
		isFv       bool
		isFf       bool
		isNyquist  bool
		isTimeZoom bool
	}
)

func (scr *screenRaster) fullScreenImage() rasterImage {
	if scr.isDft {
		return scr.scp.dftScopeFullScreen
	}
	if scr.isFv {
		return scr.scp.fvScopeFullScreen
	}
	if scr.isFf {
		return scr.scp.ffScopeFullScreen
	}
	if scr.isNyquist {
		return scr.scp.nyquistScopeFullScreen
	}
	if scr.isTimeZoom {
		return scr.scp.timeZoomScopeFullScreen
	}
	return scr.scp.ftScopeFullScreen
}

func (scr *screenRaster) Drawers() []drawer {
	if scr.isDft {
		return scr.scp.dftDrawers
	}
	if scr.isFv {
		return scr.scp.fvDrawers
	}
	if scr.isFf {
		return scr.scp.ffDrawers
	}
	if scr.isNyquist {
		return scr.scp.nyquistDrawers
	}
	if scr.isTimeZoom {
		return scr.scp.timeZoomDrawers
	}
	return scr.scp.ftDrawers
}

func (scrPart *rasterPartition) enableRefresh() {
	scrPart.refreshFlag = true
}
func (scrPart *rasterPartition) disableRefresh() {
	scrPart.refreshFlag = false
}
func (scrPart *rasterPartition) refresh() bool {
	return scrPart.refreshFlag
}
func (scrPart *rasterPartition) setRect(imgRect image.Rectangle) {
	scrPart.imgRect = imgRect
}
func (scrPart *rasterPartition) rect() (imgRect image.Rectangle) {
	return scrPart.imgRect
}

func (scp *ScpDesc) newScopeScreen(imgSize image.Point) rasterImage {
	p := image.NewRGBA(image.Rectangle{image.Point{0, 0}, imgSize})
	return p
}

func snapN(v float32, snap float32) float32 {
	v = snap * v
	v = float32(math.Round(float64(v))) / snap
	return v
}

func (raster *screenRaster) Tapped(event *fyne.PointEvent) {
}

func (raster *screenRaster) TappedSecondary(event *fyne.PointEvent) {
}
func (raster *screenRaster) MouseIn(event *desktop.MouseEvent) {
	if raster.disableInput || !raster.Visible() {
		return
	}
	if canvas := raster.Window.Canvas(); canvas != nil {
		canvas.Focus(raster)
	}
	raster.mouseIn = true
	raster.mouseX = event.Position.X
	raster.mouseY = event.Position.Y
	if raster.scp != nil {
		raster.scp.UpdateMousePos(event.Position.X, event.Position.Y)
	}
}
func (raster *screenRaster) MouseMoved(event *desktop.MouseEvent) {
	if raster.disableInput {
		return
	}
	raster.mouseX = event.Position.X
	raster.mouseY = event.Position.Y
	drawers := raster.Drawers()
	for i := range drawers {
		switch m := drawers[i].(type) {
		case mouser:
			m.mouseMoved(event.Position.X, event.Position.Y)
		}
	}
	if raster.scp != nil {
		raster.scp.UpdateMousePos(event.Position.X, event.Position.Y)
	}
}

func (raster *screenRaster) LeftMouseDown(event *desktop.MouseEvent) {
	raster.leftMouseDown(event, true)
}

func (raster *screenRaster) leftMouseDown(event *desktop.MouseEvent, refresh bool) {
	if raster.disableInput {
		return
	}
	raster.mouseX = event.Position.X
	raster.mouseY = event.Position.Y
	x := int(math.Round(float64(event.Position.X)))
	y := int(math.Round(float64(event.Position.Y)))
	p := image.Point{X: x, Y: y}

	if !raster.isFv && !raster.isFf && !raster.isNyquist {
		for channelIndex := range raster.scp.channelViewers {
			channelViewer := &raster.scp.channelViewers[channelIndex]
			if raster.isDft {
				channelViewer.dftDisplayOffsetFraction = raster.scp.offsetNToDftY(channelViewer.dftDisplayOffsetInt)
			} else {
				channelViewer.displayOffsetFraction = raster.scp.offsetNToFtY(channelViewer.displayOffsetInt)
			}
		}
		for i := range raster.scp.Settings.VirtualChannels {
			if raster.isDft {
				if i < len(raster.scp.dftVChannelLabels) {
					raster.scp.dftVChannelLabels[i].displayOffsetFraction = raster.scp.offsetNToDftY(raster.scp.Settings.VirtualChannels[i].DftDisplayVOffset)
				}
			} else {
				if i < len(raster.scp.ftVChannelLabels) {
					raster.scp.ftVChannelLabels[i].displayOffsetFraction = raster.scp.offsetNToFtY(raster.scp.Settings.VirtualChannels[i].DisplayVOffset)
				}
			}
		}
		for channelIndex := range raster.scp.channelViewers {
			channel := &raster.scp.Settings.Channels[channelIndex]
			channelViewer := &raster.scp.channelViewers[channelIndex]
			if channel.Enabled {
				if raster.isDft {
					bounds := channelViewer.dftLabel.rect()
					if p.In(bounds) {
						raster.scp.displayMovedDivs = int(channelIndex) + 1
						channelViewer.dftLabel.enableRefresh()
						break
					}
				} else {
					bounds := channelViewer.label.imgRect.Bounds()
					if p.In(bounds) {
						raster.scp.displayMovedDivs = int(channelIndex) + 1
						channelViewer.label.enableRefresh()
						break
					}
				}
			}
		}
		for vChannelIndex := range raster.scp.Settings.VirtualChannels {
			vch := &raster.scp.Settings.VirtualChannels[vChannelIndex]
			if vch.Enabled {
				if raster.isDft && vChannelIndex < len(raster.scp.dftVChannelLabels) {
					bounds := raster.scp.dftVChannelLabels[vChannelIndex].rect()
					if p.In(bounds) {
						raster.scp.displayMovedDivs = int(raster.scp.channelCount) + vChannelIndex + 1
						raster.scp.dftVChannelLabels[vChannelIndex].enableRefresh()
						break
					}
				} else if !raster.isDft && vChannelIndex < len(raster.scp.ftVChannelLabels) {
					bounds := raster.scp.ftVChannelLabels[vChannelIndex].rect()
					if p.In(bounds) {
						raster.scp.displayMovedDivs = int(raster.scp.channelCount) + vChannelIndex + 1
						raster.scp.ftVChannelLabels[vChannelIndex].enableRefresh()
						break
					}
				}
			}
		}
	}
	if refresh {
		raster.Refresh()
	}
}

func (raster *screenRaster) MouseDown(event *desktop.MouseEvent) {
	if raster.disableInput {
		return
	}
	raster.dragging = true
	raster.mouseX = event.Position.X
	raster.mouseY = event.Position.Y
	switch {
	case event.Button == desktop.RightMouseButton:
		raster.Refresh()
	case event.Button == desktop.LeftMouseButton:
		raster.leftMouseDown(event, true)
	default:
		raster.Refresh()
	}
	drawers := raster.Drawers()
	for i := range drawers {
		switch m := drawers[i].(type) {
		case mouser:
			m.mouseDown(event.Button, event.Modifier, event.Position.X, event.Position.Y)
		}
	}
}

func (raster *screenRaster) MouseUp(event *desktop.MouseEvent) {
	if raster.disableInput {
		return
	}
	raster.dragging = false
	raster.mouseX = event.Position.X
	raster.mouseY = event.Position.Y
	raster.scp.displayMovedDivs = 0
	drawers := raster.Drawers()
	for i := range drawers {
		switch m := drawers[i].(type) {
		case mouser:
			m.mouseUp(event.Button, event.Modifier, event.Position.X, event.Position.Y)
		}
	}
	raster.Refresh()
}

func (raster *screenRaster) MouseOut() {
	if raster.disableInput {
		return
	}
	raster.mouseIn = false
	if raster.scp != nil {
		raster.scp.ResetMousePos()
	}
}

func (raster *screenRaster) DragEnd() {
	if raster.disableInput {
		return
	}
	raster.dragging = false
	raster.scp.displayMovedDivs = 0
	drawers := raster.Drawers()
	for i := range drawers {
		switch m := drawers[i].(type) {
		case mouser:
			m.mouseUp(desktop.RightMouseButton, 0, raster.mouseX, raster.mouseY)
			m.mouseUp(desktop.LeftMouseButton, 0, raster.mouseX, raster.mouseY)
		}
	}
	raster.Refresh()
}
func (raster *screenRaster) TypedKey(k *fyne.KeyEvent) {
	if raster.disableInput {
		return
	}
	drawers := raster.Drawers()
	for i := range drawers {
		switch m := drawers[i].(type) {
		case keyer:
			m.typedKey(raster.mouseX, raster.mouseY, k.Name)
		}
	}
}
func (raster *screenRaster) TypedRune(r rune) {
}

func (raster *screenRaster) FocusGained() {
}

func (raster *screenRaster) FocusLost() {
}

func (raster *screenRaster) TypedShortcut(r fyne.Shortcut) {
}

func (raster *screenRaster) KeyUp(k *fyne.KeyEvent) {
	if raster.disableInput {
		return
	}
	if k.Name == desktop.KeyShiftLeft || k.Name == desktop.KeyShiftRight {
		drawers := raster.Drawers()
		for i := range drawers {
			switch m := drawers[i].(type) {
			case mouser:
				m.mouseUp(desktop.RightMouseButton, 0, raster.mouseX, raster.mouseY)
			}
		}
	}
}
func (raster *screenRaster) KeyDown(k *fyne.KeyEvent) {
}

func (raster *screenRaster) Disable() {
}

func (raster *screenRaster) Enable() {
}

func (raster *screenRaster) Disabled() bool {
	return false
}

func (raster *screenRaster) AcceptsTab() bool {
	return false
}

func (raster *screenRaster) Cursor() desktop.Cursor {
	if raster.disableInput {
		return desktop.DefaultCursor
	}
	drawers := raster.Drawers()
	for i := range drawers {
		switch m := drawers[i].(type) {
		case cursorable:
			cp, ok := m.cursor(raster.mouseX, raster.mouseY)
			if ok {
				return cp
			}
		}
	}
	return desktop.DefaultCursor
}

var _ fyne.Disableable = (*screenRaster)(nil)
var _ fyne.Draggable = (*screenRaster)(nil)
var _ fyne.Focusable = (*screenRaster)(nil)
var _ fyne.Tappable = (*screenRaster)(nil)
var _ fyne.Widget = (*screenRaster)(nil)
var _ desktop.Mouseable = (*screenRaster)(nil)
var _ desktop.Keyable = (*screenRaster)(nil)
var _ fyne.Tabbable = (*screenRaster)(nil)

func (raster *screenRaster) Scrolled(event *fyne.ScrollEvent) {
	if raster.disableInput {
		return
	}
	raster.mouseX = event.Position.X
	raster.mouseY = event.Position.Y
	x := event.Position.X
	y := event.Position.Y
	dy := float32(scrollDelta)

	// Adjust for scale to keep movement proportional to pixels
	if raster.Size().Width > 0 {
		if img := raster.fullScreenImage(); img != nil {
			scaleX := float32(img.Bounds().Dx()) / raster.Size().Width
			if !math.IsNaN(float64(scaleX)) && !math.IsInf(float64(scaleX), 0) {
				dy *= scaleX
			}
		}
	}

	if event.Scrolled.DY < 0 { // DY is 25 since fyne.io/fyne/v2 v2.4.2
		dy = -dy
	}
	drawers := raster.Drawers()
	for i := range drawers {
		switch m := drawers[i].(type) {
		case scroller:
			m.scrolled(dy, x, y)
		}
	}
}

func (raster *screenRaster) Dragged(event *fyne.DragEvent) {
	if raster.disableInput {
		return
	}
	if !raster.dragging {
		raster.dragging = true
		startPos := fyne.NewPos(event.Position.X-event.Dragged.DX, event.Position.Y-event.Dragged.DY)
		me := &desktop.MouseEvent{
			PointEvent: fyne.PointEvent{Position: startPos},
			Button:     desktop.LeftMouseButton,
		}
		raster.leftMouseDown(me, false)
		for i := range raster.Drawers() {
			if m, ok := raster.Drawers()[i].(mouser); ok {
				m.mouseDown(desktop.LeftMouseButton, 0, startPos.X, startPos.Y)
			}
		}
	}
	raster.mouseX = event.Position.X
	raster.mouseY = event.Position.Y
	x := event.Position.X
	y := event.Position.Y
	dx := event.Dragged.DX
	dy := event.Dragged.DY

	// Adjust for scale to keep movement proportional to pixels
	if raster.Size().Width > 0 {
		if img := raster.fullScreenImage(); img != nil {
			scaleX := float32(img.Bounds().Dx()) / raster.Size().Width
			if !math.IsNaN(float64(scaleX)) && !math.IsInf(float64(scaleX), 0) {
				dx *= scaleX
				dy *= scaleX
			}
		}
	}

	drawers := raster.Drawers()
	for i := range drawers {
		switch m := drawers[i].(type) {
		case dragger:
			m.dragged(dx, dy, x, y)
		}
	}
}

func (scp *ScpDesc) newScreenRaster(generate func(w, h int) image.Image, window fyne.Window, isDft, isFv, isFf, isTimeZoom bool) (scr *screenRaster) {
	scr = &screenRaster{raster: canvas.NewRaster(generate), Window: window, scp: scp, isDft: isDft, isFv: isFv, isFf: isFf, isTimeZoom: isTimeZoom}
	scr.ExtendBaseWidget(scr)
	return scr
}

func (scp *ScpDesc) newNyquistScreenRaster(generate func(w, h int) image.Image, window fyne.Window) (scr *screenRaster) {
	scr = &screenRaster{raster: canvas.NewRaster(generate), Window: window, scp: scp, isNyquist: true}
	scr.ExtendBaseWidget(scr)
	return scr
}

type (
	screenRasterRenderer struct {
		bg *canvas.Raster
	}
)

func (r *screenRaster) CreateRenderer() fyne.WidgetRenderer {
	if r.scp != nil && r.scp.isMobileLayout() {
		r.min = fyne.Size{Width: 200, Height: 120}
	} else {
		r.min = fyne.Size{Width: 400, Height: 200}
	}
	return &screenRasterRenderer{bg: canvas.NewRaster(r.raster.Generator)}
}

func (r *screenRaster) MinSize() fyne.Size {
	return r.min
}

func (r *screenRasterRenderer) Refresh() {
	fyne.Do(func() {
		canvas.Refresh(r.bg)
	})
}

func (r *screenRasterRenderer) Destroy() {
}

func (r *screenRasterRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
}

func (r *screenRasterRenderer) MinSize() fyne.Size {
	return r.MinSize()
}

func (r *screenRasterRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.bg}
}
