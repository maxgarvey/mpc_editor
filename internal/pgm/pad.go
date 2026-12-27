package pgm

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Pad is one of a program's pads, with 0 for A1 and 63 for D16. It has no data of its own.
type Pad struct {
	of    *Program
	index int
}

// Pad returns a pad.
func (p *Program) Pad(index int) Pad {
	if index < 0 || index >= Pads {
		panic(fmt.Sprintf("pgm: there is no pad %d", index))
	}
	return Pad{p, index}
}

func (p Pad) record() []byte {
	from := padsAt + p.index*padSize
	return p.of.data[from : from+padSize]
}

// Index returns which pad it is.
func (p Pad) Index() int { return p.index }

// Get returns a setting of the pad, or 0 if the program's system doesn't have it.
func (p Pad) Get(f Field) int { return p.of.in.value(p.record(), belongs(f, Overlap, soundNumber)) }

// Set changes a setting of the pad. A value that doesn't fit changes nothing.
func (p Pad) Set(f Field, v int) error {
	return p.of.in.put(p.record(), belongs(f, Overlap, soundNumber), v)
}

// belongs stops the settings of a layer from being looked up in a pad, and the like.
func belongs(f, first, last Field) Field {
	if f < first || f > last {
		panic("pgm: " + f.String() + " is no setting of this")
	}
	return f
}

// Layers returns how many sounds the pad can have: 4, or 3 in a program of JJOS.
func (p Pad) Layers() int { return p.of.in.layers }

// Layer is one of a pad's sounds with its settings.
type Layer struct {
	pad   Pad
	index int
}

// Layer returns a layer, from 0.
func (p Pad) Layer(index int) Layer {
	if index < 0 || index >= p.Layers() {
		panic(fmt.Sprintf("pgm: there is no layer %d", index))
	}
	return Layer{p, index}
}

func (l Layer) record() []byte {
	return l.pad.record()[l.index*layerSize : (l.index+1)*layerSize]
}

// Sound returns the name of the layer's sound, or "" if it has none. The MPC deletes a sound
// by its name's first letter only, so what may follow a zero is nothing.
func (l Layer) Sound() string { return text(l.record()) }

// SetSound names the layer's sound, without an extension.
func (l Layer) SetSound(name string) error {
	if len(name) > nameSize {
		return fmt.Errorf("%q is longer than the %d letters the MPC has for a name", name, nameSize)
	}
	field := l.record()[:nameSize]
	clear(field[copy(field, name):])
	return nil
}

// Get returns a setting of the layer.
func (l Layer) Get(f Field) int { return l.pad.of.in.value(l.record(), belongs(f, Level, PlayMode)) }

// Set changes a setting of the layer. A value that doesn't fit changes nothing.
func (l Layer) Set(f Field, v int) error {
	return l.pad.of.in.put(l.record(), belongs(f, Level, PlayMode), v)
}

// Semitones returns how far the layer is tuned.
func (l Layer) Semitones() float64 { return float64(l.Get(Tune)) / 100 }

// SetSemitones tunes the layer by up to 36 semitones, in hundredths.
func (l Layer) SetSemitones(v float64) error {
	if math.IsNaN(v) || math.Abs(v) > 36 {
		return fmt.Errorf("tune goes from -36 to 36 semitones, not %v", v)
	}
	return l.Set(Tune, int(math.Round(v*100)))
}

// Velocities returns the softest and the hardest hit that play the layer.
func (l Layer) Velocities() (from, to int) { return l.Get(VelocityFrom), l.Get(VelocityTo) }

// SetVelocities changes both.
func (l Layer) SetVelocities(from, to int) error {
	was := l.Get(VelocityFrom)
	if err := l.Set(VelocityFrom, from); err != nil {
		return err
	}
	if err := l.Set(VelocityTo, to); err != nil {
		l.record()[l.pad.of.in.cells[VelocityFrom].at] = byte(was)
		return err
	}
	return nil
}

// OrderLayers puts the layers with these numbers first, in this order. All they have goes
// with them.
func (p Pad) OrderLayers(first []int) {
	was := slices.Clone(p.record()[:p.Layers()*layerSize])
	order := slices.Clone(first)
	for i := range p.Layers() {
		if !slices.Contains(first, i) {
			order = append(order, i)
		}
	}
	for to, from := range order {
		copy(p.Layer(to).record(), was[from*layerSize:])
	}
}

// Clear empties the pad, as in a new program of the same system. The note stays.
func (p Pad) Clear() {
	if p.of.IsJJOS() {
		copy(p.record(), jjosPad())
	} else {
		copy(p.record(), New().Pad(p.index).record())
	}
}

// Swap exchanges two pads, but not their notes. A Q-Link slider goes with its pad.
func (p *Program) Swap(a, b int) {
	x, y := p.Pad(a).record(), p.Pad(b).record()
	was := slices.Clone(x)
	copy(x, y)
	copy(y, was)
	for i := range p.Links() {
		switch link := p.Link(i); link.Get(LinkedPad) {
		case a + 1:
			_ = link.Set(LinkedPad, b+1)
		case b + 1:
			_ = link.Set(LinkedPad, a+1)
		}
	}
}

// NumberSounds updates the number that JJOS keeps beside the first sound of a pad: its place
// in the sorted list of the folder's sounds. What a wrong one does isn't known. Akai's
// programs have none.
func (p *Program) NumberSounds(sorted []string) {
	if p.in.cells[soundNumber].bytes == 0 {
		return
	}
	for i := range Pads {
		pad, place := p.Pad(i), 0
		if name := pad.Layer(0).Sound(); name != "" {
			place = 1 + slices.IndexFunc(sorted, func(s string) bool { return strings.EqualFold(s, name) })
		}
		if pad.Set(soundNumber, place) != nil {
			_ = pad.Set(soundNumber, 0)
		}
	}
}

// Link is a Q-Link slider.
type Link struct {
	of    *Program
	index int
}

// Links returns how many sliders can be set: 2, or none in a program of JJOS, where they are
// saved in a way that isn't understood yet.
func (p *Program) Links() int { return p.in.links }

// Link returns a slider, from 0.
func (p *Program) Link(index int) Link {
	if index < 0 || index >= p.Links() {
		panic(fmt.Sprintf("pgm: there is no slider %d", index))
	}
	return Link{p, index}
}

func (l Link) record() []byte {
	from := linksAt + l.index*linkSize
	return l.of.data[from : from+linkSize]
}

// Get returns a setting of the slider.
func (l Link) Get(f Field) int { return l.of.in.value(l.record(), belongs(f, LinkedPad, DecayHigh)) }

// Set changes a setting of the slider. A value that doesn't fit changes nothing.
func (l Link) Set(f Field, v int) error {
	return l.of.in.put(l.record(), belongs(f, LinkedPad, DecayHigh), v)
}

// Mark returns a byte of the pad that isn't understood and is 1 in all files saved by an MPC.
func (p Pad) Mark() byte { return p.record()[padOneAt] }

// SetMark changes it, to find out on an MPC what it does.
func (p Pad) SetMark(v byte) { p.record()[padOneAt] = v }

// Mark is the same for a slider.
func (l Link) Mark() byte { return l.record()[linkOneAt] }

// SetMark changes it.
func (l Link) SetMark(v byte) { l.record()[linkOneAt] = v }
