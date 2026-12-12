package gui

import (
	"fmt"
	"fynescope/control"
	"fynescope/genericps"
	"fynescope/settings"
	"image"
	"image/color"
	"image/draw"
	"log/slog"
	"math"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
)

const (
	e15 = 1e15
)

type (
	signalViewer struct {
		rasterPartition
		scp            *ScpDesc
		mouseX, mouseY float32

		inspectorLastX, inspectorLastY float32
		inspectorSumV                  []float32
		inspectorSumVCur               []float32
		inspectorSamples               int
		inspectorLastUpdate            time.Time
		inspectorDispV                 []float32
		inspectorDispVCur              []float32
		// cached scratch slices reused every drawInspector call to avoid per-frame allocs
		instV             []float32
		instVCur          []float32
		isTimeZoom        bool
		isDraggingZoomBox bool

		// Reference point state for interval measurement
		showInspector bool
		refActive     bool
		refDragging   bool
		refX, refY    float32
		refTime       float64
		refVolts      []float32
	}
)

var (
	savedW float64
)

func newSignalViewer(img rasterImage, imgRect image.Rectangle,
	scp *ScpDesc, isTimeZoom bool) *signalViewer {
	sv := &signalViewer{rasterPartition: rasterPartition{img: img, imgRect: imgRect, refreshFlag: true},
		scp: scp, isTimeZoom: isTimeZoom}
	return sv
}

func (sv *signalViewer) mouseIn(x, y float32) bool {
	p := image.Point{X: int(math.Round(float64(x))), Y: int(math.Round(float64(y)))}
	if p.In(sv.imgRect) {
		return true
	}
	return false
}

func (sv *signalViewer) mouseDown(button desktop.MouseButton, modifier fyne.KeyModifier, x, y float32) {
	if sv.isTimeZoom && button == desktop.LeftMouseButton && sv.mouseIn(x, y) {
		bounds := sv.scp.timeZoomScopeSignalScreen.Bounds()
		w := float64(bounds.Dx() - 1)
		if w <= 0 {
			w = 1
		}
		ratio := sv.scp.maxScreenTime / sv.scp.timeZoomMaxScreenTime
		if ratio < 1.0 {
			pixelOffset := w * sv.scp.timeZoomBoxOffset / sv.scp.timeZoomMaxScreenTime
			leftEdge := float32(float64(bounds.Min.X) + pixelOffset)
			rightEdge := float32(float64(bounds.Min.X) + pixelOffset + w*ratio)

			// If click is within the zoom box bounds (with some margin), start dragging
			margin := float32(10.0)
			if x >= leftEdge-margin && x <= rightEdge+margin {
				sv.isDraggingZoomBox = true
			} else {
				// Center box on click
				sv.isDraggingZoomBox = true
				boxCenterPixel := (leftEdge + rightEdge) / 2
				dt := float64(x-boxCenterPixel) * sv.scp.timeZoomMaxScreenTime / w
				sv.scp.addTimeZoomBoxOffset(dt)
				sv.scp.clearAllFtPersistentLayers()
				sv.scp.clearAllDftPersistentLayers()
				if sv.scp.ftBottomLabelViewer != nil {
					sv.scp.ftBottomLabelViewer.enableRefresh()
				}
				sv.scp.refreshRasters()
			}
		}
	} else if button == desktop.RightMouseButton && sv.mouseIn(x, y) {
		if modifier&fyne.KeyModifierShift != 0 {
			sv.refActive = true
			sv.refDragging = true
			sv.refX = x
			sv.refY = y
		} else {
			sv.showInspector = true
		}
		sv.mouseX = x
		sv.mouseY = y
		sv.enableRefresh()
		canvas.Refresh(sv.scp.ftRaster)
	}
}

func (sv *signalViewer) typedKey(x, y float32, keyName fyne.KeyName) {
	if keyName == fyne.KeyDelete && sv.mouseIn(x, y) {
		sv.refActive = false
		sv.enableRefresh()
		canvas.Refresh(sv.scp.ftRaster)
	}
}

func (sv *signalViewer) mouseUp(button desktop.MouseButton, modifier fyne.KeyModifier, x, y float32) {
	if button == desktop.RightMouseButton {
		sv.showInspector = false
		sv.refDragging = false
		sv.enableRefresh()
		canvas.Refresh(sv.scp.ftRaster)
		return
	}
	if sv.isTimeZoom && button == desktop.LeftMouseButton {
		sv.isDraggingZoomBox = false
	}
}

func (sv *signalViewer) mouseMoved(x, y float32) {
	if sv.showInspector {
		sv.mouseX = x
		sv.mouseY = y
		// Clamp to signal viewer bounds
		if sv.mouseX < float32(sv.imgRect.Min.X) {
			sv.mouseX = float32(sv.imgRect.Min.X)
		}
		if sv.mouseX > float32(sv.imgRect.Max.X-1) { // -1 because it's the last pixel
			sv.mouseX = float32(sv.imgRect.Max.X - 1)
		}
		if sv.mouseY < float32(sv.imgRect.Min.Y) {
			sv.mouseY = float32(sv.imgRect.Min.Y)
		}
		if sv.mouseY > float32(sv.imgRect.Max.Y-1) {
			sv.mouseY = float32(sv.imgRect.Max.Y - 1)
		}
		sv.enableRefresh()
		canvas.Refresh(sv.scp.ftRaster)
	} else if sv.refDragging {
		sv.refX = x
		sv.refY = y
		// Clamp to signal viewer bounds
		if sv.refX < float32(sv.imgRect.Min.X) {
			sv.refX = float32(sv.imgRect.Min.X)
		}
		if sv.refX > float32(sv.imgRect.Max.X-1) { // -1 because it's the last pixel
			sv.refX = float32(sv.imgRect.Max.X - 1)
		}
		if sv.refY < float32(sv.imgRect.Min.Y) {
			sv.refY = float32(sv.imgRect.Min.Y)
		}
		if sv.refY > float32(sv.imgRect.Max.Y-1) {
			sv.refY = float32(sv.imgRect.Max.Y - 1)
		}
		sv.enableRefresh()
		canvas.Refresh(sv.scp.ftRaster)
	}
}

func (sv *signalViewer) dragged(dx, dy, x, y float32) {
	if sv.isTimeZoom && sv.isDraggingZoomBox {
		bounds := sv.scp.timeZoomScopeSignalScreen.Bounds()
		w := float64(bounds.Dx() - 1)
		if w <= 0 {
			w = 1
		}
		dt := float64(dx) * sv.scp.timeZoomMaxScreenTime / w
		sv.scp.addTimeZoomBoxOffset(dt)
		sv.scp.clearAllFtPersistentLayers()
		sv.scp.clearAllDftPersistentLayers()
		if sv.scp.ftBottomLabelViewer != nil {
			sv.scp.ftBottomLabelViewer.enableRefresh()
		}
		sv.scp.refreshRasters()
	} else if sv.showInspector {
		sv.mouseX = x
		sv.mouseY = y
		if sv.mouseX < float32(sv.imgRect.Min.X) {
			sv.mouseX = float32(sv.imgRect.Min.X)
		}
		if sv.mouseX > float32(sv.imgRect.Max.X-1) {
			sv.mouseX = float32(sv.imgRect.Max.X - 1)
		}
		if sv.mouseY < float32(sv.imgRect.Min.Y) {
			sv.mouseY = float32(sv.imgRect.Min.Y)
		}
		if sv.mouseY > float32(sv.imgRect.Max.Y-1) {
			sv.mouseY = float32(sv.imgRect.Max.Y - 1)
		}
		sv.enableRefresh()
		canvas.Refresh(sv.scp.ftRaster)
	} else if sv.refDragging {
		sv.refX = x
		sv.refY = y
		if sv.refX < float32(sv.imgRect.Min.X) {
			sv.refX = float32(sv.imgRect.Min.X)
		}
		if sv.refX > float32(sv.imgRect.Max.X-1) {
			sv.refX = float32(sv.imgRect.Max.X - 1)
		}
		if sv.refY < float32(sv.imgRect.Min.Y) {
			sv.refY = float32(sv.imgRect.Min.Y)
		}
		if sv.refY > float32(sv.imgRect.Max.Y-1) {
			sv.refY = float32(sv.imgRect.Max.Y - 1)
		}
		sv.enableRefresh()
		canvas.Refresh(sv.scp.ftRaster)
	}
}

func (sv *signalViewer) draw() {
	if !sv.scp.shouldDrawRaster(ftTabIndex) && !sv.isTimeZoom {
		return
	}
	var bounds image.Rectangle
	if sv.isTimeZoom {
		bounds = sv.scp.timeZoomScopeSignalScreen.Bounds()
	} else {
		bounds = sv.scp.ftScopeSignalScreen.Bounds()
	}
	h := float64(bounds.Dy())
	w := float64(bounds.Dx() - 1)
	if w <= 0 {
		w = 1
	}
	if sv.isTimeZoom {
		sv.scp.drawTzDivisions()
	} else {
		sv.scp.drawFtDivisions()
	}
	zeroOffset := bounds.Min.Y + bounds.Dy()/2

	maxScreenTime := sv.scp.maxScreenTime
	if sv.isTimeZoom {
		maxScreenTime = sv.scp.timeZoomMaxScreenTime
	}

	if sv.scp.triggerSettingMsg.Mode == control.ETS {
		etsDx := float64(w) / (maxScreenTime * 1e15)
		sv.drawETS(w, h, bounds, zeroOffset, etsDx)
	} else {
		deltaT := (w / maxScreenTime) * sv.scp.controlSamplingTimeInterval
		sv.drawNormal(w, h, bounds, zeroOffset, deltaT)
	}

	if (sv.showInspector || sv.refActive) && !sv.isTimeZoom {
		sv.drawInspector(w, h, bounds)
	}

	if sv.isTimeZoom {
		// Draw vertical lines where the main window starts and ends.
		ratio := sv.scp.maxScreenTime / sv.scp.timeZoomMaxScreenTime
		if ratio < 1.0 { // Only draw if zoomed in
			pixelOffset := w * sv.scp.timeZoomBoxOffset / sv.scp.timeZoomMaxScreenTime
			leftEdge := float64(bounds.Min.X) + pixelOffset
			rightEdge := leftEdge + w*ratio
			c := sv.scp.theme.Color(theme.ColorNameForeground, 0)
			drawLine(sv.scp.timeZoomScopeSignalScreen.(draw.Image), float32(leftEdge+1), float32(bounds.Min.Y), float32(leftEdge+1), float32(bounds.Max.Y), c)
			drawLine(sv.scp.timeZoomScopeSignalScreen.(draw.Image), float32(rightEdge), float32(bounds.Min.Y), float32(rightEdge), float32(bounds.Max.Y), c)
		}
	}
	sv.scp.drawDecode(sv.img, bounds, w, zeroOffset, sv.isTimeZoom)
}

