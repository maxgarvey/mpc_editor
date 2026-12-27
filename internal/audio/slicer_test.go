package audio

import (
	"encoding/binary"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const rate = 44100

// sample makes a 16-bit sample of values from -1 to 1.
func sample(values []float64) *Sample {
	s := &Sample{Format: Format{SampleRate: rate, Channels: 1, BitsPerSample: 16}, FrameLength: len(values)}
	for _, v := range values {
		s.Data = binary.LittleEndian.AppendUint16(s.Data, uint16(int16(v*32767)))
	}
	return s
}

// hit adds a burst of noise that dies away.
func hit(to []float64, at int, loud float64) {
	r := rand.New(rand.NewSource(int64(at)))
	for i := at; i < min(at+rate/8, len(to)); i++ {
		to[i] += loud * math.Exp(-float64(i-at)/1500) * (2*r.Float64() - 1)
	}
}

// near tells whether the slices start where they should, within 3 ms.
func near(got, want []int) bool {
	return slices.EqualFunc(got, want, func(a, b int) bool { return max(a-b, b-a) <= rate*3/1000 })
}

func TestFindsTheBeatsOfALoop(t *testing.T) {
	s, err := OpenWAV(testdataPath("loop.wav"))
	if err != nil {
		t.Fatal(err)
	}
	var want []int
	for i := range 8 {
		want = append(want, i*s.FrameLength/8)
	}
	sl := NewSlicer(s)
	if !near(sl.Starts(), want) {
		t.Errorf("starts %v, want %v", sl.Starts(), want)
	}
	if bpm := sl.Tempo(); math.Abs(bpm-125) > 0.01 {
		t.Error("the tempo is", bpm)
	}
}

func TestFindsHatsOverBass(t *testing.T) {
	x := make([]float64, 2*rate)
	for i := range x {
		x[i] = 0.6 * math.Sin(2*math.Pi*50*float64(i)/rate)
	}
	want := []int{0, rate / 2, rate, rate * 3 / 2}
	for _, at := range want[1:] {
		hit(x, at, 0.1)
	}
	if got := NewSlicer(sample(x)).Starts(); !near(got, want) {
		t.Errorf("starts %v, want %v", got, want)
	}
}

func TestMoreSensitivityFindsMore(t *testing.T) {
	x := make([]float64, 2*rate)
	for i := range x {
		x[i] = 0.05 * (2*rand.Float64() - 1)
	}
	for i := range 8 {
		hit(x, i*rate/4, []float64{0.9, 0.12}[i%2])
	}
	sl, last := NewSlicer(sample(x)), 0
	for _, v := range []int{20, 130, 300} {
		sl.SetSensitivity(v)
		if sl.Len() < last || sl.Sensitivity() != v {
			t.Errorf("%d slices with %d, %d with less", sl.Len(), v, last)
		}
		last = sl.Len()
	}
	if last != 8 {
		t.Errorf("found %d hits, want 8", last)
	}
	sl.SetSensitivity(-5)
}

func TestNothingToFind(t *testing.T) {
	steady := make([]float64, rate)
	for i := range steady {
		steady[i] = 0.5 * math.Sin(2*math.Pi*110*float64(i)/rate)
	}
	for what, x := range map[string][]float64{"nothing": nil, "a click": {1, 0}, "silence": make([]float64, rate), "a tone": steady} {
		sl := NewSlicer(sample(x))
		if !slices.Equal(sl.Starts(), []int{0}) || sl.Slice(0).FrameLength != len(x) {
			t.Errorf("%s has slices at %v", what, sl.Starts())
		}
		sl.Split()
		sl.Nudge(5)
		sl.Join()
		if sl.Starts()[0] < 0 || sl.Starts()[0] > len(x) {
			t.Errorf("%s: a slice starts at %d", what, sl.Starts()[0])
		}
	}
}

func TestEditSlices(t *testing.T) {
	sl := &Slicer{sample: sample(make([]float64, 1000)), starts: []int{0, 200, 600}}
	check := func(what string, selected int, starts ...int) {
		t.Helper()
		if sl.Selected() != selected || !slices.Equal(sl.Starts(), starts) {
			t.Errorf("%s: %d of %v, want %d of %v", what, sl.Selected(), sl.Starts(), selected, starts)
		}
	}
	sl.Step(-1)
	check("back from the first", 2, 0, 200, 600)
	sl.Step(1)
	check("on from the last", 0, 0, 200, 600)
	sl.Join()
	check("the first has none before it", 0, 0, 200, 600)
	sl.Select(1)
	sl.Split()
	check("split", 2, 0, 200, 400, 600)
	sl.Nudge(-1000)
	check("not past the one before", 2, 0, 200, 201, 600)
	sl.Nudge(1000)
	check("not past the next", 2, 0, 200, 599, 600)
	sl.Join()
	check("joined", 1, 0, 200, 600)
	sl.Select(99)
	sl.Nudge(5000)
	check("not past the end", 2, 0, 200, 999)
	sl.Select(-1)
	sl.Nudge(-3)
	check("not before the start", 0, 0, 200, 999)
}

func TestExport(t *testing.T) {
	x := make([]float64, 1000)
	for i := range x {
		x[i] = float64(i) / 1000
	}
	whole := sample(x)
	sl := &Slicer{sample: whole, starts: []int{0, 200, 600}}
	dir := t.TempDir()
	paths, err := sl.Export(dir, "x_")
	if err != nil || !slices.Equal(paths, []string{filepath.Join(dir, "x_01.wav"), filepath.Join(dir, "x_02.wav"), filepath.Join(dir, "x_03.wav")}) {
		t.Fatal(paths, err)
	}
	var all []byte
	for _, p := range paths {
		s, err := OpenWAV(p)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, s.Data...)
	}
	if !slices.Equal(all, whole.Data) {
		t.Error("the slices together aren't the sample")
	}
	if _, err := sl.Export(filepath.Join(dir, "none"), "x"); err == nil {
		t.Error("wrote into a directory that isn't there")
	}
	if err := os.Remove(paths[0]); err != nil {
		t.Fatal(err)
	}
}

func TestTempo(t *testing.T) {
	for seconds, want := range map[float64]float64{2: 120, 4: 120, 3.2: 75, 2.4: 100, 24: 80, 0.3: 0, 300: 0, 0: 0} {
		sl := NewSlicer(sample(make([]float64, int(seconds*rate))))
		if got := sl.Tempo(); math.Abs(got-want) > 0.01 {
			t.Errorf("%v seconds are at %v BPM, want %v", seconds, got, want)
		}
	}
}
