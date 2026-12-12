package gui

import (
	"fynescope/control"
	"fynescope/disp7"
	"fynescope/genericps"
	"log/slog"

	"fyne.io/fyne/v2"
)

type dispMeasureUpdate struct {
	minV, maxV, frq, period *disp7.DigitArray
	minVal, maxVal          float64
	hasFrq                  bool
	frqVal                  float64
	frqDpos                 int
	frqUnit                 string
	periodVal               float64
	periodDpos              int
	periodUnit              string
}

func scaleFrequency(f float64) (scaled float64, unit string, dpos int) {
	unitIdx := 0
	switch {
	case f < maxFrqDisp/1000:
		unitIdx = 0
		dpos = 3
	case f < maxFrqDisp/100:
		unitIdx = 0
		dpos = 2
	case f < maxFrqDisp/10:
		unitIdx = 0
		dpos = 1
	case f < maxFrqDisp:
	case f < 10*maxFrqDisp:
		f /= 1000
		unitIdx = 1
		dpos = 2
	case f < 100*maxFrqDisp:
		f /= 1000
		unitIdx = 1
		dpos = 1
	case f < 1000*maxFrqDisp:
		f /= 1000000
		unitIdx = 2
		dpos = 3
	case f < 10000*maxFrqDisp:
		f /= 1000000
		unitIdx = 2
		dpos = 2
	case f < 100000*maxFrqDisp:
		f /= 1000000
		unitIdx = 2
		dpos = 1
	}
	return f, frqUnits[unitIdx], dpos
}

func scalePeriod(periodSec float64) (scaled float64, unit string, dpos int) {
	unitIdx := 0
	period := 1e9 * periodSec
	switch {
	case period < maxPeriodDisp:
	case period < 10*maxPeriodDisp:
		period /= 1000
		unitIdx = 1
		dpos = 2
	case period < 100*maxPeriodDisp:
		period /= 1000
		unitIdx = 1
		dpos = 1
	case period < 1000*maxPeriodDisp:
		period /= 1000000
		unitIdx = 2
		dpos = 3
	case period < 10000*maxPeriodDisp:
		period /= 1000000
		unitIdx = 2
		dpos = 2
	case period < 100000*maxPeriodDisp:
		period /= 1000000
		unitIdx = 2
		dpos = 1
	case period < 1000000*maxPeriodDisp:
		period /= 10000000
		unitIdx = 3
		dpos = 1
	case period < 10000000*maxPeriodDisp:
		period /= 100000000
		unitIdx = 3
		dpos = 1
	}
	return period, periodUnits[unitIdx], dpos
}

func computeDispUpdate(minV, maxV, frq, periodDisp *disp7.DigitArray, minVal, maxVal float32, f, period float64) dispMeasureUpdate {
	upd := dispMeasureUpdate{
		minV:   minV,
		maxV:   maxV,
		frq:    frq,
		period: periodDisp,
		minVal: float64(minVal / 1000),
		maxVal: float64(maxVal / 1000),
	}
	if f != 0 {
		upd.hasFrq = true
		upd.frqVal, upd.frqUnit, upd.frqDpos = scaleFrequency(f)
		upd.periodVal, upd.periodUnit, upd.periodDpos = scalePeriod(period)
	}
	return upd
}

var (
	frqUnits    = [...]string{" Hz", " kHz", " MHz"}
	periodUnits = [...]string{" ns", " µs", " ms", " s"}
)

const (
	maxFrqDisp    = 9999
	maxPeriodDisp = 9999
)

type measureState struct {
	min, max         float32
	count            int
	mean             float32
	meanOk           bool
	hysteresisTop    float32
	hysteresisBottom float32
}

type MeasureDesc struct {
	average    [genericps.MaxChannel]measureState
	vchAverage measureState
}