func (sv *signalViewer) drawETS(w, h float64, bounds image.Rectangle, zeroOffset int, etsDx float64) {
	fMinY := float64(bounds.Min.Y)
	fMaxY := float64(bounds.Max.Y)
	fMinX := float64(bounds.Min.X)
	fMaxX := float64(bounds.Max.X)
	maxScreenTime := sv.scp.maxScreenTime
	if sv.isTimeZoom {
		maxScreenTime = sv.scp.timeZoomMaxScreenTime
	}
	unit := (w) / float64(maxScreenTime)
	for channelIndex := range sv.scp.channelViewers {
		channelViewer := &sv.scp.channelViewers[channelIndex]
		channel := &sv.scp.Settings.Channels[channelIndex]
		if len(sv.scp.displayBuffers) > 0 {
			displayBuffer := sv.scp.displayBuffers[channelIndex]
			if len(displayBuffer) > 0 && channel.Enabled {
				yScale := h / float64((2.0 * genericps.RangeValuesMv[channel.VRange]))
				col := channel.Col[sv.scp.Settings.ChannelColorIndex]
				yOffset := float64(0)
				if channelViewer.displayOffsetInt != 0 {
					yOffset = sv.scp.offsetNToFtY(channel.DisplayVOffset)
				}

				var targetImg draw.Image = sv.scp.ftScopeSignalScreen.(draw.Image)
				if sv.isTimeZoom {
					targetImg = sv.scp.timeZoomScopeSignalScreen.(draw.Image)
				}
				if channel.Persistence {
					if !sv.isTimeZoom {
						if sv.scp.ftPersistentLayers[channelIndex] == nil || sv.scp.ftPersistentLayers[channelIndex].Bounds() != bounds {
							sv.scp.ftPersistentLayers[channelIndex] = image.NewRGBA(bounds)
						}
						targetImg = sv.scp.ftPersistentLayers[channelIndex]
					}
				}

				etsDrawDot := func() {
					startX := float64(bounds.Min.X)
					if !sv.isTimeZoom {
						startX -= sv.scp.timeZoomBoxOffset * unit
					}
					offsetFloat := float64(zeroOffset) + yOffset
					s := displayBuffer[0]
					if channel.Inverted {
						s = -s
					}
					for i := 1; i < len(sv.scp.etsBuffer) && i < len(displayBuffer); i = i + 1 {
						s := displayBuffer[i]
						if channel.Inverted {
							s = -s
						}
						y := -yScale*float64(s) + offsetFloat
						switch { // TODO not real clip
						case y > fMaxY:
							y = fMaxY
						case y < fMinY:
							y = fMinY
						}
						x := sv.scp.Settings.Time.TriggerTimeOffset*unit + (float64(sv.scp.etsBuffer[i]))*etsDx + startX
						// slog.Debug("draw", "i", i, "etsBuffer", sv.scp.etsBuffer[i], "etsDx", etsDx, "x", x)
						switch { // TODO not real clip
						case x > fMaxX:
							x = fMaxX
						case x < fMinX:
							x = fMinX
						}
						const r = 5.0
						drawCircle(targetImg, float32(x), float32(y), r, col)
						drawCircle(targetImg, float32(x), float32(y), r-1, col)
						drawCircle(targetImg, float32(x), float32(y), r-2, col)
					}
				}
				// Raw drawer
				etsDrawRaw := func() {
					startX := float64(bounds.Min.X) //+ float64(sv.scp.controlXRoundError)*unit
					if !sv.isTimeZoom {
						startX -= sv.scp.timeZoomBoxOffset * unit
					}
					offsetFloat := float64(zeroOffset) + yOffset
					prevX := startX
					switch {
					case prevX > fMaxX:
						prevX = fMaxX
					case prevX < fMinX:
						prevX = fMinX
					}
					s := displayBuffer[0]
					if channel.Inverted {
						s = -s
					}
					prevY := -yScale*float64(s) + offsetFloat
					switch { // TODO not real clip
					case prevY > fMaxY:
						prevY = fMaxY
					case prevY < fMinY:
						prevY = fMinY
					}
					for i := 1; i < len(sv.scp.etsBuffer) && i < len(displayBuffer); i = i + 1 {
						s := displayBuffer[i]
						if channel.Inverted {
							s = -s
						}
						y := -yScale*float64(s) + offsetFloat
						switch { // TODO not real clip
						case y > fMaxY:
							y = fMaxY
						case y < fMinY:
							y = fMinY
						}
						x := sv.scp.Settings.Time.TriggerTimeOffset*unit + (float64(sv.scp.etsBuffer[i]))*etsDx + startX
						switch {
						case x > fMaxX:
							x = fMaxX
						case x < fMinX:
							x = fMinX
						}
						err := drawLine(targetImg, float32(prevX), float32(prevY), float32(x), float32(prevY), col)
						if err != nil {
							slog.Debug("ets draw error 1", "err", err, "x", x, "y", y, "prevX", prevX, "prevY", prevY)
						}
						err = drawLine(targetImg, float32(x), float32(prevY), float32(x), float32(y), col)
						prevX = x
						if err != nil {
							slog.Debug("ets draw error 2", "err", err, "x", x, "y", y, "prevX", prevX, "prevY", prevY)
						}
						prevY = y
					}
				}

				// Linear interpolation 1
				etsDrawLinear := func() {
					startX := float64(bounds.Min.X)
					if !sv.isTimeZoom {
						startX -= sv.scp.timeZoomBoxOffset * unit
					}
					offsetFloat := float64(zeroOffset) + yOffset
					prevX := startX
					switch {
					case prevX > fMaxX:
						prevX = fMaxX
					case prevX < fMinX:
						prevX = fMinX
					}
					s := displayBuffer[0]
					if channel.Inverted {
						s = -s
					}
					prevY := -yScale*float64(s) + offsetFloat
					switch {
					case prevY > fMaxY:
						prevY = fMaxY
					case prevY < fMinY:
						prevY = fMinY
					}
					for i := 1; i < len(sv.scp.etsBuffer) && i < len(displayBuffer); i = i + 1 {
						s := displayBuffer[i]
						if channel.Inverted {
							s = -s
						}
						y := -yScale*float64(s) + offsetFloat
						switch {
						case y > fMaxY:
							y = fMaxY
						case y < fMinY:
							y = fMinY
						}
						x := sv.scp.Settings.Time.TriggerTimeOffset*unit + (float64(sv.scp.etsBuffer[i]))*etsDx + startX
						switch {
						case x > fMaxX:
							x = fMaxX
						case x < fMinX:
							x = fMinX
						}
						err := drawLine(targetImg, float32(prevX), float32(prevY), float32(x), float32(y), col)
						if err != nil {
							slog.Debug("ets draw error linear", "err", err, "x", x, "y", y)
						}
						prevX = x
						prevY = y
					}
				}

				switch sv.scp.Settings.Time.Interpolation {
				case settings.Dot:
					etsDrawDot()
				case settings.Raw:
					etsDrawRaw()
				case settings.Linear:
					etsDrawLinear()
				case settings.Sinc:
					slog.Error("sinc is not allowed in ETS")
					etsDrawLinear()
				default:
					panic("Undefine interpolation mode")
				}

				if channel.Persistence && !sv.isTimeZoom {
					draw.Draw(sv.scp.ftScopeSignalScreen, bounds, sv.scp.ftPersistentLayers[channelIndex], bounds.Min, draw.Over)
				}
			}
		}
	}
}

