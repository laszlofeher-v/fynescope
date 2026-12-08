package gui

import (
	"fmt"
	"fynescope/genericps"
	"fynescope/settings"
	"image"
	"image/color"
	"image/draw"
	"log/slog"
	"math"
	"math/cmplx"
	"sort"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"gonum.org/v1/gonum/dsp/fourier"
)

// bodePoint represents a single measured data point in a frequency response (Bode) sweep.
// It stores both the amplitude ratio and the relative phase offset at a specific frequency,
// along with vectors for phase averaging to prevent discontinuities at +/-180 degrees.
type bodePoint struct {
	targetFreq float64 // The commanded/target sweep frequency set on the signal generator.
	freq       float64 // The actual frequency measured from reference channel zero-crossings.
	amp        float64 // The running-average amplitude (linear peak amplitude in mV).
	ampSum     float64 // Accumulated amplitude sum used for running-average computation.
	refAmp     float64 // Averaged reference channel amplitude in mV at this frequency.
	refAmpSum  float64 // Accumulated reference amplitude sum for running-average computation.
	re         float64 // Averaged real part of complex transfer ratio H = V_ch / V_ref.
	im         float64 // Averaged imaginary part of complex transfer ratio H = V_ch / V_ref.
	reSum      float64 // Accumulated real component sum for vector averaging.
	imSum      float64 // Accumulated imaginary component sum for vector averaging.
	phase      float64 // The relative phase in degrees, wrapped within the range (-180, +180].
	phaseCos   float64 // Accumulated cosine components used for vector-based phase averaging.
	phaseSin   float64 // Accumulated sine components used for vector-based phase averaging.
	count      int     // Number of measurements blended into this point.
	needsDraw  bool    // Flag indicating that this point was updated and needs rendering on the next display refresh.
}

type (
	// ffViewer implements the custom scope screen drawer and interaction controller for the F(f) Bode plot panel.
	// It handles drawing grid divisions, frequency response curves, processing user drags for scrolling axes,
	// and displaying cursor measurement overlays.
	ffViewer struct {
		rasterPartition                                 // Embedded base raster properties including refresh flag and image pointers.
		scp                     *ScpDesc                // Reference to the global program state descriptor.
		labelBounds             map[int]image.Rectangle // Bounding boxes of interactive screen labels for dragging/interaction (-1 for X-axis, channel index for Y-axis).
		selectedChannel         int                     // The currently active channel index under interaction (-1 for X-axis/frequency scroll, -2 for none).
		frequencyOffsetFraction float64                 // Accumulates fine mouse dragging increments along the logarithmic frequency axis.
		lastMaxDb               float64                 // Cached maximum decibel value from the last full layout render.
		lastMinDb               float64                 // Cached minimum decibel value from the last full layout render.

		fft       *fourier.FFT // Pre-configured FFT structure for fast signal processing.
		samples   []float64    // Temporary buffer for FFT input samples.
		fftResult []complex128 // Temporary buffer for FFT output coefficients.
		m         int          // Internal variable for gonum DSP operations.

		showInspector         bool      // Toggled on when the user right-clicks and drags inside the signal screen.
		refActive             bool      // Reference point state for interval measurement
		refDragging           bool      // Whether the reference point is currently being dragged
		refX, refY            float32   // Coordinates of the reference point
		mouseX, mouseY        float32   // Current mouse coordinates on the scope raster image.
		inspectorLastX        float32   // Previous X coordinate to detect mouse movement.
		inspectorLastY        float32   // Previous Y coordinate to detect mouse movement.
		inspectorSumAmp       []float64 // Sum of amplitudes at current cursor frequency across channels.
		inspectorSumPhase     []float64 // Sum of phases at current cursor frequency across channels.
		inspectorSumAmpCur    []float64 // Sum of amplitudes at current cursor Y-position across channels.
		inspectorSumPhaseCur  []float64 // Sum of phases at current cursor Y-position across channels.
		inspectorDispAmp      []float64 // Averaged amplitude displayed in the inspector overlay.
		inspectorDispPhase    []float64 // Averaged phase displayed in the inspector overlay.
		inspectorDispAmpCur   []float64 // Averaged Y-position amplitude displayed in the inspector overlay.
		inspectorDispPhaseCur []float64 // Averaged Y-position phase displayed in the inspector overlay.
		inspectorSamples      int       // Count of data frames collected in the current averaging period.
		inspectorLastUpdate   time.Time // Timestamp of the last visual update of the inspector values.

		// cached scratch slices reused per drawInspector/drawChannels call to avoid per-frame allocs
		instAmp          []float64
		instPhase        []float64
		instAmpCur       []float64
		instPhaseCur     []float64
		smoothedPhaseBuf []float64
	}
)

var (
	_ cursorable = (*ffViewer)(nil)
)

// newFfViewer constructs a new ffViewer instance, initializing default interactive selections.
func newFfViewer(img rasterImage, imgRect image.Rectangle, scp *ScpDesc) *ffViewer {
	return &ffViewer{
		rasterPartition: rasterPartition{img: img, imgRect: imgRect, refreshFlag: true},
		scp:             scp,
		labelBounds:     make(map[int]image.Rectangle),
		selectedChannel: -2, // -2: none, -1: x-axis
	}
}