func measureFrq(receiveBuffer []float32, mean, hTop, hBottom float32, timeInterval float64) (frq, period float64) {
	/*
		1
		hTop    ...................................
		2, 6
		mean    ...................................
		3, 5
		hBottom ...................................
		4
	*/
	type (
		stateDesc int
	)
	const (
		s1 stateDesc = iota
		s2
		s3
		s4
		s5
		s6
	)
	var state stateDesc
	raising := true
	v0 := float32(receiveBuffer[0])
	switch {
	case v0 >= hTop:
		state = s1
	case v0 >= mean:
		if len(receiveBuffer) < 2 {
			slog.Debug("measureFrq", "len(receiveBuffer)", len(receiveBuffer))
			return
		}
		if float32(receiveBuffer[1]) > v0 {
			state = s6
		} else {
			state = s2
			raising = false
		}
	case v0 >= hBottom:
		if len(receiveBuffer) < 2 {
			slog.Debug("measureFrq", "len(receiveBuffer)", len(receiveBuffer))
			return
		}
		if float32(receiveBuffer[1]) > v0 {
			state = s5
		} else {
			state = s3
			raising = false
		}
	default:
		state = s4
	}
	halfPeriodCount := 0
	start := 0
	end := 0
	// slog.Debug("frq", "mean", mean, "uh", uh, "lh", lh)
	for i := 1; i < len(receiveBuffer); i++ {
		v := float32(receiveBuffer[i])
		// slog.Debug("frq", "v", v, "mean", mean, "d", d)
		switch state {
		case s1:
			switch {
			case v >= hTop:
			case v >= mean:
				state = s2
			case v >= hBottom:
				state = s3
				if !raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = true
				}
			default:
				state = s4
				if !raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = true
				}
			}
		case s2:
			switch {
			case v >= hTop:
				state = s1
			case v >= mean:
				state = s2
			case v >= hBottom:
				state = s3
				if !raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = true
				}
			default:
				state = s4
				if !raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = true
				}
			}
		case s3:
			switch {
			case v >= hTop:
				state = s1
			case v >= mean:
				state = s2
			case v >= hBottom:
				state = s3
			default:
				state = s4
			}
		case s4:
			switch {
			case v >= hTop:
				state = s1
				if raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = false
				}
			case v >= mean:
				state = s6
				if raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = false
				}
			case v >= hBottom:
				state = s5
			}
		case s5:
			switch {
			case v >= hTop:
				state = s1
				if raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = false
				}
			case v >= mean:
				state = s6
				if raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = false
				}
			case v >= hBottom:
				state = s5
			default:
				state = s4
			}
		case s6:
			switch {
			case v >= hTop:
				state = s1
			case v >= mean:
				state = s6
			case v >= hBottom:
				state = s5
			default:
				state = s4
			}
		}
	}
	halfPeriodCount--
	t := end - start
	period = (float64(timeInterval) * float64(t)) / (float64(halfPeriodCount) / 2)
	if period == 0 {
		frq = 0
	} else {
		frq = 1 / period
	}
	return
}

func measureFrqEts(receiveBuffer []float32, etsBuffer []int64, mean, hTop, hBottom float32) (frq, period float64) {
	/*
		1
		hTop    ...................................
		2, 6
		mean    ...................................
		3, 5
		hBottom ...................................
		4
	*/
	type (
		stateDesc int
	)
	const (
		s1 stateDesc = iota
		s2
		s3
		s4
		s5
		s6
	)
	if len(receiveBuffer) == 0 || len(etsBuffer) == 0 {
		return 0, 0
	}
	var state stateDesc
	raising := true
	v0 := float32(receiveBuffer[0])
	switch {
	case v0 >= hTop:
		state = s1
	case v0 >= mean:
		if len(receiveBuffer) < 2 {
			slog.Debug("measureFrqEts", "len(receiveBuffer)", len(receiveBuffer))
			return
		}
		if float32(receiveBuffer[1]) > v0 {
			state = s6
		} else {
			state = s2
			raising = false
		}
	case v0 >= hBottom:
		if len(receiveBuffer) < 2 {
			slog.Debug("measureFrqEts", "len(receiveBuffer)", len(receiveBuffer))
			return
		}
		if float32(receiveBuffer[1]) > v0 {
			state = s5
		} else {
			state = s3
			raising = false
		}
	default:
		state = s4
	}
	halfPeriodCount := 0
	start := 0
	end := 0
	for i := 1; i < len(receiveBuffer) && i < len(etsBuffer); i++ {
		v := float32(receiveBuffer[i])
		switch state {
		case s1:
			switch {
			case v >= hTop:
			case v >= mean:
				state = s2
			case v >= hBottom:
				state = s3
				if !raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = true
				}
			default:
				state = s4
				if !raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = true
				}
			}
		case s2:
			switch {
			case v >= hTop:
				state = s1
			case v >= mean:
				state = s2
			case v >= hBottom:
				state = s3
				if !raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = true
				}
			default:
				state = s4
				if !raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = true
				}
			}
		case s3:
			switch {
			case v >= hTop:
				state = s1
			case v >= mean:
				state = s2
			case v >= hBottom:
				state = s3
			default:
				state = s4
			}
		case s4:
			switch {
			case v >= hTop:
				state = s1
				if raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = false
				}
			case v >= mean:
				state = s6
				if raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = false
				}
			case v >= hBottom:
				state = s5
			}
		case s5:
			switch {
			case v >= hTop:
				state = s1
				if raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = false
				}
			case v >= mean:
				state = s6
				if raising {
					if halfPeriodCount == 0 {
						start = i
					} else {
						end = i
					}
					halfPeriodCount++
					raising = false
				}
			case v >= hBottom:
				state = s5
			default:
				state = s4
			}
		case s6:
			switch {
			case v >= hTop:
				state = s1
			case v >= mean:
				state = s6
			case v >= hBottom:
				state = s5
			default:
				state = s4
			}
		}
	}
	halfPeriodCount--

	if start >= len(etsBuffer) || end >= len(etsBuffer) {
		return 0, 0
	}

	t_femtoseconds := float64(etsBuffer[end] - etsBuffer[start])

	if halfPeriodCount <= 0 || t_femtoseconds <= 0 {
		return 0, 0
	}

	period = (t_femtoseconds * 1e-15) / (float64(halfPeriodCount) / 2.0)
	if period == 0 {
		frq = 0
	} else {
		frq = 1.0 / period
	}
	return
}
func (scp *ScpDesc) numOfMeasurements() (numberOfMeasurements int) {
	if scp.maxScreenTime > 0.1 {
		numberOfMeasurements = 1
	} else {
		numberOfMeasurements = 32
	}
	return
}

