package settings

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"fynescope/genericps"
	"image/color"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const warningString = "# If you edit this file the checksum will fail.\n# As a result, the system will discard your edits,\n# and revert to safe default settings.\n"

type ChannelColorIndexType int

const (
	DarkChannel ChannelColorIndexType = iota
	LightChannel
)

type FvMode int

const (
	FvDisabled FvMode = iota
	FvArgument        // X
	FvValue           // Y
)

type (
	InterpolationType int
	WindowSettings    struct {
		Width            float32 `yaml:"width"`
		Height           float32 `yaml:"height"`
		Function         int     `yaml:"function"`
		LastDispFunction int     `yaml:"lastdispfunction"`
		Fullscreen       bool    `yaml:"fullscreen"`
		LeftControl      bool    `yaml:"leftsignalscreen"`
		FilterActiveTab  int     `yaml:"filteractivetab"`
		DemoGenActiveTab int     `yaml:"demogenactivetab"`
		HelpEnabled      *bool   `yaml:"helpenabled,omitempty"`
	}
	ChTriggerSettings struct {
		Type              string                       `yaml:"type"` // "Simple", "Advanced", "Window", "Complex", "Interval", "Pulse Width"
		Condition         genericps.TriggerRespBase    `yaml:"condition"`
		TriggerDirection  genericps.ThresholdDirection `yaml:"triggerdirection"`
		ThresholdMode     genericps.ThresholdModeId    `yaml:"thresholdmode"`
		Mv                int32                        `yaml:"mv"`
		Hysteresis        int32                        `yaml:"hysteresis"`
		DropoutHysteresis int32                        `yaml:"dropouthysteresis"`
		LowerMv           int32                        `yaml:"lowermv"`
		LowerHysteresis   int32                        `yaml:"lowerhysteresis"`
		IntervalType      genericps.PulseWidthType     `yaml:"intervaltype"`
		IntervalTimeLower float64                      `yaml:"intervaltimelower"`
		IntervalTimeUpper float64                      `yaml:"intervaltimeupper"`
	}

	VirtualChSettings struct {
		Name              string              `yaml:"name"`
		Expression        string              `yaml:"expression"`
		Inverted          bool                `yaml:"inverted"`
		DisplayVOffset    int                 `yaml:"displayvoffset"`
		FfDisplayVOffset  int                 `yaml:"ffdisplayvoffset"`
		DftDisplayVOffset int                 `yaml:"dftdisplayvoffset"`
		Col               [2]color.NRGBA      `yaml:"color"`
		VRange            genericps.RangeEnum `yaml:"range"`
		Enabled           bool                `yaml:"enabled"`
	}

	ChSettings struct {
		ID                genericps.ChannelId   `yaml:"id"`
		Inverted          bool                  `yaml:"inverted"`
		X10               bool                  `yaml:"x10"`
		DisplayVOffset    int                   `yaml:"displayvoffset"`
		DftDisplayVOffset int                   `yaml:"dftdisplayvoffset"`
		Col               [2]color.NRGBA        `yaml:"color"`
		VRange            genericps.RangeEnum   `yaml:"range"`
		CoupleType        genericps.Coupling    `yaml:"couple"`
		Enabled           bool                  `yaml:"enabled"`
		Offset            float32               `yaml:"offset"`
		FvMode            FvMode                `yaml:"fvmode"`
		TriggerSource     bool                  `yaml:"triggersource"`
		Persistence       bool                  `yaml:"persistence"`
		DftPersistence    bool                  `yaml:"dftpersistence"`
		Trigger           ChTriggerSettings     `yaml:"triggersettings"`
		FfPhaseEnabled    bool                  `yaml:"ffphaseenabled"`
		FfDisplayVOffset  int                   `yaml:"ffdisplayvoffset"`
		RlcFilter         RlcFilterSettings     `yaml:"rlcfilter"`
		DigitalFilter     DigitalFilterSettings `yaml:"digitalfilter"`
	}
	DigitalFilterSettings struct {
		ZeroPhaseEnabled bool    `yaml:"zerophaseenabled"`
		LowpassEnabled   bool    `yaml:"lowpassenabled"`
		LowpassFc        float64 `yaml:"lowpassfc"`
		HighpassEnabled  bool    `yaml:"highpassenabled"`
		HighpassFc       float64 `yaml:"highpassfc"`
		BandpassEnabled  bool    `yaml:"bandpassenabled"`
		BandpassFc1      float64 `yaml:"bandpassfc1"`
		BandpassFc2      float64 `yaml:"bandpassfc2"`
		BandstopEnabled  bool    `yaml:"bandstopenabled"`
		BandstopFc1      float64 `yaml:"bandstopfc1"`
		BandstopFc2      float64 `yaml:"bandstopfc2"`
	}
	RlcFilterSettings struct {
		GeneratorSource genericps.ChannelId `yaml:"generatorsource"`
		Enabled         bool                `yaml:"enabled"`
		Type            string              `yaml:"type"` // "Lowpass RC", etc.
		R               float64             `yaml:"r"`
		RUnit           string              `yaml:"runit"`
		L               float64             `yaml:"l"`
		LUnit           string              `yaml:"lunit"`
		C               float64             `yaml:"c"`
		CUnit           string              `yaml:"cunit"`
		Q               float64             `yaml:"q"`
	}
	TimeSettings struct {
		TimeDiv           string            `yaml:"timediv"`
		Unit              string            `yaml:"unit"`
		Interpolation     InterpolationType `yaml:"interpolation"`
		TriggerTimeOffset float64           `yaml:"triggertimeoffset"` // trigger distance in sec
		SampleRate        string            `yaml:"samplerate"`
		SampleRateUnit    string            `yaml:"samplerateunits"`
		ResolutionMode    string            `yaml:"resolutionmode"`
		EtsInterleave     int16             `yaml:"etsinterleave"`
		EtsCycles         int16             `yaml:"etscycles"`
	}
	TriggerSettings struct {
		Mode            string `yaml:"triggermode"`
		Type            string `yaml:"triggertype"`
		CalculationMode int    `yaml:"calculationmode"`
		ComplexEnabled  bool   `yaml:"complexenabled"`
	}
	GeneratorSettings struct {
		On                   bool                      `yaml:"on"`
		Digital              bool                      `yaml:"digital"`
		Frequency            float64                   `yaml:"frequency"`
		StartFrequency       float64                   `yaml:"startfrequency"`
		StopFrequency        float64                   `yaml:"stopfrequency"`
		Increment            float64                   `yaml:"increment"`
		Sweep                genericps.SweepTypeEnum   `yaml:"sweep"`
		Dwelltime            float64                   `yaml:"dwelltime"`
		OffsetVoltage        int32                     `yaml:"offsetvoltage"`
		Amplitude            uint32                    `yaml:"amplitude"`
		WaveType             genericps.WaveTypeEnum    `yaml:"wavetype"`
		Operation            genericps.ExtraOperations `yaml:"operation"`
		RaiseFallTimePercent float64                   `yaml:"raisefalltimepercent"`
		TriggerTimeOffset    float64                   `yaml:"triggertimeoffset"`
		NoiseAmplitude       float64                   `yaml:"noise_amplitude"`
		PhaseNoiseDegree     float64                   `yaml:"phase_noise_degree"`
		Phase                float64                   `yaml:"phase"`
		ImpedanceMode        string                    `yaml:"impedance_mode"`    // "ohms", "INFinity", "MINimum", "MAXimum"
		ImpedanceOhms        int                       `yaml:"impedance_ohms"`    // 1–10000, used when ImpedanceMode == "ohms"
		SpiDataValue         uint32                    `yaml:"spi_data_value"`    // used for SpiData generator
		I2cAddressValue      uint32                    `yaml:"i2c_address_value"` // used for I2cData generator
		ArbitraryWaveform    []int16                   `yaml:"-"`
	}
	DigitalDemoGenSettings struct {
		Port0Enabled bool                              `yaml:"port0_enabled"`
		Port1Enabled bool                              `yaml:"port1_enabled"`
		Frequency    float64                           `yaml:"frequency"`
		Direction    genericps.DigitalDemoGenDirection `yaml:"direction"`
		Encoding     genericps.DigitalDemoGenEncoding  `yaml:"encoding"`
		Mode         genericps.DigitalDemoGenMode      `yaml:"mode"`
		BitDelay     float64                           `yaml:"bitdelay"`
	}
	DigitalPortSettings struct {
		Enabled   bool  `yaml:"enabled"`
		Threshold int16 `yaml:"threshold"`
	}
	DigitalTriggerSettings struct {
		Enabled       bool                           `yaml:"enabled"`
		Logic         string                         `yaml:"logic"` // Legacy field for backwards compatibility
		Operand       genericps.TriggerOperand       `yaml:"operand"`
		ChannelsLogic string                         `yaml:"channels_logic"` // "AND" or "OR" across digital channels
		AnalogLogic   string                         `yaml:"analog_logic"`   // "OR" or "AND" for combining with analog
		Directions    [16]genericps.DigitalDirection `yaml:"directions"`
	}
	DigitalSettings struct {
		Ports           [2]DigitalPortSettings `yaml:"ports"`
		ChannelColors   [16]color.NRGBA        `yaml:"channelcolors"`
		ChannelsEnabled [16]bool               `yaml:"channelsenabled"`
		ChannelLabels   [16]string             `yaml:"channellabels"`
		ChannelNegated  [16]bool               `yaml:"channelnegated"`
		ChannelInverted [16]bool               `yaml:"channelinverted"`
		LabelNegated    [16]bool               `yaml:"labelnegated,omitempty"`
		Trigger         DigitalTriggerSettings `yaml:"trigger"`
		HexView         bool                   `yaml:"hexview"`
		D0AtBottom      bool                   `yaml:"d0atbottom"`
	}
	DftSettings struct {
		MaxFreq         float64 `yaml:"maxfreq"`
		MinFreq         float64 `yaml:"minfreq"`
		Window          string  `yaml:"window"`
		DisplayUnit     string  `yaml:"displayunit"`
		Bins            int     `yaml:"bins"`
		SampleRate      string  `yaml:"samplerate"`
		SampleRateUnit  string  `yaml:"samplerateunits"`
		ArbitraryDbRefV float64 `yaml:"arbitrary_db_ref_v"`
		XAxisLog        bool    `yaml:"x_axis_log"`
	}
	FfSettings struct {
		ReferenceChannel  int     `yaml:"referencechannel"`
		MinFreq           float64 `yaml:"minfreq"`
		MaxFreq           float64 `yaml:"maxfreq"`
		DisplayMode       string  `yaml:"displaymode"`
		PtsScreen         float64 `yaml:"deltafreq"`
		TargetCycles      float64 `yaml:"targetcycles"`
		UseExternalGen    bool    `yaml:"useexternalgen"`
		ExternalGenPort   string  `yaml:"externalgenport"`
		ExternalGenUsbVid string  `yaml:"externalgenusbvid"`
		ExternalGenUsbPid string  `yaml:"externalgenusbpid"`
		DeltaT            float64 `yaml:"deltat"`
		Amplitude         uint32  `yaml:"amplitude"`
		ArbitraryDbRefV   float64 `yaml:"arbitrary_db_ref_v"`
		XAxisLog          bool    `yaml:"x_axis_log"`
	}
	NyquistSettings struct {
		UnitMode          string  `yaml:"unitmode"`
		ShowUnitCircle    bool    `yaml:"showunitcircle"`
		ShowNegFreqMirror bool    `yaml:"shownegfreqmirror"`
		ShowFreqMarkers   bool    `yaml:"showfreqmarkers"`
		ShowMargins       bool    `yaml:"showmargins"`
		AutoScale         bool    `yaml:"autoscale"`
		Zoom              float64 `yaml:"zoom"`
		PanRe             float64 `yaml:"panre"`
		PanIm             float64 `yaml:"panim"`
	}
	DecodeSettings struct {
		Enabled       bool   `yaml:"enabled"`
		Protocol      string `yaml:"protocol"` // "UART" or "SPI"
		Channel1      int    `yaml:"channel1"` // UART Rx or SPI CLK
		Channel2      int    `yaml:"channel2"` // SPI MOSI (Data)
		Channel3      int    `yaml:"channel3"` // SPI MISO (Data)
		Channel4      int    `yaml:"channel4"` // SPI CS
		CSActiveHigh  bool   `yaml:"csactivehigh"`
		BaudRate      int    `yaml:"baudrate"`
		DataBits      int    `yaml:"databits"`
		StopBits      string `yaml:"stopbits"`
		Parity        string `yaml:"parity"`
		BitOrder      string `yaml:"bitorder"`
		Invert        bool   `yaml:"invert"`
		Threshold     int16  `yaml:"threshold"`
		Hysteresis    int32  `yaml:"hysteresis"`
		ShowBitstarts bool   `yaml:"showbitstarts"`
	}
	MultiscopeSettings struct {
		Mode          string `yaml:"mode"`
		ServerPort    int    `yaml:"serverport"`
		ClientPort    int    `yaml:"clientport"`
		ClientIP      string `yaml:"clientip"`
		CommonTrigger string `yaml:"commontrigger"`
	}
	PsSettings struct {
		Theme               ThemeType              `yaml:"theme"`
		ChannelColorIndex   ChannelColorIndexType  `yaml:"channelcolorindex"`
		Window              WindowSettings         `yaml:"window"`
		ScreenSize          string                 `yaml:"screensize,omitempty"`
		Channels            []ChSettings           `yaml:"channels"`
		Trigger             TriggerSettings        `yaml:"trigger"`
		Time                TimeSettings           `yaml:"time"`
		GenPanel            GeneratorSettings      `yaml:"genpanel"`
		DemoGenPanel        []GeneratorSettings    `yaml:"demogenpanel"`
		DigitalDemoGenPanel DigitalDemoGenSettings `yaml:"digitaldemogenpanel"`
		FfGen               GeneratorSettings      `yaml:"ffgen"`  // Demo and real hw has the same functionality
		ExtGen              [2]GeneratorSettings   `yaml:"extgen"` // External generator explicit settings
		Dft                 DftSettings            `yaml:"dft"`
		Ff                  FfSettings             `yaml:"ff"`
		Nyquist             NyquistSettings        `yaml:"nyquist"`
		VirtualChannels     []VirtualChSettings    `yaml:"virtualchannels"`
		Decode              DecodeSettings         `yaml:"decode"`
		Digital             DigitalSettings        `yaml:"digital"`
		Multiscope          MultiscopeSettings     `yaml:"multiscope"`
		StreamEnabled       *bool                  `yaml:"streamenabled,omitempty"`
	}
)

