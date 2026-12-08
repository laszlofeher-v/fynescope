package gui

import (
	"fmt"
	"fynescope/settings"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
)

type nyquistPoint struct {
	freq     float64
	re       float64
	im       float64
	mag      float64
	phaseDeg float64
}

type nyquistViewport struct {
	bounds    image.Rectangle
	centerRe  float64
	centerIm  float64
	halfSpan  float64
	pxPerUnit float64
}

func newNyquistViewport(bounds image.Rectangle, centerRe, centerIm, halfSpan float64) nyquistViewport {
	if halfSpan <= 1e-12 || math.IsNaN(halfSpan) || math.IsInf(halfSpan, 0) {
		halfSpan = 1.25
	}
	w := float64(bounds.Dx() - 1)
	h := float64(bounds.Dy() - 1)
	side := math.Min(w, h)
	if side <= 1 {
		side = 1
	}
	return nyquistViewport{
		bounds:    bounds,
		centerRe:  centerRe,
		centerIm:  centerIm,
		halfSpan:  halfSpan,
		pxPerUnit: side / (2.0 * halfSpan),
	}
}

func newNyquistViewportFromSpans(bounds image.Rectangle, centerRe, centerIm, spanRe, spanIm float64) nyquistViewport {
	if spanRe <= 1e-12 || math.IsNaN(spanRe) || math.IsInf(spanRe, 0) {
		spanRe = 1.0
	}
	if spanIm <= 1e-12 || math.IsNaN(spanIm) || math.IsInf(spanIm, 0) {
		spanIm = 1.0
	}
	w := math.Max(1.0, float64(bounds.Dx()-1))
	h := math.Max(1.0, float64(bounds.Dy()-1))
	pxPerUnit := math.Min(w/spanRe, h/spanIm)
	if pxPerUnit <= 0 || math.IsNaN(pxPerUnit) || math.IsInf(pxPerUnit, 0) {
		pxPerUnit = 1.0
	}
	side := math.Min(w, h)
	return nyquistViewport{
		bounds:    bounds,
		centerRe:  centerRe,
		centerIm:  centerIm,
		halfSpan:  side / (2.0 * pxPerUnit),
		pxPerUnit: pxPerUnit,
	}
}

func (vp nyquistViewport) toPixel(re, im float64) (float32, float32) {
	midX := float64(vp.bounds.Min.X) + float64(vp.bounds.Dx()-1)/2.0
	midY := float64(vp.bounds.Min.Y) + float64(vp.bounds.Dy()-1)/2.0
	px := midX + (re-vp.centerRe)*vp.pxPerUnit
	py := midY - (im-vp.centerIm)*vp.pxPerUnit
	return float32(px), float32(py)
}

func (vp nyquistViewport) toComplex(px, py float64) (re, im float64) {
	midX := float64(vp.bounds.Min.X) + float64(vp.bounds.Dx()-1)/2.0
	midY := float64(vp.bounds.Min.Y) + float64(vp.bounds.Dy()-1)/2.0
	re = vp.centerRe + (px-midX)/vp.pxPerUnit
	im = vp.centerIm - (py-midY)/vp.pxPerUnit
	return re, im
}

type nyquistMargins struct {
	hasGainMargin    bool
	gainMarginLinear float64
	gainMarginDb     float64
	phaseCrossFreq   float64
	phaseCrossRe     float64

	hasPhaseMargin bool
	phaseMarginDeg float64
	gainCrossFreq  float64
	gainCrossRe    float64
	gainCrossIm    float64

	hasMinDist      bool
	minDistToCrit   float64
	sensitivityPeak float64
}

func nyquistPointFromBode(pt bodePoint, refPts []bodePoint, unitMode string) (nyquistPoint, bool) {
	if pt.freq <= 0 || math.IsNaN(pt.amp) || math.IsInf(pt.amp, 0) {
		return nyquistPoint{}, false
	}
	if unitMode == settings.NyquistModeVoltage {
		rad := pt.phase * math.Pi / 180.0
		re := pt.amp * math.Cos(rad)
		im := pt.amp * math.Sin(rad)
		return nyquistPoint{
			freq:     pt.freq,
			re:       re,
			im:       im,
			mag:      pt.amp,
			phaseDeg: pt.phase,
		}, true
	}

	var re, im, mag, phaseDeg float64
	if pt.refAmp > 0 || pt.re != 0 || pt.im != 0 {
		re = pt.re
		im = pt.im
		mag = math.Hypot(re, im)
		phaseDeg = math.Atan2(im, re) * 180.0 / math.Pi
	} else {
		var refAmp float64
		for _, r := range refPts {
			if r.freq == pt.freq || math.Abs(r.freq-pt.freq) <= 1e-6*math.Max(1.0, pt.freq) {
				refAmp = r.amp
				break
			}
		}
		if refAmp > 0 {
			mag = pt.amp / refAmp
		} else {
			mag = pt.amp / 1000.0
		}
		rad := pt.phase * math.Pi / 180.0
		re = mag * math.Cos(rad)
		im = mag * math.Sin(rad)
		phaseDeg = pt.phase
	}

	return nyquistPoint{
		freq:     pt.freq,
		re:       re,
		im:       im,
		mag:      mag,
		phaseDeg: phaseDeg,
	}, true
}

func nyquistSeriesComplexPts(pts []bodePoint, refPts []bodePoint, unitMode string) []nyquistPoint {
	if len(pts) == 0 {
		return nil
	}
	out := make([]nyquistPoint, 0, len(pts))
	for _, pt := range pts {
		if np, ok := nyquistPointFromBode(pt, refPts, unitMode); ok {
			out = append(out, np)
		}
	}
	return out
}

func phaseMarginFromAngle(thetaDeg float64) float64 {
	// Q2 points with positive atan2 (> 90 deg) correspond to phase wrapped past -180 deg.
	if thetaDeg > 90.0 {
		return thetaDeg - 180.0
	}
	return 180.0 + thetaDeg
}