func (sv *signalViewer) drawNormal(w, h float64, bounds image.Rectangle, zeroOffset int, deltaT float64) {
	if deltaT <= 0 || math.IsNaN(deltaT) || math.IsInf(deltaT, 0) || w <= 0 || h <= 0 {
		return
	}
	maxScreenTime := sv.scp.maxScreenTime
	if sv.isTimeZoom {
		maxScreenTime = sv.scp.timeZoomMaxScreenTime
	}
	if maxScreenTime <= 0 || math.IsNaN(maxScreenTime) || math.IsInf(maxScreenTime, 0) {
		return
	}
	unit := (w) / float64(maxScreenTime)
	if math.IsNaN(unit) || math.IsInf(unit, 0) {
		return
	}

	for channelIndex := range sv.scp.channelViewers {
		channelViewer := &sv.scp.channelViewers[channelIndex]
		channel := &sv.scp.Settings.Channels[channelIndex]
		if len(sv.scp.displayBuffers) > 0 {
			displayBuffer := sv.scp.displayBuffers[channelIndex]
			if displayBuffer != nil && channel.Enabled {
				yScale := h / float64(2.0*genericps.RangeValuesMv[channel.VRange])
				col := channel.Col[sv.scp.Settings.ChannelColorIndex]
				yOffset := float64(0)
				if channelViewer.displayOffsetInt != 0 {
					yOffset = sv.scp.offsetNToFtY(channelViewer.displayOffsetInt)
				}
				offsetFloat := float64(zeroOffset) + yOffset

				// Correctly identify padding and compensation based on interpolation mode
				var leftPadding float64
				var extra float64
				if sv.scp.Settings.Time.Interpolation == settings.Sinc {
					totalSamples := float64(len(displayBuffer))
					displaySamples := totalSamples / control.SincWMultiplier
					leftPadding = (totalSamples - displaySamples) / 2.0
					extra = 0
				} else {
					leftPadding = float64(control.LeftOut)
					extra = 1 // Compensation for different XRoundError definition in non-Sinc mode
				}

				// Validate triggerTimeOffset: hardware sub-sample trigger offset is within [-dt, dt].
				// If an extreme/invalid value is received, fall back to 0.
				triggerOffsetSeconds := float64(sv.scp.controlTriggerTimeOffset) / 1e15
				if sv.scp.controlSamplingTimeInterval > 0 && math.Abs(triggerOffsetSeconds) > 2*sv.scp.controlSamplingTimeInterval {
					triggerOffsetSeconds = 0
				}

				// t0 is the pixel position of the first sample (index 0) relative to bounds.Min.X
				t0 := (-leftPadding*sv.scp.controlSamplingTimeInterval +
					float64(sv.scp.controlXRoundError) +
					triggerOffsetSeconds) * unit

				if !sv.isTimeZoom {
					t0 -= sv.scp.timeZoomBoxOffset * unit
				}

				t0 -= extra * deltaT
				if math.IsNaN(t0) || math.IsInf(t0, 0) {
					t0 = 0
				}

				var targetImg draw.Image = sv.scp.ftScopeSignalScreen.(draw.Image)
				if sv.isTimeZoom {
					targetImg = sv.scp.timeZoomScopeSignalScreen.(draw.Image)
				}
				if channel.Persistence {
					if !sv.isTimeZoom {
						if sv.scp.ftPersistentLayers[channelIndex] == nil || sv.scp.ftPersistentLayers[channelIndex].Bounds() != bounds {
							sv.scp.ftPersistentLayers[channelIndex] = image.NewRGBA(bounds)
						}
						targetImg = sv.scp.ftPersistentLayers[channelIndex]
					}
				}

				drawDot := func() {
					startIndex := 0
					if deltaT > 0 {
						cs := (-t0) / deltaT
						if cs > float64(len(displayBuffer)) {
							return
						}
						calcStart := int(cs) - 1
						if calcStart > startIndex {
							startIndex = calcStart
						}
					}
					if startIndex >= len(displayBuffer) {
						return
					}

					drawSampleDot := func(x, y float64) {
						const r = 5.0
						drawCircle(targetImg, float32(x), float32(y), r, col)
						drawCircle(targetImg, float32(x), float32(y), r-1, col)
						drawCircle(targetImg, float32(x), float32(y), r-2, col)
					}

					curCol := -1
					var curColX float64
					var minY, maxY, firstY, lastY float64

					flushCol := func() {
						if curCol >= bounds.Min.X-10 && curCol <= bounds.Max.X+10 {
							drawSampleDot(curColX, minY)
							if maxY != minY && math.Abs(maxY-minY) >= 2.0 {
								drawSampleDot(curColX, maxY)
							}
							if firstY != minY && firstY != maxY &&
								math.Abs(firstY-minY) >= 2.0 && math.Abs(firstY-maxY) >= 2.0 {
								drawSampleDot(curColX, firstY)
							}
							if lastY != minY && lastY != maxY && lastY != firstY &&
								math.Abs(lastY-minY) >= 2.0 && math.Abs(lastY-maxY) >= 2.0 && math.Abs(lastY-firstY) >= 2.0 {
								drawSampleDot(curColX, lastY)
							}
						}
					}

					for i := startIndex; i < len(displayBuffer); i++ {
						x := t0 + float64(i)*deltaT + float64(bounds.Min.X)
						if deltaT > 0 && x > float64(bounds.Max.X+10) {
							break
						}
						if x < float64(bounds.Min.X-10) {
							continue
						}
						s := displayBuffer[i]
						if channel.Inverted {
							s = -s
						}
						y := -yScale*float64(s) + offsetFloat

						px := int(math.Floor(x))
						if px == curCol {
							if y < minY {
								minY = y
							}
							if y > maxY {
								maxY = y
							}
							lastY = y
						} else {
							flushCol()
							curCol = px
							curColX = x
							minY = y
							maxY = y
							firstY = y
							lastY = y
						}
					}
					flushCol()
				} //drawPoint

				drawRaw := func() {
					var prevX float64 = t0 + float64(bounds.Min.X)
					s0 := displayBuffer[0]
					if channel.Inverted {
						s0 = -s0
					}
					var prevY float64 = -yScale*float64(s0) + offsetFloat

					startIndex := 1
					if deltaT > 0 {
						cs := (-t0) / deltaT
						if cs > float64(len(displayBuffer)) {
							return
						}
						calcStart := int(cs) - 1
						if calcStart > startIndex {
							startIndex = calcStart
						}
					}
					if startIndex >= len(displayBuffer) {
						return
					}
					if startIndex > 1 {
						prevI := startIndex - 1
						prevX = t0 + float64(prevI)*deltaT + float64(bounds.Min.X)
						sPrev := displayBuffer[prevI]
						if channel.Inverted {
							sPrev = -sPrev
						}
						prevY = -yScale*float64(sPrev) + offsetFloat
					}

					curCol := -1
					var curColX float64
					var colMinY, colMaxY, firstY, lastY float64

					flushCol := func() {
						if curCol >= bounds.Min.X && curCol < bounds.Max.X {
							// Horizontal segment to this column
							drawLine(targetImg, float32(prevX), float32(prevY), float32(curColX), float32(prevY), col)
							// Vertical segment to first sample
							drawLine(targetImg, float32(curColX), float32(prevY), float32(curColX), float32(firstY), col)
							// Vertical extent of this column
							if colMinY != colMaxY {
								drawLine(targetImg, float32(curColX), float32(colMinY), float32(curColX), float32(colMaxY), col)
							}
							prevX = curColX
							prevY = lastY
						}
					}

					for i := startIndex; i < len(displayBuffer); i++ {
						x := t0 + float64(i)*deltaT + float64(bounds.Min.X)
						s := displayBuffer[i]
						if channel.Inverted {
							s = -s
						}
						y := -yScale*float64(s) + offsetFloat

						px := int(math.Floor(x))
						if px == curCol {
							if y < colMinY {
								colMinY = y
							}
							if y > colMaxY {
								colMaxY = y
							}
							lastY = y
						} else {
							flushCol()
							curCol = px
							curColX = x
							colMinY = y
							colMaxY = y
							firstY = y
							lastY = y
						}

						if deltaT > 0 && x >= float64(bounds.Max.X) {
							break
						}
					}
					flushCol()
				} //drawRaw

				// Linear interpolation
				drawLinear := func() {
					var prevX float64 = t0 + float64(bounds.Min.X)
					s0 := displayBuffer[0]
					if channel.Inverted {
						s0 = -s0
					}
					var prevY float64 = -yScale*float64(s0) + offsetFloat

					startIndex := 1
					if deltaT > 0 {
						cs := (-t0) / deltaT
						if cs > float64(len(displayBuffer)) {
							return
						}
						calcStart := int(cs) - 1
						if calcStart > startIndex {
							startIndex = calcStart
						}
					}
					if startIndex >= len(displayBuffer) {
						return
					}
					if startIndex > 1 {
						prevI := startIndex - 1
						prevX = t0 + float64(prevI)*deltaT + float64(bounds.Min.X)
						sPrev := displayBuffer[prevI]
						if channel.Inverted {
							sPrev = -sPrev
						}
						prevY = -yScale*float64(sPrev) + offsetFloat
					}

					curCol := -1
					var curColX float64
					var colMinY, colMaxY, firstY, lastY float64

					flushCol := func() {
						if curCol >= bounds.Min.X && curCol < bounds.Max.X {
							// Connect previous column's exit to this column's entry
							drawLine(targetImg, float32(prevX), float32(prevY), float32(curColX), float32(firstY), col)
							// Draw the vertical extent of this column
							if colMinY != colMaxY {
								drawLine(targetImg, float32(curColX), float32(colMinY), float32(curColX), float32(colMaxY), col)
							}
							prevX = curColX
							prevY = lastY
						}
					}

					for i := startIndex; i < len(displayBuffer); i++ {
						x := t0 + float64(i)*deltaT + float64(bounds.Min.X)
						s := displayBuffer[i]
						if channel.Inverted {
							s = -s
						}
						y := -yScale*float64(s) + offsetFloat

						px := int(math.Floor(x))
						if px == curCol {
							if y < colMinY {
								colMinY = y
							}
							if y > colMaxY {
								colMaxY = y
							}
							lastY = y
						} else {
							flushCol()
							curCol = px
							curColX = x
							colMinY = y
							colMaxY = y
							firstY = y
							lastY = y
						}

						if deltaT > 0 && x >= float64(bounds.Max.X) {
							break
						}
					}
					flushCol()
				} //drawLinear

				// sinc interpolation (Lanczos-32 windowed sinc)
				drawSinc := func() {
					t := t0 // Exact pixel position of sample 0
					totalSamples := len(displayBuffer)
					const sincWindow = 32

					sincInterpolation := func(nf float64, n int) float64 {
						d := nf - float64(n)
						if d == 0 {
							return 1.0
						}
						ad := math.Abs(d)
						if ad >= sincWindow {
							return 0
						}
						a := math.Pi * d
						aw := a / sincWindow
						return (math.Sin(a) / a) * (math.Sin(aw) / aw)
					}

					var prevX, prevY float32
					first := true
					for x := bounds.Min.X; x < bounds.Max.X; x++ {
						nf := (float64(x-bounds.Min.X) - t) / deltaT
						v := float64(0)
						centerN := int(math.Round(nf))
						startN := centerN - sincWindow
						if startN < 0 {
							startN = 0
						}
						endN := centerN + sincWindow + 1
						if endN > totalSamples {
							endN = totalSamples
						}
						for n := startN; n < endN; n++ {
							xn := displayBuffer[n]
							v += sincInterpolation(nf, n) * float64(xn)
						}
						if channel.Inverted {
							v = -v
						}
						ys := -yScale*v + offsetFloat
						currX := float32(x)
						currY := float32(ys)
						if !first {
							drawLine(targetImg, prevX, prevY, currX, currY, col)
						}
						prevX, prevY = currX, currY
						first = false
					}
				} //drawSinc

				drawED := func() {
					if len(sv.scp.displayBuffersMin) <= channelIndex {
						drawLinear()
						return
					}
					displayBufferMin := sv.scp.displayBuffersMin[channelIndex]
					if len(displayBufferMin) == 0 || len(displayBufferMin) != len(displayBuffer) {
						drawLinear()
						return
					}

					edLen := len(displayBuffer)
					if len(displayBufferMin) < edLen {
						edLen = len(displayBufferMin)
					}

					startIndex := 0
					if deltaT > 0 {
						cs := (-t0) / deltaT
						if cs > float64(edLen) {
							return
						}
						calcStart := int(cs) - 1
						if calcStart > startIndex {
							startIndex = calcStart
						}
					}
					if startIndex >= edLen {
						return
					}

					minScreenX := float64(bounds.Min.X)
					maxScreenX := float64(bounds.Max.X)

					var prevX float64 = t0 + float64(startIndex)*deltaT + minScreenX - deltaT
					var prevYTop, prevYBot float64
					if startIndex > 0 {
						prevI := startIndex - 1
						sMax := displayBuffer[prevI]
						sMin := displayBufferMin[prevI]
						if channel.Inverted {
							sMax = -displayBufferMin[prevI]
							sMin = -displayBuffer[prevI]
						}
						prevYTop = -yScale*float64(sMax) + offsetFloat
						prevYBot = -yScale*float64(sMin) + offsetFloat
						if prevYTop > prevYBot {
							prevYTop, prevYBot = prevYBot, prevYTop
						}
					}

					// For dense samples (multiple samples per pixel column), bucket them by pixel column
					// to avoid drawing hundreds/thousands of redundant overlapping vertical lines per column.
					curCol := -1
					var colTop, colBot float64

					flushCol := func() {
						if curCol >= bounds.Min.X && curCol < bounds.Max.X {
							drawLine(targetImg, float32(curCol), float32(colBot), float32(curCol), float32(colTop), col)
						}
					}

					for i := startIndex; i < edLen; i++ {
						x := t0 + float64(i)*deltaT + minScreenX

						sMax := displayBuffer[i]
						sMin := displayBufferMin[i]
						if channel.Inverted {
							sMax = -displayBufferMin[i]
							sMin = -displayBuffer[i]
						}

						yTop := -yScale*float64(sMax) + offsetFloat
						yBot := -yScale*float64(sMin) + offsetFloat
						if yTop > yBot {
							yTop, yBot = yBot, yTop
						}

						px := int(math.Floor(x))

						if (i > startIndex || startIndex > 0) && (x-prevX) > 1.0 {
							// Flush any pending column before drawing gap
							flushCol()
							curCol = -1

							// Outline the envelope
							drawLine(targetImg, float32(prevX), float32(prevYTop), float32(x), float32(yTop), col)
							drawLine(targetImg, float32(prevX), float32(prevYBot), float32(x), float32(yBot), col)

							ixStart := int(math.Ceil(prevX))
							ixEnd := int(math.Floor(x))
							// Clamp interpolation range strictly to visible screen bounds
							if ixStart < bounds.Min.X {
								ixStart = bounds.Min.X
							}
							if ixEnd >= bounds.Max.X {
								ixEnd = bounds.Max.X - 1
							}
							for ix := ixStart; ix <= ixEnd; ix++ {
								t := float64(ix) - prevX
								frac := t / (x - prevX)
								interpTop := prevYTop + frac*(yTop-prevYTop)
								interpBot := prevYBot + frac*(yBot-prevYBot)
								drawLine(targetImg, float32(ix), float32(interpBot), float32(ix), float32(interpTop), col)
							}
						} else {
							// Dense or contiguous samples: bucket by pixel column
							if px == curCol {
								if yTop < colTop {
									colTop = yTop
								}
								if yBot > colBot {
									colBot = yBot
								}
							} else {
								flushCol()
								curCol = px
								colTop = yTop
								colBot = yBot
							}
						}

						prevX = x
						prevYTop = yTop
						prevYBot = yBot
						if deltaT > 0 && x >= maxScreenX {
							break
						}
					}
					flushCol()
				} //drawED

				if sv.scp.Settings.Time.ResolutionMode == "ED" {
					drawED()
				} else {
					switch sv.scp.Settings.Time.Interpolation {
					case settings.Dot:
						drawDot()
					case settings.Raw:
						drawRaw()
					case settings.Linear:
						drawLinear()
					case settings.Sinc:
						drawSinc()
					default:
						panic("Undefined interpolation mode")
					}
				}

				if channel.Persistence && !sv.isTimeZoom {
					draw.Draw(sv.scp.ftScopeSignalScreen, bounds, sv.scp.ftPersistentLayers[channelIndex], bounds.Min, draw.Over)
				}
			}
		}
	}

	// Draw virtual channels
	for i, vch := range sv.scp.Settings.VirtualChannels {
		if !vch.Enabled {
			continue
		}
		bufIdx := int(sv.scp.channelCount) + i
		if bufIdx >= len(sv.scp.displayBuffers) {
			continue
		}
		displayBuffer := sv.scp.displayBuffers[bufIdx]
		if len(displayBuffer) == 0 {
			continue
		}

		yScale := h / float64(2.0*genericps.RangeValuesMv[vch.VRange])
		col := vch.Col[sv.scp.Settings.ChannelColorIndex]
		yOffset := sv.scp.offsetNToFtY(vch.DisplayVOffset)
		offsetFloat := float64(zeroOffset) + yOffset

		var leftPadding float64
		var extra float64
		if sv.scp.Settings.Time.Interpolation == settings.Sinc {
			totalSamples := float64(len(displayBuffer))
			displaySamples := totalSamples / control.SincWMultiplier
			leftPadding = (totalSamples - displaySamples) / 2.0
			extra = 0
		} else {
			leftPadding = float64(control.LeftOut)
			extra = 1
		}

		t0 := (-leftPadding*sv.scp.controlSamplingTimeInterval +
			float64(sv.scp.controlXRoundError) +
			float64(sv.scp.controlTriggerTimeOffset)/1e15) * unit
		if !sv.isTimeZoom {
			t0 -= sv.scp.timeZoomBoxOffset * unit
		}
		t0 -= extra * deltaT

		var targetImg draw.Image = sv.scp.ftScopeSignalScreen.(draw.Image)
		if sv.isTimeZoom {
			targetImg = sv.scp.timeZoomScopeSignalScreen.(draw.Image)
		}

		drawVchLinear := func() {
			startIndex := 1
			if deltaT > 0 {
				calcStart := int((-t0)/deltaT) - 1
				if calcStart > startIndex {
					startIndex = calcStart
				}
			}
			if startIndex >= len(displayBuffer) {
				return
			}
			prevX := t0 + float64(bounds.Min.X)
			s := displayBuffer[0]
			if vch.Inverted {
				s = -s
			}
			prevY := -yScale*float64(s) + offsetFloat
			if startIndex > 1 {
				prevI := startIndex - 1
				prevX = t0 + float64(prevI)*deltaT + float64(bounds.Min.X)
				sPrev := displayBuffer[prevI]
				if vch.Inverted {
					sPrev = -sPrev
				}
				prevY = -yScale*float64(sPrev) + offsetFloat
			}
			for j := startIndex; j < len(displayBuffer); j++ {
				x := t0 + float64(j)*deltaT + float64(bounds.Min.X)
				s := displayBuffer[j]
				if vch.Inverted {
					s = -s
				}
				y := -yScale*float64(s) + offsetFloat
				drawLine(targetImg, float32(prevX), float32(prevY), float32(x), float32(y), col)
				prevX = x
				prevY = y
				if deltaT > 0 && x >= float64(bounds.Max.X) {
					break
				}
			}
		}

		drawVchDot := func() {
			startIndex := 0
			if deltaT > 0 {
				calcStart := int((-t0)/deltaT) - 1
				if calcStart > startIndex {
					startIndex = calcStart
				}
			}
			if startIndex >= len(displayBuffer) {
				return
			}
			for j := startIndex; j < len(displayBuffer); j++ {
				x := t0 + float64(j)*deltaT + float64(bounds.Min.X)
				if deltaT > 0 && x >= float64(bounds.Max.X) {
					break
				}
				if x < float64(bounds.Min.X) {
					continue
				}
				s := displayBuffer[j]
				if vch.Inverted {
					s = -s
				}
				y := -yScale*float64(s) + offsetFloat
				ix := int(x)
				iy := int(y)
				if ix >= bounds.Min.X && ix < bounds.Max.X && iy >= bounds.Min.Y && iy < bounds.Max.Y {
					targetImg.Set(ix, iy, col)
				}
			}
		}

		switch sv.scp.Settings.Time.Interpolation {
		case settings.Dot:
			drawVchDot()
		default:
			drawVchLinear()
		}
	}

	// Draw remote channels
	sv.scp.remoteChannelsMu.RLock()
	for _, rch := range sv.scp.remoteChannels {
		if !rch.Enabled || len(rch.Buffer) == 0 {
			continue
		}
		displayBuffer := rch.Buffer
		yScale := h / float64(2.0*genericps.RangeValuesMv[rch.VRange])
		col := rch.Color
		yOffset := sv.scp.offsetNToFtY(rch.DisplayVOffset)
		offsetFloat := float64(zeroOffset) + yOffset

		var leftPadding float64
		var extra float64
		if sv.scp.Settings.Time.Interpolation == settings.Sinc {
			totalSamples := float64(len(displayBuffer))
			displaySamples := totalSamples / control.SincWMultiplier
			leftPadding = (totalSamples - displaySamples) / 2.0
			extra = 0
		} else {
			leftPadding = float64(control.LeftOut)
			extra = 1
		}

		t0 := (-leftPadding*sv.scp.controlSamplingTimeInterval +
			float64(sv.scp.controlXRoundError) +
			float64(sv.scp.controlTriggerTimeOffset)/1e15) * unit
		if !sv.isTimeZoom {
			t0 -= sv.scp.timeZoomBoxOffset * unit
		}
		t0 -= extra * deltaT

		var targetImg draw.Image = sv.scp.ftScopeSignalScreen.(draw.Image)
		if sv.isTimeZoom {
			targetImg = sv.scp.timeZoomScopeSignalScreen.(draw.Image)
		}

		drawRchLinear := func() {
			startIndex := 1
			if deltaT > 0 {
				calcStart := int((-t0)/deltaT) - 1
				if calcStart > startIndex {
					startIndex = calcStart
				}
			}
			if startIndex >= len(displayBuffer) {
				return
			}
			prevX := t0 + float64(bounds.Min.X)
			s := displayBuffer[0]
			if rch.Inverted {
				s = -s
			}
			prevY := -yScale*float64(s) + offsetFloat
			if startIndex > 1 {
				prevI := startIndex - 1
				prevX = t0 + float64(prevI)*deltaT + float64(bounds.Min.X)
				sPrev := displayBuffer[prevI]
				if rch.Inverted {
					sPrev = -sPrev
				}
				prevY = -yScale*float64(sPrev) + offsetFloat
			}
			for j := startIndex; j < len(displayBuffer); j++ {
				x := t0 + float64(j)*deltaT + float64(bounds.Min.X)
				s := displayBuffer[j]
				if rch.Inverted {
					s = -s
				}
				y := -yScale*float64(s) + offsetFloat
				drawLine(targetImg, float32(prevX), float32(prevY), float32(x), float32(y), col)
				prevX = x
				prevY = y
				if deltaT > 0 && x >= float64(bounds.Max.X) {
					break
				}
			}
		}

		drawRchDot := func() {
			startIndex := 0
			if deltaT > 0 {
				calcStart := int((-t0)/deltaT) - 1
				if calcStart > startIndex {
					startIndex = calcStart
				}
			}
			if startIndex >= len(displayBuffer) {
				return
			}
			for j := startIndex; j < len(displayBuffer); j++ {
				x := t0 + float64(j)*deltaT + float64(bounds.Min.X)
				if deltaT > 0 && x >= float64(bounds.Max.X) {
					break
				}
				if x < float64(bounds.Min.X) {
					continue
				}
				s := displayBuffer[j]
				if rch.Inverted {
					s = -s
				}
				y := -yScale*float64(s) + offsetFloat
				ix := int(x)
				iy := int(y)
				if ix >= bounds.Min.X && ix < bounds.Max.X && iy >= bounds.Min.Y && iy < bounds.Max.Y {
					targetImg.Set(ix, iy, col)
				}
			}
		}

		switch sv.scp.Settings.Time.Interpolation {
		case settings.Dot:
			drawRchDot()
		default:
			drawRchLinear()
		}
	}
	sv.scp.remoteChannelsMu.RUnlock()
}