const (
	// Dot no post processing
	Dot InterpolationType = iota
	// Raw horizontal and vertical lines
	Raw
	// Linear straight lines between sample points
	Linear
	// Sinc Sin(x)/x interpolation, needs more samples
	Sinc
)

type ThemeType int

const (
	DarkTheme ThemeType = iota
	LightTheme
)

const (
	defaultRange                = genericps.RangeEnum(8) // 5V
	defaultCouple               = genericps.Coupling(1)  // DC
	defaultTimeUnit             = "ms/div"
	defaultTime                 = "1"
	defaultInterpolation        = Raw
	defaultFrequency            = float64(1000)
	defaultAmplitude            = uint32(1000000)
	defaultRaiseFallTimePercent = float64(1.0)
	defaultTheme                = DarkTheme
	defaultSamplerate           = "1"
	defaultSampleRateUnit       = "ks/s"
)

// DefaultNyquistSettings returns the default display configuration for the Nyquist plot tab.
func DefaultNyquistSettings() NyquistSettings {
	return NyquistSettings{
		UnitMode:          NyquistModeRatio,
		ShowUnitCircle:    false,
		ShowNegFreqMirror: false,
		ShowFreqMarkers:   false,
		ShowMargins:       false,
		AutoScale:         true,
		Zoom:              1.0,
		PanRe:             0,
		PanIm:             0,
	}
}

