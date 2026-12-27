package midi

import (
	"bytes"
	"path/filepath"
	"slices"
	"testing"
)

func TestVarLen(t *testing.T) {
	tests := []struct {
		value int
		bytes []byte
	}{
		{0, []byte{0x00}},
		{127, []byte{0x7F}},
		{128, []byte{0x81, 0x00}},
		{8192, []byte{0xC0, 0x00}},
		{16383, []byte{0xFF, 0x7F}},
		{16384, []byte{0x81, 0x80, 0x00}},
	}
	for _, tt := range tests {
		encoded := encodeVarLen(tt.value)
		if !bytes.Equal(encoded, tt.bytes) {
			t.Errorf("encodeVarLen(%d) = %v, want %v", tt.value, encoded, tt.bytes)
		}
		decoded, n := decodeVarLen(tt.bytes)
		if decoded != tt.value || n != len(tt.bytes) {
			t.Errorf("decodeVarLen(%v) = %d (read %d), want %d (read %d)", tt.bytes, decoded, n, tt.value, len(tt.bytes))
		}
	}
}

func TestNewSequence(t *testing.T) {
	seq := NewSequence(96)
	if seq.PPQ != 96 {
		t.Errorf("PPQ = %d, want 96", seq.PPQ)
	}
	if len(seq.Events) != 0 {
		t.Error("new sequence should have no events")
	}
}

func TestAddNote(t *testing.T) {
	seq := NewSequence(96)
	seq.AddNote(0, 32, 60, 127)

	if len(seq.Events) != 2 {
		t.Fatalf("events = %d, want 2", len(seq.Events))
	}
	on := seq.Events[0]
	off := seq.Events[1]

	if on.Status != 0x90 || on.Key != 60 || on.Velocity != 127 || on.Tick != 0 {
		t.Errorf("NOTE_ON = %+v", on)
	}
	if off.Status != 0x80 || off.Key != 60 || off.Velocity != 127 || off.Tick != 32 {
		t.Errorf("NOTE_OFF = %+v", off)
	}
}

func TestFromSlices(t *testing.T) {
	// Two seconds at 120 BPM are four beats of 96 ticks.
	seq := FromSlices([]int{0, 22050, 66150}, 88200, 44100, 120)
	want := []Event{{0, 0x90, 35, 127}, {96, 0x80, 35, 127}, {96, 0x90, 36, 127}, {288, 0x80, 36, 127}, {288, 0x90, 37, 127}, {384, 0x80, 37, 127}}
	if !slices.Equal(seq.Events, want) || seq.PPQ != DefaultPPQ {
		t.Errorf("%+v", seq)
	}
	if n := len(FromSlices(make([]int, 200), 1, 44100, 120).Events); n != 2*(128-StartKey) {
		t.Errorf("%d events for more slices than notes", n)
	}
}

func TestWriteAndRead(t *testing.T) {
	seq := NewSequence(96)
	seq.AddNote(0, 32, 60, 127)
	seq.AddNote(96, 32, 61, 100)
	seq.AddNote(192, 32, 62, 80)

	var buf bytes.Buffer
	if err := seq.Write(&buf); err != nil {
		t.Fatalf("Write: %v", err)
	}

	// Verify MIDI header
	data := buf.Bytes()
	if string(data[:4]) != "MThd" {
		t.Error("missing MThd header")
	}
	if string(data[14:18]) != "MTrk" {
		t.Error("missing MTrk header")
	}

	// Parse it back
	parsed, err := ParseMIDI(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ParseMIDI: %v", err)
	}
	if parsed.PPQ != 96 {
		t.Errorf("parsed PPQ = %d, want 96", parsed.PPQ)
	}

	// Should have 6 events (3 notes × 2)
	if len(parsed.Events) != 6 {
		t.Fatalf("parsed events = %d, want 6", len(parsed.Events))
	}

	// Verify ticks
	expectedTicks := []int{0, 32, 96, 128, 192, 224}
	for i, ev := range parsed.Events {
		if ev.Tick != expectedTicks[i] {
			t.Errorf("event[%d] tick = %d, want %d", i, ev.Tick, expectedTicks[i])
		}
	}
}

func TestSaveAndReopen(t *testing.T) {
	seq := NewSequence(96)
	seq.AddNote(0, 32, 35, 127)
	seq.AddNote(97, 32, 36, 127)
	seq.AddNote(190, 32, 37, 127)

	path := filepath.Join(t.TempDir(), "test.mid")
	if err := seq.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	parsed, err := ReadMIDI(path)
	if err != nil {
		t.Fatalf("ReadMIDI: %v", err)
	}

	if parsed.PPQ != 96 {
		t.Errorf("PPQ = %d, want 96", parsed.PPQ)
	}
	if len(parsed.Events) != 6 {
		t.Fatalf("events = %d, want 6", len(parsed.Events))
	}
}

func TestParseMIDI_Malformed(t *testing.T) {
	cases := map[string][]byte{
		"empty":            {},
		"bad magic":        []byte("NOPE"),
		"truncated header": []byte("MThd\x00\x00\x00\x06\x00\x00"),
	}
	for name, data := range cases {
		if _, err := ParseMIDI(bytes.NewReader(data)); err == nil {
			t.Errorf("%s: ParseMIDI should return an error", name)
		}
	}
}

func TestReadMIDI_Missing(t *testing.T) {
	if _, err := ReadMIDI(filepath.Join(t.TempDir(), "missing.mid")); err == nil {
		t.Error("ReadMIDI on missing file should return an error")
	}
}
