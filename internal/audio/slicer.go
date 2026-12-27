package audio

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
)

// DefaultSensitivity suits drum loops. More of it finds softer hits, too.
const DefaultSensitivity = 130

// Slicer cuts a sample into slices that follow each other without gaps. A slice goes from its
// start to the start of the next one, the last to the end.
type Slicer struct {
	sample      *Sample
	mono        []float64
	starts      []int // rising, never empty
	selected    int
	sensitivity int
}

// NewSlicer cuts a sample at its hits.
func NewSlicer(s *Sample) *Slicer {
	sl := &Slicer{sample: s, mono: s.mono()}
	sl.SetSensitivity(DefaultSensitivity)
	return sl
}

// Sample returns what is being cut.
func (sl *Slicer) Sample() *Sample { return sl.sample }

// Sensitivity returns the setting that found the hits.
func (sl *Slicer) Sensitivity() int { return sl.sensitivity }

// SetSensitivity looks for the hits again, which undoes changes made by hand.
func (sl *Slicer) SetSensitivity(v int) {
	sl.sensitivity = max(v, 1)
	sl.selected = 0
	sl.starts = findHits(sl.mono, sl.sample.Format.SampleRate, 1+85/float64(sl.sensitivity))
	// What comes before the first hit belongs to the first slice, so that nothing gets lost.
	if len(sl.starts) == 0 {
		sl.starts = []int{0}
	}
	sl.starts[0] = 0
}

// Len returns how many slices there are.
func (sl *Slicer) Len() int { return len(sl.starts) }

// Starts returns the first frame of every slice.
func (sl *Slicer) Starts() []int { return slices.Clone(sl.starts) }

// Selected returns the index of the selected slice.
func (sl *Slicer) Selected() int { return sl.selected }

// Select selects a slice, or the nearest there is.
func (sl *Slicer) Select(i int) { sl.selected = min(max(i, 0), len(sl.starts)-1) }

// Step selects a slice further on or back, around the ends.
func (sl *Slicer) Step(by int) {
	n := len(sl.starts)
	sl.selected = ((sl.selected+by)%n + n) % n
}

// end returns the frame after a slice.
func (sl *Slicer) end(i int) int {
	if i+1 < len(sl.starts) {
		return sl.starts[i+1]
	}
	return sl.sample.FrameLength
}

// Slice returns a slice as a sample.
func (sl *Slicer) Slice(i int) *Sample { return sl.sample.Cut(sl.starts[i], sl.end(i)) }

// Join joins the selected slice with the one before. The first one can't be.
func (sl *Slicer) Join() {
	if sl.selected == 0 {
		return
	}
	sl.starts = slices.Delete(sl.starts, sl.selected, sl.selected+1)
	sl.selected--
}

// Split halves the selected slice and selects the second half.
func (sl *Slicer) Split() {
	from, to := sl.starts[sl.selected], sl.end(sl.selected)
	if to-from < 2 {
		return
	}
	sl.selected++
	sl.starts = slices.Insert(sl.starts, sl.selected, from+(to-from)/2)
}

// Nudge moves the start of the selected slice, but not past its neighbours.
func (sl *Slicer) Nudge(frames int) {
	lowest := 0
	if sl.selected > 0 {
		lowest = sl.starts[sl.selected-1] + 1
	}
	highest := max(sl.end(sl.selected)-1, lowest)
	sl.starts[sl.selected] = min(max(sl.starts[sl.selected]+frames, lowest), highest)
}

// Seconds returns the length of the sample.
func (sl *Slicer) Seconds() float64 {
	return float64(sl.sample.FrameLength) / float64(sl.sample.Format.SampleRate)
}

// Tempo guesses the tempo of a loop from its length: it takes it for 1, 2, 4, 8 or 16 bars of
// four beats, whichever is from 70 to 140 BPM. It returns 0 for anything else.
func (sl *Slicer) Tempo() float64 {
	for beats := 4.0; beats <= 64; beats *= 2 {
		if bpm := beats * 60 / sl.Seconds(); bpm >= 70 && bpm < 140 {
			return bpm
		}
	}
	return 0
}

