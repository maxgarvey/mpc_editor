package pgm

// CopyFrom makes the pad like another one, of this or another program. It keeps its note.
//
// Within one system everything is copied, also what isn't understood. Between Akai's and
// JJOS's, only what both have is, and the rest is as on an empty pad.
func (p Pad) CopyFrom(src Pad) {
	if p.of.in == src.of.in {
		copy(p.record(), src.record())
		return
	}
	p.Clear()
	for i := range min(p.Layers(), src.Layers()) {
		to, from := p.Layer(i), src.Layer(i)
		_ = to.SetSound(from.Sound())
		_ = to.SetVelocities(from.Velocities())
		for _, f := range []Field{Level, Tune, PlayMode} {
			_ = to.Set(f, from.Get(f))
		}
	}
	for f := Overlap; f < soundNumber; f++ {
		switch f {
		case Decay, DecayFrom, Sustain, Release:
		default:
			_ = p.Set(f, src.Get(f)) // what is missing or doesn't fit stays as it was cleared
		}
	}
	for f, v := range translated(src) {
		_ = p.Set(f, v)
	}
}

// translated returns the envelope of a pad for the other system, the way JJOS itself does it
// when it loads one of Akai's programs. JJOS has no end to fade on a one-shot pad, so Akai's
// decay at the end is lost there; on a Note On pad it is the release.
func translated(src Pad) map[Field]int {
	decay := src.Get(Decay)
	if src.of.IsJJOS() {
		if src.Get(Sustain) == 0 {
			return map[Field]int{DecayFrom: FromStart, Decay: decay}
		}
		return map[Field]int{DecayFrom: FromEnd, Decay: src.Get(Release)}
	}
	switch {
	case src.Get(DecayFrom) == FromStart:
		return map[Field]int{Decay: decay, Sustain: 0, Release: 1}
	case src.Layer(0).Get(PlayMode) == NoteOn:
		return map[Field]int{Decay: 0, Sustain: 100, Release: decay}
	}
	return map[Field]int{Decay: 0, Sustain: 100, Release: 0}
}

// jjosPad is an empty pad of a new program made by JJOS2XL (testdata/jjos/NEWPGM.PGM). Only
// what isn't zero is listed, by its place. Some of it isn't understood.
func jjosPad() []byte {
	pad := make([]byte, padSize)
	for layer := range jjos.layers {
		pad[layer*layerSize+0x11], pad[layer*layerSize+0x13] = 80, 127
	}
	for at, v := range map[int]byte{
		0x49: 0x6D,
		0x69: 100, 0x6A: 20, 0x6B: 50, 0x6C: 30, 0x6D: 30, 0x6E: 40, 0x6F: 101,
		0x72: 100, 0x76: 100, 0x77: 10, 0x7A: 100, 0x7C: 36, 0x7D: 99, 0x7F: 10,
		0x82: 30, 0x8F: 100, 0x90: 50, 0x93: 33,
	} {
		pad[at] = v
	}
	return pad
}
