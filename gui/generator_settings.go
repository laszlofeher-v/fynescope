package gui

import (
	"fynescope/control"
	"fynescope/control/scpi"
	"fynescope/genericps"
	"strings"
)

// enqueueDemoGen sends demo generator updates strictly in FIFO order via a single worker
// goroutine so concurrent tab transitions or sweep restarts cannot invert On/Off or frequency state.
func (scp *ScpDesc) enqueueDemoGen(msgs ...*control.GeneratorDescMsg) {
	if scp.psControl == nil || len(msgs) == 0 {
		return
	}
	scp.demoGenQueueMu.Lock()
	scp.demoGenQueue = append(scp.demoGenQueue, msgs...)
	active := scp.demoGenQueueActive
	if !active {
		scp.demoGenQueueActive = true
	}
	scp.demoGenQueueMu.Unlock()
	if active {
		return
	}
	go func() {
		for {
			scp.demoGenQueueMu.Lock()
			if len(scp.demoGenQueue) == 0 {
				scp.demoGenQueueActive = false
				scp.demoGenQueueMu.Unlock()
				return
			}
			msg := scp.demoGenQueue[0]
			scp.demoGenQueue = scp.demoGenQueue[1:]
			scp.demoGenQueueMu.Unlock()
			scp.psControl.SetDemoGen(msg)
		}
	}()
}

// enqueueGenerator sends scope signal generator updates strictly in FIFO order.
func (scp *ScpDesc) enqueueGenerator(msgs ...*control.GeneratorDescMsg) {
	if scp.psControl == nil || len(msgs) == 0 {
		return
	}
	scp.genQueueMu.Lock()
	scp.genQueue = append(scp.genQueue, msgs...)
	active := scp.genQueueActive
	if !active {
		scp.genQueueActive = true
	}
	scp.genQueueMu.Unlock()
	if active {
		return
	}
	go func() {
		for {
			scp.genQueueMu.Lock()
			if len(scp.genQueue) == 0 {
				scp.genQueueActive = false
				scp.genQueueMu.Unlock()
				return
			}
			msg := scp.genQueue[0]
			scp.genQueue = scp.genQueue[1:]
			scp.genQueueMu.Unlock()
			scp.psControl.SetGenerator(msg)
		}
	}()
}

// restartActiveFfGenerator applies (or resets and re-applies for hardware/sim) the sweep
// generator configuration in strict order.
func (scp *ScpDesc) restartActiveFfGenerator() {
	if scp.psControl == nil {
		return
	}
	if scp.psControl.IsDemo() {
		scp.applyFfDemoGenSettings(scp.Settings.FfGen.On)
		return
	}
	scp.applyFfGenSettings(false)
	scp.applyFfGenSettings(scp.Settings.FfGen.On)
}

func (scp *ScpDesc) resolveDemoFfActiveGens(on bool) []bool {
	activeGens := make([]bool, scp.channelCount)
	var missingGenChannels []string

	if on {
		for i := 0; i < int(scp.channelCount); i++ {
			if scp.Settings.Channels[i].Enabled {
				genSrc := int(scp.Settings.Channels[i].RlcFilter.GeneratorSource)
				if genSrc >= 0 && genSrc < int(scp.channelCount) {
					if scp.Settings.DemoGenPanel[genSrc].On {
						activeGens[genSrc] = true
					} else {
						missingGenChannels = append(missingGenChannels, channelNames[i])
					}
				}
			}
		}
	}

	if len(missingGenChannels) > 0 {
		if scp.psControl != nil {
			scp.psControl.ShowDisplayStatus("Error: Channel "+strings.Join(missingGenChannels, ", ")+" has no active generator input", control.Warning)
		}
	} else if !on {
		if scp.controlTab != nil && isFreqSweepFunction(scp.getActiveFunctionIndex()) &&
			!(scp.ExtGenEnabled && scp.Settings.Ff.UseExternalGen && scp.extGen.Connected()) &&
			scp.psControl != nil {
			scp.psControl.ShowDisplayStatus(ErrDemoFfGenOff, control.Warning)
		}
	} else if scp.status != nil && (scp.status.Code() == StatusChannelNoActiveGen || scp.status.Code() == StatusDemoFfGenOff) {
		scp.psControl.ShowDisplayStatus("", control.Info)
	}
	return activeGens
}