func (scp *ScpDesc) UpdateMeasurements(buffers [][]int16, buffersMin [][]int16, samplingTimeInterval float64) {
	numberOfMeasurements := scp.numOfMeasurements()
	var dispUpdates []dispMeasureUpdate
	for channelIndex := range buffers {
		channel := &scp.Settings.Channels[channelIndex]
		channelViewer := &scp.channelViewers[channelIndex]
		receiveBuffer := buffers[channelIndex]
		if channelIndex < len(scp.displayBuffers) {
			if len(scp.displayBuffers[channelIndex]) != len(receiveBuffer) {
				if cap(scp.displayBuffers[channelIndex]) >= len(receiveBuffer) {
					scp.displayBuffers[channelIndex] = scp.displayBuffers[channelIndex][:len(receiveBuffer)]
				} else {
					scp.displayBuffers[channelIndex] = make([]float32, len(receiveBuffer))
				}
			}
		}
		displayBuffer := scp.displayBuffers[channelIndex]

		if channel.Enabled {
			avg := &scp.Measure.average[channelIndex]
			avg.count++
			min := float32(32767)
			max := float32(-32768)
			scale := float32(0)
			if scp.MaxValue != 0 {
				scale = float32(genericps.InputRangeMv(channel.VRange)) / float32(scp.MaxValue)
			}

			n := len(receiveBuffer)
			if n > len(displayBuffer) {
				n = len(displayBuffer)
			}
			for i := 0; i < n; i++ {
				displayBuffer[i] = float32(receiveBuffer[i]) * scale
			}

			if buffersMin != nil && len(buffersMin) > channelIndex && len(buffersMin[channelIndex]) > 0 {
				receiveBufferMin := buffersMin[channelIndex]
				if len(scp.displayBuffersMin) > channelIndex {
					if len(scp.displayBuffersMin[channelIndex]) != len(receiveBufferMin) {
						if cap(scp.displayBuffersMin[channelIndex]) >= len(receiveBufferMin) {
							scp.displayBuffersMin[channelIndex] = scp.displayBuffersMin[channelIndex][:len(receiveBufferMin)]
						} else {
							scp.displayBuffersMin[channelIndex] = make([]float32, len(receiveBufferMin))
						}
					}
					displayBufferMin := scp.displayBuffersMin[channelIndex]
					if len(displayBufferMin) > 0 {
						nMin := len(receiveBufferMin)
						if nMin > len(displayBufferMin) {
							nMin = len(displayBufferMin)
						}
						for i := 0; i < nMin; i++ {
							displayBufferMin[i] = float32(receiveBufferMin[i]) * scale
						}
					}
				}
			} else {
				if len(scp.displayBuffersMin) > channelIndex {
					scp.displayBuffersMin[channelIndex] = scp.displayBuffersMin[channelIndex][:0]
				}
			}

			scp.applyDigitalFilters(channelIndex, displayBuffer, samplingTimeInterval)
			// TODO: Should digital filters apply to min buffer? Probably not for now.

			for i := range displayBuffer {
				v := displayBuffer[i]
				if v > max {
					max = v
				}
				if v < min {
					min = v
				}
			}
			avg.max += max
			avg.min += min

			if avg.count >= numberOfMeasurements {
				nf := float32(numberOfMeasurements)
				avg.min = avg.min / nf
				avg.max = avg.max / nf
				min = avg.min
				max = avg.max

				avg.max = 0
				avg.min = 0
				avg.count = 0
				mean := (min + max) / 2
				var f, period float64
				if scp.triggerSettingMsg.Mode == control.ETS {
					f, period = measureFrqEts(displayBuffer, scp.etsBuffer, mean, mean+0.8*(max-mean),
						mean-0.8*(mean-min))
				} else {
					f, period = measureFrq(displayBuffer, mean, mean+0.8*(max-mean),
						mean-0.8*(mean-min), samplingTimeInterval)
				}

				dispUpdates = append(dispUpdates, computeDispUpdate(
					channelViewer.minV, channelViewer.maxV,
					channelViewer.frq, channelViewer.period,
					min, max, f, period,
				))
			}
		}
	}

	// Evaluate Virtual Channels
	var bufA, bufB, bufC, bufD []float32
	if len(scp.displayBuffers) > 0 {
		bufA = scp.displayBuffers[0]
	}
	if len(scp.displayBuffers) > 1 {
		bufB = scp.displayBuffers[1]
	}
	if len(scp.displayBuffers) > 2 {
		bufC = scp.displayBuffers[2]
	}
	if len(scp.displayBuffers) > 3 {
		bufD = scp.displayBuffers[3]
	}

	size := 0
	if len(bufA) > size {
		size = len(bufA)
	}
	if len(bufB) > size {
		size = len(bufB)
	}

	for i, vch := range scp.Settings.VirtualChannels {
		if !vch.Enabled || i >= len(scp.virtualChannelEngines) || scp.virtualChannelEngines[i] == nil {
			continue
		}
		idx := int(scp.channelCount) + i
		if idx < len(scp.displayBuffers) {
			dest := scp.displayBuffers[idx]
			if len(dest) < size {
				dest = make([]float32, size)
				scp.displayBuffers[idx] = dest
			}
			scp.virtualChannelEngines[i].EvaluateBuffer(dest, bufA, bufB, bufC, bufD, size)

			if i == scp.vchMeasureIndex && scp.vchMinV != nil {
				avg := &scp.Measure.vchAverage
				avg.count++
				var min float32 = 1e9
				var max float32 = -1e9

				for j := 0; j < size; j++ {
					v := dest[j]
					if v > max {
						max = v
					}
					if v < min {
						min = v
					}
				}
				avg.max += max
				avg.min += min

				numberOfMeasurements := scp.numOfMeasurements()
				if avg.count >= numberOfMeasurements {
					nf := float32(numberOfMeasurements)
					avg.min = avg.min / nf
					avg.max = avg.max / nf

					min = avg.min
					max = avg.max

					avg.max = 0
					avg.min = 0
					avg.count = 0
					mean := (min + max) / 2
					var f, period float64
					if scp.triggerSettingMsg.Mode == control.ETS {
						f, period = measureFrqEts(dest, scp.etsBuffer, mean, mean+0.8*(max-mean), mean-0.8*(mean-min))
					} else {
						f, period = measureFrq(dest, mean, mean+0.8*(max-mean), mean-0.8*(mean-min), samplingTimeInterval)
					}

					dispUpdates = append(dispUpdates, computeDispUpdate(
						scp.vchMinV, scp.vchMaxV,
						scp.vchFrq, scp.vchPeriod,
						min, max, f, period,
					))
				}
			}
		}
	}

	if len(dispUpdates) > 0 {
		fyne.Do(func() {
			for _, u := range dispUpdates {
				if u.minV != nil {
					u.minV.SilentSetFloatValue(u.minVal, 3)
					u.minV.Refresh()
				}
				if u.maxV != nil {
					u.maxV.SilentSetFloatValue(u.maxVal, 3)
					u.maxV.Refresh()
				}
				if !u.hasFrq {
					if u.frq != nil {
						u.frq.SilentSetFloatValue(0, 0)
						u.frq.Refresh()
					}
					if u.period != nil {
						u.period.SilentSetFloatValue(0, 0)
						u.period.Refresh()
					}
				} else {
					if u.frq != nil {
						u.frq.SilentSetFloatValue(u.frqVal, u.frqDpos)
						u.frq.SetUnit(u.frqUnit)
						u.frq.Refresh()
					}
					if u.period != nil {
						u.period.SilentSetFloatValue(u.periodVal, u.periodDpos)
						u.period.SetUnit(u.periodUnit)
						u.period.Refresh()
					}
				}
			}
		})
	}

	if scp.controlTab != nil && isFreqSweepFunction(scp.getActiveFunctionIndex()) {
		scp.processFfData()
		if scp.getActiveFunctionIndex() == nyquistTabIndex {
			if scp.nyquistRaster != nil {
				fyne.Do(scp.nyquistRaster.Refresh)
			}
		} else if scp.ffRaster != nil {
			fyne.Do(scp.ffRaster.Refresh)
		}
	}

	scp.UpdateCorrelation()
}
