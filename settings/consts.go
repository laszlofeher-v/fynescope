package settings

const (
	UnitHz  = "Hz"
	UnitKHz = "kHz"
	UnitMHz = "MHz"

	UnitVoltage     = "Voltage"
	UnitDB          = "dB"
	UnitDBFS        = "dBFS"
	UnitDBV         = "dBV"
	UnitDBU         = "dBu"
	UnitDBM         = "dBm"
	UnitArbitraryDB = "Arbitrary dB"

	WindowBartlettHann    = "BartlettHann"
	WindowBlackman        = "Blackman"
	WindowBlackmanHarris  = "BlackmanHarris"
	WindowBlackmanNuttall = "BlackmanNuttall"
	WindowFlatTop         = "FlatTop"
	WindowHamming         = "Hamming"
	WindowHann            = "Hann"
	WindowLanczos         = "Lanczos"
	WindowNuttall         = "Nuttall"
	WindowTriangular      = "Triangular"
	WindowRectangular     = "Rectangular"
)

// Trigger type name constants (stored as strings in settings YAML).
const (
	TriggerTypeSimple           = "Simple"
	TriggerTypeAdvanced         = "Advanced"
	TriggerTypeWindow           = "Window"
	TriggerTypeInterval         = "Interval"
	TriggerTypePulseWidth       = "Pulse Width"
	TriggerTypeWindowPulseWidth = "Window PW"
	TriggerTypeComplex          = "Complex"
	TriggerTypeDropout          = "Dropout"
	TriggerTypeWindowDropout    = "Window Dropout"
	TriggerTypeRunt             = "Runt"
	TriggerTypeRiseFall         = "Rise/Fall"
)

// Trigger mode name constants (stored as strings in settings YAML).
const (
	TriggerModeAuto   = "Auto"
	TriggerModeETS    = "ETS"
	TriggerModeRepeat = "Repeat"
	TriggerModeSingle = "Single"
)

// Screen-size preset strings.
const (
	ScreenSize1920x1080 = "1920x1080"
	ScreenSize1366x768  = "1366x768"
	ScreenSize1280x720  = "1280x720"
	ScreenSize1024x768  = "1024x768"
)

// RlcFilterTypeDisabled is the sentinel value for a disabled RLC filter.
const RlcFilterTypeDisabled = "Disabled"

// Nyquist plot quantity mode constants.
const (
	NyquistModeRatio   = "H (V/Vref)"
	NyquistModeVoltage = "V (mV/V)"
)
