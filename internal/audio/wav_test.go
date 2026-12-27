package audio

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func testdataPath(name string) string {
	return filepath.Join("..", "..", "testdata", name)
}

func TestOpenWAV(t *testing.T) {
	s, err := OpenWAV(testdataPath("loop.wav"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Format != (Format{SampleRate: 44100, Channels: 1, BitsPerSample: 16}) || s.FrameLength != 169344 {
		t.Errorf("%+v, %d frames", s.Format, s.FrameLength)
	}
}

func TestChannels(t *testing.T) {
	s := &Sample{Format: Format{SampleRate: 44100, Channels: 2, BitsPerSample: 16}, FrameLength: 2, Data: []byte{1, 0, 0xFF, 0xFF, 0, 0x80, 0xFF, 0x7F}}
	if got := s.Channels(); !slices.Equal(got[0], []int{1, -32768}) || !slices.Equal(got[1], []int{-1, 32767}) {
		t.Error(got)
	}
	if got := s.mono(); !slices.Equal(got, []float64{0, -0.5}) {
		t.Error(got)
	}
}

func TestCut(t *testing.T) {
	s := &Sample{Format: Format{SampleRate: 44100, Channels: 1, BitsPerSample: 16}, FrameLength: 3, Data: []byte{1, 0, 2, 0, 3, 0}}
	for _, c := range []struct{ from, to, frames int }{{1, 2, 1}, {-5, 99, 3}, {2, 1, 0}, {9, 12, 0}} {
		if got := s.Cut(c.from, c.to); got.FrameLength != c.frames || len(got.Data) != 2*c.frames || got.Format != s.Format {
			t.Errorf("%+v gave %d frames", c, got.FrameLength)
		}
	}
	s.Cut(0, 3).Data[0] = 9
	if s.Data[0] != 1 {
		t.Error("the cut shares its bytes")
	}
}

func TestSaveAndReopen(t *testing.T) {
	s, err := OpenWAV(testdataPath("chh.wav"))
	if err != nil {
		t.Fatalf("OpenWAV: %v", err)
	}

	tmp := filepath.Join(t.TempDir(), "out.wav")
	if err := s.SaveWAV(tmp); err != nil {
		t.Fatalf("SaveWAV: %v", err)
	}

	info, err := os.Stat(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Error("saved file is empty")
	}

	s2, err := OpenWAV(tmp)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if s2.FrameLength != s.FrameLength {
		t.Errorf("reopened FrameLength = %d, want %d", s2.FrameLength, s.FrameLength)
	}
	if s2.Format.SampleRate != s.Format.SampleRate {
		t.Errorf("reopened SampleRate = %d, want %d", s2.Format.SampleRate, s.Format.SampleRate)
	}
}

func TestReadWAVHeader(t *testing.T) {
	format, frames, err := ReadWAVHeader(testdataPath("chh.wav"))
	if err != nil {
		t.Fatalf("ReadWAVHeader: %v", err)
	}
	if format.SampleRate != 44100 {
		t.Errorf("SampleRate = %d, want 44100", format.SampleRate)
	}
	if format.BitsPerSample != 16 {
		t.Errorf("BitsPerSample = %d, want 16", format.BitsPerSample)
	}

	// Header frame count must agree with a full decode.
	s, err := OpenWAV(testdataPath("chh.wav"))
	if err != nil {
		t.Fatal(err)
	}
	if frames != s.FrameLength {
		t.Errorf("header frames = %d, decoded frames = %d", frames, s.FrameLength)
	}
}

func TestReadWAVHeader_Missing(t *testing.T) {
	if _, _, err := ReadWAVHeader(testdataPath("does_not_exist.wav")); err == nil {
		t.Error("ReadWAVHeader on missing file should return an error")
	}
}
