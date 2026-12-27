package midi

import "math"

const (
	DefaultPPQ      = 96
	DefaultVelocity = 127
	StartKey        = 35 // pad A1 in a new program
)

// Event represents a MIDI event at a specific tick.
type Event struct {
	Tick     int
	Status   byte
	Key      byte
	Velocity byte
}

// Sequence holds a MIDI sequence (Type 0, single track).
type Sequence struct {
	PPQ    int
	Events []Event
}

// NewSequence creates an empty MIDI sequence with the given PPQ.
func NewSequence(ppq int) *Sequence {
	return &Sequence{PPQ: ppq}
}

// AddNote adds a NOTE_ON and NOTE_OFF event pair.
func (s *Sequence) AddNote(startTick, tickLength int, key, velocity byte) {
	s.Events = append(s.Events,
		Event{Tick: startTick, Status: 0x90, Key: key, Velocity: velocity},
		Event{Tick: startTick + tickLength, Status: 0x80, Key: key, Velocity: velocity},
	)
}

// FromSlices plays the slices of a loop one after the other, each until the next one starts.
// The first is on StartKey, the others above it. starts are frames, and so is the loop's length.
func FromSlices(starts []int, length, rate int, bpm float64) *Sequence {
	seq := NewSequence(DefaultPPQ)
	tick := func(frame int) int {
		return int(math.Round(float64(frame) / float64(rate) * bpm / 60 * DefaultPPQ))
	}
	for i, start := range starts {
		if StartKey+i > 127 {
			break // there are no more notes
		}
		end := length
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		seq.AddNote(tick(start), max(tick(end)-tick(start), 1), byte(StartKey+i), DefaultVelocity)
	}
	return seq
}