func computeNyquistMargins(pts []nyquistPoint) nyquistMargins {
	var m nyquistMargins
	if len(pts) == 0 {
		return m
	}

	m.minDistToCrit = math.Inf(1)
	for _, pt := range pts {
		d := math.Hypot(pt.re+1.0, pt.im)
		if d < m.minDistToCrit {
			m.minDistToCrit = d
			m.hasMinDist = true
		}
	}
	if m.hasMinDist && m.minDistToCrit > 1e-9 {
		m.sensitivityPeak = 1.0 / m.minDistToCrit
	}

	for i := 0; i+1 < len(pts); i++ {
		p0 := pts[i]
		p1 := pts[i+1]

		// Gain crossover: |H| crosses 1.0
		d0 := p0.mag - 1.0
		d1 := p1.mag - 1.0
		if (d0 <= 0 && d1 >= 0) || (d0 >= 0 && d1 <= 0) {
			if d0 != 0 || d1 != 0 {
				t := 0.5
				if math.Abs(d0-d1) > 1e-12 {
					t = d0 / (d0 - d1)
				}
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				re := p0.re + t*(p1.re-p0.re)
				im := p0.im + t*(p1.im-p0.im)
				norm := math.Hypot(re, im)
				if norm > 1e-12 {
					re /= norm
					im /= norm
				}
				f := p0.freq + t*(p1.freq-p0.freq)
				theta := math.Atan2(im, re) * 180.0 / math.Pi
				pm := phaseMarginFromAngle(theta)
				if !m.hasPhaseMargin || math.Abs(pm) < math.Abs(m.phaseMarginDeg) {
					m.hasPhaseMargin = true
					m.phaseMarginDeg = pm
					m.gainCrossFreq = f
					m.gainCrossRe = re
					m.gainCrossIm = im
				}
			}
		}

		// Phase crossover: Im crosses 0 on negative real axis (Re < 0)
		if (p0.im < 0 && p1.im >= 0) || (p0.im > 0 && p1.im <= 0) {
			t := 0.0
			if math.Abs(p0.im-p1.im) > 1e-12 {
				t = p0.im / (p0.im - p1.im)
			}
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
			re := p0.re + t*(p1.re-p0.re)
			f := p0.freq + t*(p1.freq-p0.freq)
			if re < -1e-9 {
				gmLin := 1.0 / (-re)
				gmDb := -20.0 * math.Log10(-re)
				if !m.hasGainMargin || math.Abs(gmDb) < math.Abs(m.gainMarginDb) {
					m.hasGainMargin = true
					m.gainMarginLinear = gmLin
					m.gainMarginDb = gmDb
					m.phaseCrossFreq = f
					m.phaseCrossRe = re
				}
			}
		}
	}

	return m
}

func niceNyquistStep(fullSpan float64, targetDivs int) float64 {
	if fullSpan <= 0 || math.IsNaN(fullSpan) || math.IsInf(fullSpan, 0) {
		return 0.5
	}
	if targetDivs < 2 {
		targetDivs = 2
	}
	raw := fullSpan / float64(targetDivs)
	exp := math.Floor(math.Log10(raw))
	base := math.Pow(10, exp)
	frac := raw / base
	switch {
	case frac <= 1.2:
		return 1.0 * base
	case frac <= 2.5:
		return 2.0 * base
	case frac <= 5.5:
		return 5.0 * base
	default:
		return 10.0 * base
	}
}

func formatNyquistAxisVal(v, step float64, unitMode string) string {
	if math.Abs(v) < 1e-12 || math.Abs(v) < 1e-6*step {
		return "0"
	}
	if unitMode == settings.NyquistModeVoltage {
		absV := math.Abs(v)
		if absV >= 1000.0 {
			val := v / 1000.0
			if math.Abs(val-math.Round(val)) < 1e-3 {
				return fmt.Sprintf("%.0fV", val)
			}
			return fmt.Sprintf("%.3gV", val)
		}
		if absV >= 1.0 {
			return fmt.Sprintf("%.3gmV", v)
		}
		return fmt.Sprintf("%.3gmV", v)
	}
	absV := math.Abs(v)
	if absV >= 1000 || (absV > 0 && absV < 1e-4) {
		return fmt.Sprintf("%.3g", v)
	}
	if math.Abs(v-math.Round(v)) < 1e-9 {
		return strconv.FormatFloat(math.Round(v), 'f', 0, 64)
	}
	dec := decimalsForStep(step)
	if dec < 1 {
		dec = 1
	}
	s := strconv.FormatFloat(v, 'f', dec, 64)
	for len(s) > 1 && s[len(s)-1] == '0' {
		s = s[:len(s)-1]
	}
	if s[len(s)-1] == '.' {
		s = s[:len(s)-1]
	}
	return s
}

func formatCompactFreq(f float64) string {
	switch {
	case f >= 1e6:
		return fmt.Sprintf("%.3gM", f/1e6)
	case f >= 1e3:
		return fmt.Sprintf("%.3gk", f/1e3)
	case f >= 1:
		return fmt.Sprintf("%.3g", f)
	default:
		return fmt.Sprintf("%.2g", f)
	}
}

type nyquistViewer struct {
	rasterPartition
	scp        *ScpDesc
	axisBounds map[int]image.Rectangle // 0: X/Re axis area, 1: Y/Im axis area

	showInspector bool
	refActive     bool
	refDragging   bool
	panning       bool
	mouseX        float32
	mouseY        float32
	refX          float32
	refY          float32
}

var (
	_ cursorable = (*nyquistViewer)(nil)
	_ mouser     = (*nyquistViewer)(nil)
	_ scroller   = (*nyquistViewer)(nil)
	_ dragger    = (*nyquistViewer)(nil)
	_ keyer      = (*nyquistViewer)(nil)
)

func newNyquistViewer(img rasterImage, imgRect image.Rectangle, scp *ScpDesc) *nyquistViewer {
	return &nyquistViewer{
		rasterPartition: rasterPartition{img: img, imgRect: imgRect, refreshFlag: true},
		scp:             scp,
		axisBounds:      make(map[int]image.Rectangle),
	}
}

func (scp *ScpDesc) addNyquistDrawer(d drawer) {
	scp.nyquistDrawers = append(scp.nyquistDrawers, d)
}

func (scp *ScpDesc) nyquistBaseHalfSpan() float64 {
	if scp.Settings != nil && scp.Settings.Nyquist.UnitMode == settings.NyquistModeVoltage {
		return 1000.0
	}
	return 1.25
}

type nyquistChannelSeries struct {
	chIdx int
	name  string
	col   color.NRGBA
	isRef bool
	pts   []nyquistPoint
}