// draw renders the complete frequency response visual interface on the scope screen.
// It handles drawing the grid system (logarithmic vertical grid lines for frequency,
// horizontal grid lines for division reference), adding axis scale labels (e.g. Hz, kHz, V, dB, degrees),
// and calling the routines to draw individual channel response curves and the inspector popup.
func (ff *ffViewer) draw() {
	if !ff.scp.shouldDrawRaster(ffTabIndex) {
		return
	}
	fullRefresh := ff.refreshFlag
	ff.refreshFlag = false

	if fullRefresh {
		ff.labelBounds = make(map[int]image.Rectangle)
	}
	bounds := ff.scp.ffScopeSignalScreen.Bounds()
	w := float64(bounds.Dx() - 1)
	if w <= 0 {
		w = 1
	}
	h := float64(bounds.Dy())

	// Background and Grid
	gridCol := ff.scp.Settings.Channels[ff.scp.Settings.ChannelColorIndex].Col[ff.scp.Settings.ChannelColorIndex]
	gridCol = color.NRGBA{50, 50, 50, 255}

	// Frequency Axis (Horizontal) using Ff parameters
	minFreq := ff.scp.Settings.Ff.MinFreq
	maxFreq := ff.scp.Settings.Ff.MaxFreq
	freqRange := maxFreq - minFreq
	if freqRange <= 0 {
		freqRange = 1000 // safe fallback
	}

	// Add horizontal drag/scroll hit box for X axis
	ff.labelBounds[-1] = image.Rect(bounds.Min.X, bounds.Max.Y, bounds.Max.X, bounds.Max.Y+40)

	drawVDiv := func(xf float64, col color.Color) {
		ixf := int(math.Round(xf))
		if ixf >= bounds.Min.X && ixf <= bounds.Max.X {
			counter := 0
			for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
				if counter%10 < 4 {
					ff.scp.ffScopeFullScreen.Set(ixf, y, col)
				}
				counter++
			}
		}
	}

	drawHDiv := func(yf float64, col color.Color) {
		iyf := int(math.Round(yf))
		if iyf >= bounds.Min.Y && iyf <= bounds.Max.Y {
			counter := 0
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				if counter%10 < 4 {
					ff.scp.ffScopeFullScreen.Set(x, iyf, col)
				}
				counter++
			}
		}
	}

	channelIndex := ff.scp.displayMovedDivs - 1
	var yOffsetShift float64
	if channelIndex >= 0 {
		if channelIndex < int(ff.scp.channelCount) {
			channelViewer := &ff.scp.channelViewers[channelIndex]
			yOffsetShift = channelViewer.ffDisplayOffsetFraction
		} else {
			vchIdx := channelIndex - int(ff.scp.channelCount)
			if vchIdx < len(ff.scp.Settings.VirtualChannels) {
				yOffsetShift = ff.offsetNToFf(ff.scp.Settings.VirtualChannels[vchIdx].FfDisplayVOffset)
			} else {
				yOffsetShift = 0
			}
		}
	}

	if fullRefresh {
		// Draw horizontal linear grid (amplitude)
		for i := -40; i <= 48; i++ {
			yf := float64(bounds.Min.Y) + float64(i)*h/8.0

			if channelIndex >= 0 {
				drawHDiv(yf, color.NRGBA{50, 50, 50, 255})
				var col color.NRGBA
				if channelIndex < int(ff.scp.channelCount) {
					col = ff.scp.Settings.Channels[channelIndex].Col[ff.scp.Settings.ChannelColorIndex]
				} else {
					vchIdx := channelIndex - int(ff.scp.channelCount)
					if vchIdx < len(ff.scp.Settings.VirtualChannels) {
						col = ff.scp.Settings.VirtualChannels[vchIdx].Col[ff.scp.Settings.ChannelColorIndex]
					} else {
						col = ff.scp.Settings.Channels[0].Col[ff.scp.Settings.ChannelColorIndex] // Fallback
					}
				}
				counter := 0
				yfShifted := yf + yOffsetShift
				for x := bounds.Min.X; x < bounds.Max.X; x++ {
					if counter%10 < 4 {
						if yfShifted >= float64(bounds.Min.Y) && yfShifted < float64(bounds.Max.Y) {
							ff.scp.ffScopeFullScreen.Set(x, int(math.Round(yfShifted)), col)
						}
					}
					counter++
				}
			} else {
				drawHDiv(yf, gridCol)
			}
		}
	}

	if fullRefresh {
		if ff.scp.Settings.Ff.XAxisLog {
			// Draw vertical logarithmic grid (frequency)
			logMin := math.Log10(math.Max(minFreq, 1e-6))
			logMax := math.Log10(math.Max(maxFreq, math.Max(minFreq, 1e-6)*1.001))
			logRange := logMax - logMin

			getX := func(f float64) float64 {
				if f <= 0 {
					f = 1e-6
				}
				return float64(bounds.Min.X) + ((math.Log10(f)-logMin)/logRange)*w
			}

			startDecade := int(math.Floor(logMin))
			endDecade := int(math.Ceil(logMax))
			numDecades := logMax - logMin

			var multipliers []int
			if numDecades <= 1.2 {
				multipliers = []int{1, 2, 3, 4, 5, 6, 7, 8, 9}
			} else if numDecades <= 3.5 {
				multipliers = []int{1, 2, 5}
			} else {
				multipliers = []int{1}
			}

			decadePointsCount := 0
			for dec := startDecade; dec <= endDecade; dec++ {
				base := math.Pow(10, float64(dec))
				for _, j := range multipliers {
					f := base * float64(j)
					if f >= minFreq && f <= maxFreq {
						decadePointsCount++
					}
				}
			}

			if decadePointsCount < 4 {
				// Narrow frequency interval on log scale (e.g. 13 MHz to 14 MHz):
				// Standard decade multipliers (1..9) don't subdivide this span sufficiently.
				// Generate nice frequency steps mapped to logarithmic X coordinates.
				col := gridCol
				if channelIndex >= 0 {
					col = color.NRGBA{50, 50, 50, 255}
				}
				ff.drawLinearOrSmallSpanFreqGrid(bounds, w, minFreq, maxFreq, getX, false, col, drawVDiv)
			} else {
				// Standard multi-decade logarithmic grid
				lastLabelRight := -100000.0

				for dec := startDecade; dec <= endDecade; dec++ {
					base := math.Pow(10, float64(dec))
					for j := 1; j < 10; j++ {
						f := base * float64(j)
						xf := getX(f)
						if xf >= float64(bounds.Min.X) && xf <= float64(bounds.Max.X) {
							col := gridCol
							if channelIndex >= 0 {
								col = color.NRGBA{50, 50, 50, 255}
							}

							shouldLabel := false
							for _, m := range multipliers {
								if j == m {
									shouldLabel = true
									break
								}
							}

							if j == 1 {
								ixf := int(math.Round(xf))
								for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
									ff.scp.ffScopeFullScreen.Set(ixf, y, col)
								}
							} else {
								drawVDiv(xf, col)
							}

							if shouldLabel {
								vstr := formatDecadeFreq(f)
								left, _, right, _ := ff.scp.boundString(vstr)
								lblW := float64(right - left)
								drawX := xf - lblW/2.0
								if drawX >= lastLabelRight+8.0 {
									ff.scp.addLabel(ff.scp.ffScopeFullScreen, int(math.Round(drawX)), bounds.Max.Y+20, vstr, color.NRGBA{200, 200, 200, 255})
									lastLabelRight = drawX + lblW
								}
							}
						}
					}
				}
			}
		} else {
			// Draw vertical linear grid (frequency)
			span := maxFreq - minFreq
			if span <= 0 {
				span = 1e6
			}
			linearGetX := func(f float64) float64 {
				return float64(bounds.Min.X) + ((f-minFreq)/span)*w
			}
			col := gridCol
			if channelIndex >= 0 {
				col = color.NRGBA{50, 50, 50, 255}
			}
			ff.drawLinearOrSmallSpanFreqGrid(bounds, w, minFreq, maxFreq, linearGetX, true, col, drawVDiv)
		}
	}

	yLabelOffsetLeft := 0
	yLabelOffsetRight := 0
	yCount := 0

	if fullRefresh {
		totalChannels := int(ff.scp.channelCount) + len(ff.scp.Settings.VirtualChannels)
		for i := 0; i < totalChannels; i++ {
			var enabled bool
			var col color.NRGBA
			var vRange genericps.RangeEnum
			var ffDisplayVOffset int

			if i < int(ff.scp.channelCount) {
				ch := ff.scp.Settings.Channels[i]
				enabled = ch.Enabled
				col = ch.Col[ff.scp.Settings.ChannelColorIndex]
				vRange = ch.VRange
				ffDisplayVOffset = ch.FfDisplayVOffset
			} else {
				vch := ff.scp.Settings.VirtualChannels[i-int(ff.scp.channelCount)]
				enabled = vch.Enabled
				col = vch.Col[ff.scp.Settings.ChannelColorIndex]
				vRange = vch.VRange
				ffDisplayVOffset = vch.FfDisplayVOffset
			}

			if !enabled {
				continue
			}

			yOffset := ff.offsetNToFf(ffDisplayVOffset)

			var minX, maxX int
			if yCount%2 == 0 {
				minX = bounds.Min.X - 60 - yLabelOffsetLeft
				maxX = bounds.Min.X - yLabelOffsetLeft
			} else {
				minX = bounds.Max.X + yLabelOffsetRight
				maxX = bounds.Max.X + 60 + yLabelOffsetRight
			}
			ff.labelBounds[i] = image.Rect(minX, bounds.Min.Y, maxX, bounds.Max.Y)

			var unitName string
			if ff.scp.Settings.Dft.DisplayUnit == settings.UnitVoltage {
				maxV := genericps.RangeValuesMv[vRange]
				if maxV < 1000.0 {
					unitName = "mV"
				} else {
					unitName = "V"
					maxV /= 1000.0
				}

				lx_unit := 0
				left_u, _, right_u, _ := ff.scp.boundString(unitName)
				if yCount%2 == 0 {
					lx_unit = bounds.Min.X - int(right_u-left_u) - 5 - yLabelOffsetLeft
				} else {
					lx_unit = bounds.Max.X + 5 + yLabelOffsetRight
				}

				divH := h / 8.0
				j_min := math.Ceil(-yOffset / divH)
				yf_top := float64(bounds.Min.Y) + j_min*divH + yOffset

				stride := 1
				if divH < float64(fontSize)+6.0 {
					stride = 2
				}
				lastDrawnY := -100000.0
				unitDrawn := false
				unitY := yf_top + divH/2.0 + 10.0
				if unitY >= float64(bounds.Min.Y) && unitY <= float64(bounds.Max.Y) {
					ff.scp.addLabel(ff.scp.ffScopeFullScreen, lx_unit, int(math.Round(unitY)), unitName, col)
					unitDrawn = true
				}

				dv := maxV / 8.0
				for j := -40; j <= 48; j++ {
					if j%stride != 0 {
						continue
					}
					yf := float64(bounds.Min.Y) + float64(j)*divH + yOffset
					if yf < float64(bounds.Min.Y) || yf > float64(bounds.Max.Y) {
						continue
					}
					v := maxV - float64(j)*dv
					vstr := strconv.FormatFloat(v, 'f', 1, 64)
					if !unitDrawn {
						vstr += " " + unitName
						unitDrawn = true
					}

					left, top, right, bottom := ff.scp.boundString(vstr)
					drawY := yf - float64(top-bottom)/2.0
					if math.Abs(drawY-lastDrawnY) < float64(fontSize)-1.0 {
						continue
					}
					var lx int
					if yCount%2 == 0 {
						lx = bounds.Min.X - int(right-left) - 5 - yLabelOffsetLeft
					} else {
						lx = bounds.Max.X + 5 + yLabelOffsetRight
					}
					ff.scp.addLabel(ff.scp.ffScopeFullScreen, lx, int(math.Round(drawY)), vstr, col)
					lastDrawnY = drawY
				}
			} else {
				unitName = ff.scp.Settings.Dft.DisplayUnit
				if unitName == settings.UnitArbitraryDB {
					unitName = "dB"
				}
				lx_unit := 0
				left_u, _, right_u, _ := ff.scp.boundString(unitName)
				if yCount%2 == 0 {
					lx_unit = bounds.Min.X - int(right_u-left_u) - 5 - yLabelOffsetLeft
				} else {
					lx_unit = bounds.Max.X + 5 + yLabelOffsetRight
				}

				divH := h / 8.0
				j_min := math.Ceil(-yOffset / divH)
				yf_top := float64(bounds.Min.Y) + j_min*divH + yOffset

				stride := 1
				if divH < float64(fontSize)+6.0 {
					stride = 2
				}
				lastDrawnY := -100000.0
				unitDrawn := false
				unitY := yf_top + divH/2.0 + 10.0
				if unitY >= float64(bounds.Min.Y) && unitY <= float64(bounds.Max.Y) {
					ff.scp.addLabel(ff.scp.ffScopeFullScreen, lx_unit, int(math.Round(unitY)), unitName, col)
					unitDrawn = true
				}

				for j := -40; j <= 48; j++ {
					if j%stride != 0 {
						continue
					}
					yf := float64(bounds.Min.Y) + float64(j)*divH + yOffset
					if yf < float64(bounds.Min.Y) || yf > float64(bounds.Max.Y) {
						continue
					}
					v := float64(j) * -10.0
					vstr := strconv.FormatFloat(v, 'f', 0, 64)
					if !unitDrawn {
						vstr += " " + unitName
						unitDrawn = true
					}

					left, top, right, bottom := ff.scp.boundString(vstr)
					drawY := yf - float64(top-bottom)/2.0
					if math.Abs(drawY-lastDrawnY) < float64(fontSize)-1.0 {
						continue
					}
					var lx int
					if yCount%2 == 0 {
						lx = bounds.Min.X - int(right-left) - 5 - yLabelOffsetLeft
					} else {
						lx = bounds.Max.X + 5 + yLabelOffsetRight
					}
					ff.scp.addLabel(ff.scp.ffScopeFullScreen, lx, int(math.Round(drawY)), vstr, col)
					lastDrawnY = drawY
				}
			}

			if yCount%2 == 0 {
				yLabelOffsetLeft += 60
			} else {
				yLabelOffsetRight += 60
			}
			yCount++
		}

		hasPhase := false
		for i := 0; i < int(ff.scp.channelCount); i++ {
			if ff.scp.Settings.Channels[i].Enabled && ff.scp.Settings.Channels[i].FfPhaseEnabled {
				hasPhase = true
				break
			}
		}

		if hasPhase {
			col := color.NRGBA{160, 160, 160, 255}
			unitName := "°"
			lx_unit := 0
			left_u, _, right_u, _ := ff.scp.boundString(unitName)
			if yCount%2 == 0 {
				lx_unit = bounds.Min.X - int(right_u-left_u) - 5 - yLabelOffsetLeft
			} else {
				lx_unit = bounds.Max.X + 5 + yLabelOffsetRight
			}

			divHPhase := h / 8.0
			stride := 1
			if divHPhase < float64(fontSize)+6.0 {
				stride = 2
			}
			lastDrawnY := -100000.0
			unitY := float64(bounds.Min.Y) + divHPhase/2.0 + 10.0
			if unitY >= float64(bounds.Min.Y) && unitY <= float64(bounds.Max.Y) {
				ff.scp.addLabel(ff.scp.ffScopeFullScreen, lx_unit, int(math.Round(unitY)), unitName, col)
			}

			for j := 0; j <= 8; j++ {
				if j%stride != 0 && j != 0 && j != 8 {
					continue
				}
				yf := float64(bounds.Min.Y) + float64(j)*divHPhase
				v := 180.0 - float64(j)*45.0
				vstr := strconv.FormatFloat(v, 'f', 0, 64)

				left, top, right, bottom := ff.scp.boundString(vstr)
				drawY := yf - float64(top-bottom)/2.0
				if math.Abs(drawY-lastDrawnY) < float64(fontSize)-1.0 {
					continue
				}
				var lx int
				if yCount%2 == 0 {
					lx = bounds.Min.X - int(right-left) - 5 - yLabelOffsetLeft
				} else {
					lx = bounds.Max.X + 5 + yLabelOffsetRight
				}
				if yf >= float64(bounds.Min.Y) && yf <= float64(bounds.Max.Y) {
					ff.scp.addLabel(ff.scp.ffScopeFullScreen, lx, int(math.Round(drawY)), vstr, col)
					lastDrawnY = drawY
				}
			}

			if yCount%2 == 0 {
				yLabelOffsetLeft += 60
			} else {
				yLabelOffsetRight += 60
			}
			yCount++
		}
	}

	ff.drawChannels(minFreq, freqRange, w, h)

	if ff.showInspector {
		ff.drawInspector(w, h, bounds)
	}
}

// drawDashedLine draws a dashed segment between two coordinates on the target image.
// This is primarily used for phase plots to visually distinguish them from amplitude plots.
func drawDashedLine(img draw.Image, x0, y0, x1, y1 float32, c color.Color) {
	if img == nil {
		return
	}
	bounds := img.Bounds()
	if bounds.Empty() {
		return
	}
	if math.IsNaN(float64(x0)) || math.IsNaN(float64(y0)) || math.IsNaN(float64(x1)) || math.IsNaN(float64(y1)) {
		return
	}
	if math.IsInf(float64(x0), 0) || math.IsInf(float64(y0), 0) || math.IsInf(float64(x1), 0) || math.IsInf(float64(y1), 0) {
		return
	}
	const maxCoord = 1e8
	const minCoord = -1e8
	clampF := func(v float32) float64 {
		if v > maxCoord {
			return maxCoord
		}
		if v < minCoord {
			return minCoord
		}
		return float64(v)
	}
	ix0 := int(math.Round(clampF(x0)))
	iy0 := int(math.Round(clampF(y0)))
	ix1 := int(math.Round(clampF(x1)))
	iy1 := int(math.Round(clampF(y1)))
	if !clipLine(bounds, &ix0, &iy0, &ix1, &iy1) {
		return
	}

	x0, y0 = float32(ix0), float32(iy0)
	x1, y1 = float32(ix1), float32(iy1)
	dx := x1 - x0
	dy := y1 - y0
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	if dist == 0 {
		return
	}
	dashLen := float32(4.0)
	gapLen := float32(4.0)
	step := dashLen + gapLen

	for t := float32(0.0); t < dist; t += step {
		tEnd := t + dashLen
		if tEnd > dist {
			tEnd = dist
		}
		xStart := x0 + dx*(t/dist)
		yStart := y0 + dy*(t/dist)
		xEnd := x0 + dx*(tEnd/dist)
		yEnd := y0 + dy*(tEnd/dist)
		_ = drawLine(img, xStart, yStart, xEnd, yEnd, c)
	}
}

func calcFfDb(val float64, mode string, vRange genericps.RangeEnum, arbitraryDbRefV float64) float64 {
	if mode == settings.UnitDBFS {
		return 20 * math.Log10(val)
	}
	vPeak := val * float64(genericps.RangeValuesMv[vRange]) / 1000.0
	vRms := vPeak / math.Sqrt(2)
	switch mode {
	case settings.UnitDBV:
		return 20 * math.Log10(vRms/1.0)
	case settings.UnitDBU:
		return 20 * math.Log10(vRms/0.7746)
	case settings.UnitDBM:
		return 20 * math.Log10(vRms/0.2236)
	case settings.UnitArbitraryDB:
		ref := arbitraryDbRefV
		if ref <= 0 {
			ref = 1e-6
		}
		return 20 * math.Log10(vPeak/ref)
	default:
		return 20 * math.Log10(val)
	}
}