func (sv *signalViewer) calcValuesAt(mx, my float32, w, h float64, bounds image.Rectangle) (tAtCursor float64, instV, instVCur []float32) {
	unit := w / sv.scp.maxScreenTime
	tAtCursor = (float64(mx)-float64(bounds.Min.X))/unit - sv.scp.Settings.Time.TriggerTimeOffset
	if !sv.isTimeZoom {
		tAtCursor += sv.scp.timeZoomBoxOffset
	}

	n := int(sv.scp.channelCount) + len(sv.scp.Settings.VirtualChannels)
	instV = make([]float32, n)
	instVCur = make([]float32, n)

	for channelIndex := range sv.scp.channelViewers {
		channel := &sv.scp.Settings.Channels[channelIndex]
		if channel.Enabled && len(sv.scp.displayBuffers) > channelIndex {
			displayBuffer := sv.scp.displayBuffers[channelIndex]
			if len(displayBuffer) == 0 {
				continue
			}

			var v float32
			if sv.scp.triggerSettingMsg.Mode == control.ETS {
				targetTime := tAtCursor * 1e15
				bestIdx := 0
				minDiff := math.MaxFloat64
				for i, val := range sv.scp.etsBuffer {
					diff := math.Abs(float64(val) - targetTime)
					if diff < minDiff {
						minDiff = diff
						bestIdx = i
					}
				}
				if bestIdx < len(displayBuffer) {
					v = displayBuffer[bestIdx]
				}
			} else {
				var leftPadding float64
				if sv.scp.Settings.Time.Interpolation == settings.Sinc {
					totalSamples := float64(len(displayBuffer))
					displaySamples := totalSamples / control.SincWMultiplier
					leftPadding = (totalSamples - displaySamples) / 2.0
				} else {
					leftPadding = float64(control.LeftOut) + 1.5
				}

				deltaT_samples := sv.scp.controlSamplingTimeInterval
				t_start_of_buffer_rel_to_trigger := -leftPadding*deltaT_samples +
					float64(sv.scp.controlXRoundError) +
					float64(sv.scp.controlTriggerTimeOffset)/1e15 -
					sv.scp.Settings.Time.TriggerTimeOffset

				i := (tAtCursor - t_start_of_buffer_rel_to_trigger) / deltaT_samples
				idx := int(math.Round(i))
				if idx >= 0 && idx < len(displayBuffer) {
					v = displayBuffer[idx]
				}
			}
			zeroOffset := float64(bounds.Min.Y) + h/2.0
			yScale := h / float64(2.0*genericps.RangeValuesMv[channel.VRange])
			channelViewer := &sv.scp.channelViewers[channelIndex]
			yOffset := float64(0)
			if channelViewer.displayOffsetInt != 0 {
				yOffset = sv.scp.offsetNToFtY(channelViewer.displayOffsetInt)
			}
			offsetFloat := zeroOffset + yOffset
			v_cursor := float32((offsetFloat - float64(my)) / yScale)

			instV[channelIndex] = v
			instVCur[channelIndex] = v_cursor
		}
	}

	for i, vch := range sv.scp.Settings.VirtualChannels {
		if !vch.Enabled {
			continue
		}
		bufIdx := int(sv.scp.channelCount) + i
		if bufIdx >= len(sv.scp.displayBuffers) {
			continue
		}
		displayBuffer := sv.scp.displayBuffers[bufIdx]
		if len(displayBuffer) == 0 {
			continue
		}

		var v float32
		var leftPadding float64
		if sv.scp.Settings.Time.Interpolation == settings.Sinc {
			totalSamples := float64(len(displayBuffer))
			displaySamples := totalSamples / control.SincWMultiplier
			leftPadding = (totalSamples - displaySamples) / 2.0
		} else {
			leftPadding = float64(control.LeftOut) + 1.5
		}

		deltaT_samples := sv.scp.controlSamplingTimeInterval
		t_start_of_buffer_rel_to_trigger := -leftPadding*deltaT_samples +
			float64(sv.scp.controlXRoundError) +
			float64(sv.scp.controlTriggerTimeOffset)/1e15 -
			sv.scp.Settings.Time.TriggerTimeOffset

		idxFloat := (tAtCursor - t_start_of_buffer_rel_to_trigger) / deltaT_samples
		idx := int(math.Round(idxFloat))
		if idx >= 0 && idx < len(displayBuffer) {
			v = displayBuffer[idx]
			if vch.Inverted {
				v = -v
			}
		}
		zeroOffset := float64(bounds.Min.Y) + h/2.0
		yScale := h / float64(2.0*genericps.RangeValuesMv[vch.VRange])
		yOffset := sv.scp.offsetNToFtY(vch.DisplayVOffset)
		offsetFloat := zeroOffset + yOffset
		v_cursor := float32((offsetFloat - float64(my)) / yScale)

		if vch.Inverted {
			v_cursor = -v_cursor
		}

		instV[bufIdx] = v
		instVCur[bufIdx] = v_cursor
	}

	return tAtCursor, instV, instVCur
}