func (nv *nyquistViewer) collectSeries() ([]nyquistChannelSeries, int, string) {
	nv.scp.ensureNyquistDefaults()
	unitMode := nv.scp.Settings.Nyquist.UnitMode
	refCh := nv.scp.Settings.Ff.ReferenceChannel

	var refPts []bodePoint
	nv.scp.ffLocker.Lock()
	if refCh >= 0 && refCh < len(nv.scp.bodeBuffers) && len(nv.scp.bodeBuffers[refCh]) > 0 {
		refPts = make([]bodePoint, len(nv.scp.bodeBuffers[refCh]))
		copy(refPts, nv.scp.bodeBuffers[refCh])
	}

	totalChannels := int(nv.scp.channelCount) + len(nv.scp.Settings.VirtualChannels)
	series := make([]nyquistChannelSeries, 0, totalChannels)

	for chIdx := 0; chIdx < totalChannels; chIdx++ {
		if unitMode == settings.NyquistModeRatio && chIdx == refCh {
			continue
		}
		var enabled bool
		var col color.NRGBA
		var chName string
		if chIdx < int(nv.scp.channelCount) {
			ch := nv.scp.Settings.Channels[chIdx]
			enabled = ch.Enabled
			col = ch.Col[nv.scp.Settings.ChannelColorIndex]
			chName = fmt.Sprintf("Ch%c", 'A'+chIdx)
		} else {
			vch := nv.scp.Settings.VirtualChannels[chIdx-int(nv.scp.channelCount)]
			enabled = vch.Enabled
			col = vch.Col[nv.scp.Settings.ChannelColorIndex]
			chName = vch.Name
		}
		if !enabled || chIdx >= len(nv.scp.bodeBuffers) {
			continue
		}
		bufCopy := make([]bodePoint, len(nv.scp.bodeBuffers[chIdx]))
		copy(bufCopy, nv.scp.bodeBuffers[chIdx])
		pts := nyquistSeriesComplexPts(bufCopy, refPts, unitMode)
		series = append(series, nyquistChannelSeries{
			chIdx: chIdx,
			name:  chName,
			col:   col,
			isRef: chIdx == refCh,
			pts:   pts,
		})
	}
	nv.scp.ffLocker.Unlock()
	return series, refCh, unitMode
}

func (nv *nyquistViewer) activeViewport(bounds image.Rectangle, series []nyquistChannelSeries, unitMode string) nyquistViewport {
	nv.scp.ensureNyquistDefaults()
	ns := &nv.scp.Settings.Nyquist
	if !ns.AutoScale {
		zoom := ns.Zoom
		if zoom <= 0 {
			zoom = 1.0
		}
		halfSpan := nv.scp.nyquistBaseHalfSpan() / zoom
		return newNyquistViewport(bounds, ns.PanRe, ns.PanIm, halfSpan)
	}

	minRe, maxRe := 0.0, 0.0
	minIm, maxIm := 0.0, 0.0
	hasPoints := false
	maxMag := 0.0

	for _, s := range series {
		for _, pt := range s.pts {
			if !hasPoints {
				minRe, maxRe = pt.re, pt.re
				minIm, maxIm = pt.im, pt.im
				hasPoints = true
			}
			if pt.re < minRe {
				minRe = pt.re
			}
			if pt.re > maxRe {
				maxRe = pt.re
			}
			if pt.im < minIm {
				minIm = pt.im
			}
			if pt.im > maxIm {
				maxIm = pt.im
			}
			if ns.ShowNegFreqMirror {
				if -pt.im < minIm {
					minIm = -pt.im
				}
				if -pt.im > maxIm {
					maxIm = -pt.im
				}
			}
			if pt.mag > maxMag {
				maxMag = pt.mag
			}
		}
	}

	if !hasPoints {
		return newNyquistViewport(bounds, 0, 0, nv.scp.nyquistBaseHalfSpan())
	}

	// Include origin (0, 0) unless all data lies in a narrowband arc far from the origin.
	rawSpan := math.Max(maxRe-minRe, maxIm-minIm)
	distRe := math.Max(0, math.Max(minRe, -maxRe))
	distIm := math.Max(0, math.Max(minIm, -maxIm))
	distToOrigin := math.Hypot(distRe, distIm)
	if rawSpan < 1e-6 || distToOrigin <= 3.0*rawSpan {
		if 0 < minRe {
			minRe = 0
		}
		if 0 > maxRe {
			maxRe = 0
		}
		if 0 < minIm {
			minIm = 0
		}
		if 0 > maxIm {
			maxIm = 0
		}
	}

	spanRe := maxRe - minRe
	spanIm := maxIm - minIm
	maxSpan := math.Max(spanRe, spanIm)
	if maxSpan < 1e-6 {
		if unitMode == settings.NyquistModeVoltage {
			maxSpan = math.Max(maxMag*0.5, 10.0)
		} else {
			maxSpan = math.Max(maxMag*0.5, 0.2)
		}
		spanRe = maxSpan
		spanIm = maxSpan
	} else {
		minAxisSpan := maxSpan * 0.1
		if spanRe < minAxisSpan {
			spanRe = minAxisSpan
		}
		if spanIm < minAxisSpan {
			spanIm = minAxisSpan
		}
	}
	spanRe *= 1.18
	spanIm *= 1.18
	centerRe := (minRe + maxRe) / 2.0
	centerIm := (minIm + maxIm) / 2.0
	return newNyquistViewportFromSpans(bounds, centerRe, centerIm, spanRe, spanIm)
}

func (nv *nyquistViewer) materializeManualViewport(bounds image.Rectangle) {
	ns := &nv.scp.Settings.Nyquist
	if !ns.AutoScale {
		return
	}
	series, _, unitMode := nv.collectSeries()
	vp := nv.activeViewport(bounds, series, unitMode)
	w := math.Max(1.0, float64(bounds.Dx()-1))
	h := math.Max(1.0, float64(bounds.Dy()-1))
	side := math.Min(w, h)
	if vp.pxPerUnit > 0 {
		effectiveHalfSpan := side / (2.0 * vp.pxPerUnit)
		ns.Zoom = nv.scp.nyquistBaseHalfSpan() / effectiveHalfSpan
	}
	ns.PanRe = vp.centerRe
	ns.PanIm = vp.centerIm
	ns.AutoScale = false
	nv.scp.syncNyquistViewControls()
}

func (nv *nyquistViewer) isLightTheme() bool {
	return nv.scp != nil && nv.scp.Settings != nil && nv.scp.Settings.Theme == settings.LightTheme
}

func (nv *nyquistViewer) draw() {
	if !nv.scp.shouldDrawRaster(nyquistTabIndex) || nv.scp.nyquistScopeSignalScreen == nil {
		return
	}
	nv.scp.nyquistFullRefresh = false

	bounds := nv.scp.nyquistScopeSignalScreen.Bounds()
	draw.Draw(nv.scp.nyquistScopeSignalScreen, bounds, &image.Uniform{nv.scp.theme.Color(ColorNameSignalBackground, 0)}, image.Point{}, draw.Src)

	nv.axisBounds = make(map[int]image.Rectangle)
	nv.axisBounds[0] = image.Rect(bounds.Min.X, bounds.Max.Y, bounds.Max.X, bounds.Max.Y+45)
	nv.axisBounds[1] = image.Rect(0, bounds.Min.Y, bounds.Min.X, bounds.Max.Y)

	series, _, unitMode := nv.collectSeries()
	vp := nv.activeViewport(bounds, series, unitMode)

	nv.drawGridAndAxes(vp, bounds, unitMode)
	if unitMode == settings.NyquistModeRatio && nv.scp.Settings.Nyquist.ShowUnitCircle {
		nv.drawUnitCircleAndCriticalPoint(vp, bounds)
	}
	nv.drawSeries(vp, bounds, series)
	if unitMode == settings.NyquistModeRatio && nv.scp.Settings.Nyquist.ShowMargins {
		nv.drawMarginsSummary(vp, bounds, series)
	}
	if nv.showInspector || nv.refActive {
		nv.drawInspector(vp, bounds, series, unitMode)
	}
}