// drawChannels plots the amplitude (always) and phase (if enabled) frequency response curves for all enabled scope channels.
// Amplitude curves are drawn as solid lines (scaled as either linear peak voltage or logarithmic decibels).
// Phase curves are drawn as dashed, dimmed lines mapped on a fixed Y-scale from -180 to 180 degrees.
// To avoid messy vertical segments when phase wraps between -180 and +180 degrees, transitions exceeding 270 degrees are not joined.
func (ff *ffViewer) drawChannels(minFreq, freqRange, w, h float64) {
	bounds := ff.scp.ffScopeSignalScreen.Bounds()

	var getX func(f float64) float64
	if ff.scp.Settings.Ff.XAxisLog {
		logMin := math.Log10(math.Max(minFreq, 1e-6))
		logMax := math.Log10(math.Max(minFreq+freqRange, math.Max(minFreq, 1e-6)*1.001))
		logRange := logMax - logMin

		getX = func(f float64) float64 {
			if f <= 0 {
				f = 1e-6
			}
			return float64(bounds.Min.X) + ((math.Log10(f)-logMin)/logRange)*w
		}
	} else {
		span := freqRange
		if span <= 0 {
			span = 1e6
		}
		getX = func(f float64) float64 {
			return float64(bounds.Min.X) + ((f-minFreq)/span)*w
		}
	}

	totalChannels := int(ff.scp.channelCount) + len(ff.scp.Settings.VirtualChannels)
	for chIdx := 0; chIdx < totalChannels; chIdx++ {
		var enabled bool
		var col color.NRGBA
		var vRange genericps.RangeEnum
		var ffDisplayVOffset int
		var phaseEnabled bool

		if chIdx < int(ff.scp.channelCount) {
			ch := ff.scp.Settings.Channels[chIdx]
			enabled = ch.Enabled
			col = ch.Col[ff.scp.Settings.ChannelColorIndex]
			vRange = ch.VRange
			ffDisplayVOffset = ch.FfDisplayVOffset
			phaseEnabled = ch.FfPhaseEnabled
		} else {
			vch := ff.scp.Settings.VirtualChannels[chIdx-int(ff.scp.channelCount)]
			enabled = vch.Enabled
			col = vch.Col[ff.scp.Settings.ChannelColorIndex]
			vRange = vch.VRange
			ffDisplayVOffset = vch.FfDisplayVOffset
			phaseEnabled = false
		}

		if !enabled {
			continue
		}

		ff.scp.ffLocker.Lock()
		pts := make([]bodePoint, len(ff.scp.bodeBuffers[chIdx]))
		copy(pts, ff.scp.bodeBuffers[chIdx])
		ff.scp.ffLocker.Unlock()

		if len(pts) < 1 {
			continue
		}

		yOffset := ff.offsetNToFf(ffDisplayVOffset)

		if enabled {
			var prevX, prevY float32
			first := true

			for _, pt := range pts {
				if pt.freq < minFreq {
					continue
				}
				if pt.freq > minFreq+freqRange {
					break
				}

				x := float32(getX(pt.freq))
				var y float32

				if ff.scp.Settings.Dft.DisplayUnit == settings.UnitVoltage {
					val := pt.amp / genericps.RangeValuesMv[vRange]
					if val > 1.0 {
						val = 1.0
					}
					y = float32(float64(bounds.Min.Y) + (1.0-val)*h + yOffset)
				} else {
					dbFloor := -80.0
					val := pt.amp / genericps.RangeValuesMv[vRange]
					var db float64
					if val < 1e-10 {
						db = dbFloor
					} else {
						db = calcFfDb(val, ff.scp.Settings.Dft.DisplayUnit, vRange, ff.scp.Settings.Dft.ArbitraryDbRefV)
					}
					if db < dbFloor {
						db = dbFloor
					}
					if db > 0 {
						db = 0
					}
					y = float32(float64(bounds.Min.Y) + (db/dbFloor)*h + yOffset)
				}

				if !first {
					_ = drawLine(ff.scp.ffScopeSignalScreen, prevX, prevY, x, y, col)
				} else {
					first = false
					if len(pts) == 1 {
						_ = drawLine(ff.scp.ffScopeSignalScreen, x, y, x, y, col)
					}
				}
				prevX = x
				prevY = y
			}
		}

		if phaseEnabled {
			r, g, b, a := col.RGBA()
			dimmedCol := color.NRGBA{
				R: uint8(r >> 9),
				G: uint8(g >> 9),
				B: uint8(b >> 9),
				A: uint8(a >> 8),
			}

			if len(ff.smoothedPhaseBuf) != len(pts) {
				ff.smoothedPhaseBuf = make([]float64, len(pts))
			}
			smoothedPhases := smoothPhaseInto(pts, 7, ff.smoothedPhaseBuf)

			var prevX, prevY float32
			var prevPhase float64
			first := true

			for idx, pt := range pts {
				if pt.freq < minFreq {
					continue
				}
				if pt.freq > minFreq+freqRange {
					break
				}

				x := float32(getX(pt.freq))
				phase := smoothedPhases[idx]
				// Fixed scale: -180 to 180 degrees mapped to height h
				y := float32(float64(bounds.Min.Y) + (180.0-phase)/360.0*h)

				if !first {
					// Avoid drawing ugly vertical lines when the phase wraps around between -180 and 180 degrees.
					// We only draw the line segment if the difference between successive phases is less than 270 degrees.
					if math.Abs(phase-prevPhase) < 270.0 {
						drawDashedLine(ff.scp.ffScopeSignalScreen, prevX, prevY, x, y, dimmedCol)
					}
				} else {
					first = false
					if len(pts) == 1 {
						drawDashedLine(ff.scp.ffScopeSignalScreen, x, y, x, y, dimmedCol)
					}
				}
				prevX = x
				prevY = y
				prevPhase = phase
			}
		}
	}
	if ff.showInspector || ff.refActive {
		ff.drawInspector(w, h, ff.scp.ffScopeSignalScreen.Bounds())
	}
}

func (ff *ffViewer) calcValuesAt(mx float32, my float32, w float64, h float64, bounds image.Rectangle) (freqAtCursor float64, instAmp []float64, instPhase []float64, instAmpCur []float64, instPhaseCur []float64) {
	minFreq := ff.scp.Settings.Ff.MinFreq
	maxFreq := ff.scp.Settings.Ff.MaxFreq
	freqRange := maxFreq - minFreq
	if freqRange <= 0 {
		freqRange = 1000
	}

	fractionAtCursor := (float64(mx) - float64(bounds.Min.X)) / w
	if ff.scp.Settings.Ff.XAxisLog {
		logMin := math.Log10(math.Max(minFreq, 1e-6))
		logMax := math.Log10(math.Max(minFreq+freqRange, math.Max(minFreq, 1e-6)*1.001))
		logRange := logMax - logMin
		logF := logMin + fractionAtCursor*logRange
		freqAtCursor = math.Pow(10, logF)
	} else {
		freqAtCursor = minFreq + fractionAtCursor*freqRange
	}

	n := int(ff.scp.channelCount) + len(ff.scp.Settings.VirtualChannels)
	instAmp = make([]float64, n)
	instPhase = make([]float64, n)
	instAmpCur = make([]float64, n)
	instPhaseCur = make([]float64, n)

	for chIdx := 0; chIdx < n; chIdx++ {
		var enabled bool
		var vRange genericps.RangeEnum
		var ffDisplayVOffset int
		if chIdx < int(ff.scp.channelCount) {
			ch := ff.scp.Settings.Channels[chIdx]
			enabled = ch.Enabled
			vRange = ch.VRange
			ffDisplayVOffset = ch.FfDisplayVOffset
		} else {
			vch := ff.scp.Settings.VirtualChannels[chIdx-int(ff.scp.channelCount)]
			enabled = vch.Enabled
			vRange = vch.VRange
			ffDisplayVOffset = 0
		}
		if !enabled {
			continue
		}

		ff.scp.ffLocker.Lock()
		pts := make([]bodePoint, len(ff.scp.bodeBuffers[chIdx]))
		copy(pts, ff.scp.bodeBuffers[chIdx])
		ff.scp.ffLocker.Unlock()

		if len(pts) == 0 {
			continue
		}

		if len(ff.smoothedPhaseBuf) != len(pts) {
			ff.smoothedPhaseBuf = make([]float64, len(pts))
		}
		smoothedPhases := smoothPhaseInto(pts, 7, ff.smoothedPhaseBuf)

		var bestPt *bodePoint
		bestIdx := -1
		minDiff := math.MaxFloat64
		for i := range pts {
			diff := math.Abs(pts[i].freq - freqAtCursor)
			if diff < minDiff {
				minDiff = diff
				bestPt = &pts[i]
				bestIdx = i
			}
		}

		if bestPt != nil {
			instAmp[chIdx] = bestPt.amp
			instPhase[chIdx] = smoothedPhases[bestIdx]
		}

		yOffset := ff.offsetNToFf(ffDisplayVOffset)
		instPhaseCur[chIdx] = 180.0 - (float64(my)-float64(bounds.Min.Y))/h*360.0

		if ff.scp.Settings.Dft.DisplayUnit == settings.UnitVoltage {
			val_cursor := (float64(bounds.Min.Y) + h + yOffset - float64(my)) / h
			instAmpCur[chIdx] = val_cursor * float64(genericps.RangeValuesMv[vRange])
		} else {
			dbFloor := -80.0
			instAmpCur[chIdx] = (float64(my) - float64(bounds.Min.Y) - yOffset) / h * dbFloor
		}
	}
	return freqAtCursor, instAmp, instPhase, instAmpCur, instPhaseCur
}