func (sv *signalViewer) drawInspector(w, h float64, bounds image.Rectangle) {
	if sv.scp.maxScreenTime == 0 {
		return
	}

	if sv.showInspector {
		crosscol := color.RGBA{180, 180, 180, 180}
		mx := int(sv.mouseX)
		my := int(sv.mouseY)
		for i := bounds.Min.X; i < bounds.Max.X; i++ {
			sv.scp.ftScopeFullScreen.Set(i, my, crosscol)
		}
		for i := bounds.Min.Y; i < bounds.Max.Y; i++ {
			sv.scp.ftScopeFullScreen.Set(mx, i, crosscol)
		}
	}

	if sv.refActive {
		refcol := color.RGBA{255, 255, 0, 180}
		rx := int(sv.refX)
		ry := int(sv.refY)
		for i := bounds.Min.X; i < bounds.Max.X; i++ {
			sv.scp.ftScopeFullScreen.Set(i, ry, refcol)
		}
		for i := bounds.Min.Y; i < bounds.Max.Y; i++ {
			sv.scp.ftScopeFullScreen.Set(rx, i, refcol)
		}
	}

	if !sv.showInspector {
		return
	}

	tAtCursor, instVLocal, instVCurLocal := sv.calcValuesAt(sv.mouseX, sv.mouseY, w, h, bounds)

	var refTime float64
	var refInstV, refInstVCur []float32
	if sv.refActive {
		refTime, refInstV, refInstVCur = sv.calcValuesAt(sv.refX, sv.refY, w, h, bounds)
	}

	var info []struct {
		text string
		col  color.Color
	}
	info = append(info, struct {
		text string
		col  color.Color
	}{"T: " + sv.formatTime(tAtCursor), color.White})

	if sv.refActive {
		dt := tAtCursor - refTime
		freqStr := ""
		if dt != 0 {
			freqStr = fmt.Sprintf(" (%.2f Hz)", 1.0/math.Abs(dt))
		}
		info = append(info, struct {
			text string
			col  color.Color
		}{"ΔT: " + sv.formatTime(dt) + freqStr, color.White})
	}

	moved := false
	if sv.mouseX != sv.inspectorLastX || sv.mouseY != sv.inspectorLastY {
		moved = true
		sv.inspectorLastX = sv.mouseX
		sv.inspectorLastY = sv.mouseY
	}

	numChannels := int(sv.scp.channelCount) + len(sv.scp.Settings.VirtualChannels)
	if sv.inspectorSumV == nil || len(sv.inspectorSumV) != numChannels {
		sv.inspectorSumV = make([]float32, numChannels)
		sv.inspectorSumVCur = make([]float32, numChannels)
		sv.inspectorDispV = make([]float32, numChannels)
		sv.inspectorDispVCur = make([]float32, numChannels)
	}

	if moved {
		for i := range sv.inspectorSumV {
			sv.inspectorSumV[i] = 0
			sv.inspectorSumVCur[i] = 0
		}
		sv.inspectorSamples = 0
	}

	for i := 0; i < numChannels; i++ {
		sv.inspectorSumV[i] += instVLocal[i]
		sv.inspectorSumVCur[i] += instVCurLocal[i]
	}
	sv.inspectorSamples++

	now := time.Now()
	updateDisplay := false
	if moved || now.Sub(sv.inspectorLastUpdate) >= 500*time.Millisecond {
		updateDisplay = true
		sv.inspectorLastUpdate = now
	}

	if updateDisplay {
		for i := 0; i < numChannels; i++ {
			if sv.inspectorSamples > 0 {
				sv.inspectorDispV[i] = sv.inspectorSumV[i] / float32(sv.inspectorSamples)
				sv.inspectorDispVCur[i] = sv.inspectorSumVCur[i] / float32(sv.inspectorSamples)
			}
			sv.inspectorSumV[i] = 0
			sv.inspectorSumVCur[i] = 0
		}
		sv.inspectorSamples = 0
	}

	for channelIndex := range sv.scp.channelViewers {
		channel := &sv.scp.Settings.Channels[channelIndex]
		if channel.Enabled && len(sv.scp.displayBuffers) > channelIndex && len(sv.scp.displayBuffers[channelIndex]) > 0 {
			v := sv.inspectorDispV[channelIndex]
			v_cursor := sv.inspectorDispVCur[channelIndex]
			col := channel.Col[sv.scp.Settings.ChannelColorIndex]
			text := fmt.Sprintf("Ch%c: %s (Cur: %s)", 'A'+channelIndex, sv.formatVoltage(v, channel.VRange), sv.formatVoltage(v_cursor, channel.VRange))
			if sv.refActive {
				dv := v - refInstV[channelIndex]
				dvCur := v_cursor - refInstVCur[channelIndex]
				text += fmt.Sprintf(" ΔV: %s (ΔCur: %s)", sv.formatVoltage(dv, channel.VRange), sv.formatVoltage(dvCur, channel.VRange))
			}
			info = append(info, struct {
				text string
				col  color.Color
			}{text, col})
		}
	}

	for i, vch := range sv.scp.Settings.VirtualChannels {
		if vch.Enabled {
			bufIdx := int(sv.scp.channelCount) + i
			if len(sv.scp.displayBuffers) > bufIdx && len(sv.scp.displayBuffers[bufIdx]) > 0 {
				v := sv.inspectorDispV[bufIdx]
				v_cursor := sv.inspectorDispVCur[bufIdx]
				col := vch.Col[sv.scp.Settings.ChannelColorIndex]
				text := fmt.Sprintf("VCh%d: %s (Cur: %s)", i+1, sv.formatVoltage(v, vch.VRange), sv.formatVoltage(v_cursor, vch.VRange))
				if sv.refActive {
					dv := v - refInstV[bufIdx]
					dvCur := v_cursor - refInstVCur[bufIdx]
					text += fmt.Sprintf(" ΔV: %s (ΔCur: %s)", sv.formatVoltage(dv, vch.VRange), sv.formatVoltage(dvCur, vch.VRange))
				}
				info = append(info, struct {
					text string
					col  color.Color
				}{text, col})
			}
		}
	}

	// Draw the box
	lineHeight := 20
	// Calculate box width based on content
	maxW := float32(0)
	for _, item := range info {
		left, _, right, _ := sv.scp.boundString(item.text)
		if right-left > maxW {
			maxW = right - left
		}
	}
	boxWidth := int(maxW) + 15
	boxHeight := len(info)*lineHeight + 10

	x := int(sv.mouseX) + 20
	y := int(sv.mouseY) + 20

	// Flip to left if it would touch or go beyond the right edge (with small margin)
	if x+boxWidth > bounds.Max.X-2 {
		x = int(sv.mouseX) - boxWidth - 20
	}
	// Constrain to left edge
	if x < bounds.Min.X+2 {
		x = bounds.Min.X + 2
	}

	// Ensure it's within Y bounds
	if y+boxHeight > bounds.Max.Y-2 {
		y = int(sv.mouseY) - boxHeight - 20
	}
	if y < bounds.Min.Y+2 {
		y = bounds.Min.Y + 2
	}

	rect := image.Rect(x, y, x+boxWidth, y+boxHeight)
	draw.Draw(sv.scp.ftScopeFullScreen, rect, &image.Uniform{color.RGBA{20, 20, 20, 220}}, image.ZP, draw.Over)
	// Draw border (inside the box bounds)
	for i := 0; i < boxWidth; i++ {
		sv.scp.ftScopeFullScreen.Set(x+i, y, color.White)
		sv.scp.ftScopeFullScreen.Set(x+i, y+boxHeight-1, color.White)
	}
	for i := 0; i < boxHeight; i++ {
		sv.scp.ftScopeFullScreen.Set(x, y+i, color.White)
		sv.scp.ftScopeFullScreen.Set(x+boxWidth-1, y+i, color.White)
	}

	for i, item := range info {
		sv.scp.addLabel(sv.scp.ftScopeFullScreen, x+5, y+5+(i+1)*lineHeight-5, item.text, item.col)
	}
}

