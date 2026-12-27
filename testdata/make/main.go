// Make writes the test files that are made up: two sounds and a program. Run it from the
// top folder: go run ./testdata/make
package main

import (
	"encoding/binary"
	"errors"
	"log"
	"math"
	"math/rand"
	"path/filepath"

	"github.com/maxgarvey/mpc_editor/internal/audio"
	"github.com/maxgarvey/mpc_editor/internal/pgm"
)

const rate = 44100

// add mixes a sound into out: a tone that may fall in pitch, and noise, both dying away.
func add(out []float64, at, seconds, from, to, noise, loud float64, r *rand.Rand) {
	start, phase := int(at*rate), 0.0
	for i := 0; i < int(seconds*rate) && start+i < len(out); i++ {
		t := float64(i) / rate
		phase += 2 * math.Pi * (to + (from-to)*math.Exp(-t*30)) / rate
		out[start+i] += loud * math.Exp(-6*t/seconds) * ((1-noise)*math.Sin(phase) + noise*(2*r.Float64()-1))
	}
}

func save(name string, x []float64) error {
	s := audio.Sample{Format: audio.Format{SampleRate: rate, Channels: 1, BitsPerSample: 16}, FrameLength: len(x)}
	for _, v := range x {
		s.Data = binary.LittleEndian.AppendUint16(s.Data, uint16(int16(math.Round(v*32767))))
	}
	return s.SaveWAV(filepath.Join("testdata", name))
}

func main() {
	r := rand.New(rand.NewSource(1))
	hat := make([]float64, rate/8)
	add(hat, 0, 0.12, 0, 0, 1, 0.5, r)

	// Two bars at 125 BPM: a kick or a snare on each beat, starting at 0.
	const beat = 60.0 / 125
	loop := make([]float64, int(8*beat*rate))
	for i := range 8 {
		if i%2 == 0 {
			add(loop, float64(i)*beat, 0.3, 160, 50, 0.02, 0.8, r)
		} else {
			add(loop, float64(i)*beat, 0.2, 220, 180, 0.7, 0.6, r)
		}
	}

	// A program whose tables disagree, as some editors leave them: A1 and C5 share note 60,
	// which plays C5, and note 37 still points to A1.
	p := pgm.New()
	for i := pgm.Pads - 1; i >= 0; i-- {
		p.Pad(i).SetNote(36 + i) // as JJOS numbers them
	}
	errs := []error{save("chh.wav", hat), save("loop.wav", loop)}
	for i, name := range []string{"loop", "test", "chh", "SNARE_A", "SNARE_B", "a 16-letter name"} {
		l := p.Pad(i).Layer(i % 2)
		errs = append(errs, l.SetSound(name), l.Set(pgm.Level, 90-i), l.SetSemitones(float64(i)/4-0.5))
	}
	errs = append(errs, p.Pad(2).Set(pgm.MuteGroup, 1), p.Pad(3).Set(pgm.Overlap, pgm.Mono), p.Pad(3).Set(pgm.Filter1, 1), p.Pad(3).Set(pgm.Cutoff1, 61))
	p.Pad(1).SetNote(82)
	p.Pad(0).SetNote(60)
	p.Pad(36).SetNote(60)
	errs = append(errs, p.PointNote(37, 0), p.Save(filepath.Join("testdata", "test.pgm")))
	if err := errors.Join(errs...); err != nil {
		log.Fatal(err)
	}
}