func (nv *nyquistViewer) drawGridAndAxes(vp nyquistViewport, bounds image.Rectangle, unitMode string) {
	fullImg := nv.scp.nyquistScopeFullScreen
	sigImg := nv.scp.nyquistScopeSignalScreen
	gridCol := nv.scp.theme.Color(ColorNameDivision, 0)
	axisCol := color.NRGBA{85, 115, 85, 255}
	borderCol := color.NRGBA{55, 75, 55, 255}
	if nv.isLightTheme() {
		axisCol = color.NRGBA{135, 165, 135, 255}
		borderCol = color.NRGBA{165, 185, 165, 255}
	}
	labelCol := nv.scp.theme.Color(theme.ColorNameForeground, 0)

	reMin, imMax := vp.toComplex(float64(bounds.Min.X), float64(bounds.Min.Y))
	reMax, imMin := vp.toComplex(float64(bounds.Max.X-1), float64(bounds.Max.Y-1))

	targetDivs := int(math.Max(4, math.Min(12, math.Round(float64(bounds.Dx())/100.0))))
	step := niceNyquistStep(reMax-reMin, targetDivs)
	if (reMax-reMin)/step > 200 || (imMax-imMin)/step > 200 {
		maxVisibleSpan := math.Max(reMax-reMin, imMax-imMin)
		step = niceNyquistStep(maxVisibleSpan, targetDivs)
		if maxVisibleSpan/step > 200 {
			step = maxVisibleSpan / 20.0
		}
	}

	// Vertical grid lines & X (Re) labels
	startK := int(math.Ceil(reMin / step))
	endK := int(math.Floor(reMax / step))
	lastLabelRight := -100000.0
	for k := startK; k <= endK; k++ {
		re := float64(k) * step
		px, _ := vp.toPixel(re, 0)
		ix := int(math.Round(float64(px)))
		if ix < bounds.Min.X || ix >= bounds.Max.X {
			continue
		}
		col := gridCol
		if k == 0 {
			col = axisCol
		}
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			if k == 0 || (y-bounds.Min.Y)%10 < 4 {
				sigImg.Set(ix, y, col)
			}
		}

		lbl := formatNyquistAxisVal(re, step, unitMode)
		left, _, right, _ := nv.scp.boundString(lbl)
		lblW := float64(right - left)
		drawX := float64(ix) - lblW/2.0
		if drawX >= lastLabelRight+8.0 && drawX >= float64(bounds.Min.X)-20 && drawX+lblW <= float64(bounds.Max.X)+20 {
			nv.scp.addLabel(fullImg, int(math.Round(drawX)), bounds.Max.Y+20, lbl, labelCol)
			lastLabelRight = drawX + lblW
		}
	}

	// Horizontal grid lines & Y (Im) labels
	startJ := int(math.Ceil(imMin / step))
	endJ := int(math.Floor(imMax / step))
	lastLabelY := 1000000.0
	for j := startJ; j <= endJ; j++ {
		im := float64(j) * step
		_, py := vp.toPixel(0, im)
		iy := int(math.Round(float64(py)))
		if iy < bounds.Min.Y || iy >= bounds.Max.Y {
			continue
		}
		col := gridCol
		if j == 0 {
			col = axisCol
		}
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if j == 0 || (x-bounds.Min.X)%10 < 4 {
				sigImg.Set(x, iy, col)
			}
		}

		lbl := formatNyquistAxisVal(im, step, unitMode)
		left, top, right, bottom := nv.scp.boundString(lbl)
		lblW := int(right - left)
		lblH := float64(bottom - top)
		drawY := float64(iy) + lblH/2.0 - 2.0
		if math.Abs(drawY-lastLabelY) >= lblH+6.0 {
			lx := bounds.Min.X - lblW - 8
			if lx < 2 {
				lx = 2
			}
			nv.scp.addLabel(fullImg, lx, int(math.Round(drawY)), lbl, labelCol)
			lastLabelY = drawY
		}
	}

	// Axis titles
	reTitle := "Re(H)"
	imTitle := "Im(H)"
	if unitMode == settings.NyquistModeVoltage {
		reTitle = "Re(V)"
		imTitle = "Im(V)"
	}
	reL, _, reR, _ := nv.scp.boundString(reTitle)
	reTitleX := bounds.Max.X + 6
	if reTitleX+int(reR-reL) > fullImg.Bounds().Max.X-2 {
		reTitleX = fullImg.Bounds().Max.X - int(reR-reL) - 2
	}
	nv.scp.addLabel(fullImg, reTitleX, bounds.Max.Y+20, reTitle, labelCol)
	nv.scp.addLabel(fullImg, bounds.Min.X, bounds.Min.Y-6, imTitle, labelCol)

	// Draw border around signal screen
	for x := bounds.Min.X; x < bounds.Max.X; x++ {
		sigImg.Set(x, bounds.Min.Y, borderCol)
		sigImg.Set(x, bounds.Max.Y-1, borderCol)
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		sigImg.Set(bounds.Min.X, y, borderCol)
		sigImg.Set(bounds.Max.X-1, y, borderCol)
	}
}

func (nv *nyquistViewer) drawUnitCircleAndCriticalPoint(vp nyquistViewport, bounds image.Rectangle) {
	sigImg := nv.scp.nyquistScopeSignalScreen
	circleCol := color.NRGBA{85, 125, 155, 255}
	critCol := color.NRGBA{255, 90, 90, 255}
	if nv.isLightTheme() {
		circleCol = color.NRGBA{70, 115, 165, 255}
		critCol = color.NRGBA{205, 35, 35, 255}
	}

	const segments = 240
	var prevX, prevY float32
	for i := 0; i <= segments; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segments)
		x, y := vp.toPixel(math.Cos(ang), math.Sin(ang))
		if i > 0 && i%2 == 1 {
			_ = drawLine(sigImg, prevX, prevY, x, y, circleCol)
		}
		prevX, prevY = x, y
	}

	cx, cy := vp.toPixel(-1.0, 0.0)
	icx := int(math.Round(float64(cx)))
	icy := int(math.Round(float64(cy)))
	if image.Pt(icx, icy).In(bounds) {
		_ = drawLine(sigImg, cx-7, cy, cx+7, cy, critCol)
		_ = drawLine(sigImg, cx, cy-7, cx, cy+7, critCol)
		drawCircle(sigImg, cx, cy, 4, critCol)
		lblX := icx + 8
		if lblX+55 >= bounds.Max.X {
			lblX = icx - 55
		}
		lblY := icy - 8
		if lblY < bounds.Min.Y+16 {
			lblY = icy + 18
		}
		nv.scp.addLabel(sigImg, lblX, lblY, "-1+j0", critCol, 15)
	}
}

