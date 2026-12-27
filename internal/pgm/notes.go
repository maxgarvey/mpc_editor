package pgm

import (
	"bytes"
	"fmt"
)

// A file has two tables: the note of each pad, and the pad of each note. They should say the
// same, but where two pads share a note, only the second tells which of them plays.

func (p *Program) noteOfPad() []byte { return p.data[notesAt : notesAt+Pads] }
func (p *Program) padOfNote() []byte { return p.data[padsOfAt : padsOfAt+notes] }

// firstWith returns the lowest pad with this note, or nobody.
func (p *Program) firstWith(note int) byte {
	if i := bytes.IndexByte(p.noteOfPad(), byte(note)); i >= 0 {
		return byte(i)
	}
	return nobody
}

// PadForNote returns the pad that a note plays, or -1.
func (p *Program) PadForNote(note int) int {
	if note < 0 || note >= notes {
		return -1
	}
	pad := int(p.padOfNote()[note])
	if p.in.keepsTo > 0 {
		pad = note - p.in.keepsTo
	}
	if pad < 0 || pad >= Pads {
		return -1
	}
	return pad
}

// Note returns the note that plays the pad.
func (p Pad) Note() int {
	if first := p.of.in.keepsTo; first > 0 {
		return first + p.index
	}
	return int(p.of.noteOfPad()[p.index])
}

// SetNote gives the pad a note, which plays it from now on. Another pad with the pad's old
// note takes that over. JJOS fixes the notes of its pads, so there nothing happens.
func (p Pad) SetNote(note int) {
	if p.of.in.keepsTo > 0 || note < 0 || note >= notes {
		return
	}
	old := p.Note()
	p.of.noteOfPad()[p.index] = byte(note)
	players := p.of.padOfNote()
	if old < notes && int(players[old]) == p.index {
		players[old] = p.of.firstWith(old)
	}
	players[note] = byte(p.index)
}

// RepairNotes makes the second table agree with the first, as some editors write only that
// one. Entries that agree already stay; others get the lowest pad with the note, or none. It
// reports whether there was anything to repair.
func (p *Program) RepairNotes() bool {
	repaired := false
	of := p.noteOfPad()
	for note, pad := range p.padOfNote() {
		if pad < Pads && int(of[pad]) == note {
			continue
		}
		if right := p.firstWith(note); right != pad {
			p.padOfNote()[note], repaired = right, true
		}
	}
	return repaired
}

// PointNote writes one entry of the second table, and nothing else; pad 64 is none. The
// tables may then disagree: that is for trying things out on an MPC, not for editing.
func (p *Program) PointNote(note, pad int) error {
	if note < 0 || note >= notes || pad < 0 || pad > nobody {
		return fmt.Errorf("there is no note %d or no pad %d", note, pad)
	}
	p.padOfNote()[note] = byte(pad)
	return nil
}
