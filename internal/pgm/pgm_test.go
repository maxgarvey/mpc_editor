package pgm

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func file(t *testing.T, name string) *Program {
	t.Helper()
	p, err := Open(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func ok(t *testing.T, errs ...error) {
	t.Helper()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

func same(t *testing.T, what string, a, b *Program) {
	t.Helper()
	if d := Diff(a.Bytes(), b.Bytes()); len(d) != 0 {
		t.Errorf("%s: %d bytes differ, first %+v", what, len(d), d[0])
	}
}

// An MPC 1000 saved an empty program with the notes 35 to 98, the way Akai numbers them.
// Its checksum is enough to tell that ours is the same in every byte.
func TestNewIsAsTheMPCMakesIt(t *testing.T) {
	sum := sha256.Sum256(New().Bytes())
	if got := hex.EncodeToString(sum[:]); got != "318173f1a0e540764cc8e2210324ca294e418f856458df84ca145a5bee01583a" {
		t.Error("the bytes of a new program changed:", got)
	}
}

// Every setting can take its lowest and its highest value and nothing beyond, reads back as
// set, and has bytes of its own.
func TestEverySetting(t *testing.T) {
	type record interface {
		Get(Field) int
		Set(Field, int) error
	}
	for _, p := range []*Program{New(), file(t, "jjos/M1_KIT.PGM")} {
		try := func(r record, first, last Field) {
			for f := first; f <= last; f++ {
				lo, hi := f.Limits()
				if n := len(f.Choices()); n > 0 && n != hi+1 {
					t.Errorf("%s has %d names for %d values", f, n, hi+1)
				}
				if p.in.cells[f].bytes == 0 {
					if !errors.Is(r.Set(f, lo), ErrAbsent) || r.Get(f) != 0 {
						t.Errorf("%s isn't in %s, but can be set", f, p.Version())
					}
					continue
				}
				if p.IsJJOS() && f == Output {
					lo, hi = TrackOutput, 7
				}
				for _, v := range []int{hi, lo, hi} {
					was := p.Clone()
					if err := r.Set(f, v); err != nil || r.Get(f) != v {
						t.Errorf("%s: set to %d, reads %d, %v", f, v, r.Get(f), err)
					}
					if d := Diff(was.Bytes(), p.Bytes()); len(d) > p.in.cells[f].bytes || len(d) > 0 && !strings.Contains(d[0].Field, f.String()) {
						t.Errorf("%s = %d changed %+v", f, v, d)
					}
				}
				was := p.Clone()
				if r.Set(f, lo-1) == nil || r.Set(f, hi+1) == nil {
					t.Errorf("%s takes more than %d to %d", f, lo, hi)
				}
				same(t, "a refusal", was, p)
			}
		}
		try(p.Pad(9), Overlap, EffectLevel)
		try(p.Pad(9).Layer(2), Level, PlayMode)
		for i := range p.Links() {
			try(p.Link(i), LinkedPad, DecayHigh)
		}
	}
}

func TestLayer(t *testing.T) {
	l := New().Pad(3).Layer(1)
	ok(t, l.SetSound("LONGER"), l.SetSound("SHORT"))
	if l.Sound() != "SHORT" || !bytes.Equal(l.record()[:nameSize], append([]byte("SHORT"), make([]byte, 11)...)) {
		t.Errorf("% x", l.record()[:nameSize])
	}
	ok(t, l.SetSound("exactly 16 chars"))
	if l.SetSound("that's 17 letters") == nil || l.Sound() != "exactly 16 chars" {
		t.Error("a long name was taken")
	}
	for v := -3600; v <= 3600; v++ {
		if err := l.SetSemitones(float64(v) / 100); err != nil || l.Semitones() != float64(v)/100 {
			t.Fatalf("%d hundredths read back as %v, %v", v, l.Semitones(), err)
		}
	}
	for _, v := range []float64{math.NaN(), math.Inf(1), 36.01, -36.01} {
		if l.SetSemitones(v) == nil {
			t.Error("tuned by", v)
		}
	}
	ok(t, l.SetVelocities(5, 60))
	if l.SetVelocities(10, 128) == nil || l.SetVelocities(-1, 10) == nil {
		t.Error("wrong velocities were taken")
	}
	if from, to := l.Velocities(); from != 5 || to != 60 {
		t.Error("a refusal changed the velocities to", from, to)
	}
}

func agree(t *testing.T, p *Program) {
	t.Helper()
	for i := range Pads {
		if on := p.PadForNote(p.Pad(i).Note()); on < 0 || p.Pad(on).Note() != p.Pad(i).Note() {
			t.Errorf("%s has note %d, which plays %d", PadName(i), p.Pad(i).Note(), on)
		}
	}
	for n := range notes {
		if on := p.PadForNote(n); on >= 0 && p.Pad(on).Note() != n {
			t.Errorf("note %d plays %s, which has %d", n, PadName(on), p.Pad(on).Note())
		}
	}
}

func TestNotes(t *testing.T) {
	p := New()
	p.Pad(0).SetNote(99) // one that nobody has
	for i := range Pads {
		p.Pad(i).SetNote(36 + i)
	}
	agree(t, p)
	p.Pad(0).SetNote(60) // A1 takes it from B9, and nobody has 36
	agree(t, p)
	if p.PadForNote(60) != 0 || p.PadForNote(36) != -1 {
		t.Error(p.PadForNote(60), p.PadForNote(36))
	}
	p.Pad(0).SetNote(10)
	p.Pad(0).SetNote(10)
	agree(t, p)
	if p.PadForNote(60) != 24 || p.PadForNote(10) != 0 {
		t.Error("the note didn't go back to B9:", p.PadForNote(60))
	}
	if p.PadForNote(-1) != -1 || p.PadForNote(128) != -1 {
		t.Error("notes that don't exist play something")
	}
	j := file(t, "jjos/M1_KIT.PGM")
	was := j.Clone()
	j.Pad(4).SetNote(90)
	same(t, "a note in JJOS", was, j)
	if j.Pad(4).Note() != 40 || j.PadForNote(40) != 4 || j.PadForNote(35) != -1 || j.PadForNote(100) != -1 {
		t.Error("JJOS plays A1 to D16 with 36 to 99")
	}
}

func TestRepairNotes(t *testing.T) {
	p := New()
	clear(p.padOfNote()) // some editors leave it like that
	if !p.RepairNotes() || p.RepairNotes() {
		t.Error("it is repaired once")
	}
	same(t, "repaired", New(), p)

	// In this file note 37 points to A1, and 60 is on A1 and C5.
	p = file(t, "test.pgm")
	if p.PadForNote(37) != 0 || p.Pad(0).Note() != 60 || p.Pad(36).Note() != 60 {
		t.Fatal("the file isn't what the test needs")
	}
	p.RepairNotes()
	agree(t, p)
	if p.PadForNote(37) != -1 || p.PadForNote(60) != 36 {
		t.Error("note 37 should play nothing, and 60 still C5:", p.PadForNote(37), p.PadForNote(60))
	}

	ok(t, p.PointNote(50, 3), p.PointNote(51, 64))
	if p.PadForNote(50) != 3 || p.PadForNote(51) != -1 {
		t.Error("an entry wasn't written")
	}
	for _, c := range [][2]int{{-1, 0}, {128, 0}, {0, -1}, {0, 65}} {
		if p.PointNote(c[0], c[1]) == nil {
			t.Error("took", c)
		}
	}
}

func TestSaveAndOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.pgm")
	for _, name := range []string{"test.pgm", "jjos/M1_KIT.PGM"} {
		p := file(t, name)
		ok(t, p.Save(path))
		again, err := Open(path)
		ok(t, err)
		same(t, name, p, again)
		if !again.Known() || again.IsJJOS() != strings.HasPrefix(name, "jjos") {
			t.Error(name, again.Version())
		}
		ok(t, p.Pad(0).Layer(0).SetSound("CHANGED"))
		if again.Pad(0).Layer(0).Sound() == "CHANGED" {
			t.Error("two programs share their bytes")
		}
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".*")); len(left) != 0 {
		t.Error("left behind:", left)
	}
	if New().Save(filepath.Join(path, "no", "folder")) == nil {
		t.Error("saved into a folder that isn't there")
	}
}

func TestParseRefuses(t *testing.T) {
	good := New().Bytes()
	for what, data := range map[string][]byte{"nothing": nil, "a part": good[:Size-1], "zeros": make([]byte, Size)} {
		if _, err := Parse(data); err == nil {
			t.Error("took", what)
		}
	}
	// Another system's program, longer than ours, is kept whole.
	other := append(bytes.Clone(good), 1, 2, 3)
	copy(other[versionAt:], "MPC1000 PGM 3.16")
	p, err := Parse(bytes.Clone(other))
	if err != nil || p.Known() || p.IsJJOS() || p.Pad(0).Layers() != 4 || !bytes.Equal(p.Bytes(), other) {
		t.Error(p.Version(), err)
	}
	path := filepath.Join(t.TempDir(), "long.pgm")
	ok(t, os.WriteFile(path, make([]byte, most+1), 0o600))
	if _, err := Open(path); err == nil {
		t.Error("read a very long file")
	}
}

// The MPC deletes a sound by the first letter of its name. The rest of the name, and bytes
// that aren't understood, must stay when something else changes.
func TestWhatIsNotUnderstoodStays(t *testing.T) {
	p := New()
	copy(p.Pad(2).record(), "\x00J_KICK")
	copy(p.Pad(2).record()[padWordAt:], []byte{0xD7, 0xFF})
	if p.Pad(2).Layer(0).Sound() != "" {
		t.Error("a deleted sound has a name")
	}
	ok(t, p.Pad(2).Layer(0).Set(Level, 55))
	if !bytes.HasPrefix(p.Pad(2).record(), []byte("\x00J_KICK")) || p.Pad(2).record()[padWordAt] != 0xD7 {
		t.Error("something was lost")
	}
	q := New()
	q.Pad(8).CopyFrom(p.Pad(2))
	if !bytes.Equal(q.Pad(8).record(), p.Pad(2).record()) || q.Pad(8).Note() != FirstNote+8 {
		t.Error("a copy isn't whole, or took the note along")
	}
}

func TestSwapAndOrder(t *testing.T) {
	p := New()
	ok(t, p.Pad(0).Layer(0).SetSound("KICK"), p.Link(0).Set(LinkedPad, 1))
	was := p.Clone()
	p.Swap(0, 20)
	if p.Pad(20).Layer(0).Sound() != "KICK" || p.Pad(0).Layer(0).Sound() != "" || p.Pad(20).Note() != FirstNote+20 || p.Link(0).Get(LinkedPad) != 21 {
		t.Error("the swap went wrong")
	}
	p.Swap(20, 0)
	same(t, "swapped back", was, p)

	pad := p.Pad(1)
	for i, n := range []string{"A", "B", "C", "D"} {
		ok(t, pad.Layer(i).SetSound(n), pad.Layer(i).Set(Level, i))
	}
	pad.OrderLayers([]int{2, 0})
	got := ""
	for i := range pad.Layers() {
		got += pad.Layer(i).Sound()
		if pad.Layer(i).Get(Level) != int(pad.Layer(i).Sound()[0]-'A') {
			t.Error("a level didn't go with its sound")
		}
	}
	if got != "CABD" {
		t.Error(got)
	}
}

func TestClear(t *testing.T) {
	for _, p := range []*Program{New(), file(t, "jjos/NEWPGM.PGM")} {
		was := p.Clone()
		for i := range padSize {
			p.Pad(5).record()[i] = 77
		}
		p.Pad(5).Clear()
		same(t, "a cleared pad", was, p)
	}
}

// ---- JJOS ----

func TestJJOSReadsItsOwnPlaces(t *testing.T) {
	// The kit was made with velocity to level 100, except 0 on A16, and then saved by JJOS.
	p := file(t, "jjos/M1_KIT.PGM")
	a16 := p.Pad(15)
	from, to := a16.Layer(1).Velocities()
	if p.Pad(0).Get(VelocityToLevel) != 100 || a16.Get(VelocityToLevel) != 0 || a16.Get(Filter1) != 1 || a16.Get(Cutoff1) != 35 ||
		a16.Layer(1).Sound() != "M_BUZZHI" || from != 30 || to != 127 || a16.Get(Output) != 0 || p.Links() != 0 || a16.Layers() != 3 {
		t.Error("A16 reads wrong")
	}
	fresh := file(t, "jjos/NEWPGM.PGM").Pad(0)
	if fresh.Get(Output) != TrackOutput || fresh.Get(Sustain) != 100 || fresh.Get(Release) != 20 {
		t.Error("a new program reads wrong")
	}
	// The owner set this envelope on the MPC.
	e := file(t, "jjos/J6_ADSR.PGM").Pad(0)
	if e.Get(Attack) != 11 || e.Get(Decay) != 12 || e.Get(Sustain) != 13 || e.Get(Release) != 14 {
		t.Error("the envelope isn't 11 12 13 14")
	}
}

func TestJJOSWritesItsOwnPlaces(t *testing.T) {
	for f, want := range map[Field][3]int{ // set, place, byte
		Attack: {12, 0x66, 12}, Decay: {34, 0x67, 34}, Sustain: {56, 0x69, 56}, Release: {78, 0x6A, 78},
		VelocityToLevel: {30, 0x6B, 70}, Output: {TrackOutput, 0x91, 0},
	} {
		p := file(t, "jjos/M1_KIT.PGM")
		was := p.Clone()
		ok(t, p.Pad(1).Set(f, want[0]))
		if d := Diff(was.Bytes(), p.Bytes()); len(d) != 1 || d[0].Offset != padsAt+padSize+want[1] || int(d[0].B) != want[2] {
			t.Errorf("%s: %+v", f, d)
		}
	}
	if New().Pad(0).Set(Output, TrackOutput) == nil {
		t.Error("Akai's pads have no track output")
	}
}

// J5_CAL.PGM is what JJOS made of a program by cmd/gensession, with other settings on each
// pad. Ours of the same pads must agree.
func TestTranslatesAsJJOSDoes(t *testing.T) {
	hw := file(t, "jjos/J5_CAL.PGM")
	noteOn := func(p Pad) { ok(t, p.Layer(0).Set(PlayMode, NoteOn)) }
	for _, c := range []struct {
		pad  int
		set  map[Field]int
		also func(Pad)
	}{
		{0, map[Field]int{Attack: 21}, nil},
		{3, map[Field]int{Decay: 84}, nil},
		{4, map[Field]int{Decay: 23, DecayFrom: FromStart}, nil},
		{6, map[Field]int{Attack: 24, Decay: 86}, noteOn},
		{7, map[Field]int{VelocityToLevel: 37}, nil},
		{8, map[Field]int{Filter1: 2, Cutoff1: 41, Resonance1: 42}, nil},
		{9, map[Field]int{Filter1: 1, VelocityToCutoff1: 43}, nil},
		{11, map[Field]int{Attenuation: 2}, nil},
		{12, map[Field]int{Output: 1}, nil},
		{13, map[Field]int{Output: 2}, nil},
		{14, map[Field]int{Effect: 2, EffectLevel: 47, Pan: 48}, nil},
		{15, map[Field]int{MuteGroup: 5, Overlap: Mono}, nil},
	} {
		src := New().Pad(0)
		for f, v := range c.set {
			ok(t, src.Set(f, v))
		}
		if c.also != nil {
			c.also(src)
		}
		ours := file(t, "jjos/M1_KIT.PGM").Pad(c.pad)
		ours.CopyFrom(src)
		for f := Overlap; f <= EffectLevel; f++ {
			if f >= Filter2 && f <= VelocityToCutoff2 {
				continue // JJOS has one filter
			}
			if got, want := ours.Get(f), hw.Pad(c.pad).Get(f); got != want {
				t.Errorf("%s %s: ours is %d, JJOS made %d", PadName(c.pad), f, got, want)
			}
		}
	}
	if v := hw.Pad(15).Layer(0).Semitones(); v != -3.5 {
		t.Error("A16 is tuned by", v)
	}
}

func TestTranslateBackAndStartClean(t *testing.T) {
	jj, ak := file(t, "jjos/M1_KIT.PGM"), New()
	for _, c := range [][2]*Program{{jj, ak}, {ak, jj}} {
		once, twice := c[0].Clone(), c[0].Clone()
		for i := range padSize {
			twice.Pad(3).record()[i] = 77
		}
		once.Pad(3).CopyFrom(c[1].Pad(15))
		twice.Pad(3).CopyFrom(c[1].Pad(15))
		if !bytes.Equal(once.Pad(3).record(), twice.Pad(3).record()) {
			t.Error("something of the old pad is left")
		}
	}
	ak.Pad(0).CopyFrom(jj.Pad(15))
	if p := ak.Pad(0); p.Get(VelocityToLevel) != 0 || p.Get(Output) != 0 || p.Layer(1).Sound() != "M_BUZZHI" || p.Mark() != 1 {
		t.Error("JJOS to Akai lost something")
	}
	ok(t, jj.Pad(2).Set(Sustain, 0), jj.Pad(2).Set(Decay, 33), jj.Pad(4).Set(Sustain, 100), jj.Pad(4).Set(Release, 44))
	ak.Pad(2).CopyFrom(jj.Pad(2))
	ak.Pad(4).CopyFrom(jj.Pad(4))
	if a, b := ak.Pad(2), ak.Pad(4); a.Get(DecayFrom) != FromStart || a.Get(Decay) != 33 || b.Get(DecayFrom) != FromEnd || b.Get(Decay) != 44 {
		t.Error("the envelope came back wrong")
	}
}

func TestNumberSounds(t *testing.T) {
	p := file(t, "jjos/M1_KIT.PGM")
	was := p.Clone()
	for i := range Pads {
		ok(t, p.Pad(i).Set(soundNumber, 99))
	}
	p.NumberSounds([]string{"m_a01", "M_A02", "M_A03", "M_A04", "M_A05", "M_A06", "M_A07", "M_A08", "M_BUZZHI", "M_BUZZLO", "M_TRIM"})
	same(t, "the numbers", was, p)
	a := New()
	a.NumberSounds([]string{"X"})
	same(t, "Akai's", New(), a)
}

// ---- Names of bytes ----

func TestDescribe(t *testing.T) {
	pad := func(i, at int) int { return padsAt + i*padSize + at }
	for at, want := range map[int]string{
		-1: "outside", Size: "outside", 0: "header: file size", 8: "header: version", 0x15: "header: unknown",
		pad(0, 3): "pad A1 layer 1: Sample name", pad(0, 0x18+0x15): "pad A1 layer 2: Tune", pad(17, 0x10): "pad B2 layer 1: unknown",
		pad(63, 0x62): "pad D16: Voice overlap", pad(0, 0x65): "pad A1: unknown, always 1", pad(5, 0x61): "pad A6: unknown number",
		pad(0, 0x69): "pad A1: unknown (", pad(0, 0xA3): "pad A1: unknown (", pad(0, 0x94): "pad A1: Pre-attenuation",
		notesAt + 4: "pad→note table: pad A5", padsOfAt + 36: "note→pad table: note 36", changeAt: "MIDI program change",
		linksAt: "slider 1: Pad", linksAt + 1: "slider 1: unknown, always 1", linksAt + linkSize + 4: "slider 2: Tune high", Size - 1: "end: unknown",
	} {
		if got := Describe(at); !strings.HasPrefix(got, want) {
			t.Errorf("0x%X is %q, want %q", at, got, want)
		}
	}
	for i, want := range map[int]string{0: "A1", 15: "A16", 16: "B1", 63: "D16"} {
		if PadName(i) != want {
			t.Error(PadName(i), want)
		}
	}
	p := New()
	p.Pad(0).SetMark(0)
	p.Link(1).SetMark(0)
	if d := Diff(New().Bytes(), p.Bytes()); len(d) != 2 || d[0].Offset != pad(0, 0x65) || d[1].Field != "slider 2: unknown, always 1 (+0x01)" || p.Pad(0).Mark() != 0 || p.Link(1).Mark() != 0 {
		t.Errorf("%+v", d)
	}
}

func TestProgramChange(t *testing.T) {
	p := New()
	ok(t, p.SetChange(128))
	if p.Change() != 128 || p.SetChange(129) == nil || p.SetChange(-1) == nil {
		t.Error(p.Change())
	}
}
