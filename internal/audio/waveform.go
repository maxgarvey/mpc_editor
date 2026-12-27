package audio

import "slices"

// Peak is the lowest and the highest value of a stretch of a wave.
type Peak struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// Peaks divides a wave into n stretches, to draw it that wide.
func Peaks(wave []int, n int) []Peak {
	if n <= 0 || len(wave) == 0 {
		return nil
	}
	out := make([]Peak, n)
	for i := range out {
		if part := wave[i*len(wave)/n : (i+1)*len(wave)/n]; len(part) > 0 {
			out[i] = Peak{slices.Min(part), slices.Max(part)}
		}
	}
	return out
}