func (sv *signalViewer) formatVoltage(mv float32, vRange genericps.RangeEnum) string {
	if genericps.InputRanges[vRange] >= 1000 {
		return fmt.Sprintf("%+.3f V", mv/1000.0)
	}
	return fmt.Sprintf("%+.1f mV", mv)
}

func (sv *signalViewer) formatTime(seconds float64) string {
	absT := math.Abs(seconds)
	unit := "s"
	val := seconds

	if absT < 1e-9 {
		val *= 1e12
		unit = "ps"
	} else if absT < 1e-6 {
		val *= 1e9
		unit = "ns"
	} else if absT < 1e-3 {
		val *= 1e6
		unit = "µs"
	} else if absT < 1 {
		val *= 1e3
		unit = "ms"
	}

	return fmt.Sprintf("%.2f %s", val, unit)
}

func (scp *ScpDesc) addFtXOffset(dx float64) {
	if scp.ftScopeSignalScreen == nil {
		return
	}
	scp.Settings.Time.TriggerTimeOffset += scp.maxScreenTime * dx / float64(scp.ftScopeSignalScreen.Bounds().Dx())
	switch {
	case scp.Settings.Time.TriggerTimeOffset < 0:
		scp.Settings.Time.TriggerTimeOffset = 0
	case scp.Settings.Time.TriggerTimeOffset > scp.maxScreenTime:
		scp.Settings.Time.TriggerTimeOffset = scp.maxScreenTime
	default:
	}
}

func (scp *ScpDesc) addTimeZoomBoxOffset(dt float64) {
	scp.timeZoomBoxOffset += dt
	maxOffset := scp.timeZoomMaxScreenTime - scp.maxScreenTime
	if maxOffset < 0 {
		maxOffset = 0
	}
	if scp.timeZoomBoxOffset < 0 {
		scp.timeZoomBoxOffset = 0
	}
	if scp.timeZoomBoxOffset > maxOffset {
		scp.timeZoomBoxOffset = maxOffset
	}
}

func (scp *ScpDesc) snapYToFtN(y float64) int {
	h := scp.ftScopeSignalScreen.Bounds().Dy()
	yRasterDiv := (float64(h) / float64(numberOfDivs)) / 5
	n := int(math.Round((y / yRasterDiv)))
	return n
}

func (scp *ScpDesc) offsetNToFtY(n int) float64 {
	h := float64(scp.ftScopeSignalScreen.Bounds().Dy())
	yRasterDiv := (h / float64(numberOfDivs)) / 5.0
	return float64(n) * yRasterDiv
}

func (scp *ScpDesc) setFtVDivsY() {
	if scp.ftScopeSignalScreen == nil {
		return
	}
	bounds := scp.ftScopeSignalScreen.Bounds()
	h := float32(bounds.Dy())
	dh := (h - 1) / numberOfDivs
	for i := range scp.ftDivsY {
		scp.ftDivsY[i] = -1.0
	}
	for i, y := 0, float32(bounds.Min.Y); y <= float32(bounds.Max.Y) && i < len(scp.ftDivsY); i, y = i+1, y+dh {
		scp.ftDivsY[i] = y
	}
}

func (scp *ScpDesc) setFtHDivsX() {
	if scp.ftScopeSignalScreen == nil {
		return
	}
	bounds := scp.ftScopeSignalScreen.Bounds()
	w := float64(bounds.Dx()) - 1
	dx := (w) / float64(numberOfDivs)
	unit := w / float64(scp.maxScreenTime)
	// When zoom window is open, use the view-relative phase so the grid slides
	// with timeZoomBoxOffset without moving TriggerTimeOffset (trigger point stays fixed).
	phaseTime := scp.Settings.Time.TriggerTimeOffset
	if scp.timeZoomWindow != nil {
		phaseTime -= scp.timeZoomBoxOffset
	}
	offset := phaseTime * unit
	n := float64(math.Round(float64(offset / dx)))
	offset = float64(snapN(float32(offset-n*dx), xSnapValue))
	x := float64(bounds.Min.X)
	for i := range scp.ftDivsX {
		scp.ftDivsX[i] = float32(x + offset)
		x = x + dx
	}
}

func drawGridDivisions(signalScreen draw.Image, divsY, divsX []float32, yOffset float32, col color.Color) {
	bounds := signalScreen.Bounds()
	if bounds.Empty() {
		return
	}
	if rgba, ok := signalScreen.(*image.RGBA); ok {
		cr, cg, cb, ca := col.RGBA()
		r, g, b, a := uint8(cr>>8), uint8(cg>>8), uint8(cb>>8), uint8(ca>>8)
		pix := rgba.Pix
		stride := rgba.Stride
		for _, v := range divsY {
			if v < 0 {
				continue
			}
			yi := int(math.Round(float64(v + yOffset)))
			if yi < bounds.Min.Y || yi >= bounds.Max.Y {
				continue
			}
			off := rgba.PixOffset(bounds.Min.X, yi)
			for x, counter := bounds.Min.X, 0; x < bounds.Max.X; x, counter = x+1, counter+1 {
				if counter%10 < 4 {
					pix[off] = r
					pix[off+1] = g
					pix[off+2] = b
					pix[off+3] = a
				}
				off += 4
			}
		}
		for _, v := range divsX {
			xi := int(math.Round(float64(v)))
			if xi < bounds.Min.X || xi >= bounds.Max.X {
				continue
			}
			off := rgba.PixOffset(xi, bounds.Min.Y)
			for y, counter := bounds.Min.Y, 0; y < bounds.Max.Y; y, counter = y+1, counter+1 {
				if counter%10 < 4 {
					pix[off] = r
					pix[off+1] = g
					pix[off+2] = b
					pix[off+3] = a
				}
				off += stride
			}
		}
		return
	}

	for _, v := range divsY {
		if v < 0 {
			continue
		}
		yi := int(math.Round(float64(v + yOffset)))
		for x, counter := bounds.Min.X, 0; x < bounds.Max.X; x, counter = x+1, counter+1 {
			if counter%10 < 4 {
				signalScreen.Set(x, yi, col)
			}
		}
	}
	for _, v := range divsX {
		xi := int(math.Round(float64(v)))
		for y, counter := bounds.Min.Y, 0; y < bounds.Max.Y; y, counter = y+1, counter+1 {
			if counter%10 < 4 {
				signalScreen.Set(xi, y, col)
			}
		}
	}
}

func (scp *ScpDesc) drawFtDivisions() {
	if scp.ftScopeSignalScreen == nil {
		return
	}
	bounds := scp.ftScopeSignalScreen.Bounds()
	draw.Draw(scp.ftScopeFullScreen, bounds, &image.Uniform{scp.theme.Color(ColorNameSignalBackground, 0)}, image.ZP, draw.Src)
	drawDivs := func(yOffset float32, col color.Color) {
		drawGridDivisions(scp.ftScopeSignalScreen, scp.ftDivsY[:], scp.ftDivsX[:], yOffset, col)
	}
	channelIndex := scp.displayMovedDivs - 1
	col := scp.theme.Color(ColorNameDivision, 0)
	if channelIndex >= 0 {
		var offsetInt int
		var chCol color.NRGBA
		if channelIndex < int(scp.channelCount) {
			offsetInt = scp.channelViewers[channelIndex].displayOffsetInt
			chCol = scp.Settings.Channels[channelIndex].Col[scp.Settings.ChannelColorIndex]
		} else {
			vchIdx := channelIndex - int(scp.channelCount)
			if vchIdx < len(scp.ftVChannelLabels) {
				offsetInt = scp.Settings.VirtualChannels[vchIdx].DisplayVOffset
				chCol = scp.Settings.VirtualChannels[vchIdx].Col[scp.Settings.ChannelColorIndex]
			}
		}

		if scp.displayMovedDivs > 0 && offsetInt != 0 {
			drawDivs(0, gray)
			yOffset := scp.offsetNToFtY(offsetInt)
			drawDivs(float32(yOffset), chCol)
		} else {
			drawDivs(0, col)
		}
	} else {
		drawDivs(0, col)
	}
}