// drawInspector draws a measurement overlay (crosshairs + dynamic info panel) on the screen.
func (ff *ffViewer) drawInspector(w, h float64, bounds image.Rectangle) {
	minFreq := ff.scp.Settings.Ff.MinFreq
	maxFreq := ff.scp.Settings.Ff.MaxFreq
	freqRange := maxFreq - minFreq
	if freqRange <= 0 {
		freqRange = 1000
	}

	if ff.showInspector {
		crosscol := color.RGBA{180, 180, 180, 180}
		mx := int(ff.mouseX)
		my := int(ff.mouseY)
		for i := bounds.Min.X; i < bounds.Max.X; i++ {
			ff.scp.ffScopeFullScreen.Set(i, my, crosscol)
		}
		for i := bounds.Min.Y; i < bounds.Max.Y; i++ {
			ff.scp.ffScopeFullScreen.Set(mx, i, crosscol)
		}
	}

	if ff.refActive {
		refcol := color.RGBA{255, 255, 0, 180}
		rx := int(ff.refX)
		ry := int(ff.refY)
		for i := bounds.Min.X; i < bounds.Max.X; i++ {
			ff.scp.ffScopeFullScreen.Set(i, ry, refcol)
		}
		for i := bounds.Min.Y; i < bounds.Max.Y; i++ {
			ff.scp.ffScopeFullScreen.Set(rx, i, refcol)
		}
	}

	if !ff.showInspector {
		return
	}

	freqAtCursor, instAmpLocal, instPhaseLocal, instAmpCurLocal, instPhaseCurLocal := ff.calcValuesAt(ff.mouseX, ff.mouseY, w, h, bounds)

	var refFreq float64
	var refInstAmp, refInstPhase, refInstAmpCur, refInstPhaseCur []float64
	if ff.refActive {
		refFreq, refInstAmp, refInstPhase, refInstAmpCur, refInstPhaseCur = ff.calcValuesAt(ff.refX, ff.refY, w, h, bounds)
	}

	var info []struct {
		text string
		col  color.Color
	}
	info = append(info, struct {
		text string
		col  color.Color
	}{"F: " + formatFreqHighRes(freqAtCursor), color.White})

	if ff.refActive {
		df := freqAtCursor - refFreq
		prefix := ""
		if df > 0 {
			prefix = "+"
		}
		info = append(info, struct {
			text string
			col  color.Color
		}{"ΔF: " + prefix + formatFreqHighRes(df), color.White})
	}

	moved := false
	if ff.mouseX != ff.inspectorLastX || ff.mouseY != ff.inspectorLastY {
		moved = true
		ff.inspectorLastX = ff.mouseX
		ff.inspectorLastY = ff.mouseY
	}

	totalChannels := int(ff.scp.channelCount) + len(ff.scp.Settings.VirtualChannels)
	if ff.inspectorSumAmp == nil || len(ff.inspectorSumAmp) != totalChannels {
		ff.inspectorSumAmp = make([]float64, totalChannels)
		ff.inspectorSumPhase = make([]float64, totalChannels)
		ff.inspectorSumAmpCur = make([]float64, totalChannels)
		ff.inspectorSumPhaseCur = make([]float64, totalChannels)

		ff.inspectorDispAmp = make([]float64, totalChannels)
		ff.inspectorDispPhase = make([]float64, totalChannels)
		ff.inspectorDispAmpCur = make([]float64, totalChannels)
		ff.inspectorDispPhaseCur = make([]float64, totalChannels)
	}

	if moved {
		for i := range ff.inspectorSumAmp {
			ff.inspectorSumAmp[i] = 0
			ff.inspectorSumPhase[i] = 0
			ff.inspectorSumAmpCur[i] = 0
			ff.inspectorSumPhaseCur[i] = 0
		}
		ff.inspectorSamples = 0
	}

	for i := 0; i < totalChannels; i++ {
		ff.inspectorSumAmp[i] += instAmpLocal[i]
		ff.inspectorSumPhase[i] += instPhaseLocal[i]
		ff.inspectorSumAmpCur[i] += instAmpCurLocal[i]
		ff.inspectorSumPhaseCur[i] += instPhaseCurLocal[i]
	}
	ff.inspectorSamples++

	now := time.Now()
	updateDisplay := false
	if moved || now.Sub(ff.inspectorLastUpdate) >= 500*time.Millisecond {
		updateDisplay = true
		ff.inspectorLastUpdate = now
	}

	if updateDisplay {
		for i := 0; i < totalChannels; i++ {
			if ff.inspectorSamples > 0 {
				ff.inspectorDispAmp[i] = ff.inspectorSumAmp[i] / float64(ff.inspectorSamples)
				ff.inspectorDispPhase[i] = ff.inspectorSumPhase[i] / float64(ff.inspectorSamples)
				ff.inspectorDispAmpCur[i] = ff.inspectorSumAmpCur[i] / float64(ff.inspectorSamples)
				ff.inspectorDispPhaseCur[i] = ff.inspectorSumPhaseCur[i] / float64(ff.inspectorSamples)
			}
			ff.inspectorSumAmp[i] = 0
			ff.inspectorSumPhase[i] = 0
			ff.inspectorSumAmpCur[i] = 0
			ff.inspectorSumPhaseCur[i] = 0
		}
		ff.inspectorSamples = 0
	}

	for chIdx := 0; chIdx < totalChannels; chIdx++ {
		var enabled bool
		var col color.NRGBA
		var vRange genericps.RangeEnum
		var phaseEnabled bool
		var chName string

		if chIdx < int(ff.scp.channelCount) {
			ch := ff.scp.Settings.Channels[chIdx]
			enabled = ch.Enabled
			col = ch.Col[ff.scp.Settings.ChannelColorIndex]
			vRange = ch.VRange
			phaseEnabled = ch.FfPhaseEnabled
			chName = fmt.Sprintf("Ch%c", 'A'+chIdx)
		} else {
			vch := ff.scp.Settings.VirtualChannels[chIdx-int(ff.scp.channelCount)]
			enabled = vch.Enabled
			col = vch.Col[ff.scp.Settings.ChannelColorIndex]
			vRange = vch.VRange
			phaseEnabled = false
			chName = vch.Name
		}

		if !enabled {
			continue
		}

		var ampStr, ampCurStr, phaseStr, phaseCurStr string

		if enabled {
			if ff.scp.Settings.Dft.DisplayUnit == settings.UnitVoltage {
				ampStr = formatVoltageFloat64(ff.inspectorDispAmp[chIdx], vRange)
				ampCurStr = formatVoltageFloat64(ff.inspectorDispAmpCur[chIdx], vRange)
			} else {
				val := ff.inspectorDispAmp[chIdx] / float64(genericps.RangeValuesMv[vRange])
				var db float64
				if val < 1e-10 {
					db = -80.0
				} else {
					db = calcFfDb(val, ff.scp.Settings.Dft.DisplayUnit, vRange, ff.scp.Settings.Dft.ArbitraryDbRefV)
				}
				if db < -80.0 {
					db = -80.0
				}
				if db > 0 {
					db = 0
				}
				unitStr := ff.scp.Settings.Dft.DisplayUnit
				if unitStr == settings.UnitArbitraryDB {
					unitStr = "dB"
				}
				ampStr = fmt.Sprintf("%+.1f%s", db, unitStr)
				ampCurStr = fmt.Sprintf("%+.1f%s", ff.inspectorDispAmpCur[chIdx], unitStr)
			}
		}

		if phaseEnabled {
			phaseStr = fmt.Sprintf("%+.1f°", ff.inspectorDispPhase[chIdx])
			phaseCurStr = fmt.Sprintf("%+.1f°", ff.inspectorDispPhaseCur[chIdx])
		}

		var line string
		if enabled && phaseEnabled {
			line = fmt.Sprintf("%s: %s/%s (Cur: %s/%s)", chName, ampStr, phaseStr, ampCurStr, phaseCurStr)
		} else if enabled {
			line = fmt.Sprintf("%s: %s (Cur: %s)", chName, ampStr, ampCurStr)
		} else {
			line = fmt.Sprintf("%s: %s (Cur: %s)", chName, phaseStr, phaseCurStr)
		}

		if ff.refActive {
			var dAmpStr, dAmpCurStr, dPhaseStr, dPhaseCurStr string

			if enabled {
				// inspectorDispAmp / refInstAmp hold linear amplitudes in mV (bodePoint.amp).
				// inspectorDispAmpCur / refInstAmpCur hold the crosshair Y level, already in the
				// display unit (mV in voltage mode, dB in any dB mode).
				dvAmpCur := ff.inspectorDispAmpCur[chIdx] - refInstAmpCur[chIdx]

				if ff.scp.Settings.Dft.DisplayUnit == settings.UnitVoltage {
					dvAmp := ff.inspectorDispAmp[chIdx] - refInstAmp[chIdx]
					dAmpStr = formatVoltageFloat64(dvAmp, vRange)
					dAmpCurStr = formatVoltageFloat64(dvAmpCur, vRange)
				} else {
					// The difference of two absolute dB levels (dBFS, dBV, ...) is a plain dB ratio.
					dDb := ff.ampToDb(ff.inspectorDispAmp[chIdx], vRange) - ff.ampToDb(refInstAmp[chIdx], vRange)
					dAmpStr = fmt.Sprintf("%+.1fdB", dDb)
					dAmpCurStr = fmt.Sprintf("%+.1fdB", dvAmpCur)
				}
			}
			if phaseEnabled {
				dPhaseStr = fmt.Sprintf("%+.1f°", wrapPhaseDeg(ff.inspectorDispPhase[chIdx]-refInstPhase[chIdx]))
				dPhaseCurStr = fmt.Sprintf("%+.1f°", wrapPhaseDeg(ff.inspectorDispPhaseCur[chIdx]-refInstPhaseCur[chIdx]))
			}

			if enabled && phaseEnabled {
				line += fmt.Sprintf(" Δ: %s/%s (ΔCur: %s/%s)", dAmpStr, dPhaseStr, dAmpCurStr, dPhaseCurStr)
			} else if enabled {
				line += fmt.Sprintf(" Δ: %s (ΔCur: %s)", dAmpStr, dAmpCurStr)
			} else {
				line += fmt.Sprintf(" Δ: %s (ΔCur: %s)", dPhaseStr, dPhaseCurStr)
			}
		}

		info = append(info, struct {
			text string
			col  color.Color
		}{line, col})
	}

	lineHeight := 20
	maxW := float32(0)
	for _, item := range info {
		left, _, right, _ := ff.scp.boundString(item.text)
		if right-left > maxW {
			maxW = right - left
		}
	}
	boxWidth := int(maxW) + 15
	boxHeight := len(info)*lineHeight + 10

	xBox := int(ff.mouseX) + 20
	yBox := int(ff.mouseY) + 20

	if xBox+boxWidth > bounds.Max.X-2 {
		xBox = int(ff.mouseX) - boxWidth - 20
	}
	if xBox < bounds.Min.X+2 {
		xBox = bounds.Min.X + 2
	}
	if yBox+boxHeight > bounds.Max.Y-2 {
		yBox = int(ff.mouseY) - boxHeight - 20
	}
	if yBox < bounds.Min.Y+2 {
		yBox = bounds.Min.Y + 2
	}

	rect := image.Rect(xBox, yBox, xBox+boxWidth, yBox+boxHeight)
	draw.Draw(ff.scp.ffScopeFullScreen, rect, &image.Uniform{color.RGBA{20, 20, 20, 220}}, image.ZP, draw.Over)
	for i := 0; i < boxWidth; i++ {
		ff.scp.ffScopeFullScreen.Set(xBox+i, yBox, color.White)
		ff.scp.ffScopeFullScreen.Set(xBox+i, yBox+boxHeight-1, color.White)
	}
	for i := 0; i < boxHeight; i++ {
		ff.scp.ffScopeFullScreen.Set(xBox, yBox+i, color.White)
		ff.scp.ffScopeFullScreen.Set(xBox+boxWidth-1, yBox+i, color.White)
	}

	for i, item := range info {
		ff.scp.addLabel(ff.scp.ffScopeFullScreen, xBox+8, yBox+10+i*lineHeight+15, item.text, item.col)
	}
}

// ampToDb converts a linear bodePoint amplitude (mV) into the current dB display unit,
// clamped to the same [-80, 0] window used for drawing the curves.
func (ff *ffViewer) ampToDb(mv float64, vRange genericps.RangeEnum) float64 {
	const dbFloor = -80.0
	val := mv / float64(genericps.RangeValuesMv[vRange])
	if val < 1e-10 {
		return dbFloor
	}
	db := calcFfDb(val, ff.scp.Settings.Dft.DisplayUnit, vRange, ff.scp.Settings.Dft.ArbitraryDbRefV)
	if db < dbFloor {
		return dbFloor
	}
	if db > 0 {
		return 0
	}
	return db
}

// wrapPhaseDeg wraps a phase difference in degrees into the range (-180, 180].
func wrapPhaseDeg(d float64) float64 {
	d = math.Mod(d+180.0, 360.0)
	if d <= 0 {
		d += 360.0
	}
	return d - 180.0
}

// fyneToImg converts Fyne logical UI coordinates to actual raster image pixel coordinates.
func (ff *ffViewer) fyneToImg(x, y float32) (int, int) {
	if ff.scp.ffRaster == nil {
		return int(math.Round(float64(x))), int(math.Round(float64(y)))
	}
	size := ff.scp.ffRaster.Size()
	if size.Width == 0 || size.Height == 0 {
		return int(math.Round(float64(x))), int(math.Round(float64(y)))
	}
	scaleX := float32(ff.img.Bounds().Dx()) / size.Width
	scaleY := float32(ff.img.Bounds().Dy()) / size.Height
	return int(math.Round(float64(x * scaleX))), int(math.Round(float64(y * scaleY)))
}

// mouseInSignalScreen checks whether the given Fyne coordinate is located within the active scope screen area (excluding external label gutters).
func (ff *ffViewer) mouseInSignalScreen(x, y float32) bool {
	ix, iy := ff.fyneToImg(x, y)
	p := image.Point{X: ix, Y: iy}
	return p.In(ff.scp.ffScopeSignalScreen.Bounds())
}