func NewDefaultSettings() *PsSettings {
	streamDefault := true
	defaultHelpEnabled := true
	return &PsSettings{
		Window: WindowSettings{Width: 1366, Height: 768, LeftControl: false,
			Function: 0, HelpEnabled: &defaultHelpEnabled},
		ScreenSize: ScreenSize1920x1080,
		Multiscope: MultiscopeSettings{Mode: "Server", ServerPort: 50000, ClientPort: 50000, ClientIP: "", CommonTrigger: "Ch A"},
		Time: TimeSettings{Unit: defaultTimeUnit, TriggerTimeOffset: 0, TimeDiv: defaultTime,
			Interpolation: Raw, SampleRate: defaultSamplerate, SampleRateUnit: defaultSampleRateUnit,
			ResolutionMode: "Normal"},
		Trigger: TriggerSettings{Mode: TriggerModeAuto, Type: TriggerTypeSimple, CalculationMode: 0, ComplexEnabled: false},
		Channels: []ChSettings{
			{ID: genericps.ChA, Col: [2]color.NRGBA{{100, 200, 255, 255},
				{1, 5, 191, 255}}, VRange: defaultRange,
				CoupleType: defaultCouple, Enabled: true, TriggerSource: true,
				Trigger:       ChTriggerSettings{TriggerDirection: genericps.TriggerRising, Mv: 0},
				RlcFilter:     RlcFilterSettings{GeneratorSource: genericps.ChA, Enabled: false, Type: RlcFilterTypeDisabled, R: 1, RUnit: "kΩ", L: 1, LUnit: "mH", C: 1, CUnit: "µF", Q: 2.5},
				DigitalFilter: DigitalFilterSettings{LowpassFc: 10000.0, HighpassFc: 100.0, BandpassFc1: 500.0, BandpassFc2: 5000.0, BandstopFc1: 900.0, BandstopFc2: 1100.0}},
			{ID: genericps.ChB, Col: [2]color.NRGBA{{255, 0, 0, 255},
				{255, 0, 0, 255}}, VRange: defaultRange,
				CoupleType: defaultCouple, Enabled: false, TriggerSource: false,
				Trigger:       ChTriggerSettings{TriggerDirection: genericps.TriggerRising, Mv: 0},
				RlcFilter:     RlcFilterSettings{GeneratorSource: genericps.ChB, Enabled: false, Type: RlcFilterTypeDisabled, R: 1, RUnit: "kΩ", L: 1, LUnit: "mH", C: 1, CUnit: "µF", Q: 2.5},
				DigitalFilter: DigitalFilterSettings{LowpassFc: 10000.0, HighpassFc: 100.0, BandpassFc1: 500.0, BandpassFc2: 5000.0, BandstopFc1: 900.0, BandstopFc2: 1100.0}},
			{ID: genericps.ChC, Col: [2]color.NRGBA{{0, 255, 0, 255},
				{0, 135, 0, 255}}, VRange: defaultRange,
				CoupleType: defaultCouple, Enabled: false, TriggerSource: false,
				Trigger:       ChTriggerSettings{TriggerDirection: genericps.TriggerRising, Mv: 0},
				RlcFilter:     RlcFilterSettings{GeneratorSource: genericps.ChC, Enabled: false, Type: RlcFilterTypeDisabled, R: 1, RUnit: "kΩ", L: 1, LUnit: "mH", C: 1, CUnit: "µF", Q: 2.5},
				DigitalFilter: DigitalFilterSettings{LowpassFc: 10000.0, HighpassFc: 100.0, BandpassFc1: 500.0, BandpassFc2: 5000.0, BandstopFc1: 900.0, BandstopFc2: 1100.0}},
			{ID: genericps.ChD, Col: [2]color.NRGBA{{255, 255, 0, 255},
				{100, 100, 0, 255}}, VRange: defaultRange,
				CoupleType: defaultCouple, Enabled: false, TriggerSource: false,
				Trigger:       ChTriggerSettings{TriggerDirection: genericps.TriggerRising, Mv: 0},
				RlcFilter:     RlcFilterSettings{GeneratorSource: genericps.ChD, Enabled: false, Type: RlcFilterTypeDisabled, R: 1, RUnit: "kΩ", L: 1, LUnit: "mH", C: 1, CUnit: "µF", Q: 2.5},
				DigitalFilter: DigitalFilterSettings{LowpassFc: 10000.0, HighpassFc: 100.0, BandpassFc1: 500.0, BandpassFc2: 5000.0, BandstopFc1: 900.0, BandstopFc2: 1100.0}},
		},
		GenPanel: GeneratorSettings{Frequency: defaultFrequency, StartFrequency: defaultFrequency,
			StopFrequency: defaultFrequency, Sweep: genericps.NoSweep, Digital: true,
			Amplitude: defaultAmplitude, RaiseFallTimePercent: defaultRaiseFallTimePercent,
			TriggerTimeOffset: 0, NoiseAmplitude: 0, PhaseNoiseDegree: 0, Phase: 0},
		FfGen: GeneratorSettings{Frequency: defaultFrequency, StartFrequency: defaultFrequency,
			StopFrequency: defaultFrequency, Sweep: genericps.SweepUp, Digital: true,
			Amplitude: defaultAmplitude, RaiseFallTimePercent: defaultRaiseFallTimePercent,
			TriggerTimeOffset: 0, NoiseAmplitude: 0, PhaseNoiseDegree: 0, Phase: 0, WaveType: genericps.Sine, On: true},
		ExtGen: [2]GeneratorSettings{
			{Frequency: defaultFrequency, StartFrequency: defaultFrequency, StopFrequency: defaultFrequency, Amplitude: defaultAmplitude, WaveType: genericps.Sine, On: false},
			{Frequency: defaultFrequency, StartFrequency: defaultFrequency, StopFrequency: defaultFrequency, Amplitude: defaultAmplitude, WaveType: genericps.Sine, On: false},
		},
		DemoGenPanel: []GeneratorSettings{
			{Frequency: defaultFrequency, StartFrequency: defaultFrequency,
				StopFrequency: defaultFrequency, Sweep: genericps.NoSweep, Digital: true,
				Amplitude: defaultAmplitude, RaiseFallTimePercent: defaultRaiseFallTimePercent,
				TriggerTimeOffset: 0, NoiseAmplitude: 0, PhaseNoiseDegree: 0, Phase: 0},
			{Frequency: defaultFrequency, StartFrequency: defaultFrequency,
				StopFrequency: defaultFrequency, Sweep: genericps.NoSweep, Digital: true,
				Amplitude: defaultAmplitude, RaiseFallTimePercent: defaultRaiseFallTimePercent,
				TriggerTimeOffset: 0, NoiseAmplitude: 0, PhaseNoiseDegree: 0, Phase: 0},
			{Frequency: defaultFrequency, StartFrequency: defaultFrequency,
				StopFrequency: defaultFrequency, Sweep: genericps.NoSweep, Digital: true,
				Amplitude: defaultAmplitude, RaiseFallTimePercent: defaultRaiseFallTimePercent,
				TriggerTimeOffset: 0, NoiseAmplitude: 0, PhaseNoiseDegree: 0, Phase: 0},
			{Frequency: defaultFrequency, StartFrequency: defaultFrequency,
				StopFrequency: defaultFrequency, Sweep: genericps.NoSweep, Digital: true,
				Amplitude: defaultAmplitude, RaiseFallTimePercent: defaultRaiseFallTimePercent,
				TriggerTimeOffset: 0, NoiseAmplitude: 0, PhaseNoiseDegree: 0, Phase: 0},
		},
		Decode: DecodeSettings{
			Enabled:      false,
			Protocol:     "UART",
			Channel1:     int(genericps.ChA),
			Channel2:     int(genericps.ChB),
			Channel3:     -1,
			Channel4:     -1,
			CSActiveHigh: false,
			BaudRate:     115200,
			DataBits:     8,
			StopBits:     "1",
			Parity:       "None",
			BitOrder:     "LSB First",
			Invert:       false,
			Threshold:    0,
			Hysteresis:   100,
		},
		Dft:     DftSettings{MaxFreq: 1000000.0, MinFreq: 0, Window: WindowRectangular, DisplayUnit: UnitDBFS, Bins: 1024, SampleRate: "100", SampleRateUnit: "MS/s", ArbitraryDbRefV: 1.0, XAxisLog: false},
		Ff:      FfSettings{ReferenceChannel: 0, MinFreq: 1000, MaxFreq: 10000, DisplayMode: UnitDBFS, PtsScreen: 100, TargetCycles: 20.0, DeltaT: 0.1, Amplitude: defaultAmplitude, ArbitraryDbRefV: 1.0, XAxisLog: true},
		Nyquist: DefaultNyquistSettings(),
		Digital: DigitalSettings{
			Ports: [2]DigitalPortSettings{
				{Enabled: false, Threshold: 1500},
				{Enabled: false, Threshold: 1500},
			},
			ChannelColors: [16]color.NRGBA{
				// Port 0 channels 0-7
				{255, 220, 0, 255},  // ch0 – yellow
				{0, 200, 255, 255},  // ch1 – cyan
				{255, 80, 80, 255},  // ch2 – red
				{80, 255, 80, 255},  // ch3 – lime green
				{255, 140, 0, 255},  // ch4 – orange
				{180, 80, 255, 255}, // ch5 – violet
				{0, 255, 180, 255},  // ch6 – mint
				{255, 80, 200, 255}, // ch7 – pink
				// Port 1 channels 8-15
				{200, 255, 0, 255},   // ch8  – yellow-green
				{0, 140, 255, 255},   // ch9  – sky blue
				{255, 50, 50, 255},   // ch10 – bright red
				{50, 220, 50, 255},   // ch11 – green
				{255, 180, 50, 255},  // ch12 – amber
				{220, 50, 255, 255},  // ch13 – purple
				{0, 230, 230, 255},   // ch14 – teal
				{255, 130, 230, 255}, // ch15 – lavender pink
			},
			ChannelsEnabled: [16]bool{
				true, true, true, true, true, true, true, true,
				true, true, true, true, true, true, true, true,
			},
			ChannelLabels: [16]string{
				"", "", "", "", "", "", "", "",
				"", "", "", "", "", "", "", "",
			},
			Trigger: DigitalTriggerSettings{
				Enabled:       false,
				Logic:         "OR",
				Operand:       genericps.OperandOr,
				ChannelsLogic: "AND",
				AnalogLogic:   "OR",
			},
			HexView: false,
		},
		DigitalDemoGenPanel: DigitalDemoGenSettings{
			Frequency: defaultFrequency,
			Direction: genericps.DigitalDemoGenDirectionUp,
			Encoding:  genericps.DigitalDemoGenEncodingBinary,
			Mode:      genericps.DigitalDemoGenModeSynchronous,
		},
		Theme:         DarkTheme,
		StreamEnabled: &streamDefault,
	}
}