func drawNyquistArrowhead(img draw.Image, x0, y0, x1, y1 float32, c color.Color) {
	dx := float64(x1 - x0)
	dy := float64(y1 - y0)
	segLen := math.Hypot(dx, dy)
	if segLen < 12 {
		return
	}
	ux := dx / segLen
	uy := dy / segLen
	tipX := float64(x0)*0.45 + float64(x1)*0.55
	tipY := float64(y0)*0.45 + float64(y1)*0.55
	const arrowLen = 8.0
	const arrowHalfW = 4.5
	bx := tipX - ux*arrowLen
	by := tipY - uy*arrowLen
	nx := -uy * arrowHalfW
	ny := ux * arrowHalfW
	_ = drawLine(img, float32(tipX), float32(tipY), float32(bx+nx), float32(by+ny), c)
	_ = drawLine(img, float32(tipX), float32(tipY), float32(bx-nx), float32(by-ny), c)
}

func drawFilledMarker(img draw.Image, bounds image.Rectangle, cx, cy float32, radius int, c color.Color) {
	icx := int(math.Round(float64(cx)))
	icy := int(math.Round(float64(cy)))
	r2 := radius * radius
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			if dx*dx+dy*dy <= r2 {
				pt := image.Pt(icx+dx, icy+dy)
				if pt.In(bounds) {
					img.Set(pt.X, pt.Y, c)
				}
			}
		}
	}
}

func dimmedNyquistColor(col color.NRGBA, bg color.Color) color.NRGBA {
	bgN := color.NRGBAModel.Convert(bg).(color.NRGBA)
	const w = 0.45
	return color.NRGBA{
		R: uint8(math.Round(float64(col.R)*w + float64(bgN.R)*(1.0-w))),
		G: uint8(math.Round(float64(col.G)*w + float64(bgN.G)*(1.0-w))),
		B: uint8(math.Round(float64(col.B)*w + float64(bgN.B)*(1.0-w))),
		A: col.A,
	}
}

func segmentIntersectsRect(bounds image.Rectangle, x0, y0, x1, y1 float32) bool {
	if math.IsNaN(float64(x0)) || math.IsNaN(float64(y0)) || math.IsNaN(float64(x1)) || math.IsNaN(float64(y1)) {
		return false
	}
	if math.IsInf(float64(x0), 0) || math.IsInf(float64(y0), 0) || math.IsInf(float64(x1), 0) || math.IsInf(float64(y1), 0) {
		return false
	}
	ix0 := int(math.Round(float64(x0)))
	iy0 := int(math.Round(float64(y0)))
	ix1 := int(math.Round(float64(x1)))
	iy1 := int(math.Round(float64(y1)))
	return clipLine(bounds, &ix0, &iy0, &ix1, &iy1)
}

func (nv *nyquistViewer) drawSeries(vp nyquistViewport, bounds image.Rectangle, series []nyquistChannelSeries) {
	sigImg := nv.scp.nyquistScopeSignalScreen
	ns := &nv.scp.Settings.Nyquist
	bgCol := nv.scp.theme.Color(ColorNameSignalBackground, 0)

	var placedLabels []image.Rectangle

	for _, s := range series {
		if len(s.pts) == 0 {
			continue
		}

		// Optional conjugate mirror (-omega) drawn first underneath primary curve
		if ns.ShowNegFreqMirror {
			dimCol := dimmedNyquistColor(s.col, bgCol)
			var prevX, prevY float32
			for i, pt := range s.pts {
				x, y := vp.toPixel(pt.re, -pt.im)
				if i > 0 {
					drawDashedLine(sigImg, prevX, prevY, x, y, dimCol)
				} else if len(s.pts) == 1 {
					drawCircle(sigImg, x, y, 2, dimCol)
				}
				prevX, prevY = x, y
			}
		}

		// Primary (+omega) locus
		var prevX, prevY float32
		var arrowAccum float64
		for i, pt := range s.pts {
			x, y := vp.toPixel(pt.re, pt.im)
			if i > 0 {
				_ = drawLine(sigImg, prevX, prevY, x, y, s.col)
				if ns.ShowFreqMarkers && segmentIntersectsRect(bounds, prevX, prevY, x, y) {
					arrowAccum += math.Hypot(float64(x-prevX), float64(y-prevY))
					if arrowAccum >= 55.0 {
						drawNyquistArrowhead(sigImg, prevX, prevY, x, y, s.col)
						arrowAccum = 0
					}
				}
			} else {
				drawFilledMarker(sigImg, bounds, x, y, 3, s.col)
			}
			prevX, prevY = x, y
		}
		if len(s.pts) > 1 {
			last := s.pts[len(s.pts)-1]
			lx, ly := vp.toPixel(last.re, last.im)
			drawCircle(sigImg, lx, ly, 4, s.col)
		}

		// Sparse frequency annotations along non-trivial trajectories
		if ns.ShowFreqMarkers && !s.isRef && len(s.pts) >= 2 {
			stepIdx := len(s.pts) / 4
			if stepIdx < 1 {
				stepIdx = 1
			}
			for i := 0; i < len(s.pts); i += stepIdx {
				if i != 0 && i+stepIdx > len(s.pts)-1 && i != len(s.pts)-1 {
					continue
				}
				pt := s.pts[i]
				px, py := vp.toPixel(pt.re, pt.im)
				ipx := int(math.Round(float64(px)))
				ipy := int(math.Round(float64(py)))
				if !image.Pt(ipx, ipy).In(bounds) {
					continue
				}
				drawFilledMarker(sigImg, bounds, px, py, 2, s.col)
				lbl := formatCompactFreq(pt.freq) + "Hz"
				l, t, r, b := nv.scp.boundString(lbl, 14)
				lw := int(r - l)
				lh := int(b - t)
				tx := ipx + 6
				ty := ipy - 4
				if tx+lw >= bounds.Max.X-4 {
					tx = ipx - lw - 6
				}
				if ty-lh <= bounds.Min.Y+2 {
					ty = ipy + lh + 6
				}
				box := image.Rect(tx-2, ty-lh-2, tx+lw+2, ty+2)
				overlaps := false
				for _, existing := range placedLabels {
					if box.Overlaps(existing) {
						overlaps = true
						break
					}
				}
				if !overlaps && box.In(bounds) {
					nv.scp.addLabel(sigImg, tx, ty, lbl, s.col, 14)
					placedLabels = append(placedLabels, box)
				}
			}
		}
	}
}