// cursor returns the appropriate desktop cursor type based on the mouse coordinate.
// It displays a Crosshair when over the signal screen, a Pointer when hovering interactive labels,
// and falls back to Default otherwise.
func (ff *ffViewer) cursor(x, y float32) (desktop.Cursor, bool) {
	if ff.mouseInSignalScreen(x, y) {
		return desktop.CrosshairCursor, true
	}
	ix, iy := ff.fyneToImg(x, y)
	p := image.Point{X: ix, Y: iy}
	for _, bounds := range ff.labelBounds {
		if p.In(bounds) {
			return desktop.PointerCursor, true
		}
	}
	return desktop.DefaultCursor, false
}

// mouseIn returns true if the coordinate is within any interactive label hit boxes.
func (ff *ffViewer) mouseIn(x, y float32) bool {
	ix, iy := ff.fyneToImg(x, y)
	p := image.Point{X: ix, Y: iy}
	for _, bounds := range ff.labelBounds {
		if p.In(bounds) {
			return true
		}
	}
	return false
}

// mouseDown handles mouse press events. Right-clicking toggles the measurement inspector overlay,
// while left-clicking is checked against label hitboxes to register scroll/drag focus.
func (ff *ffViewer) mouseDown(button desktop.MouseButton, modifier fyne.KeyModifier, x, y float32) {
	if button == desktop.RightMouseButton && ff.mouseInSignalScreen(x, y) {
		if modifier&fyne.KeyModifierShift != 0 {
			ff.refActive = true
			ff.refDragging = true
			ix, iy := ff.fyneToImg(x, y)
			ff.refX = float32(ix)
			ff.refY = float32(iy)
		} else {
			ff.showInspector = true
		}
		ix, iy := ff.fyneToImg(x, y)
		ff.mouseX = float32(ix)
		ff.mouseY = float32(iy)
		ff.scp.ffFullRefresh = true
		ff.enableRefresh()
		canvas.Refresh(ff.scp.ffRaster)
		return
	}
	ix, iy := ff.fyneToImg(x, y)
	p := image.Point{X: ix, Y: iy}
	ff.selectedChannel = -2
	for chIdx, bounds := range ff.labelBounds {
		if p.In(bounds) {
			if button == desktop.MouseButtonSecondary || button == desktop.RightMouseButton {
				if chIdx >= 0 {
					if chIdx < int(ff.scp.channelCount) {
						channelViewer := &ff.scp.channelViewers[chIdx]
						channelViewer.ffDisplayOffsetFraction = 0
						ff.scp.Settings.Channels[chIdx].FfDisplayVOffset = 0
					} else {
						vchIdx := chIdx - int(ff.scp.channelCount)
						if vchIdx < len(ff.scp.Settings.VirtualChannels) {
							ff.scp.Settings.VirtualChannels[vchIdx].FfDisplayVOffset = 0
						}
					}
					ff.scp.ffFullRefresh = true
					ff.scp.refreshRasters()
				}
				return
			}
			ff.selectedChannel = chIdx
			if chIdx >= 0 {
				ff.scp.displayMovedDivs = chIdx + 1
			}
			break
		}
	}
}

// mouseUp handles mouse release events, hiding the inspector if active, and resetting interactive states.
func (ff *ffViewer) mouseUp(button desktop.MouseButton, modifier fyne.KeyModifier, x, y float32) {
	if button == desktop.RightMouseButton {
		ff.showInspector = false
		ff.refDragging = false
		ff.scp.ffFullRefresh = true
		ff.enableRefresh()
		canvas.Refresh(ff.scp.ffRaster)
		return
	}
	ff.selectedChannel = -2
	ff.scp.displayMovedDivs = 0
}

// mouseMoved handles mouse movement events, updating the inspector position and forcing a refresh if it's currently visible.
func (ff *ffViewer) mouseMoved(x, y float32) {
	if ff.showInspector {
		ix, iy := ff.fyneToImg(x, y)
		ff.mouseX = float32(ix)
		ff.mouseY = float32(iy)
		bounds := ff.scp.ffScopeSignalScreen.Bounds()
		if ff.mouseX < float32(bounds.Min.X) {
			ff.mouseX = float32(bounds.Min.X)
		}
		if ff.mouseX > float32(bounds.Max.X-1) {
			ff.mouseX = float32(bounds.Max.X - 1)
		}
		if ff.mouseY < float32(bounds.Min.Y) {
			ff.mouseY = float32(bounds.Min.Y)
		}
		if ff.mouseY > float32(bounds.Max.Y-1) {
			ff.mouseY = float32(bounds.Max.Y - 1)
		}
		ff.scp.ffFullRefresh = true
		ff.enableRefresh()
		canvas.Refresh(ff.scp.ffRaster)
	} else if ff.refDragging {
		ix, iy := ff.fyneToImg(x, y)
		ff.refX = float32(ix)
		ff.refY = float32(iy)
		bounds := ff.scp.ffScopeSignalScreen.Bounds()
		if ff.refX < float32(bounds.Min.X) {
			ff.refX = float32(bounds.Min.X)
		}
		if ff.refX > float32(bounds.Max.X-1) {
			ff.refX = float32(bounds.Max.X - 1)
		}
		if ff.refY < float32(bounds.Min.Y) {
			ff.refY = float32(bounds.Min.Y)
		}
		if ff.refY > float32(bounds.Max.Y-1) {
			ff.refY = float32(bounds.Max.Y - 1)
		}
		ff.scp.ffFullRefresh = true
		ff.enableRefresh()
		canvas.Refresh(ff.scp.ffRaster)
	}
}

// offsetNToFf converts integer division offsets to Ff display vertical pixel offsets.
func (ff *ffViewer) offsetNToFf(n int) float64 {
	h := float64(ff.scp.ffScopeSignalScreen.Bounds().Dy())
	yRasterDiv := (h / float64(numberOfDivs)) / 5.0
	return float64(n) * yRasterDiv
}

// snapYToFfN rounds a visual Y-pixel offset to the nearest division grid step.
func (ff *ffViewer) snapYToFfN(y float64) int {
	h := float64(ff.scp.ffScopeSignalScreen.Bounds().Dy())
	yRasterDiv := (h / float64(numberOfDivs)) / 5.0
	return int(math.Round(y / yRasterDiv))
}

// setChDispOffset implements vertical and horizontal offset changes.
// When chIndex == -1, it modifies the logarithmic frequency sweep range (Start/Stop frequency),
// recalculates step values, updates local generator configuration, and resets the sweep.
// Otherwise, it updates vertical offset positions for the specified scope channel.
func (ff *ffViewer) setChDispOffset(chIndex int, dy float64, scroll bool) {
	if chIndex == -1 {
		if ff.scp.Settings.Ff.XAxisLog {
			logMin := math.Log10(math.Max(ff.scp.Settings.Ff.MinFreq, 1e-6))
			logMax := math.Log10(math.Max(ff.scp.Settings.Ff.MaxFreq, math.Max(ff.scp.Settings.Ff.MinFreq, 1e-6)*1.001))
			diff := logMax - logMin
			shift := -diff * (dy / float64(ff.img.Bounds().Dx()))

			ff.scp.Settings.Ff.MinFreq = math.Pow(10, logMin+shift)
			ff.scp.Settings.Ff.MaxFreq = math.Pow(10, logMax+shift)
		} else {
			diff := ff.scp.Settings.Ff.MaxFreq - ff.scp.Settings.Ff.MinFreq
			if diff <= 0 {
				diff = 1000
			}
			shift := -diff * (dy / float64(ff.img.Bounds().Dx()))

			ff.scp.Settings.Ff.MinFreq += shift
			ff.scp.Settings.Ff.MaxFreq += shift
		}

		if ff.scp.ffMinFreqDisp != nil {
			ff.scp.ffMinFreqDisp.SetFloatValue(ff.scp.Settings.Ff.MinFreq, 2)
		}
		if ff.scp.ffMaxFreqDisp != nil {
			ff.scp.ffMaxFreqDisp.SetFloatValue(ff.scp.Settings.Ff.MaxFreq, 2)
		}
		ff.scp.SaveSettings()
		ff.scp.applyActiveFfGenerator(ff.scp.Settings.FfGen.On)
		if scroll {
			ff.frequencyOffsetFraction = 0
		} else {
			ff.frequencyOffsetFraction += dy
		}
		ff.scp.ResetFfSweep()
		return
	}
	// Vertical shift
	h := float64(ff.img.Bounds().Dy())
	if chIndex < int(ff.scp.channelCount) {
		ch := &ff.scp.Settings.Channels[chIndex]
		channelViewer := &ff.scp.channelViewers[chIndex]
		if scroll {
			channelViewer.ffDisplayOffsetFraction = dy + ff.offsetNToFf(ch.FfDisplayVOffset)
		} else {
			channelViewer.ffDisplayOffsetFraction += dy
		}
		if channelViewer.ffDisplayOffsetFraction < -h {
			channelViewer.ffDisplayOffsetFraction = -h
		}
		if channelViewer.ffDisplayOffsetFraction > h {
			channelViewer.ffDisplayOffsetFraction = h
		}
		ch.FfDisplayVOffset = ff.snapYToFfN(channelViewer.ffDisplayOffsetFraction)
		ff.scp.ffFullRefresh = true
		ff.scp.refreshRasters()
	} else {
		vchIdx := chIndex - int(ff.scp.channelCount)
		if vchIdx < len(ff.scp.Settings.VirtualChannels) {
			vch := &ff.scp.Settings.VirtualChannels[vchIdx]
			var currentFraction float64
			if scroll {
				currentFraction = dy + ff.offsetNToFf(vch.FfDisplayVOffset)
			} else {
				currentFraction = dy + ff.offsetNToFf(vch.FfDisplayVOffset)
			}

			if currentFraction < -h {
				currentFraction = -h
			}
			if currentFraction > h {
				currentFraction = h
			}
			vch.FfDisplayVOffset = ff.snapYToFfN(currentFraction)
			ff.scp.ffFullRefresh = true
			ff.scp.refreshRasters()
		}
	}
}

// dragged handles click-and-drag interactions.
// If the inspector is active, it moves the inspector coordinate.
// If an interactive label is focused, it performs vertical offset panning for channels
// or horizontal frequency range scrolling.
func (ff *ffViewer) dragged(dx, dy, x, y float32) {
	if ff.showInspector {
		ix, iy := ff.fyneToImg(x, y)
		ff.mouseX = float32(ix)
		ff.mouseY = float32(iy)
		bounds := ff.scp.ffScopeSignalScreen.Bounds()
		if ff.mouseX < float32(bounds.Min.X) {
			ff.mouseX = float32(bounds.Min.X)
		}
		if ff.mouseX > float32(bounds.Max.X-1) {
			ff.mouseX = float32(bounds.Max.X - 1)
		}
		if ff.mouseY < float32(bounds.Min.Y) {
			ff.mouseY = float32(bounds.Min.Y)
		}
		if ff.mouseY > float32(bounds.Max.Y-1) {
			ff.mouseY = float32(bounds.Max.Y - 1)
		}
		ff.scp.ffFullRefresh = true
		ff.enableRefresh()
		canvas.Refresh(ff.scp.ffRaster)
	} else if ff.refDragging {
		ix, iy := ff.fyneToImg(x, y)
		ff.refX = float32(ix)
		ff.refY = float32(iy)
		bounds := ff.scp.ffScopeSignalScreen.Bounds()
		if ff.refX < float32(bounds.Min.X) {
			ff.refX = float32(bounds.Min.X)
		}
		if ff.refX > float32(bounds.Max.X-1) {
			ff.refX = float32(bounds.Max.X - 1)
		}
		if ff.refY < float32(bounds.Min.Y) {
			ff.refY = float32(bounds.Min.Y)
		}
		if ff.refY > float32(bounds.Max.Y-1) {
			ff.refY = float32(bounds.Max.Y - 1)
		}
		ff.scp.ffFullRefresh = true
		ff.enableRefresh()
		canvas.Refresh(ff.scp.ffRaster)
	}
	if ff.selectedChannel != -2 {
		if ff.selectedChannel == -1 {
			ff.setChDispOffset(-1, float64(dx), false)
		} else {
			ff.setChDispOffset(ff.selectedChannel, float64(dy), false)
		}
	}
}