func (scp *ScpDesc) setTzVDivsY() {
	if scp.timeZoomScopeSignalScreen == nil {
		return
	}
	bounds := scp.timeZoomScopeSignalScreen.Bounds()
	h := float32(bounds.Dy())
	dh := (h - 1) / numberOfDivs
	for i := range scp.timeZoomDivsY {
		scp.timeZoomDivsY[i] = -1.0
	}
	for i, y := 0, float32(bounds.Min.Y); y <= float32(bounds.Max.Y) && i < len(scp.timeZoomDivsY); i, y = i+1, y+dh {
		scp.timeZoomDivsY[i] = y
	}
}

func (scp *ScpDesc) setTzHDivsX() {
	if scp.timeZoomScopeSignalScreen == nil {
		return
	}
	bounds := scp.timeZoomScopeSignalScreen.Bounds()
	w := float64(bounds.Dx()) - 1
	dx := (w) / float64(numberOfDivs)
	unit := w / float64(scp.timeZoomMaxScreenTime)
	offset := float64(scp.Settings.Time.TriggerTimeOffset) * unit
	n := float64(math.Round(float64(offset / dx)))
	offset = float64(snapN(float32(offset-n*dx), xSnapValue))
	x := float64(bounds.Min.X)
	for i := range scp.timeZoomDivsX {
		scp.timeZoomDivsX[i] = float32(x + offset)
		x = x + dx
	}
}

func (scp *ScpDesc) drawTzDivisions() {
	if scp.timeZoomScopeSignalScreen == nil {
		return
	}
	bounds := scp.timeZoomScopeSignalScreen.Bounds()
	draw.Draw(scp.timeZoomScopeFullScreen, bounds, &image.Uniform{scp.theme.Color(ColorNameSignalBackground, 0)}, image.ZP, draw.Src)
	drawDivs := func(yOffset float32, col color.Color) {
		drawGridDivisions(scp.timeZoomScopeSignalScreen, scp.timeZoomDivsY[:], scp.timeZoomDivsX[:], yOffset, col)
	}
	channelIndex := scp.displayMovedDivs - 1
	col := scp.theme.Color(ColorNameDivision, 0)
	if channelIndex >= 0 {
		var offsetInt int
		var chCol color.NRGBA
		if channelIndex < int(scp.channelCount) {
			offsetInt = scp.channelViewers[channelIndex].displayOffsetInt
			chCol = scp.Settings.Channels[channelIndex].Col[scp.Settings.ChannelColorIndex]
		} else {
			vchIdx := channelIndex - int(scp.channelCount)
			if scp.Settings != nil && vchIdx < len(scp.Settings.VirtualChannels) {
				offsetInt = scp.Settings.VirtualChannels[vchIdx].DisplayVOffset
				chCol = scp.Settings.VirtualChannels[vchIdx].Col[scp.Settings.ChannelColorIndex]
			} else if scp.Settings != nil {
				rchIdx := vchIdx - len(scp.Settings.VirtualChannels)
				scp.remoteChannelsMu.RLock()
				if rchIdx < len(scp.remoteChannels) {
					offsetInt = scp.remoteChannels[rchIdx].DisplayVOffset
					chCol = scp.remoteChannels[rchIdx].Color
				}
				scp.remoteChannelsMu.RUnlock()
			}
		}

		if scp.displayMovedDivs > 0 && offsetInt != 0 {
			drawDivs(0, gray)
			yOffset := scp.offsetNToFtY(offsetInt)
			drawDivs(float32(yOffset), chCol)
		} else {
			drawDivs(0, col)
		}
	} else {
		drawDivs(0, col)
	}
}
func (scp *ScpDesc) clipFtChRangeScrs(w, h float32) (leftMargin, rightMargin float32) {
	numberOfEnabledChannels := scp.numberOfAllEnabledChannels()
	if numberOfEnabledChannels == 0 {
		leftMargin = defaultLeftMargin
		rightMargin = defaultRightMargin
		return
	}
	leftColumnCount := numberOfEnabledChannels / 2
	rightColumnCount := numberOfEnabledChannels / 2
	if numberOfEnabledChannels%2 != 0 {
		leftColumnCount++
	}
	leftMargin = float32(leftColumnCount) * scp.rangeMargin
	if rightColumnCount == 0 {
		rightMargin = defaultRightMargin
	} else {
		rightMargin = float32(rightColumnCount) * scp.rangeMargin
	}
	start := float32(0)
	end := scp.rangeMargin
	for channelIndex := range scp.channelViewers {
		channel := &scp.Settings.Channels[channelIndex]
		channelViewer := &scp.channelViewers[channelIndex]
		if channel.Enabled {
			channelViewer.label = newFtChannelLabelViewer(scp.ftScopeFullScreen,
				image.Rect(int(math.Round(float64(start))), 0, int(math.Round(float64(end))), int(math.Round(float64(h-defaultTimeMargin)))),
				channelIndex, image.Rect(int(math.Round(float64(leftMargin))), defaultTopMargin,
					int(math.Round(float64(w-rightMargin))), int(math.Round(float64(h-defaultBottomMargin)))), scp, false)
			scp.addFtDrawer(&channelViewer.label)
			switch {
			case leftColumnCount > 1:
				channelViewer.leftLabel = true
				leftColumnCount--
				start = end
				end += scp.rangeMargin
			case leftColumnCount == 1:
				channelViewer.leftLabel = true
				leftColumnCount--
				start = w - rightMargin
				end = start + scp.rangeMargin
			default:
				channelViewer.leftLabel = false
				start = end
				end += scp.rangeMargin
			}
			channelViewer.hasScreenPartition = true
		} else {
			channelViewer.hasScreenPartition = false
		}
	}
	scp.ftVChannelLabels = make([]ftVChannelLabelViewer, len(scp.Settings.VirtualChannels))
	for vChannelIndex := range scp.Settings.VirtualChannels {
		vch := &scp.Settings.VirtualChannels[vChannelIndex]
		if vch.Enabled {
			scp.ftVChannelLabels[vChannelIndex] = newFtVChannelLabelViewer(scp.ftScopeFullScreen,
				image.Rect(int(math.Round(float64(start))), 0, int(math.Round(float64(end))), int(math.Round(float64(h-defaultTimeMargin)))),
				vChannelIndex, image.Rect(int(math.Round(float64(leftMargin))), defaultTopMargin,
					int(math.Round(float64(w-rightMargin))), int(math.Round(float64(h-defaultBottomMargin)))), false, scp, false)
			scp.addFtDrawer(&scp.ftVChannelLabels[vChannelIndex])

			switch {
			case leftColumnCount > 1:
				scp.ftVChannelLabels[vChannelIndex].leftLabel = true
				leftColumnCount--
				start = end
				end += scp.rangeMargin
			case leftColumnCount == 1:
				scp.ftVChannelLabels[vChannelIndex].leftLabel = true
				leftColumnCount--
				start = w - rightMargin
				end = start + scp.rangeMargin
			default:
				scp.ftVChannelLabels[vChannelIndex].leftLabel = false
				start = end
				end += scp.rangeMargin
			}
		}
	}

	scp.remoteChannelsMu.RLock()
	scp.ftRemoteChannelLabels = make([]ftRemoteChannelLabelViewer, len(scp.remoteChannels))
	for rIdx := range scp.remoteChannels {
		rch := &scp.remoteChannels[rIdx]
		if rch.Enabled {
			scp.ftRemoteChannelLabels[rIdx] = newFtRemoteChannelLabelViewer(scp.ftScopeFullScreen,
				image.Rect(int(math.Round(float64(start))), 0, int(math.Round(float64(end))), int(math.Round(float64(h-defaultTimeMargin)))),
				rIdx, image.Rect(int(math.Round(float64(leftMargin))), defaultTopMargin,
					int(math.Round(float64(w-rightMargin))), int(math.Round(float64(h-defaultBottomMargin)))), false, scp, false)
			scp.addFtDrawer(&scp.ftRemoteChannelLabels[rIdx])

			switch {
			case leftColumnCount > 1:
				scp.ftRemoteChannelLabels[rIdx].leftLabel = true
				leftColumnCount--
				start = end
				end += scp.rangeMargin
			case leftColumnCount == 1:
				scp.ftRemoteChannelLabels[rIdx].leftLabel = true
				leftColumnCount--
				start = w - rightMargin
				end = start + scp.rangeMargin
			default:
				scp.ftRemoteChannelLabels[rIdx].leftLabel = false
				start = end
				end += scp.rangeMargin
			}
		}
	}
	scp.remoteChannelsMu.RUnlock()

	return
}

func (scp *ScpDesc) partitionFtScreen(w, h float32) {
	ip := scp.ftScopeFullScreen.(*image.RGBA)
	scp.ftDrawers = nil
	leftMargin, rightMargin := scp.clipFtChRangeScrs(w, h)
	scp.ftScopeSignalScreen = ip.SubImage(image.Rect(int(math.Round(float64(leftMargin))),
		defaultTopMargin, int(math.Round(float64(w-rightMargin))),
		int(math.Round(float64(h-defaultBottomMargin))))).(draw.RGBA64Image)
	sampleMultiplier := 1.0
	if scp.timeZoomWindow != nil && scp.timeZoomMaxScreenTime > scp.maxScreenTime && scp.maxScreenTime > 0 {
		sampleMultiplier = scp.timeZoomMaxScreenTime / scp.maxScreenTime
		if sampleMultiplier > 1000 {
			sampleMultiplier = 1000
		}
		if sampleMultiplier < 1.0 {
			sampleMultiplier = 1.0
		}
	}
	screenWidth := scp.ftTargetScreenWidth(sampleMultiplier)
	scp.psControl.SetScopeScreenWidth(screenWidth)
	scp.ftBottomLabelViewer = newTimelLabelViewer(scp.ftScopeFullScreen,
		image.Rect(int(math.Round(0)), int(math.Round(float64(h-defaultTimeMargin))),
			int(math.Round(float64(w))), int(math.Round(float64(h)))), scp, false)
	scp.addFtDrawer(scp.ftBottomLabelViewer)
	scp.addFtDrawer(newSignalViewer(scp.ftScopeFullScreen, scp.ftScopeSignalScreen.Bounds(), scp, false))
	scp.addFtDrawer(scp.triggerPoint)
}

