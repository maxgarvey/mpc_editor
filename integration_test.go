package mpc_editor_test

import (
	"path/filepath"
	"testing"

	"github.com/maxgarvey/mpc_editor/internal/audio"
	"github.com/maxgarvey/mpc_editor/internal/midi"
)

// TestSliceToMIDI slices a loop, edits the slices and reads the MIDI file that plays them.
func TestSliceToMIDI(t *testing.T) {
	loop, err := audio.OpenWAV(filepath.Join("testdata", "loop.wav"))
	if err != nil {
		t.Fatal(err)
	}
	sl := audio.NewSlicer(loop)
	if sl.Len() != 8 {
		t.Fatalf("%d slices, want 8", sl.Len())
	}
	sl.Select(4)
	sl.Join() // the fourth lasts two beats now
	path := filepath.Join(t.TempDir(), "loop.mid")
	if err := midi.FromSlices(sl.Starts(), loop.FrameLength, loop.Format.SampleRate, sl.Tempo()).Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := midi.ReadMIDI(path)
	if err != nil {
		t.Fatal(err)
	}
	var on []midi.Event
	for _, e := range got.Events {
		if e.Status == 0x90 {
			on = append(on, e)
		}
	}
	beats := []int{0, 1, 2, 3, 5, 6, 7}
	if len(on) != len(beats) {
		t.Fatalf("%d notes, want %d", len(on), len(beats))
	}
	for i, e := range on {
		if off := e.Tick - beats[i]*midi.DefaultPPQ; off < -1 || off > 1 || int(e.Key) != midi.StartKey+i {
			t.Errorf("note %d is %+v, want it on beat %d", i, e, beats[i])
		}
	}
}