// Export writes the slices to dir as prefix01.wav and so on, and returns the paths.
func (sl *Slicer) Export(dir, prefix string) ([]string, error) {
	digits := max(2, len(fmt.Sprint(len(sl.starts))))
	paths := make([]string, len(sl.starts))
	var errs []error
	for i := range paths {
		paths[i] = filepath.Join(dir, fmt.Sprintf("%s%0*d.wav", prefix, digits, i+1))
		errs = append(errs, sl.Slice(i).SaveWAV(paths[i]))
	}
	return paths, errors.Join(errs...)
}

const (
	hop    = 256       // frames between two measurements of the level
	window = 4 * hop   // frames of one measurement
	before = 8         // measurements that a new one is compared with
	quiet  = 0.03      // of the loudest measurement; softer ones aren't hits
	block  = 64        // frames; how exactly the start of a hit is found
	apart  = 60. / 1e3 // seconds between two hits
)

// findHits returns the frames where the level rises by the given factor. It listens to the
// sound as it is and to its treble, as a hat over a long bass note only shows there.
func findHits(mono []float64, rate int, factor float64) []int {
	treble := make([]float64, len(mono))
	for i := 1; i < len(mono); i++ {
		treble[i] = mono[i] - mono[i-1]
	}
	var hits []int
	for _, sound := range [][]float64{mono, treble} {
		for _, i := range rises(levels(sound), factor) {
			hits = append(hits, attack(sound, i*hop))
		}
	}
	slices.Sort(hits)
	least := int(apart * float64(rate))
	kept := hits[:0]
	for _, h := range hits {
		if len(kept) == 0 || h-kept[len(kept)-1] >= least {
			kept = append(kept, h)
		}
	}
	return kept
}

// levels measures the loudness (RMS) from every hop on.
func levels(sound []float64) []float64 {
	out := make([]float64, len(sound)/hop)
	for i := range out {
		part := sound[i*hop : min(i*hop+window, len(sound))]
		sum := 0.
		for _, v := range part {
			sum += v * v
		}
		out[i] = math.Sqrt(sum / float64(len(part)))
	}
	return out
}

// rises returns the measurements that are the first to be louder than those before them.
func rises(level []float64, factor float64) (at []int) {
	if len(level) == 0 {
		return nil
	}
	floor := quiet * slices.Max(level)
	was := false
	for i, v := range level {
		mean := 0.
		if past := level[max(i-before, 0):i]; len(past) > 0 {
			for _, p := range past {
				mean += p / float64(len(past))
			}
		}
		is := v > floor && v > factor*mean
		if is && !was {
			at = append(at, i)
		}
		was = is
	}
	return at
}

// attack finds the start of a hit in the two windows from a frame on: the block whose peak
// rises most above the block before it. It goes back to where the wave crosses zero, so that
// the cut doesn't click.
func attack(sound []float64, from int) int {
	type step struct {
		at   int
		rise float64
	}
	last := 0.
	var steps []step
	for at := max(from-block, 0); at < min(from+2*window, len(sound)); at += block {
		part := sound[at:min(at+block, len(sound))]
		peak := max(slices.Max(part), -slices.Min(part))
		steps = append(steps, step{at, peak - last})
		last = peak
	}
	if from > 0 {
		steps = steps[1:] // the first was only there to compare with
	}
	if len(steps) == 0 {
		return from
	}
	at := slices.MaxFunc(steps, func(a, b step) int { return cmp.Compare(a.rise, b.rise) }).at
	for i := at; i > max(at-2*block, 0); i-- {
		if sound[i-1] <= 0 && sound[i] >= 0 || sound[i-1] >= 0 && sound[i] <= 0 {
			return i
		}
	}
	return at
}
