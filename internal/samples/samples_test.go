package samples

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/maxgarvey/mpc_editor/internal/pgm"
)

func refs(names ...string) (out []*Ref) {
	for _, n := range names {
		out = append(out, &Ref{Name: n, FilePath: "/x/" + n + ".wav"})
	}
	return out
}

func TestFind(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for _, f := range []string{filepath.Join(b, "KICK.WAV"), filepath.Join(a, "hat.wav"), filepath.Join(b, "hat.wav")} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(a, "KICK.wav"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := Find("hat", "", a, b); got.FilePath != filepath.Join(a, "hat.wav") {
		t.Error("not the first directory's:", got.FilePath)
	}
	if got := Find("KICK", a, b); filepath.Dir(got.FilePath) != b {
		t.Error("a directory was taken for a sample:", got.FilePath)
	}
	for _, n := range []string{"", "snare"} {
		if got := Find(n, a, b); got.FilePath != "" || got.Name != n {
			t.Errorf("found %+v", got)
		}
	}
}

func TestFromFiles(t *testing.T) {
	got, sum := FromFiles([]string{"/a/Kick.WAV", "/a/notes.txt", "/a/a name that is too long.wav", "/a/v1.2.wav"})
	if len(got) != 3 || got[0].Name != "Kick" || got[1].Name != "a name that is t" || got[2].Name != "v1.2" || got[0].FilePath != "/a/Kick.WAV" {
		t.Errorf("%+v", got)
	}
	if sum != (Summary{Added: 3, Shortened: 1, Skipped: 1}) || sum.String() != "Added 3, shortened 1 to 16 letters, skipped 1 (not WAV)" {
		t.Error(sum)
	}
	if s := (Summary{Added: 2}).String(); s != "Added 2" {
		t.Error(s)
	}
}

func TestTable(t *testing.T) {
	var tab Table
	tab.Put(1, 2, nil)
	r := refs("A")[0]
	tab.Put(1, 2, r)
	if tab.At(1, 2) != r || tab.At(2, 1) != nil {
		t.Error("it is in the wrong place")
	}
	tab.Put(1, 2, nil)
	if tab.At(1, 2) != nil {
		t.Error("it is still there")
	}
	tab.Put(0, 0, r)
	tab.Clear()
	if tab.At(0, 0) != nil {
		t.Error("it isn't empty")
	}
}

func TestFill(t *testing.T) {
	p, tab := pgm.New(), &Table{}
	if err := p.Pad(3).Layer(0).SetSound("OLD"); err != nil {
		t.Fatal(err)
	}
	if got := Fill(p, tab, refs("A", "B"), 2, false); !slices.Equal(got, []int{2, 3}) {
		t.Error("pads", got)
	}
	if p.Pad(3).Layer(0).Sound() != "OLD" || p.Pad(3).Layer(1).Sound() != "B" || tab.At(3, 1).Name != "B" {
		t.Error("a taken layer isn't free")
	}
	if got := Fill(p, tab, refs("1", "2", "3", "4", "5", "6"), 62, true); !slices.Equal(got, []int{62, 62, 62, 62, 63, 63}) {
		t.Error("stacked on", got)
	}
	if got := Fill(p, tab, refs("1", "2", "3"), 63, false); !slices.Equal(got, []int{63}) {
		t.Error("beyond the last pad:", got)
	}
}

func TestAudible(t *testing.T) {
	p := pgm.New()
	pad := p.Pad(0)
	layer := pad.Layer(0)
	if err := errors.Join(layer.Set(pgm.Level, 0), layer.SetVelocities(0, 0), pad.Set(pgm.PadLevel, 0), pad.Set(pgm.Pan, 0)); err != nil {
		t.Fatal(err)
	}
	Audible(pad, layer)
	if _, to := layer.Velocities(); to != 127 || layer.Get(pgm.Level) != 100 || pad.Get(pgm.PadLevel) != 100 || pad.Get(pgm.Pan) != 50 {
		t.Error("it is still silent")
	}
	_ = layer.Set(pgm.Level, 7)
	Audible(pad, layer)
	if layer.Get(pgm.Level) != 7 {
		t.Error("a quiet layer was changed")
	}
}

func TestNoteOf(t *testing.T) {
	for name, want := range map[string]int{
		"Piano C3": 60, "bass_F#2": 54, "Bb1": 46, "x-D 4": 74, "B0 loud": 35, "A1 to C2": 48,
		"PAD3": -1, "piano": -1, "Bass": -1, "Piano C": -1, "": -1,
	} {
		note, ok := NoteOf(name)
		if !ok {
			note = -1
		}
		if note != want {
			t.Errorf("%q is %d, want %d", name, note, want)
		}
	}
}

func TestSpread(t *testing.T) {
	p, tab := pgm.New(), &Table{}
	used, left, err := Spread(p, tab, refs("Pia G3", "noise", "Pia C3", "Pia E3"))
	if err != nil || len(used) != pgm.Pads || !slices.Equal(left, []string{"noise"}) {
		t.Fatal(len(used), left, err)
	}
	for note, want := range map[int]struct {
		name string
		tune float64
	}{
		35: {"Pia C3", -25}, 60: {"Pia C3", 0}, 62: {"Pia C3", 2}, 63: {"Pia E3", -1}, 64: {"Pia E3", 0}, 66: {"Pia G3", -1}, 98: {"Pia G3", 31},
	} {
		i := p.PadForNote(note)
		if i != note-lowestNote {
			t.Fatalf("note %d is on pad %d", note, i)
		}
		if l := p.Pad(i).Layer(0); l.Sound() != want.name || l.Semitones() != want.tune || tab.At(i, 0).Name != want.name {
			t.Errorf("note %d: %s tuned %v, want %+v", note, l.Sound(), l.Semitones(), want)
		}
	}
	// B0 can't be tuned up to all notes.
	p = pgm.New()
	if used, _, err = Spread(p, &Table{}, refs("x C0", "x B0")); err != nil || len(used) != 37 || p.Pad(37).Layer(0).Sound() != "" {
		t.Error("tuned too far:", len(used), err)
	}
	was := p.Bytes()
	if _, _, err = Spread(p, &Table{}, refs("x C3", "y")); !errors.Is(err, ErrFewNotes) || !slices.Equal(was, p.Bytes()) {
		t.Error("one note is not enough:", err)
	}
}

func TestSpreadInJJOS(t *testing.T) {
	p, err := pgm.Open("../../testdata/jjos/NEWPGM.PGM")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Spread(p, &Table{}, refs("Pia C2", "Pia C3")); err != nil {
		t.Fatal(err)
	}
	if l := p.Pad(12).Layer(0); p.Pad(12).Note() != 48 || l.Sound() != "Pia C2" || l.Semitones() != 0 {
		t.Error("A13 has note 48 there, but plays", l.Sound(), l.Semitones())
	}
}
