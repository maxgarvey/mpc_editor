package pgm

// Field is one setting in a program file. Which record it sits in, and where, is up to
// the file's layout.
type Field uint8

// Settings of a layer.
const (
	Level        Field = iota // 0-100
	VelocityFrom              // 0-127
	VelocityTo                // 0-127
	Tune                      // hundredths of a semitone
	PlayMode                  // OneShot or NoteOn

	// Settings of a pad.

	Overlap   // Poly or Mono
	MuteGroup // 0 is none
	Attack
	Decay
	DecayFrom       // the sound's end or its start; only Akai
	Sustain         // only JJOS
	Release         // only JJOS
	VelocityToLevel // 0 plays every hit equally loud
	Filter1
	Cutoff1
	Resonance1
	VelocityToCutoff1
	Attenuation
	Filter2
	Cutoff2
	Resonance2
	VelocityToCutoff2
	PadLevel
	Pan // 50 is the centre
	Output
	Effect
	EffectLevel
	soundNumber // place of layer 1's sound in the folder; only JJOS

	// Settings of a Q-Link slider.

	LinkedPad  // from 1; 0 is none
	LinkedTo   // what it changes
	TuneLow    // tenths of a semitone
	TuneHigh   // the ends of the slider's travel, for each thing it can change
	FilterLow  // -50 to 50
	FilterHigh //
	LayerLow   // velocities
	LayerHigh  //
	AttackLow
	AttackHigh
	DecayLow
	DecayHigh

	fieldCount
)

// Values with a meaning of their own.
const (
	OneShot, NoteOn = 0, 1 // PlayMode
	Poly, Mono      = 0, 1 // Overlap
	FromEnd         = 0    // DecayFrom
	FromStart       = 1
	TrackOutput     = -1 // Output of a JJOS pad that follows its track
)

// info describes a field: how it is called, what fits, and what a new program has.
type info struct {
	name    string
	lo, hi  int
	fresh   int
	choices []string
}

var fields = [fieldCount]info{
	Level:        {name: "Level", hi: 100, fresh: 70},
	VelocityFrom: {name: "Velocity from", hi: 127},
	VelocityTo:   {name: "Velocity to", hi: 127, fresh: 127},
	Tune:         {name: "Tune", lo: -3600, hi: 3600},
	PlayMode:     {name: "Play mode", hi: 1, choices: []string{"One Shot", "Note On"}},

	Overlap:           {name: "Voice overlap", hi: 1, choices: []string{"Poly", "Mono"}},
	MuteGroup:         {name: "Mute group", hi: 32},
	Attack:            {name: "Attack", hi: 100},
	Decay:             {name: "Decay", hi: 100, fresh: 5},
	DecayFrom:         {name: "Decay from", hi: 1, choices: []string{"End", "Start"}},
	Sustain:           {name: "Sustain", hi: 100},
	Release:           {name: "Release", hi: 100},
	VelocityToLevel:   {name: "Velocity to level", hi: 100, fresh: 100},
	Filter1:           {name: "Filter 1", hi: 3, choices: []string{"Off", "Lowpass", "Bandpass", "Highpass"}},
	Cutoff1:           {name: "Filter 1 cutoff", hi: 100, fresh: 100},
	Resonance1:        {name: "Filter 1 resonance", hi: 100},
	VelocityToCutoff1: {name: "Filter 1 velocity to cutoff", hi: 100},
	Attenuation:       {name: "Pre-attenuation", hi: 2, choices: []string{"0dB", "-6dB", "-12dB"}},
	Filter2:           {name: "Filter 2", hi: 4, choices: []string{"Off", "Lowpass", "Bandpass", "Highpass", "Link"}},
	Cutoff2:           {name: "Filter 2 cutoff", hi: 100, fresh: 100},
	Resonance2:        {name: "Filter 2 resonance", hi: 100},
	VelocityToCutoff2: {name: "Filter 2 velocity to cutoff", hi: 100},
	PadLevel:          {name: "Pad level", hi: 100, fresh: 100},
	Pan:               {name: "Pan", hi: 100, fresh: 50},
	Output:            {name: "Output", hi: 2, choices: []string{"Stereo", "1-2", "3-4"}},
	Effect:            {name: "FX send", hi: 2, choices: []string{"Off", "1", "2"}},
	EffectLevel:       {name: "FX send level", hi: 100, fresh: 33},
	soundNumber:       {name: "Layer 1 sample number", hi: 255},

	LinkedPad:  {name: "Pad", hi: 64},
	LinkedTo:   {name: "Changes", hi: 4, choices: []string{"Tune", "Filter", "Layer", "Attack", "Decay"}},
	TuneLow:    {name: "Tune low", lo: -120, hi: 120, fresh: -120},
	TuneHigh:   {name: "Tune high", lo: -120, hi: 120, fresh: 120},
	FilterLow:  {name: "Filter low", lo: -50, hi: 50, fresh: -50},
	FilterHigh: {name: "Filter high", lo: -50, hi: 50, fresh: 50},
	LayerLow:   {name: "Layer low", hi: 127},
	LayerHigh:  {name: "Layer high", hi: 127, fresh: 127},
	AttackLow:  {name: "Attack low", hi: 100},
	AttackHigh: {name: "Attack high", hi: 100, fresh: 100},
	DecayLow:   {name: "Decay low", hi: 100},
	DecayHigh:  {name: "Decay high", hi: 100, fresh: 100},
}

func (f Field) String() string { return fields[f].name }

// Limits returns the lowest and the highest value.
func (f Field) Limits() (lo, hi int) { return fields[f].lo, fields[f].hi }

// Choices names the values from 0 on, for a field that has names instead of an amount.
func (f Field) Choices() []string { return fields[f].choices }
