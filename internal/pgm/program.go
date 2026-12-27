// Package pgm reads and changes the program files (.pgm) of the MPC 1000 and 500, those of
// JJOS2XL included. A Program is the bytes of its file: what isn't understood stays as it is.
package pgm

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Program is a program file in memory.
type Program struct {
	data []byte
	in   *layout
}

// FirstNote is the note of pad A1 in a new program, as in one made by Akai's OS. JJOS2XL gives
// A1 to D16 the notes 36 to 99, also in a program that it loads.
const FirstNote = 35

// New makes an empty program with the settings that a new one has on the MPC.
func New() *Program {
	p := &Program{data: make([]byte, Size), in: &akai}
	binary.LittleEndian.PutUint32(p.data, Size)
	copy(p.data[versionAt:], akai.version)
	fresh := func(record []byte, from, to Field) {
		for f := from; f <= to; f++ {
			if akai.cells[f].bytes > 0 {
				_ = akai.put(record, f, fields[f].fresh) // fits, as a test makes sure
			}
		}
	}
	for n := range notes {
		p.data[padsOfAt+n] = nobody
	}
	for i := range Pads {
		pad := p.Pad(i)
		for k := range pad.Layers() {
			fresh(pad.Layer(k).record(), Level, PlayMode)
		}
		fresh(pad.record(), Overlap, EffectLevel)
		pad.record()[padOneAt] = 1
		pad.SetNote(FirstNote + i)
	}
	for i := range p.Links() {
		fresh(p.Link(i).record(), LinkedPad, DecayHigh)
		p.Link(i).record()[linkOneAt] = 1
		p.Link(i).record()[akai.cells[LinkedTo].at] = byte(i) // tune, then filter
	}
	return p
}

// most is how long a file may be to be read as a program.
const most = 1 << 20

// Open reads a program file. It changes nothing in it: see RepairNotes for stale tables.
func Open(path string) (*Program, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // only read
	data, err := io.ReadAll(io.LimitReader(f, most+1))
	if err != nil {
		return nil, err
	}
	if len(data) > most {
		return nil, errors.New("this file is too long for a program")
	}
	return Parse(data)
}

// Parse takes the bytes of a program file, which it keeps and changes in place. More bytes
// than expected stay at the end. A program from an unknown system is read as one of Akai's,
// the likeliest guess; Known tells.
func Parse(data []byte) (*Program, error) {
	if len(data) < Size {
		return nil, fmt.Errorf("the program is incomplete: %d of %d bytes", len(data), Size)
	}
	p := &Program{data: data, in: layoutOf(data)}
	if v := p.Version(); !strings.HasPrefix(v, "MPC") || !strings.Contains(v, " PGM ") {
		return nil, errors.New("this isn't an MPC program")
	}
	return p, nil
}

func layoutOf(data []byte) *layout {
	if len(data) >= padsAt && text(data[versionAt:]) == jjos.version {
		return &jjos
	}
	return &akai
}

// text reads a name, which ends at the first zero or after 16 bytes.
func text(field []byte) string {
	name, _, _ := strings.Cut(string(field[:nameSize]), "\x00")
	return name
}

// Version returns what the file says it is, such as "MPC1000 PGM 1.00".
func (p *Program) Version() string { return text(p.data[versionAt:]) }

// Known reports whether the version is one that was checked on an MPC.
func (p *Program) Known() bool { return p.Version() == p.in.version }

// IsJJOS reports whether JJOS2XL saved the program.
func (p *Program) IsJJOS() bool { return p.in == &jjos }

// Bytes returns the file. It isn't a copy.
func (p *Program) Bytes() []byte { return p.data }

// Clone returns a copy that can be changed on its own.
func (p *Program) Clone() *Program {
	return &Program{data: append([]byte(nil), p.data...), in: p.in}
}

// Save writes the file. A failure leaves the old one in place, never half a new one.
func (p *Program) Save(path string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".saving-*")
	if err != nil {
		return err
	}
	_, err = f.Write(p.data)
	err = errors.Join(err, f.Chmod(0o644), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}

// Change returns the MIDI program change that picks this program, or 0 for none.
func (p *Program) Change() int { return int(p.data[changeAt]) }

// SetChange sets it, from 0 to 128.
func (p *Program) SetChange(v int) error {
	if v < 0 || v > 128 {
		return fmt.Errorf("the program change goes from 0 to 128, not %d", v)
	}
	p.data[changeAt] = byte(v)
	return nil
}
