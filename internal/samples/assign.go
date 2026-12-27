package samples

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strconv"

	"github.com/maxgarvey/mpc_editor/internal/pgm"
)

// Audible gives a layer that would be silent, as in programs filled with zeros, the settings of
// a new one.
func Audible(pad pgm.Pad, layer pgm.Layer) {
	// The values are in range, so nothing here can fail.
	if layer.Get(pgm.Level) == 0 {
		_ = layer.Set(pgm.Level, 100)
	}
	if from, to := layer.Velocities(); from == 0 && to == 0 {
		_ = layer.SetVelocities(0, 127)
	}
	if pad.Get(pgm.PadLevel) == 0 {
		_ = pad.Set(pgm.PadLevel, 100)
		_ = pad.Set(pgm.Pan, 50)
	}
}

// Fill puts samples into the free layers from pad first on: one on each pad, or with stack as
// many as the pad takes. It returns the pad of each sample; those that found no room are left out.
func Fill(p *pgm.Program, t *Table, refs []*Ref, first int, stack bool) []int {
	var used []int
	for i := max(first, 0); i < pgm.Pads; i++ {
		pad := p.Pad(i)
		for k := range pad.Layers() {
			if len(used) == len(refs) {
				return used
			}
			layer := pad.Layer(k)
			if layer.Sound() != "" {
				continue
			}
			ref := refs[len(used)]
			if layer.SetSound(ref.Name) != nil {
				return used
			}
			Audible(pad, layer)
			t.Put(i, k, ref)
			used = append(used, i)
			if !stack {
				break
			}
		}
	}
	return used
}

// ErrFewNotes says that there is nothing to spread over the pads.
var ErrFewNotes = errors.New("needs two samples or more with a note in their name, such as Piano C3")

// lowestNote is the note of A1 when a sound is spread over the pads.
const lowestNote = 35

// noteInName is a note's letter that doesn't end a word, an accidental, and the octave.
var noteInName = regexp.MustCompile(`(?:^|[^A-Za-z])([A-G])([#b]?) ?([0-8])`)

// NoteOf reads the last note in a name; C3 is 60.
func NoteOf(name string) (note int, ok bool) {
	found := noteInName.FindAllStringSubmatch(name, -1)
	if len(found) == 0 {
		return 0, false
	}
	m := found[len(found)-1]
	above := map[string]int{"C": 0, "D": 2, "E": 4, "F": 5, "G": 7, "A": 9, "B": 11}[m[1]]
	switch m[2] {
	case "#":
		above++
	case "b":
		above--
	}
	octave, err := strconv.Atoi(m[3])
	return 24 + 12*octave + above, err == nil
}

// Spread makes an instrument of samples with notes in their names. The pads get a note each,
// upwards from A1, and play the sample with the nearest note, tuned to theirs. JJOS's pads
// keep the notes they have. It returns the pads it set and the names it couldn't use.
func Spread(p *pgm.Program, t *Table, refs []*Ref) (used []int, left []string, err error) {
	type key struct {
		note int
		ref  *Ref
	}
	var keys []key
	for _, ref := range refs {
		if note, ok := NoteOf(ref.Name); ok {
			keys = append(keys, key{note, ref})
		} else {
			left = append(left, ref.Name)
		}
	}
	if len(keys) < 2 {
		return nil, left, ErrFewNotes
	}
	slices.SortStableFunc(keys, func(a, b key) int { return cmp.Compare(a.note, b.note) })

	for i := range pgm.Pads {
		pad := p.Pad(i)
		note := lowestNote + i
		if p.IsJJOS() {
			note = pad.Note()
		}
		// Of two that are as near, the lower one: tuned up, a sound stays crisp.
		best := slices.MinFunc(keys, func(a, b key) int { return cmp.Compare(abs(note-a.note), abs(note-b.note)) })
		layer := pad.Layer(0)
		if layer.SetSemitones(float64(note-best.note)) != nil {
			continue // further than a sample can be tuned
		}
		if err := errors.Join(layer.SetSound(best.ref.Name), layer.Set(pgm.PlayMode, pgm.OneShot)); err != nil {
			return used, left, err
		}
		pad.SetNote(note)
		Audible(pad, layer)
		t.Put(i, 0, best.ref)
		used = append(used, i)
	}
	return used, left, nil
}

func abs(n int) int { return max(n, -n) }