func (nv *nyquistViewer) drawMarginsSummary(vp nyquistViewport, bounds image.Rectangle, series []nyquistChannelSeries) {
	sigImg := nv.scp.nyquistScopeSignalScreen
	type marginLine struct {
		text string
		col  color.Color
	}
	var lines []marginLine

	for _, s := range series {
		if s.isRef || len(s.pts) < 2 {
			continue
		}
		m := computeNyquistMargins(s.pts)
		if m.hasPhaseMargin {
			px, py := vp.toPixel(m.gainCrossRe, m.gainCrossIm)
			drawCircle(sigImg, px, py, 5, s.col)
		}
		if m.hasGainMargin {
			px, py := vp.toPixel(m.phaseCrossRe, 0)
			_ = drawLine(sigImg, px-4, py-4, px+4, py+4, s.col)
			_ = drawLine(sigImg, px-4, py+4, px+4, py-4, s.col)
		}

		parts := ""
		if m.hasPhaseMargin {
			parts += fmt.Sprintf("PM=%+.1f°(@%sHz)", m.phaseMarginDeg, formatCompactFreq(m.gainCrossFreq))
		}
		if m.hasGainMargin {
			if parts != "" {
				parts += "  "
			}
			parts += fmt.Sprintf("GM=%+.1fdB(@%sHz)", m.gainMarginDb, formatCompactFreq(m.phaseCrossFreq))
		}
		if m.sensitivityPeak > 0 {
			if parts != "" {
				parts += "  "
			}
			parts += fmt.Sprintf("Ms=%.2f", m.sensitivityPeak)
		}
		if parts != "" {
			lines = append(lines, marginLine{
				text: fmt.Sprintf("%s: %s", s.name, parts),
				col:  s.col,
			})
		}
	}

	if len(lines) == 0 {
		return
	}
	const lineHeight = 18
	maxW := float32(0)
	for _, line := range lines {
		l, _, r, _ := nv.scp.boundString(line.text, 14)
		if r-l > maxW {
			maxW = r - l
		}
	}
	boxW := int(maxW) + 12
	boxH := len(lines)*lineHeight + 8
	boxX := bounds.Max.X - boxW - 6
	if boxX < bounds.Min.X+70 {
		boxX = bounds.Min.X + 70
	}
	boxY := bounds.Min.Y + 6
	rect := image.Rect(boxX, boxY, boxX+boxW, boxY+boxH).Intersect(bounds)
	if !rect.Empty() {
		boxBg := color.RGBA{20, 20, 20, 210}
		boxBorder := color.RGBA{220, 220, 220, 180}
		if nv.isLightTheme() {
			boxBg = color.RGBA{248, 248, 248, 235}
			boxBorder = color.RGBA{70, 70, 70, 200}
		}
		draw.Draw(sigImg, rect, &image.Uniform{boxBg}, image.Point{}, draw.Over)
		for x := rect.Min.X; x < rect.Max.X; x++ {
			sigImg.Set(x, rect.Min.Y, boxBorder)
			sigImg.Set(x, rect.Max.Y-1, boxBorder)
		}
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			sigImg.Set(rect.Min.X, y, boxBorder)
			sigImg.Set(rect.Max.X-1, y, boxBorder)
		}
	}
	y := boxY + 18
	for _, line := range lines {
		nv.scp.addLabel(sigImg, boxX+6, y, line.text, line.col, 14)
		y += lineHeight
	}
}

func findNearestNyquistPoint(pts []nyquistPoint, targetRe, targetIm float64) (nyquistPoint, bool) {
	if len(pts) == 0 {
		return nyquistPoint{}, false
	}
	bestDist := math.Inf(1)
	var best nyquistPoint
	for _, pt := range pts {
		d := math.Hypot(pt.re-targetRe, pt.im-targetIm)
		if d < bestDist {
			bestDist = d
			best = pt
		}
	}
	return best, true
}

func (nv *nyquistViewer) drawInspector(vp nyquistViewport, bounds image.Rectangle, series []nyquistChannelSeries, unitMode string) {
	fullImg := nv.scp.nyquistScopeFullScreen
	sigImg := nv.scp.nyquistScopeSignalScreen
	isLight := nv.isLightTheme()
	crosscol := color.RGBA{180, 180, 180, 180}
	refcol := color.RGBA{255, 255, 0, 180}
	primaryTextCol := color.Color(color.White)
	deltaCol := color.RGBA{255, 255, 0, 255}
	boxBg := color.RGBA{20, 20, 20, 225}
	boxBorder := color.RGBA{220, 220, 220, 255}
	if isLight {
		crosscol = color.RGBA{80, 80, 80, 180}
		refcol = color.RGBA{185, 120, 0, 200}
		primaryTextCol = color.Black
		deltaCol = color.RGBA{165, 105, 0, 255}
		boxBg = color.RGBA{248, 248, 248, 235}
		boxBorder = color.RGBA{70, 70, 70, 255}
	}

	if nv.showInspector {
		mx := int(nv.mouseX)
		my := int(nv.mouseY)
		for i := bounds.Min.X; i < bounds.Max.X; i++ {
			fullImg.Set(i, my, crosscol)
		}
		for i := bounds.Min.Y; i < bounds.Max.Y; i++ {
			fullImg.Set(mx, i, crosscol)
		}
	}
	if nv.refActive {
		rx := int(nv.refX)
		ry := int(nv.refY)
		for i := bounds.Min.X; i < bounds.Max.X; i++ {
			fullImg.Set(i, ry, refcol)
		}
		for i := bounds.Min.Y; i < bounds.Max.Y; i++ {
			fullImg.Set(rx, i, refcol)
		}
	}
	if !nv.showInspector {
		return
	}

	curRe, curIm := vp.toComplex(float64(nv.mouseX), float64(nv.mouseY))
	curMag := math.Hypot(curRe, curIm)
	curAng := math.Atan2(curIm, curRe) * 180.0 / math.Pi

	type infoLine struct {
		text string
		col  color.Color
	}
	var lines []infoLine
	lines = append(lines, infoLine{
		text: fmt.Sprintf("Cur: %+.3g %+.3gj  (|%.3g| ∠%+.1f°)", curRe, curIm, curMag, curAng),
		col:  primaryTextCol,
	})

	if nv.refActive {
		refRe, refIm := vp.toComplex(float64(nv.refX), float64(nv.refY))
		dRe := curRe - refRe
		dIm := curIm - refIm
		dMag := math.Hypot(dRe, dIm)
		dAng := wrapPhaseDeg(curAng - math.Atan2(refIm, refRe)*180.0/math.Pi)
		lines = append(lines, infoLine{
			text: fmt.Sprintf("Δ: %+.3g %+.3gj  (|Δ|=%.3g ∠%+.1f°)", dRe, dIm, dMag, dAng),
			col:  deltaCol,
		})
	}

	for _, s := range series {
		pt, ok := findNearestNyquistPoint(s.pts, curRe, curIm)
		if !ok {
			continue
		}
		if sigImg != nil {
			snapPx, snapPy := vp.toPixel(pt.re, pt.im)
			drawCircle(sigImg, snapPx, snapPy, 5, s.col)
		}
		extra := ""
		if unitMode == settings.NyquistModeRatio && pt.mag > 1e-10 {
			extra = fmt.Sprintf(" %.1fdB", 20.0*math.Log10(pt.mag))
		}
		lines = append(lines, infoLine{
			text: fmt.Sprintf("%s @ %s: %+.3g%+.3gj (|%.3g|%s ∠%+.1f°)",
				s.name, formatFreqHighRes(pt.freq), pt.re, pt.im, pt.mag, extra, pt.phaseDeg),
			col: s.col,
		})
	}

	const lineHeight = 20
	maxW := float32(0)
	for _, l := range lines {
		left, _, right, _ := nv.scp.boundString(l.text)
		if right-left > maxW {
			maxW = right - left
		}
	}
	boxW := int(maxW) + 16
	boxH := len(lines)*lineHeight + 10
	xBox := int(nv.mouseX) + 18
	yBox := int(nv.mouseY) + 18
	if xBox+boxW > bounds.Max.X-2 {
		xBox = int(nv.mouseX) - boxW - 18
	}
	if xBox < bounds.Min.X+2 {
		xBox = bounds.Min.X + 2
	}
	if yBox+boxH > bounds.Max.Y-2 {
		yBox = int(nv.mouseY) - boxH - 18
	}
	if yBox < bounds.Min.Y+2 {
		yBox = bounds.Min.Y + 2
	}

	rect := image.Rect(xBox, yBox, xBox+boxW, yBox+boxH)
	draw.Draw(fullImg, rect, &image.Uniform{boxBg}, image.Point{}, draw.Over)
	for i := 0; i < boxW; i++ {
		fullImg.Set(xBox+i, yBox, boxBorder)
		fullImg.Set(xBox+i, yBox+boxH-1, boxBorder)
	}
	for i := 0; i < boxH; i++ {
		fullImg.Set(xBox, yBox+i, boxBorder)
		fullImg.Set(xBox+boxW-1, yBox+i, boxBorder)
	}
	for i, l := range lines {
		nv.scp.addLabel(fullImg, xBox+8, yBox+10+i*lineHeight+15, l.text, l.col)
	}
}