func (scp *ScpDesc) configureExtGenForSweep(on bool) {
	if on {
		scp.extGen.SetAmplitude(scpi.Ch1, float64(scp.Settings.FfGen.Amplitude)/1000000.0)
		scp.extGen.SetOffset(scpi.Ch1, float64(scp.Settings.FfGen.OffsetVoltage)/1000000.0)
		scp.extGen.SetWaveform(scpi.Ch1, "SINusoid")
		scp.extGen.SetOutput(scpi.Ch1, true)
	} else {
		scp.extGen.SetOutput(scpi.Ch1, false)
	}
}

func (scp *ScpDesc) setGeneratorFreq(f float64) {
	if scp.psControl == nil {
		return
	}

	if scp.ExtGenEnabled && scp.Settings.Ff.UseExternalGen && scp.extGen.Connected() {
		scp.setExtGenFrequency(f)
		return
	}

	if isFreqSweepFunction(scp.getActiveFunctionIndex()) {
		if scp.psControl != nil && scp.psControl.IsDemo() {
			// Simulator mode: only sinus wave, for generators mapped via RLC
			activeGens := scp.resolveDemoFfActiveGens(scp.Settings.FfGen.On)
			msgs := make([]*control.GeneratorDescMsg, 0, int(scp.channelCount))
			for i := 0; i < int(scp.channelCount); i++ {
				if activeGens[i] {
					msgs = append(msgs, &control.GeneratorDescMsg{
						GeneratorDesc: control.GeneratorDesc{
							StartFrequency: f,
							StopFrequency:  f,
							Increment:      0,
							DwellTime:      1,
							SweepType:      genericps.SweepDown,
							WaveType:       genericps.Sine,
							OffsetVoltage:  scp.Settings.FfGen.OffsetVoltage,
							PkToPK:         scp.Settings.FfGen.Amplitude * 2,
							Channel:        genericps.ChannelId(i),
							On:             true,
							Phase:          0,
						},
					})
				} else {
					msgs = append(msgs, &control.GeneratorDescMsg{
						GeneratorDesc: control.GeneratorDesc{
							Channel: genericps.ChannelId(i),
							On:      false,
						},
					})
				}
			}
			scp.enqueueDemoGen(msgs...)
			return
		}

		msg := &control.GeneratorDescMsg{
			GeneratorDesc: control.GeneratorDesc{
				StartFrequency: f,
				StopFrequency:  f,
				Increment:      0,
				DwellTime:      1,
				SweepType:      genericps.SweepDown, // No sweep
				WaveType:       genericps.Sine,      // Force Sine wave for Bode plots
				OffsetVoltage:  scp.Settings.FfGen.OffsetVoltage,
				PkToPK:         scp.Settings.FfGen.Amplitude * 2,
				On:             scp.Settings.FfGen.On,
			},
		}
		scp.psControl.SetGenerator(msg)
		return
	}

	if scp.psControl != nil && scp.psControl.IsDemo() {
		// Simulator mode: update all enabled simulator channels
		msgs := make([]*control.GeneratorDescMsg, 0, int(scp.channelCount))
		for i := 0; i < int(scp.channelCount); i++ {
			msgs = append(msgs, &control.GeneratorDescMsg{
				GeneratorDesc: control.GeneratorDesc{
					StartFrequency:    f,
					StopFrequency:     f,
					Increment:         0,
					DwellTime:         1,
					SweepType:         genericps.SweepDown,
					WaveType:          scp.Settings.DemoGenPanel[i].WaveType,
					OffsetVoltage:     scp.Settings.DemoGenPanel[i].OffsetVoltage,
					PkToPK:            scp.Settings.DemoGenPanel[i].Amplitude * 2,
					ArbitraryWaveform: scp.Settings.DemoGenPanel[i].ArbitraryWaveform,
					Channel:           genericps.ChannelId(i),
					On:                true,
				},
			})
		}
		scp.enqueueDemoGen(msgs...)
		return
	}

	msg := &control.GeneratorDescMsg{
		GeneratorDesc: control.GeneratorDesc{
			StartFrequency:    f,
			StopFrequency:     f,
			Increment:         0,
			DwellTime:         1,
			SweepType:         genericps.SweepDown, // No sweep
			WaveType:          scp.Settings.GenPanel.WaveType,
			OffsetVoltage:     scp.Settings.GenPanel.OffsetVoltage,
			PkToPK:            scp.Settings.GenPanel.Amplitude * 2,
			ArbitraryWaveform: scp.Settings.GenPanel.ArbitraryWaveform,
		},
	}
	scp.psControl.SetGenerator(msg)
}

