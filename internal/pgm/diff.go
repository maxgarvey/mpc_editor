package pgm

import "fmt"

// Change is a byte that differs between two program files.
type Change struct {
	Offset int
	Field  string // what is there; see Describe
	A, B   byte
}

// Diff lists the bytes that differ, as far as both files go. With a JJOS program among them,
// the names are those of its layout.
func Diff(a, b []byte) []Change {
	in := layoutOf(a)
	if in != &jjos {
		in = layoutOf(b)
	}
	var out []Change
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			out = append(out, Change{i, in.describe(i), a[i], b[i]})
		}
	}
	return out
}

// PadName returns the name of a pad, such as "A1" or "D16".
func PadName(index int) string { return fmt.Sprintf("%c%d", 'A'+index/16, index%16+1) }

// Describe tells what is at an offset of a program with Akai's layout.
func Describe(offset int) string { return akai.describe(offset) }

func (l *layout) describe(offset int) string {
	switch {
	case offset < 0 || offset >= Size:
		return "outside the file"
	case offset < versionAt:
		return "header: file size"
	case offset < versionAt+nameSize:
		return "header: version"
	case offset < padsAt:
		return "header: unknown"
	case offset < notesAt:
		pad, at := (offset-padsAt)/padSize, (offset-padsAt)%padSize
		where := "pad " + PadName(pad)
		if at < l.layers*layerSize {
			where += fmt.Sprintf(" layer %d", at/layerSize+1)
			return fmt.Sprintf("%s: %s (+0x%02X)", where, l.nameAt(at%layerSize, Level, PlayMode), at)
		}
		return fmt.Sprintf("%s: %s (+0x%02X)", where, l.nameAt(at, Overlap, soundNumber), at)
	case offset < padsOfAt:
		return "pad→note table: pad " + PadName(offset-notesAt)
	case offset < changeAt:
		return fmt.Sprintf("note→pad table: note %d", offset-padsOfAt)
	case offset == changeAt:
		return "MIDI program change"
	case l.links == 0:
		return fmt.Sprintf("sliders of JJOS (0x%04X)", offset)
	case offset < linksAt+l.links*linkSize:
		at := (offset - linksAt) % linkSize
		return fmt.Sprintf("slider %d: %s (+0x%02X)", (offset-linksAt)/linkSize+1, l.nameAt(at, LinkedPad, DecayHigh), at)
	}
	return "end: unknown"
}

// nameAt names what is at an offset of a record that has the settings from first to last.
func (l *layout) nameAt(at int, first, last Field) string {
	if first == Level && at < nameSize {
		return "Sample name"
	}
	for f := first; f <= last; f++ {
		if c := l.cells[f]; at >= c.at && at < c.at+c.bytes {
			if c.guess {
				return f.String() + "?"
			}
			return f.String()
		}
	}
	switch {
	case first == Overlap && at == padOneAt || first == LinkedPad && at == linkOneAt:
		return "unknown, always 1"
	case first == Overlap && l == &akai && (at == padWordAt || at == padWordAt+1):
		// Akai's own programs have something here: often about layer 1's tune ÷ 10.
		return "unknown number"
	}
	return "unknown"
}