func (nv *nyquistViewer) fyneToImg(x, y float32) (int, int) {
	if nv.scp.nyquistRaster == nil {
		return 0, 0
	}
	size := nv.scp.nyquistRaster.Size()
	if size.Width <= 0 || size.Height <= 0 || nv.img == nil {
		return 0, 0
	}
	imgBounds := nv.img.Bounds()
	ix := int(x * float32(imgBounds.Dx()) / size.Width)
	iy := int(y * float32(imgBounds.Dy()) / size.Height)
	return ix, iy
}

func (nv *nyquistViewer) mouseInSignalScreen(x, y float32) bool {
	if nv.scp.nyquistScopeSignalScreen == nil {
		return false
	}
	ix, iy := nv.fyneToImg(x, y)
	return image.Pt(ix, iy).In(nv.scp.nyquistScopeSignalScreen.Bounds())
}

func (nv *nyquistViewer) clampToSignal(ix, iy int) (float32, float32) {
	if nv.scp.nyquistScopeSignalScreen == nil {
		return float32(ix), float32(iy)
	}
	bounds := nv.scp.nyquistScopeSignalScreen.Bounds()
	cx := ix
	cy := iy
	if cx < bounds.Min.X {
		cx = bounds.Min.X
	} else if cx > bounds.Max.X-1 {
		cx = bounds.Max.X - 1
	}
	if cy < bounds.Min.Y {
		cy = bounds.Min.Y
	} else if cy > bounds.Max.Y-1 {
		cy = bounds.Max.Y - 1
	}
	return float32(cx), float32(cy)
}

func (nv *nyquistViewer) cursor(x, y float32) (desktop.Cursor, bool) {
	if nv.mouseInSignalScreen(x, y) {
		return desktop.CrosshairCursor, true
	}
	ix, iy := nv.fyneToImg(x, y)
	p := image.Pt(ix, iy)
	for _, b := range nv.axisBounds {
		if p.In(b) {
			return desktop.PointerCursor, true
		}
	}
	return desktop.DefaultCursor, false
}

func (nv *nyquistViewer) mouseDown(button desktop.MouseButton, modifier fyne.KeyModifier, x, y float32) {
	ix, iy := nv.fyneToImg(x, y)
	if button == desktop.RightMouseButton || button == desktop.MouseButtonSecondary {
		if nv.mouseInSignalScreen(x, y) {
			if modifier&fyne.KeyModifierShift != 0 {
				nv.refActive = true
				nv.refDragging = true
				nv.refX, nv.refY = float32(ix), float32(iy)
			} else {
				nv.showInspector = true
			}
			nv.mouseX, nv.mouseY = float32(ix), float32(iy)
			nv.triggerRedraw()
			return
		}
		p := image.Pt(ix, iy)
		for _, b := range nv.axisBounds {
			if p.In(b) {
				nv.scp.resetNyquistView()
				return
			}
		}
		return
	}

	if button == desktop.LeftMouseButton && nv.mouseInSignalScreen(x, y) {
		nv.panning = true
	}
}

func (nv *nyquistViewer) mouseUp(button desktop.MouseButton, modifier fyne.KeyModifier, x, y float32) {
	if button == desktop.RightMouseButton || button == desktop.MouseButtonSecondary {
		if nv.showInspector || nv.refDragging {
			nv.showInspector = false
			nv.refDragging = false
			nv.triggerRedraw()
		}
		return
	}
	if nv.panning {
		nv.panning = false
		go nv.scp.SaveSettings()
	}
}

func (nv *nyquistViewer) mouseMoved(x, y float32) {
	if !nv.showInspector && !nv.refDragging {
		return
	}
	ix, iy := nv.fyneToImg(x, y)
	cx, cy := nv.clampToSignal(ix, iy)
	if nv.showInspector {
		nv.mouseX, nv.mouseY = cx, cy
	} else if nv.refDragging {
		nv.refX, nv.refY = cx, cy
	}
	nv.triggerRedraw()
}

func (nv *nyquistViewer) dragged(dx, dy, x, y float32) {
	if nv.showInspector || nv.refDragging {
		nv.mouseMoved(x, y)
		return
	}
	if !nv.panning || nv.scp.nyquistScopeSignalScreen == nil {
		return
	}
	bounds := nv.scp.nyquistScopeSignalScreen.Bounds()
	nv.materializeManualViewport(bounds)
	series, _, unitMode := nv.collectSeries()
	vp := nv.activeViewport(bounds, series, unitMode)
	if vp.pxPerUnit <= 0 {
		return
	}
	nv.scp.Settings.Nyquist.PanRe -= float64(dx) / vp.pxPerUnit
	nv.scp.Settings.Nyquist.PanIm += float64(dy) / vp.pxPerUnit
	nv.triggerRedraw()
}