func (scp *ScpDesc) applyFfGenSettings(on bool) {
	if scp.ExtGenEnabled && scp.Settings.Ff.UseExternalGen && scp.extGen.Connected() {
		go func() {
			scp.configureExtGenForSweep(on)
			// Ensure internal generator is turned off
			msg := &control.GeneratorDescMsg{}
			msg.Operation = genericps.EsOff
			scp.enqueueGenerator(msg)
		}()
		return
	}

	msg := &control.GeneratorDescMsg{}
	if on {
		msg.StartFrequency = scp.Settings.Ff.MinFreq
		msg.StopFrequency = scp.Settings.Ff.MaxFreq
		msg.Increment = 0 // App controls frequency stepping; no hardware sweep
		msg.DwellTime = scp.Settings.Ff.DeltaT
		msg.SweepType = genericps.SweepUp
		msg.WaveType = genericps.Sine
		msg.OffsetVoltage = scp.Settings.FfGen.OffsetVoltage
		msg.PkToPK = scp.Settings.FfGen.Amplitude * 2
	} else {
		msg.DwellTime = 0
		msg.OffsetVoltage = 0
		msg.PkToPK = 0
		msg.WaveType = genericps.DcVoltage
		msg.StopFrequency = scp.Settings.FfGen.StopFrequency
		msg.SweepType = genericps.SweepUp
	}
	msg.Operation = genericps.EsOff
	msg.Shots = 0
	msg.Sweeps = 0
	msg.TriggerType = genericps.SigGenRising
	msg.TriggerSource = genericps.SigGenNone
	msg.ExtInThreshold = 0
	scp.enqueueGenerator(msg)
}

func (scp *ScpDesc) applyFfDemoGenSettings(on bool) {
	if scp.ExtGenEnabled && scp.Settings.Ff.UseExternalGen && scp.extGen.Connected() {
		go func() {
			scp.configureExtGenForSweep(on)
			// Ensure internal simulator generators are turned off
			msgs := make([]*control.GeneratorDescMsg, 0, int(scp.channelCount))
			for i := 0; i < int(scp.channelCount); i++ {
				msg := &control.GeneratorDescMsg{}
				msg.Channel = genericps.ChannelId(i)
				msg.Operation = genericps.EsOff
				msgs = append(msgs, msg)
			}
			scp.enqueueDemoGen(msgs...)
		}()
		return
	}

	if scp.psControl != nil {
		activeGens := scp.resolveDemoFfActiveGens(on)
		msgs := make([]*control.GeneratorDescMsg, 0, int(scp.channelCount))
		for i := 0; i < int(scp.channelCount); i++ {
			msg := &control.GeneratorDescMsg{}
			msg.Channel = genericps.ChannelId(i)
			if activeGens[i] {
				msg.On = true
				msg.StartFrequency = scp.Settings.Ff.MinFreq
				msg.StopFrequency = scp.Settings.Ff.MaxFreq
				msg.Increment = 0 // App controls frequency stepping; no hardware sweep
				msg.DwellTime = scp.Settings.Ff.DeltaT
				msg.SweepType = genericps.SweepUp
				msg.WaveType = genericps.Sine
				msg.OffsetVoltage = scp.Settings.FfGen.OffsetVoltage
				msg.PkToPK = scp.Settings.FfGen.Amplitude * 2
				msg.Phase = 0
			} else {
				msg.On = false
				msg.DwellTime = 0
				msg.OffsetVoltage = 0
				msg.PkToPK = 0
				msg.WaveType = genericps.DcVoltage
				msg.StopFrequency = scp.Settings.FfGen.StopFrequency
				msg.SweepType = genericps.SweepDown
			}
			msg.Operation = genericps.EsOff
			msg.Shots = 0
			msg.Sweeps = 0
			msg.TriggerType = genericps.SigGenRising
			msg.TriggerSource = genericps.SigGenNone
			msg.ExtInThreshold = 0
			msgs = append(msgs, msg)
		}
		scp.enqueueDemoGen(msgs...)
	}
}