// scrolled handles mouse wheel scroll events over interactive label coordinates.
func (ff *ffViewer) scrolled(delta, x, y float32) {
	ix, iy := ff.fyneToImg(x, y)
	p := image.Point{X: ix, Y: iy}
	for chIdx, bounds := range ff.labelBounds {
		if p.In(bounds) {
			if chIdx == -1 {
				nX := float64(ff.img.Bounds().Dx()) / float64(numberOfDivs)
				if delta < 0 {
					ff.setChDispOffset(-1, nX, true)
				} else if delta > 0 {
					ff.setChDispOffset(-1, -nX, true)
				}
			} else {
				nY := float64(ff.img.Bounds().Dy()) / float64(numberOfDivs)
				if delta < 0 {
					ff.setChDispOffset(chIdx, nY, true)
				} else if delta > 0 {
					ff.setChDispOffset(chIdx, -nY, true)
				}
			}
			break
		}
	}
}

// typedKey handles arrow key presses when focusing interactive label coordinates.
func (ff *ffViewer) typedKey(x, y float32, keyName fyne.KeyName) {
	if keyName == fyne.KeyDelete && ff.mouseInSignalScreen(x, y) {
		ff.refActive = false
		ff.scp.ffFullRefresh = true
		ff.enableRefresh()
		canvas.Refresh(ff.scp.ffRaster)
	}
	ix, iy := ff.fyneToImg(x, y)
	p := image.Point{X: ix, Y: iy}
	for chIdx, bounds := range ff.labelBounds {
		if p.In(bounds) {
			if chIdx == -1 {
				switch keyName {
				case fyne.KeyLeft:
					ff.scrolled(-scrollDelta, x, y)
				case fyne.KeyRight:
					ff.scrolled(scrollDelta, x, y)
				}
			} else {
				switch keyName {
				case fyne.KeyDown:
					ff.scrolled(-scrollDelta, x, y)
				case fyne.KeyUp:
					ff.scrolled(scrollDelta, x, y)
				}
			}
			break
		}
	}
}

// ffRasterGenerator is the primary generator callback used by Fyne to draw/redraw
// the entire F(f) Bode tab scope image.
// It recalculates display margins based on which channels are enabled (Amplitude) and have Phase axes active,
// updates the sub-image bounding rect for the signal screen, and delegates drawing tasks to registered drawers.
func (scp *ScpDesc) ffRasterGenerator(wInt int, hInt int) image.Image {
	// slog.Debug("ffRasterGenerator called", "w", wInt, "h", hInt)
	defer scp.screenLocker.Unlock()
	scp.screenLocker.Lock()

	// fullRefresh tells us if we must clear the raster and redraw the grid and labels.
	// We check the global ffFullRefresh flag which is set when the Run button is clicked,
	// or on window size/bounds changes.
	fullRefresh := scp.ffFullRefresh
	scp.ffFullRefresh = false

	if scp.ffScopeFullScreen == nil || scp.ffScopeFullScreen.Bounds().Dx() != wInt || scp.ffScopeFullScreen.Bounds().Dy() != hInt {
		scp.ffScopeFullScreen = scp.newScopeScreen(image.Point{wInt, hInt})
		fullRefresh = true
		if scp.ffViewer != nil {
			// Update existing viewer's image and dimensions
			fv, ok := scp.ffViewer.(*ffViewer)
			if ok {
				fv.img = scp.ffScopeFullScreen
				fv.imgRect = image.Rect(0, 0, wInt, hInt)
			}
		}
	}

	ip := scp.ffScopeFullScreen.(*image.RGBA)

	if fullRefresh {
		bgCol := scp.theme.Color(theme.ColorNameBackground, 0)
		draw.Draw(ip, ip.Bounds(), &image.Uniform{bgCol}, image.Point{}, draw.Src)
	}

	w := float64(wInt)
	h := float64(hInt)
	var leftMargin, rightMargin, topMargin, bottomMargin float64

	var ampChannelsCount int
	var hasPhase bool
	for i := 0; i < int(scp.channelCount); i++ {
		ch := scp.Settings.Channels[i]
		if ch.Enabled {
			ampChannelsCount++
			if ch.FfPhaseEnabled {
				hasPhase = true
			}
		}
	}
	for i := 0; i < len(scp.Settings.VirtualChannels); i++ {
		vch := scp.Settings.VirtualChannels[i]
		if vch.Enabled {
			ampChannelsCount++
		}
	}
	ffActiveAxesCount := ampChannelsCount
	if hasPhase {
		ffActiveAxesCount++
	}

	leftColumnCount := (ffActiveAxesCount + 1) / 2
	rightColumnCount := ffActiveAxesCount / 2

	leftMargin = 35.0 + float64(leftColumnCount)*60.0
	rightMargin = 35.0 + float64(rightColumnCount)*60.0
	topMargin = float64(scp.Settings.Window.Height) * 0.05
	bottomMargin = float64(scp.Settings.Window.Height) * 0.08

	// F(f) doesn't need to be square like F(v). It can use the whole available space.
	wSigMax := w - leftMargin - rightMargin
	hSigMax := h - topMargin - bottomMargin

	scp.ffScopeSignalScreen = ip.SubImage(image.Rect(
		int(leftMargin),
		int(topMargin),
		int(leftMargin+wSigMax),
		int(topMargin+hSigMax),
	)).(draw.RGBA64Image)

	if scp.ffViewer == nil {
		scp.ffViewer = newFfViewer(scp.ffScopeFullScreen, image.Rect(0, 0, wInt, hInt), scp)
		scp.addFfDrawer(scp.ffViewer)
	}

	for i := range scp.ffDrawers {
		if fullRefresh {
			scp.ffDrawers[i].enableRefresh()
		}
		scp.ffDrawers[i].draw()
	}

	return ip.SubImage(ip.Bounds())
}

// ResetFfSweep clears all recorded Bode sweep point data from the channels' buffers
// and schedules a full scope screen refresh to restart the frequency sweep.
func (scp *ScpDesc) ResetFfSweep() {
	scp.ffLocker.Lock()
	for i := range scp.bodeBuffers {
		scp.bodeBuffers[i] = nil
	}
	scp.ffLocker.Unlock()
	scp.ffFullRefresh = true
	scp.nyquistFullRefresh = true
	scp.refreshRasters()
}

// generateLogFrequencies generates logarithmically spaced frequency points
// between minFreq and maxFreq. The DeltaFreq setting controls the number of
// points per screen (e.g. PtsScreen=100 means 100 points across the whole plot).
func generateLogFrequencies(minFreq, maxFreq, pointsPerScreen float64) []float64 {
	if minFreq <= 0 {
		minFreq = 1.0
	}
	if maxFreq <= minFreq {
		return []float64{minFreq}
	}
	if pointsPerScreen < 5 {
		pointsPerScreen = 5
	}
	if pointsPerScreen > 2000 {
		pointsPerScreen = 2000
	}

	logMin := math.Log10(minFreq)
	logMax := math.Log10(maxFreq)
	totalPoints := int(math.Ceil(pointsPerScreen))
	if totalPoints < 2 {
		totalPoints = 2
	}

	freqs := make([]float64, totalPoints+1)
	for i := 0; i <= totalPoints; i++ {
		logF := logMin + (logMax-logMin)*float64(i)/float64(totalPoints)
		freqs[i] = math.Pow(10, logF)
	}
	return freqs
}

func generateLinearFrequencies(minFreq, maxFreq, pointsPerScreen float64) []float64 {
	if minFreq <= 0 {
		minFreq = 1.0
	}
	if maxFreq <= minFreq {
		return []float64{minFreq}
	}
	if pointsPerScreen < 5 {
		pointsPerScreen = 5
	}
	if pointsPerScreen > 2000 {
		pointsPerScreen = 2000
	}

	totalPoints := int(math.Ceil(pointsPerScreen))
	if totalPoints < 2 {
		totalPoints = 2
	}

	freqs := make([]float64, totalPoints+1)
	for i := 0; i <= totalPoints; i++ {
		freqs[i] = minFreq + (maxFreq-minFreq)*float64(i)/float64(totalPoints)
	}
	return freqs
}

// startFfSweep launches the application-controlled Bode frequency sweep.
// It generates logarithmically spaced frequency points and steps through them,
// setting the generator to a fixed frequency at each step and waiting for
// DeltaT seconds of dwell time before advancing. This replaces the old
// approach of relying on the simulator's SweepController.
func (scp *ScpDesc) startFfSweep() {
	scp.stopFfSweep()  // stop any existing sweep
	scp.ResetFfSweep() // clear old sweep data

	scp.ffSweepQuit = make(chan struct{})
	scp.ffSweepDataReady = make(chan struct{}, 1)
	quit := scp.ffSweepQuit

	pointsPerScreen := scp.Settings.Ff.PtsScreen
	if pointsPerScreen <= 0 {
		pointsPerScreen = 50
	}

	var freqs []float64
	if scp.Settings.Ff.XAxisLog {
		freqs = generateLogFrequencies(
			scp.Settings.Ff.MinFreq,
			scp.Settings.Ff.MaxFreq,
			pointsPerScreen,
		)
	} else {
		freqs = generateLinearFrequencies(
			scp.Settings.Ff.MinFreq,
			scp.Settings.Ff.MaxFreq,
			pointsPerScreen,
		)
	}

	dwellTime := scp.Settings.Ff.DeltaT
	if dwellTime < 0.01 {
		dwellTime = 0.01
	}

	// Pre-allocate bodeBuffers so no append growth occurs during the sweep.
	scp.ffLocker.Lock()
	scp.ffOriginalRanges = make(map[genericps.ChannelId]genericps.RangeEnum)
	for i := 0; i < int(scp.channelCount); i++ {
		if scp.Settings.Channels[i].Enabled {
			scp.ffOriginalRanges[genericps.ChannelId(i)] = scp.Settings.Channels[i].VRange
		}
	}
	scp.ffAutoRangedFreq = -1.0
	for i := range scp.bodeBuffers {
		scp.bodeBuffers[i] = make([]bodePoint, 0, len(freqs))
	}
	scp.ffLocker.Unlock()

	go func() {
		completed := false
		defer func() {
			if completed {
				// Automatically stop the run block mode when the sweep completes and restore ranges
				fyne.Do(func() {
					scp.StopRunning()
					for ch, rEnum := range scp.ffOriginalRanges {
						if opt, ok := rangeEnumToString[rEnum]; ok {
							scp.changeChannelRange(ch, opt)
						}
					}
				})
			}
		}()
		slog.Debug("startFfSweep", "points", len(freqs), "pps", pointsPerScreen,
			"min", scp.Settings.Ff.MinFreq, "max", scp.Settings.Ff.MaxFreq,
			"dwell", dwellTime)

		for _, f := range freqs {
			// Drain any stale data ready signals
			for {
				select {
				case <-scp.ffSweepDataReady:
				default:
					goto Drained
				}
			}
		Drained:
			select {
			case <-quit:
				slog.Debug("startFfSweep: quit signal received")
				return
			default:
			}

			// Set the current target frequency
			scp.currentFfFreq = f

			// Update the frequency display
			scp.measuredFfFreq = f
			fyne.Do(func() {
				scp.updateFfCurrentFreq()
				// Set the generator to this fixed frequency
				scp.setGeneratorFreq(f)
				// Update acquisition parameters for the new target frequency
				scp.updateAcquisitionParameters()
			})

			// Dwell at this frequency — the scope's RefreshCallback will
			// call processFfData which records the Bode points
			// We wait for both dwellTime (for the physical system to settle)
			// and maxScreenTime (to fill the scope buffer with the new signal).
			totalWait := dwellTime
			if scp.maxScreenTime > 0 {
				totalWait += scp.maxScreenTime
			}

			scp.ffLocker.Lock()
			scp.ffSweepAcquireTime = time.Now().Add(time.Duration(totalWait * float64(time.Second)))
			scp.ffLocker.Unlock()

			timer := time.NewTimer(time.Duration(totalWait * float64(time.Second)))
			dwellExpired := false
			dataReady := false

			for !dwellExpired || !dataReady {
				select {
				case <-quit:
					timer.Stop()
					slog.Debug("startFfSweep: quit during dwell/acq wait")
					return
				case <-timer.C:
					dwellExpired = true
				case <-scp.ffSweepDataReady:
					dataReady = true
				}
			}
		}

		completed = true
		slog.Debug("startFfSweep: sweep complete")
	}()
}