func Load(fileName string) (*PsSettings, error) {
	f, err := os.ReadFile(fileName)
	if err != nil {
		return nil, fmt.Errorf("read settings file: %w", err)
	}
	if len(f) < 65 {
		return nil, fmt.Errorf("settings file too short")
	}
	savedSum := string(f[0:64])
	f = f[65:]
	h := sha256.New()
	if _, err := h.Write(f); err != nil {
		return nil, fmt.Errorf("calculate hash: %w", err)
	}
	sum := fmt.Sprintf("%x", h.Sum(nil))
	if sum != savedSum {
		return nil, fmt.Errorf("checksum mismatch: expected %s, got %s", savedSum, sum)
	}
	settings := &PsSettings{}
	if err := yaml.Unmarshal(f, settings); err != nil {
		return nil, fmt.Errorf("unmarshal settings: %w", err)
	}

	// Ensure DemoGenPanel has at least 4 elements (matching maximum possible channels)
	const minDemoGenElements = 4
	for len(settings.DemoGenPanel) < minDemoGenElements {
		settings.DemoGenPanel = append(settings.DemoGenPanel, GeneratorSettings{
			Frequency:            defaultFrequency,
			StartFrequency:       defaultFrequency,
			StopFrequency:        defaultFrequency,
			Sweep:                genericps.NoSweep,
			Digital:              true,
			Amplitude:            defaultAmplitude,
			RaiseFallTimePercent: defaultRaiseFallTimePercent,
			TriggerTimeOffset:    0,
			NoiseAmplitude:       0,
			PhaseNoiseDegree:     0,
			Phase:                270,
		})
	}

	// Ensure digital filter settings are initialized if missing
	for i := range settings.Channels {
		df := &settings.Channels[i].DigitalFilter
		if df.LowpassFc == 0 {
			df.LowpassFc = 10000.0
		}
		if df.HighpassFc == 0 {
			df.HighpassFc = 100.0
		}
		if df.BandpassFc1 == 0 {
			df.BandpassFc1 = 500.0
		}
		if df.BandpassFc2 == 0 {
			df.BandpassFc2 = 5000.0
		}
		if df.BandstopFc1 == 0 {
			df.BandstopFc1 = 900.0
		}
		if df.BandstopFc2 == 0 {
			df.BandstopFc2 = 1100.0
		}
	}

	allDigitalDisabled := true
	for i := range settings.Digital.ChannelsEnabled {
		if settings.Digital.ChannelsEnabled[i] {
			allDigitalDisabled = false
			break
		}
	}
	if allDigitalDisabled {
		for i := range settings.Digital.ChannelsEnabled {
			settings.Digital.ChannelsEnabled[i] = true
		}
	}

	if settings.Trigger.Type == TriggerTypeComplex {
		settings.Trigger.ComplexEnabled = true
		settings.Trigger.Type = TriggerTypeAdvanced
	}

	if settings.StreamEnabled == nil {
		streamDefault := true
		settings.StreamEnabled = &streamDefault
	}

	if settings.DigitalDemoGenPanel.Frequency <= 0 {
		settings.DigitalDemoGenPanel.Frequency = defaultFrequency
	}

	if settings.Nyquist.UnitMode == "" {
		settings.Nyquist = DefaultNyquistSettings()
	} else if settings.Nyquist.Zoom <= 0 {
		settings.Nyquist.Zoom = 1.0
	}

	if settings.Digital.Trigger.ChannelsLogic == "" {
		settings.Digital.Trigger.ChannelsLogic = "AND"
	}
	if settings.Digital.Trigger.AnalogLogic == "" {
		if settings.Digital.Trigger.Logic != "" {
			settings.Digital.Trigger.AnalogLogic = settings.Digital.Trigger.Logic
		} else {
			settings.Digital.Trigger.AnalogLogic = "OR"
		}
	}
	if settings.Digital.Trigger.Operand == genericps.OperandNone {
		if settings.Digital.Trigger.AnalogLogic == "AND" || settings.Digital.Trigger.Logic == "AND" {
			settings.Digital.Trigger.Operand = genericps.OperandAnd
		} else {
			settings.Digital.Trigger.Operand = genericps.OperandOr
		}
	}

	if settings.ScreenSize == "" {
		settings.ScreenSize = ScreenSize1920x1080
	}

	if settings.Decode.DataBits == 0 {
		settings.Decode.DataBits = 8
	}
	if settings.Decode.StopBits == "" {
		settings.Decode.StopBits = "1"
	}
	if settings.Decode.Parity == "" {
		settings.Decode.Parity = "None"
	}

	waveformFile := WaveformFileName(fileName)
	if wfData, err := os.ReadFile(waveformFile); err == nil {
		wfLen := len(wfData) / 2
		wf := make([]int16, wfLen)
		for i := 0; i < wfLen; i++ {
			wf[i] = int16(binary.LittleEndian.Uint16(wfData[i*2 : i*2+2]))
		}
		settings.GenPanel.ArbitraryWaveform = wf
	}

	for ch := range settings.DemoGenPanel {
		wfFile := WaveformDemoFileName(fileName, ch)
		if wfData, err := os.ReadFile(wfFile); err == nil {
			wfLen := len(wfData) / 2
			wf := make([]int16, wfLen)
			for i := 0; i < wfLen; i++ {
				wf[i] = int16(binary.LittleEndian.Uint16(wfData[i*2 : i*2+2]))
			}
			settings.DemoGenPanel[ch].ArbitraryWaveform = wf
		}
	}

	return settings, nil
}