func (nv *nyquistViewer) scrolled(delta, x, y float32) {
	if nv.scp.nyquistScopeSignalScreen == nil {
		return
	}
	bounds := nv.scp.nyquistScopeSignalScreen.Bounds()
	ix, iy := nv.fyneToImg(x, y)
	nv.materializeManualViewport(bounds)

	series, _, unitMode := nv.collectSeries()
	vp := nv.activeViewport(bounds, series, unitMode)

	// Anchor cursor world point when inside signal screen
	anchorPx := float64(ix)
	anchorPy := float64(iy)
	if !image.Pt(ix, iy).In(bounds) {
		anchorPx = float64(bounds.Min.X) + float64(bounds.Dx()-1)/2.0
		anchorPy = float64(bounds.Min.Y) + float64(bounds.Dy()-1)/2.0
	}
	worldRe, worldIm := vp.toComplex(anchorPx, anchorPy)

	factor := 1.15
	if delta < 0 {
		factor = 1.0 / 1.15
	}
	newZoom := nv.scp.Settings.Nyquist.Zoom * factor
	if newZoom < 1e-4 {
		newZoom = 1e-4
	} else if newZoom > 1e5 {
		newZoom = 1e5
	}
	nv.scp.Settings.Nyquist.Zoom = newZoom

	newHalfSpan := nv.scp.nyquistBaseHalfSpan() / newZoom
	side := math.Min(float64(bounds.Dx()-1), float64(bounds.Dy()-1))
	if side <= 1 {
		side = 1
	}
	newPxPerUnit := side / (2.0 * newHalfSpan)
	midX := float64(bounds.Min.X) + float64(bounds.Dx()-1)/2.0
	midY := float64(bounds.Min.Y) + float64(bounds.Dy()-1)/2.0
	nv.scp.Settings.Nyquist.PanRe = worldRe - (anchorPx-midX)/newPxPerUnit
	nv.scp.Settings.Nyquist.PanIm = worldIm + (anchorPy-midY)/newPxPerUnit

	nv.triggerRedraw()
	go nv.scp.SaveSettings()
}

func (nv *nyquistViewer) typedKey(x, y float32, keyName fyne.KeyName) {
	if keyName == fyne.KeyDelete && nv.mouseInSignalScreen(x, y) {
		nv.refActive = false
		nv.triggerRedraw()
		return
	}
	if keyName == fyne.KeyR {
		nv.scp.resetNyquistView()
		return
	}
	if !nv.mouseInSignalScreen(x, y) {
		return
	}
	const panStepPx = float32(30)
	if nv.scp.nyquistScopeSignalScreen == nil {
		return
	}
	bounds := nv.scp.nyquistScopeSignalScreen.Bounds()
	nv.materializeManualViewport(bounds)
	series, _, unitMode := nv.collectSeries()
	vp := nv.activeViewport(bounds, series, unitMode)
	if vp.pxPerUnit <= 0 {
		return
	}
	stepComplex := float64(panStepPx) / vp.pxPerUnit
	switch keyName {
	case fyne.KeyLeft:
		nv.scp.Settings.Nyquist.PanRe -= stepComplex
	case fyne.KeyRight:
		nv.scp.Settings.Nyquist.PanRe += stepComplex
	case fyne.KeyUp:
		nv.scp.Settings.Nyquist.PanIm += stepComplex
	case fyne.KeyDown:
		nv.scp.Settings.Nyquist.PanIm -= stepComplex
	case fyne.KeyPlus, fyne.KeyEqual:
		nv.scrolled(scrollDelta, x, y)
		return
	case fyne.KeyMinus:
		nv.scrolled(-scrollDelta, x, y)
		return
	default:
		return
	}
	nv.triggerRedraw()
	go nv.scp.SaveSettings()
}

func (nv *nyquistViewer) triggerRedraw() {
	nv.scp.nyquistFullRefresh = true
	nv.enableRefresh()
	if nv.scp.nyquistRaster != nil {
		canvas.Refresh(nv.scp.nyquistRaster)
	}
}

func (scp *ScpDesc) nyquistRasterGenerator(wInt int, hInt int) image.Image {
	if wInt < 1 {
		wInt = 1
	}
	if hInt < 1 {
		hInt = 1
	}
	defer scp.screenLocker.Unlock()
	scp.screenLocker.Lock()

	if scp.nyquistScopeFullScreen == nil || scp.nyquistScopeFullScreen.Bounds().Dx() != wInt || scp.nyquistScopeFullScreen.Bounds().Dy() != hInt {
		scp.nyquistScopeFullScreen = scp.newScopeScreen(image.Point{wInt, hInt})
		scp.nyquistFullRefresh = true
		if scp.nyquistViewer != nil {
			if nv, ok := scp.nyquistViewer.(*nyquistViewer); ok {
				nv.img = scp.nyquistScopeFullScreen
				nv.imgRect = image.Rect(0, 0, wInt, hInt)
			}
		}
	}

	ip := scp.nyquistScopeFullScreen.(*image.RGBA)
	bgCol := scp.theme.Color(ColorNameSignalBackground, 0)
	draw.Draw(ip, ip.Bounds(), &image.Uniform{bgCol}, image.Point{}, draw.Src)

	const (
		leftMargin   = 78.0
		rightMargin  = 48.0
		topMargin    = 24.0
		bottomMargin = 46.0
	)
	w := float64(wInt)
	h := float64(hInt)
	wSig := math.Max(10.0, w-leftMargin-rightMargin)
	hSig := math.Max(10.0, h-topMargin-bottomMargin)
	x0 := int(leftMargin)
	y0 := int(topMargin)
	if x0 >= wInt {
		x0 = 0
	}
	if y0 >= hInt {
		y0 = 0
	}
	x1 := int(math.Min(float64(wInt), float64(x0)+wSig))
	y1 := int(math.Min(float64(hInt), float64(y0)+hSig))
	if x1 <= x0 {
		x1 = wInt
	}
	if y1 <= y0 {
		y1 = hInt
	}

	scp.nyquistScopeSignalScreen = ip.SubImage(image.Rect(x0, y0, x1, y1)).(draw.RGBA64Image)

	if scp.nyquistViewer == nil {
		scp.nyquistViewer = newNyquistViewer(scp.nyquistScopeFullScreen, image.Rect(0, 0, wInt, hInt), scp)
		scp.addNyquistDrawer(scp.nyquistViewer)
	}

	for i := range scp.nyquistDrawers {
		scp.nyquistDrawers[i].setRect(image.Rect(0, 0, wInt, hInt))
		scp.nyquistDrawers[i].enableRefresh()
		scp.nyquistDrawers[i].draw()
	}

	return ip.SubImage(ip.Bounds())
}