// stopFfSweep signals the running sweep goroutine to stop.
func (scp *ScpDesc) stopFfSweep() {
	if scp.ffSweepQuit != nil {
		close(scp.ffSweepQuit)
		scp.ffSweepQuit = nil
	}
}

// addFfDrawer registers a custom drawing component (like ffViewer) to be called
// by the raster generator during screen rendering.
func (scp *ScpDesc) addFfDrawer(d drawer) {
	scp.ffDrawers = append(scp.ffDrawers, d)
}

// deleteFfDrawer removes d from the ffDrawers slice (order-preserving).
func (scp *ScpDesc) deleteFfDrawer(d drawer) {
	for i, v := range scp.ffDrawers {
		if v == d {
			scp.ffDrawers = append(scp.ffDrawers[:i], scp.ffDrawers[i+1:]...)
			return
		}
	}
}

// measurePeriod estimates the signal period (in seconds) from a sample buffer
// by detecting rising zero-crossings relative to the signal mean and averaging
// the intervals between them. Returns an error if fewer than 2 crossings are found.
func (scp *ScpDesc) measurePeriod(buf []float32, samplingInterval float64) (float64, error) {
	if len(buf) < 10 {
		return 0, fmt.Errorf("buffer too short")
	}

	// Calculate average to find zero-crossing level
	sum := 0.0
	for _, v := range buf {
		sum += float64(v)
	}
	avg := sum / float64(len(buf))

	// Find min/max to calculate hysteresis
	minVal := buf[0]
	maxVal := buf[0]
	for _, v := range buf {
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}
	pkToPk := float64(maxVal - minVal)
	hysteresis := 0.1 * pkToPk
	if hysteresis < 10.0 { // fallback minimum threshold
		hysteresis = 10.0
	}

	// Schmitt trigger state machine
	// state: -1 = low, 1 = high, 0 = unknown
	state := 0
	var crossings []float64

	// First determine initial state
	if float64(buf[0])-avg > hysteresis {
		state = 1
	} else if float64(buf[0])-avg < -hysteresis {
		state = -1
	}

	for i := 0; i < len(buf)-1; i++ {
		v1 := float64(buf[i]) - avg
		v2 := float64(buf[i+1]) - avg

		switch state {
		case -1:
			if v2 > hysteresis {
				// Transition to high state (rising edge crossing)
				// Estimate crossing at avg (0) using linear interpolation between v1 and v2
				t := float64(i) + (-v1 / (v2 - v1))
				crossings = append(crossings, t)
				state = 1
			}
		case 1:
			if v2 < -hysteresis {
				// Transition to low state (falling edge)
				state = -1
			}
		default:
			// Unknown state: wait until we cross threshold
			if v2 > hysteresis {
				state = 1
			} else if v2 < -hysteresis {
				state = -1
			}
		}
	}

	// We need at least 2 crossings to measure a period
	if len(crossings) < 2 {
		return 0, fmt.Errorf(ErrFrequencyCannotBeDetected)
	}

	// Calculate average period in samples
	totalT := 0.0
	for i := 0; i < len(crossings)-1; i++ {
		totalT += (crossings[i+1] - crossings[i])
	}
	avgTInSamples := totalT / float64(len(crossings)-1)

	return avgTInSamples * samplingInterval, nil
}

// processFfData is the core signal processing function called when new scope channel buffers arrive.
// It estimates the actual frequency on the reference channel, computes FFTs for all enabled channels,
// determines the signal magnitude and relative phase shift at the measured peak frequency bin,
// performs envelope tracking (peak-hold) to keep the highest values, blends new phase estimates using vector averaging,
// and appends/sorts new sweep points into the channels' Bode buffers.
func (scp *ScpDesc) processFfData() {
	if !scp.running {
		return
	}
	scp.ffLocker.Lock()
	if scp.ffSweepQuit == nil {
		scp.ffLocker.Unlock()
		return
	}
	acquireTime := scp.ffSweepAcquireTime
	scp.ffLocker.Unlock()

	// Only process data if the required wait time for the current sweep step has elapsed.
	// This ensures we do not accumulate FFTs containing historical data from the previous frequency.
	if time.Now().Before(acquireTime) {
		slog.Info("processFfData early return: before acquireTime", "now", time.Now(), "acquireTime", acquireTime)
		return
	}

	refCh := scp.Settings.Ff.ReferenceChannel
	if !scp.Settings.Channels[refCh].Enabled {
		slog.Info("processFfData early return: refCh not enabled", "refCh", refCh)
		return
	}

	// 1. Measure actual frequency using measurePeriod on the reference channel
	refBuf := scp.displayBuffers[refCh]
	samplingInterval := scp.controlSamplingTimeInterval
	if samplingInterval <= 0 && scp.psControl != nil {
		samplingInterval = float64(scp.psControl.GetSamplingTimeInterval())
	}
	if samplingInterval <= 0 {
		samplingInterval = 1e-6 // fallback
	}

	period, err := scp.measurePeriod(refBuf, samplingInterval)
	var measuredFreq float64
	if err == nil && period > 0 {
		measuredFreq = 1.0 / period
	} else {
		// If frequency cannot be detected via zero-crossings (e.g., signal attenuated at high freq),
		// fall back to the known sweep target frequency if we are currently sweeping.
		if scp.currentFfFreq > 0 {
			measuredFreq = scp.currentFfFreq
		} else {
			// Not sweeping and no signal, skip measurement
			slog.Info("processFfData early return: no signal and no sweep target", "err", err, "period", period)
			return
		}
	}

	// Use the app-controlled target frequency for Bode point placement.
	// The sweep goroutine manages currentFfFreq and the frequency display.
	// Fall back to measuredFreq if no target is set (legacy/non-sweep mode).
	targetFreq := scp.currentFfFreq
	if targetFreq <= 0 {
		targetFreq = measuredFreq
	}

	// Auto-Ranging step
	if scp.FfAutoRangeEnabled && targetFreq > 0 && targetFreq != scp.ffAutoRangedFreq {
		needsWait := false
		totalChannels := int(scp.channelCount) + len(scp.Settings.VirtualChannels)
		for i := 0; i < totalChannels; i++ {
			if i >= int(scp.channelCount) || !scp.Settings.Channels[i].Enabled {
				continue
			}

			chBuf := scp.displayBuffers[i]
			if len(chBuf) == 0 {
				continue
			}
			maxAbs := float32(0.0)
			for _, v := range chBuf {
				absV := v
				if absV < 0 {
					absV = -absV
				}
				if absV > maxAbs {
					maxAbs = absV
				}
			}

			if maxAbs > 0.9 || maxAbs < 0.25 {
				currentRangeEnum := scp.Settings.Channels[i].VRange
				peakMv := float64(maxAbs) * genericps.RangeValuesMv[currentRangeEnum]

				availableRanges, _ := scp.psControl.ChannelRanges(genericps.ChannelId(i))
				var bestRange genericps.RangeEnum
				var bestRangeMv float64 = 1e9

				for _, rInt := range availableRanges {
					r := genericps.RangeEnum(rInt)
					rangeMv := genericps.RangeValuesMv[r]
					if rangeMv >= peakMv*1.2 {
						if rangeMv < bestRangeMv {
							bestRangeMv = rangeMv
							bestRange = r
						}
					}
				}

				if bestRangeMv == 1e9 && len(availableRanges) > 0 {
					bestRange = genericps.RangeEnum(availableRanges[len(availableRanges)-1])
				}

				if bestRange != currentRangeEnum {
					slog.Info("Auto-ranging", "channel", i, "old", currentRangeEnum, "new", bestRange, "peakMv", peakMv)
					if opt, ok := rangeEnumToString[bestRange]; ok {
						fyne.Do(func() {
							scp.changeChannelRange(genericps.ChannelId(i), opt)
						})
						needsWait = true
					}
				}
			}
		}

		scp.ffAutoRangedFreq = targetFreq
		if needsWait {
			scp.ffLocker.Lock()
			scp.ffSweepAcquireTime = time.Now().Add(time.Duration(scp.maxScreenTime * float64(time.Second)))
			scp.ffLocker.Unlock()
			return
		}
	}

	// 2. Compute FFT for each channel to get magnitude at measured frequency
	samplesLen := len(refBuf)
	if samplesLen < 4 {
		slog.Info("processFfData early return: samplesLen < 4", "len", samplesLen)
		return
	}

	scp.ensureFfFft(samplesLen)
	fft := scp.ffFftObj
	fftBuf := scp.ffFftBuf
	fftResult := scp.ffFftResult

	// We apply the same window configuration as DFT raster
	window := settings.WindowFlatTop
	normFactor := (float64(samplesLen) / 2.0) * scp.getCoherentGain(window, samplesLen)
	if normFactor <= 0 {
		normFactor = 1.0
	}

	// Find the peak bin in the reference channel around the measured frequency
	var refPeakBin int
	var refPhase float64
	var refMag float64
	{
		for j, v := range refBuf {
			fftBuf[j] = float64(v)
		}
		applyWindow(fftBuf, window)
		fftResult = fft.Coefficients(fftResult, fftBuf)

		// Expected bin
		binFreq := targetFreq
		if binFreq <= 0 {
			binFreq = measuredFreq
		}
		expectedBin := int(math.Round(binFreq * float64(samplesLen) * samplingInterval))
		if expectedBin >= len(fftResult) {
			expectedBin = len(fftResult) - 1
		}
		if expectedBin < 1 {
			expectedBin = 1
		}

		// Search in a window around expectedBin
		searchStart := expectedBin - 5
		if searchStart < 1 {
			searchStart = 1
		}
		searchEnd := expectedBin + 5
		if searchEnd >= len(fftResult) {
			searchEnd = len(fftResult) - 1
		}

		maxMag := -1.0
		refPeakBin = expectedBin
		for bin := searchStart; bin <= searchEnd; bin++ {
			mag := cmplx.Abs(fftResult[bin])
			if mag > maxMag {
				maxMag = mag
				refPeakBin = bin
			}
		}
		if refPeakBin < 1 {
			refPeakBin = 1
		}
		refPhase = cmplx.Phase(fftResult[refPeakBin])
		refMag = cmplx.Abs(fftResult[refPeakBin]) / normFactor
	}

	// Now compute magnitudes and phases for all enabled channels at refPeakBin
	scp.ffLocker.Lock()
	defer scp.ffLocker.Unlock()

	if scp.ffSweepQuit == nil {
		slog.Info("processFfData early return: sweep stopped during FFT")
		return
	}

	totalChannels := int(scp.channelCount) + len(scp.Settings.VirtualChannels)
	for i := 0; i < totalChannels; i++ {
		var enabled bool
		if i < int(scp.channelCount) {
			enabled = scp.Settings.Channels[i].Enabled
		} else {
			enabled = scp.Settings.VirtualChannels[i-int(scp.channelCount)].Enabled
		}
		if !enabled {
			continue
		}

		chBuf := scp.displayBuffers[i]
		if len(chBuf) != samplesLen {
			continue
		}

		for j, v := range chBuf {
			fftBuf[j] = float64(v)
		}
		applyWindow(fftBuf, window)
		chFftResult := fft.Coefficients(scp.ffFftResult, fftBuf)

		// Get magnitude and phase at the reference peak bin
		cVal := chFftResult[refPeakBin]
		mag := cmplx.Abs(cVal) / normFactor
		chPhaseRad := cmplx.Phase(cVal)

		// Phase relative to the reference channel
		relPhaseRad := chPhaseRad - refPhase

		// Wrap/normalize to (-Pi, Pi]
		for relPhaseRad > math.Pi {
			relPhaseRad -= 2 * math.Pi
		}
		for relPhaseRad <= -math.Pi {
			relPhaseRad += 2 * math.Pi
		}

		// Convert to degrees
		relPhaseDeg := relPhaseRad * 180.0 / math.Pi
		ratio := 0.0
		if refMag > 0 {
			ratio = mag / refMag
		}
		instRe := ratio * math.Cos(relPhaseRad)
		instIm := ratio * math.Sin(relPhaseRad)

		// Find if we already have a bodePoint for this targetFreq.
		// When the sweep is controlling generator frequency, match the exact target
		// frequency (or identical within floating precision) so that fine sweeps
		// (e.g. 13 MHz - 14 MHz across 100 points, 0.07% step) do not collapse into each other.
		found := false
		for idx := len(scp.bodeBuffers[i]) - 1; idx >= 0; idx-- {
			pt := scp.bodeBuffers[i][idx]
			matched := false
			if scp.currentFfFreq > 0 {
				matched = (pt.targetFreq == targetFreq) || (math.Abs(pt.targetFreq-targetFreq) <= 1e-9*targetFreq)
			} else {
				relDiff := math.Abs(pt.targetFreq - targetFreq)
				if pt.targetFreq > 0 {
					relDiff /= pt.targetFreq
				}
				matched = relDiff < 0.001
			}
			if matched {
				// Accumulate amplitude and complex ratio as running averages to
				// smooth out measurement noise and eliminate zig-zag spikes.
				newCount := scp.bodeBuffers[i][idx].count + 1
				scp.bodeBuffers[i][idx].ampSum += mag
				scp.bodeBuffers[i][idx].amp = scp.bodeBuffers[i][idx].ampSum / float64(newCount)
				scp.bodeBuffers[i][idx].refAmpSum += refMag
				scp.bodeBuffers[i][idx].refAmp = scp.bodeBuffers[i][idx].refAmpSum / float64(newCount)
				scp.bodeBuffers[i][idx].reSum += instRe
				scp.bodeBuffers[i][idx].imSum += instIm
				scp.bodeBuffers[i][idx].re = scp.bodeBuffers[i][idx].reSum / float64(newCount)
				scp.bodeBuffers[i][idx].im = scp.bodeBuffers[i][idx].imSum / float64(newCount)
				// Blend phase using running vector average for smooth results.
				newRad := relPhaseDeg * math.Pi / 180.0
				scp.bodeBuffers[i][idx].phaseCos += math.Cos(newRad)
				scp.bodeBuffers[i][idx].phaseSin += math.Sin(newRad)
				scp.bodeBuffers[i][idx].phase = math.Atan2(
					scp.bodeBuffers[i][idx].phaseSin,
					scp.bodeBuffers[i][idx].phaseCos,
				) * 180.0 / math.Pi
				scp.bodeBuffers[i][idx].count = newCount
				scp.bodeBuffers[i][idx].needsDraw = true
				scp.ffFullRefresh = true
				scp.nyquistFullRefresh = true
				found = true
				break
			}
		}

		if !found {
			initRad := relPhaseDeg * math.Pi / 180.0
			newPt := bodePoint{
				targetFreq: targetFreq,
				freq:       targetFreq,
				amp:        mag,
				ampSum:     mag,
				refAmp:     refMag,
				refAmpSum:  refMag,
				re:         instRe,
				im:         instIm,
				reSum:      instRe,
				imSum:      instIm,
				phase:      relPhaseDeg,
				phaseCos:   math.Cos(initRad),
				phaseSin:   math.Sin(initRad),
				count:      1,
				needsDraw:  true,
			}
			scp.bodeBuffers[i] = append(scp.bodeBuffers[i], newPt)

			// Sort by frequency
			sort.Slice(scp.bodeBuffers[i], func(a, b int) bool {
				return scp.bodeBuffers[i][a].freq < scp.bodeBuffers[i][b].freq
			})
			scp.ffFullRefresh = true
			scp.nyquistFullRefresh = true
		}
	}

	if scp.ffSweepDataReady != nil {
		slog.Info("processFfData: sending to ffSweepDataReady", "freq", targetFreq)
		select {
		case scp.ffSweepDataReady <- struct{}{}:
		default:
		}
	}
}