func Save(fileName string, settings *PsSettings) error {
	d, err := yaml.Marshal(settings)
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	h := sha256.New()
	var buf []byte
	buf = append(buf, warningString...)
	d = append(buf, d...)
	if _, err := h.Write(d); err != nil {
		return fmt.Errorf("calculate hash: %w", err)
	}
	sum := fmt.Sprintf("%x\n", h.Sum(nil))
	d = append([]byte(sum), d...)
	if err := os.WriteFile(fileName, d, 0644); err != nil {
		slog.Debug("os.WriteFile 0644", "filename", fileName, "err", err)
		return fmt.Errorf("write settings file: %w", err)
	}

	waveformFile := WaveformFileName(fileName)
	if len(settings.GenPanel.ArbitraryWaveform) > 0 {
		wfData := make([]byte, len(settings.GenPanel.ArbitraryWaveform)*2)
		for i, v := range settings.GenPanel.ArbitraryWaveform {
			binary.LittleEndian.PutUint16(wfData[i*2:], uint16(v))
		}
		if err := os.WriteFile(waveformFile, wfData, 0644); err != nil {
			slog.Debug("os.WriteFile waveform.bin", "err", err)
		}
	} else {
		os.Remove(waveformFile)
	}

	for ch, dgen := range settings.DemoGenPanel {
		wfFile := WaveformDemoFileName(fileName, ch)
		if len(dgen.ArbitraryWaveform) > 0 {
			wfData := make([]byte, len(dgen.ArbitraryWaveform)*2)
			for i, v := range dgen.ArbitraryWaveform {
				binary.LittleEndian.PutUint16(wfData[i*2:], uint16(v))
			}
			if err := os.WriteFile(wfFile, wfData, 0644); err != nil {
				slog.Debug("os.WriteFile waveform_demo", "err", err)
			}
		} else {
			os.Remove(wfFile)
		}
	}

	return nil
}

func WaveformDemoFileName(settingFileName string, channel int) string {
	base := filepath.Base(settingFileName)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	if strings.HasPrefix(base, "scopesettings") {
		base = strings.Replace(base, "scopesettings", fmt.Sprintf("waveform_demo%d", channel), 1)
		return filepath.Join(filepath.Dir(settingFileName), base+".bin")
	}
	return filepath.Join(filepath.Dir(settingFileName), fmt.Sprintf("waveform_demo%d.bin", channel))
}

func WaveformFileName(settingFileName string) string {
	base := filepath.Base(settingFileName)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	if strings.HasPrefix(base, "scopesettings") {
		base = strings.Replace(base, "scopesettings", "waveform", 1)
	} else {
		base = "waveform_" + base
	}
	return filepath.Join(filepath.Dir(settingFileName), base+".bin")
}
