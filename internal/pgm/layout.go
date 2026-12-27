package pgm

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Size is how long a program file is.
const Size = 10756

// Pads is how many pads a program has.
const Pads = 64

// Where the parts of a file are. Both layouts agree on these.
const (
	versionAt = 0x04
	padsAt    = 0x18
	padSize   = 0xA4
	layerSize = 0x18
	notesAt   = padsAt + Pads*padSize // the note of each pad
	padsOfAt  = notesAt + Pads        // the pad of each note
	changeAt  = padsOfAt + notes      // MIDI program change
	linksAt   = changeAt + 1
	linkSize  = 13

	notes    = 128
	nobody   = Pads // in the second table: no pad plays this note
	nameSize = 16
)

// Bytes whose meaning isn't known. Every file saved by an MPC has 1 in the first and the
// last; see README.md.
const (
	padOneAt  = 0x65
	padWordAt = 0x60
	linkOneAt = 0x01
)

// cell tells where a field is in its record and how its value is written there.
type cell struct {
	at     int
	bytes  int // 0: this layout doesn't have the field
	signed bool
	minus  int // the value is this less than what is written
	mirror int // the value is this minus what is written
	hi     int // the highest value, if it isn't the field's own
	guess  bool
}

// layout is what differs between the systems that save programs.
type layout struct {
	version string
	layers  int
	links   int
	keepsTo int // the note of the first pad, if the system fixes them; else 0
	cells   [fieldCount]cell
}

func at(offset int) cell { return cell{at: offset, bytes: 1} }

var akai = layout{version: "MPC1000 PGM 1.00", layers: 4, links: 2, cells: [fieldCount]cell{
	Level: at(0x11), VelocityFrom: at(0x12), VelocityTo: at(0x13), Tune: {at: 0x14, bytes: 2, signed: true}, PlayMode: at(0x16),

	Overlap: at(0x62), MuteGroup: at(0x63),
	Attack: at(0x66), Decay: at(0x67), DecayFrom: at(0x68), VelocityToLevel: at(0x6B),
	Filter1: at(0x71), Cutoff1: at(0x72), Resonance1: at(0x73), VelocityToCutoff1: at(0x78),
	Filter2: at(0x79), Cutoff2: at(0x7A), Resonance2: at(0x7B), VelocityToCutoff2: at(0x80),
	PadLevel: at(0x8F), Pan: at(0x90), Output: at(0x91), Effect: at(0x92), EffectLevel: at(0x93), Attenuation: at(0x94),

	LinkedPad: at(0), LinkedTo: at(2),
	TuneLow: {at: 3, bytes: 1, signed: true}, TuneHigh: {at: 4, bytes: 1, signed: true},
	FilterLow: {at: 5, bytes: 1, signed: true}, FilterHigh: {at: 6, bytes: 1, signed: true},
	LayerLow: at(7), LayerHigh: at(8), AttackLow: at(9), AttackHigh: at(10), DecayLow: at(11), DecayHigh: at(12),
}}

// jjos is what JJOS2XL saves: as long as Akai's, with some pad settings elsewhere, layer 4
// gone, and four sliders in a section that isn't understood yet.
//
// The places were found by letting JJOS convert a program with other settings on each pad,
// and by setting an envelope to 11, 12, 13, 14 by hand (testdata/jjos).
var jjos = func() layout {
	l := akai
	l.version, l.layers, l.links, l.keepsTo = "MPC1000 PGM 6.00", 3, 0, 36
	for f := LinkedPad; f < fieldCount; f++ {
		l.cells[f] = cell{}
	}
	l.cells[DecayFrom] = cell{}
	l.cells[Sustain], l.cells[Release] = at(0x69), at(0x6A)
	l.cells[VelocityToLevel].mirror = 100
	l.cells[Output].minus, l.cells[Output].hi = 1, 7
	l.cells[VelocityToCutoff2].guess = true
	l.cells[soundNumber] = at(0x60)
	return l
}()

// ErrAbsent is returned when setting something that the program's system doesn't have.
var ErrAbsent = errors.New("programs of this system don't have that setting")

// value reads a field from its record. One that isn't there is 0.
func (l *layout) value(record []byte, f Field) int {
	c, v := l.cells[f], 0
	switch {
	case c.bytes == 0:
		return 0
	case c.bytes == 2:
		v = int(int16(binary.LittleEndian.Uint16(record[c.at:])))
	case c.signed:
		v = int(int8(record[c.at]))
	default:
		v = int(record[c.at])
	}
	if c.mirror > 0 {
		return c.mirror - v
	}
	return v - c.minus
}

// put writes a field into its record. A value that doesn't fit changes nothing.
func (l *layout) put(record []byte, f Field, v int) error {
	c := l.cells[f]
	if c.bytes == 0 {
		return fmt.Errorf("%s: %w", f, ErrAbsent)
	}
	lo, hi := f.Limits()
	if lo -= c.minus; c.hi > 0 {
		hi = c.hi
	}
	if v < lo || v > hi {
		return fmt.Errorf("%s goes from %d to %d, not %d", f, lo, hi, v)
	}
	if v += c.minus; c.mirror > 0 {
		v = c.mirror - v
	}
	if c.bytes == 2 {
		binary.LittleEndian.PutUint16(record[c.at:], uint16(int16(v)))
	} else {
		record[c.at] = byte(v)
	}
	return nil
}