func (scp *ScpDesc) addTzDrawer(d drawer) {
	scp.timeZoomDrawers = append(scp.timeZoomDrawers, d)
}

func (scp *ScpDesc) clipTzChRangeScrs(w, h float32) (leftMargin, rightMargin float32) {
	numberOfEnabledChannels := scp.numberOfAllEnabledChannels()
	if numberOfEnabledChannels == 0 {
		leftMargin = defaultLeftMargin
		rightMargin = defaultRightMargin
		return
	}
	leftColumnCount := numberOfEnabledChannels / 2
	rightColumnCount := numberOfEnabledChannels / 2
	if numberOfEnabledChannels%2 != 0 {
		leftColumnCount++
	}
	leftMargin = float32(leftColumnCount) * scp.rangeMargin
	if rightColumnCount == 0 {
		rightMargin = defaultRightMargin
	} else {
		rightMargin = float32(rightColumnCount) * scp.rangeMargin
	}
	start := float32(0)
	end := scp.rangeMargin
	for channelIndex := range scp.channelViewers {
		channel := &scp.Settings.Channels[channelIndex]
		channelViewer := &scp.channelViewers[channelIndex]
		if channel.Enabled {
			tzLabel := newFtChannelLabelViewer(scp.timeZoomScopeFullScreen,
				image.Rect(int(math.Round(float64(start))), 0, int(math.Round(float64(end))), int(math.Round(float64(h-defaultTimeMargin)))),
				channelIndex, image.Rect(int(math.Round(float64(leftMargin))), defaultTopMargin,
					int(math.Round(float64(w-rightMargin))), int(math.Round(float64(h-defaultBottomMargin)))), scp, true)
			channelViewer.tzLabel = &tzLabel
			scp.addTzDrawer(channelViewer.tzLabel)
			switch {
			case leftColumnCount > 1:
				channelViewer.leftLabel = true
				leftColumnCount--
				start = end
				end += scp.rangeMargin
			case leftColumnCount == 1:
				channelViewer.leftLabel = true
				leftColumnCount--
				start = w - rightMargin
				end = start + scp.rangeMargin
			default:
				channelViewer.leftLabel = false
				start = end
				end += scp.rangeMargin
			}
			channelViewer.hasScreenPartition = true
		} else {
			channelViewer.hasScreenPartition = false
			channelViewer.tzLabel = nil
		}
	}
	scp.tzVChannelLabels = make([]ftVChannelLabelViewer, len(scp.Settings.VirtualChannels))
	for vChannelIndex := range scp.Settings.VirtualChannels {
		vch := &scp.Settings.VirtualChannels[vChannelIndex]
		if vch.Enabled {
			scp.tzVChannelLabels[vChannelIndex] = newFtVChannelLabelViewer(scp.timeZoomScopeFullScreen,
				image.Rect(int(math.Round(float64(start))), 0, int(math.Round(float64(end))), int(math.Round(float64(h-defaultTimeMargin)))),
				vChannelIndex, image.Rect(int(math.Round(float64(leftMargin))), defaultTopMargin,
					int(math.Round(float64(w-rightMargin))), int(math.Round(float64(h-defaultBottomMargin)))), false, scp, true)
			scp.addTzDrawer(&scp.tzVChannelLabels[vChannelIndex])

			switch {
			case leftColumnCount > 1:
				scp.tzVChannelLabels[vChannelIndex].leftLabel = true
				leftColumnCount--
				start = end
				end += scp.rangeMargin
			case leftColumnCount == 1:
				scp.tzVChannelLabels[vChannelIndex].leftLabel = true
				leftColumnCount--
				start = w - rightMargin
				end = start + scp.rangeMargin
			default:
				scp.tzVChannelLabels[vChannelIndex].leftLabel = false
				start = end
				end += scp.rangeMargin
			}
		}
	}

	scp.remoteChannelsMu.RLock()
	scp.tzRemoteChannelLabels = make([]ftRemoteChannelLabelViewer, len(scp.remoteChannels))
	for rIdx := range scp.remoteChannels {
		rch := &scp.remoteChannels[rIdx]
		if rch.Enabled {
			scp.tzRemoteChannelLabels[rIdx] = newFtRemoteChannelLabelViewer(scp.timeZoomScopeFullScreen,
				image.Rect(int(math.Round(float64(start))), 0, int(math.Round(float64(end))), int(math.Round(float64(h-defaultTimeMargin)))),
				rIdx, image.Rect(int(math.Round(float64(leftMargin))), defaultTopMargin,
					int(math.Round(float64(w-rightMargin))), int(math.Round(float64(h-defaultBottomMargin)))), false, scp, true)
			scp.addTzDrawer(&scp.tzRemoteChannelLabels[rIdx])

			switch {
			case leftColumnCount > 1:
				scp.tzRemoteChannelLabels[rIdx].leftLabel = true
				leftColumnCount--
				start = end
				end += scp.rangeMargin
			case leftColumnCount == 1:
				scp.tzRemoteChannelLabels[rIdx].leftLabel = true
				leftColumnCount--
				start = w - rightMargin
				end = start + scp.rangeMargin
			default:
				scp.tzRemoteChannelLabels[rIdx].leftLabel = false
				start = end
				end += scp.rangeMargin
			}
		}
	}
	scp.remoteChannelsMu.RUnlock()

	return
}

func (scp *ScpDesc) partitionTzScreen(w, h float32) {
	ip := scp.timeZoomScopeFullScreen.(*image.RGBA)
	scp.timeZoomDrawers = nil
	leftMargin, rightMargin := scp.clipTzChRangeScrs(w, h)
	scp.timeZoomScopeSignalScreen = ip.SubImage(image.Rect(int(math.Round(float64(leftMargin))),
		defaultTopMargin, int(math.Round(float64(w-rightMargin))),
		int(math.Round(float64(h-defaultBottomMargin))))).(draw.RGBA64Image)

	scp.timeZoomBottomLabelViewer = newTimelLabelViewer(scp.timeZoomScopeFullScreen,
		image.Rect(int(math.Round(0)), int(math.Round(float64(h-defaultTimeMargin))),
			int(math.Round(float64(w))), int(math.Round(float64(h)))), scp, true)
	scp.addTzDrawer(scp.timeZoomBottomLabelViewer)
	scp.addTzDrawer(newSignalViewer(scp.timeZoomScopeFullScreen, scp.timeZoomScopeSignalScreen.Bounds(), scp, true))
	scp.addTzDrawer(scp.timeZoomTriggerPoint)
}

func (scp *ScpDesc) ftRasterGenerator(wInt int, hInt int) image.Image {
	ws := scp.Window.Canvas().Size()
	scp.Settings.Window.Height = ws.Height
	scp.Settings.Window.Width = ws.Width
	defer scp.screenLocker.Unlock()
	scp.screenLocker.Lock()
	w := float32(wInt)
	h := float32(hInt)
	rect := scp.ftScopeFullScreen.Bounds()
	if wInt != rect.Max.X-rect.Min.X || hInt != rect.Max.Y-rect.Min.Y { // window resized
		slog.Debug("RESIZED")
		scp.ftScopeFullScreen = scp.newScopeScreen(image.Point{wInt, hInt})
		switch scp.triggerSettingMsg.Type {
		case control.Simple:
			scp.triggerPoint = newTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.Advanced:
			scp.triggerPoint = newAdvTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.Window:
			scp.triggerPoint = newWindowTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.WindowPulseWidth, control.RiseFall:
			scp.triggerPoint = newWindowPulseWidthTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.WindowDropout:
			scp.triggerPoint = newWindowDropoutTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.Runt:
			scp.triggerPoint = newRuntTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.Complex:
			scp.triggerPoint = newComplexTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.Interval, control.PulseWidth, control.Dropout:
			scp.triggerPoint = newIntervalTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		default:
			scp.triggerPoint = newTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		}
		rect = scp.ftScopeFullScreen.Bounds()
		w = float32(rect.Dx())
		h = float32(rect.Dy())
		draw.Draw(scp.ftScopeFullScreen, scp.ftScopeFullScreen.Bounds(), &image.Uniform{scp.theme.Color(ColorNameSignalBackground, 0)}, image.ZP, draw.Src)
		getFlag(scp.repartition) //clear flag
		scp.partitionFtScreen(w, h)
	} else if getFlag(scp.repartition) {
		slog.Debug("REPARTITION")
		switch scp.triggerSettingMsg.Type {
		case control.Simple:
			scp.triggerPoint = newTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.Advanced:
			scp.triggerPoint = newAdvTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.Window:
			scp.triggerPoint = newWindowTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.WindowPulseWidth, control.RiseFall:
			scp.triggerPoint = newWindowPulseWidthTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.WindowDropout:
			scp.triggerPoint = newWindowDropoutTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.Runt:
			scp.triggerPoint = newRuntTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.Complex:
			scp.triggerPoint = newComplexTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		case control.Interval, control.PulseWidth, control.Dropout:
			scp.triggerPoint = newIntervalTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		default:
			scp.triggerPoint = newTriggerPointViewer(scp.ftScopeFullScreen, scp, false)
		}
		scp.partitionFtScreen(w, h)
		draw.Draw(scp.ftScopeFullScreen, scp.ftScopeFullScreen.Bounds(), &image.Uniform{scp.theme.Color(ColorNameSignalBackground, 0)}, image.ZP, draw.Src)
	} else if scp.ftScopeSignalScreen == nil {
		slog.Debug("ftScopeSignalScreen == nil")
	} else if getFlag(scp.themeChanged) {
		slog.Debug("themeChanged")
		draw.Draw(scp.ftScopeFullScreen, scp.ftScopeFullScreen.Bounds(), &image.Uniform{scp.theme.Color(ColorNameSignalBackground, 0)}, image.ZP, draw.Src)
		for channelIndex := range scp.channelViewers {
			channelViewer := &scp.channelViewers[channelIndex]
			channelViewer.label.enableRefresh()
		}
		if scp.ftBottomLabelViewer != nil {
			tl := scp.ftBottomLabelViewer.(*timeLabelViewer)
			tl.enableRefresh()
		}
	}
	scp.setFtVDivsY()
	scp.setFtHDivsX()
	for i := range scp.ftDrawers {
		scp.ftDrawers[i].draw()
	}
	return scp.ftScopeFullScreen
}