// digitEntry is a customized Fyne entry widget designed to input numerical digits.
// It overrides the MinSize method to enforce a minimum width suitable for multi-digit numbers.
type digitEntry struct {
	widget.Entry
}

// MinSize returns the minimum size required by the digit entry widget.
// Enforces a minimum width of 90 units to ensure numerical values aren't clipped.
func (d *digitEntry) MinSize() fyne.Size {
	m := d.Entry.MinSize()
	// 90 units of width comfortably fits 8-10 digits in standard Fyne layouts
	if m.Width < 90 {
		m.Width = 90
	}
	return m
}

// newDigitEntry creates and initializes a new digit entry widget.
func newDigitEntry() *digitEntry {
	e := &digitEntry{}
	e.ExtendBaseWidget(e)
	return e
}

// updateFfCurrentFreq retrieves the latest measured frequency
// and updates the corresponding seven-segment frequency display widget.
func (scp *ScpDesc) updateFfCurrentFreq() {
	f := scp.measuredFfFreq
	if f <= 0 {
		f = 0
	}
	if scp.ffCurrentFreqDisp != nil {
		scp.ffCurrentFreqDisp.SetFloatValue(f, 2)
		scp.ffCurrentFreqDisp.Refresh()
	}
	if scp.nyquistCurrentFreqDisp != nil {
		scp.nyquistCurrentFreqDisp.SetFloatValue(f, 2)
		scp.nyquistCurrentFreqDisp.Refresh()
	}
}

// ensureFfFft lazily initialises (or re-initialises when the sample count changes) the shared
// FFT object and its input/output buffers used by processFfData.  Calling this before every
// use avoids the ~O(n) twiddle-factor allocation that fourier.NewFFT would incur on every
// scope buffer callback.
func (scp *ScpDesc) ensureFfFft(samplesLen int) {
	if scp.ffFftSamples == samplesLen && scp.ffFftObj != nil {
		return
	}
	scp.ffFftObj = fourier.NewFFT(samplesLen)
	scp.ffFftBuf = make([]float64, samplesLen)
	scp.ffFftResult = make([]complex128, samplesLen/2+1)
	scp.ffFftSamples = samplesLen
}

// smoothPhase applies a moving average window over the phase responses.
// To handle the -180 to +180 degrees discontinuity correctly, it converts phases to unit vectors (sine/cosine),
// computes the moving average of these components, and transforms the resulting average vector back to degrees.
func smoothPhase(pts []bodePoint, windowSize int) []float64 {
	return smoothPhaseInto(pts, windowSize, make([]float64, len(pts)))
}

// smoothPhaseInto is like smoothPhase but writes results into the caller-supplied output buffer (len must equal len(pts)).
// Use this when the caller can cache the output buffer to avoid per-call heap allocation.
func smoothPhaseInto(pts []bodePoint, windowSize int, out []float64) []float64 {
	if len(pts) == 0 {
		return out
	}
	if windowSize < 1 {
		windowSize = 1
	}
	halfWin := windowSize / 2

	for i := range pts {
		sumCos := 0.0
		sumSin := 0.0
		count := 0
		for k := -halfWin; k <= halfWin; k++ {
			idx := i + k
			if idx >= 0 && idx < len(pts) {
				rad := pts[idx].phase * math.Pi / 180.0
				sumCos += math.Cos(rad)
				sumSin += math.Sin(rad)
				count++
			}
		}
		if count > 0 {
			avgCos := sumCos / float64(count)
			avgSin := sumSin / float64(count)
			smoothedRad := math.Atan2(avgSin, avgCos)
			out[i] = smoothedRad * 180.0 / math.Pi
		} else {
			out[i] = pts[i].phase
		}
	}
	return out
}

// decimalsForStep returns the number of decimal digits required to represent
// steps of size s without rounding collisions.
func decimalsForStep(s float64) int {
	if s <= 0 {
		return 0
	}
	d := -math.Floor(math.Log10(s) + 1e-9)
	if d < 0 {
		return 0
	}
	if d > 6 {
		return 6
	}
	return int(d)
}

// formatDecadeFreq formats standard decade frequencies concisely (e.g. 1kHz, 10MHz).
func formatDecadeFreq(f float64) string {
	if f >= 1e6 {
		val := f / 1e6
		if val == math.Floor(val) {
			return fmt.Sprintf("%.0fMHz", val)
		}
		return fmt.Sprintf("%.1fMHz", val)
	}
	if f >= 1e3 {
		val := f / 1e3
		if val == math.Floor(val) {
			return fmt.Sprintf("%.0fkHz", val)
		}
		return fmt.Sprintf("%.1fkHz", val)
	}
	if f == math.Floor(f) {
		return fmt.Sprintf("%.0fHz", f)
	}
	return fmt.Sprintf("%gHz", f)
}

// formatFreqHighRes formats frequency with high resolution for inspector and measurement displays,
// maintaining up to 5 decimals in MHz (10 Hz resolution) and 4 in kHz (0.1 Hz resolution).
func formatFreqHighRes(f float64) string {
	absF := math.Abs(f)
	if absF < 1e-9 {
		return "0 Hz"
	}
	sign := ""
	if f < 0 {
		sign = "-"
	}

	formatWithDecimals := func(val float64, maxDec, minDec int) string {
		str := fmt.Sprintf("%.*f", maxDec, val)
		if idx := strings.Index(str, "."); idx != -1 {
			intPart := str[:idx]
			fracPart := str[idx+1:]
			for len(fracPart) > minDec && fracPart[len(fracPart)-1] == '0' {
				fracPart = fracPart[:len(fracPart)-1]
			}
			if len(fracPart) > 0 {
				return intPart + "." + fracPart
			}
			return intPart
		}
		return str
	}

	if absF >= 1e6 {
		return sign + formatWithDecimals(absF/1e6, 5, 3) + " MHz"
	}
	if absF >= 1e3 {
		return sign + formatWithDecimals(absF/1e3, 4, 2) + " kHz"
	}
	return sign + formatWithDecimals(absF, 2, 1) + " Hz"
}

// drawLinearOrSmallSpanFreqGrid renders frequency grid divisions and labels for linear sweeps
// as well as narrow-span logarithmic sweeps where standard decade multipliers are insufficient.
func (ff *ffViewer) drawLinearOrSmallSpanFreqGrid(
	bounds image.Rectangle,
	w float64,
	minFreq, maxFreq float64,
	getX func(f float64) float64,
	solidGrid bool,
	gridCol color.Color,
	drawVDiv func(xf float64, col color.Color),
) {
	span := maxFreq - minFreq
	if span <= 0 {
		span = 1e6
	}
	divCount := 10.0
	if !solidGrid {
		divCount = 8.0
	}
	step := niceStep(span / divCount)
	firstFreq := math.Floor(minFreq/step) * step

	var unitName string
	var scale float64
	if maxFreq >= 1e6 {
		unitName = "MHz"
		scale = 1e6
	} else if maxFreq >= 1e3 {
		unitName = "kHz"
		scale = 1e3
	} else {
		unitName = "Hz"
		scale = 1.0
	}

	dec := decimalsForStep(step / scale)

	type tickCandidate struct {
		xf float64
		f  float64
	}
	var candidates []tickCandidate

	for f := firstFreq; f <= maxFreq+step*0.01 && len(candidates) < 50; f += step {
		if f < minFreq-step*0.01 {
			continue
		}
		xf := getX(f)
		if xf >= float64(bounds.Min.X) && xf <= float64(bounds.Max.X) {
			if solidGrid {
				ixf := int(math.Round(xf))
				for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
					ff.scp.ffScopeFullScreen.Set(ixf, y, gridCol)
				}
			} else {
				drawVDiv(xf, gridCol)
			}
			candidates = append(candidates, tickCandidate{xf: xf, f: f})
		}
	}

	type drawnLabel struct {
		drawX int
		text  string
	}
	var drawn []drawnLabel
	lastLabelRight := -100000.0

	for idx, c := range candidates {
		isLast := idx == len(candidates)-1
		var text string
		if isLast {
			text = fmt.Sprintf("%.*f %s", dec, c.f/scale, unitName)
		} else {
			text = fmt.Sprintf("%.*f", dec, c.f/scale)
		}
		left, _, right, _ := ff.scp.boundString(text)
		lblW := float64(right - left)
		drawX := c.xf - lblW/2.0
		if drawX >= lastLabelRight+8.0 {
			drawn = append(drawn, drawnLabel{drawX: int(math.Round(drawX)), text: text})
			lastLabelRight = drawX + lblW
		}
	}

	if len(drawn) > 0 {
		lastDrawn := &drawn[len(drawn)-1]
		if !strings.HasSuffix(lastDrawn.text, unitName) {
			lastDrawn.text += " " + unitName
		}
	}

	for _, dl := range drawn {
		ff.scp.addLabel(ff.scp.ffScopeFullScreen, dl.drawX, bounds.Max.Y+20, dl.text, color.NRGBA{200, 200, 200, 255})
	}
}

