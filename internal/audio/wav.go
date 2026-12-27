package audio

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// Format describes the audio format of a WAV file.
type Format struct {
	SampleRate    int // e.g., 44100
	Channels      int // 1=mono, 2=stereo
	BitsPerSample int // typically 16
}

// FrameSize returns the number of bytes per frame (channels * bitsPerSample/8).
func (f Format) FrameSize() int {
	return f.Channels * f.BitsPerSample / 8
}

// Sample holds decoded audio data from a WAV file.
type Sample struct {
	Format      Format
	FrameLength int    // number of frames (samples per channel)
	Data        []byte // raw PCM data
}

// OpenWAV reads a WAV file and returns a Sample.
func OpenWAV(path string) (*Sample, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open wav: %w", err)
	}
	defer f.Close() //nolint:errcheck // read-only file
	return ReadWAV(f)
}

// ReadWAV reads a WAV file from a reader.
func ReadWAV(r io.ReadSeeker) (*Sample, error) {
	// Read RIFF header
	var riffHeader [12]byte
	if _, err := io.ReadFull(r, riffHeader[:]); err != nil {
		return nil, fmt.Errorf("read RIFF header: %w", err)
	}
	if string(riffHeader[0:4]) != "RIFF" {
		return nil, fmt.Errorf("not a RIFF file")
	}
	if string(riffHeader[8:12]) != "WAVE" {
		return nil, fmt.Errorf("not a WAVE file")
	}

	var format Format
	var dataBytes []byte

	// Read chunks
	for {
		var chunkHeader [8]byte
		if _, err := io.ReadFull(r, chunkHeader[:]); err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				break
			}
			return nil, fmt.Errorf("read chunk header: %w", err)
		}
		chunkID := string(chunkHeader[0:4])
		chunkSize := binary.LittleEndian.Uint32(chunkHeader[4:8])

		switch chunkID {
		case "fmt ":
			if err := readFmtChunk(r, chunkSize, &format); err != nil {
				return nil, err
			}
		case "data":
			dataBytes = make([]byte, chunkSize)
			if _, err := io.ReadFull(r, dataBytes); err != nil {
				return nil, fmt.Errorf("read data chunk: %w", err)
			}
		default:
			// Skip unknown chunks
			if _, err := r.Seek(int64(chunkSize), io.SeekCurrent); err != nil {
				return nil, fmt.Errorf("skip chunk %q: %w", chunkID, err)
			}
		}

		// Chunks are word-aligned (pad byte if odd size)
		if chunkSize%2 != 0 {
			if _, err := r.Seek(1, io.SeekCurrent); err != nil {
				return nil, fmt.Errorf("seek past pad byte: %w", err)
			}
		}
	}

	if format.SampleRate == 0 {
		return nil, fmt.Errorf("no fmt chunk found")
	}
	if dataBytes == nil {
		return nil, fmt.Errorf("no data chunk found")
	}

	frameSize := format.FrameSize()
	frameLength := len(dataBytes) / frameSize

	return &Sample{
		Format:      format,
		FrameLength: frameLength,
		Data:        dataBytes,
	}, nil
}

func readFmtChunk(r io.Reader, size uint32, format *Format) error {
	data := make([]byte, size)
	if _, err := io.ReadFull(r, data); err != nil {
		return fmt.Errorf("read fmt chunk: %w", err)
	}

	audioFormat := binary.LittleEndian.Uint16(data[0:2])
	if audioFormat != 1 {
		return fmt.Errorf("unsupported audio format %d (only PCM=1 supported)", audioFormat)
	}

	format.Channels = int(binary.LittleEndian.Uint16(data[2:4]))
	format.SampleRate = int(binary.LittleEndian.Uint32(data[4:8]))
	format.BitsPerSample = int(binary.LittleEndian.Uint16(data[14:16]))

	return nil
}

// ReadWAVHeader reads only the format metadata and frame count from a WAV file
// without loading the PCM data into memory.
func ReadWAVHeader(path string) (Format, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return Format{}, 0, fmt.Errorf("open wav: %w", err)
	}
	defer f.Close() //nolint:errcheck // read-only file

	var riffHeader [12]byte
	if _, err := io.ReadFull(f, riffHeader[:]); err != nil {
		return Format{}, 0, fmt.Errorf("read RIFF header: %w", err)
	}
	if string(riffHeader[0:4]) != "RIFF" || string(riffHeader[8:12]) != "WAVE" {
		return Format{}, 0, fmt.Errorf("not a WAVE file")
	}

	var format Format
	var dataSize uint32

	for {
		var chunkHeader [8]byte
		if _, err := io.ReadFull(f, chunkHeader[:]); err != nil {
			break
		}
		chunkID := string(chunkHeader[0:4])
		chunkSize := binary.LittleEndian.Uint32(chunkHeader[4:8])

		switch chunkID {
		case "fmt ":
			if err := readFmtChunk(f, chunkSize, &format); err != nil {
				return Format{}, 0, err
			}
		case "data":
			dataSize = chunkSize
			// Don't read the data — just record the size and stop.
			if format.SampleRate > 0 {
				frameCount := int(dataSize) / format.FrameSize()
				return format, frameCount, nil
			}
			// fmt chunk hasn't been seen yet; skip data and keep looking.
			if _, err := f.Seek(int64(chunkSize), io.SeekCurrent); err != nil {
				return Format{}, 0, err
			}
		default:
			if _, err := f.Seek(int64(chunkSize), io.SeekCurrent); err != nil {
				return Format{}, 0, err
			}
		}

		if chunkSize%2 != 0 {
			if _, err := f.Seek(1, io.SeekCurrent); err != nil {
				break
			}
		}
	}

	if format.SampleRate == 0 {
		return Format{}, 0, fmt.Errorf("no fmt chunk found")
	}
	if dataSize == 0 {
		return Format{}, 0, fmt.Errorf("no data chunk found")
	}
	return format, int(dataSize) / format.FrameSize(), nil
}

// Channels returns the values of each channel of a 16-bit sample.
func (s *Sample) Channels() [][]int {
	out := make([][]int, s.Format.Channels)
	for c := range out {
		out[c] = make([]int, s.FrameLength)
		for i := range out[c] {
			if at := i*s.Format.FrameSize() + c*2; at+2 <= len(s.Data) {
				out[c][i] = int(int16(binary.LittleEndian.Uint16(s.Data[at:])))
			}
		}
	}
	return out
}

// mono returns the mean of the channels.
func (s *Sample) mono() []float64 {
	out := make([]float64, s.FrameLength)
	for _, ch := range s.Channels() {
		for i, v := range ch {
			out[i] += float64(v) / float64(s.Format.Channels)
		}
	}
	return out
}

// Cut returns a copy of the frames from one up to another, as far as there are any.
func (s *Sample) Cut(from, to int) *Sample {
	to = min(max(to, 0), s.FrameLength)
	from = min(max(from, 0), to)
	size := s.Format.FrameSize()
	return &Sample{Format: s.Format, FrameLength: to - from, Data: bytes.Clone(s.Data[from*size : to*size])}
}

// SaveWAV writes the sample as a WAV file.
func (s *Sample) SaveWAV(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create wav: %w", err)
	}
	defer f.Close() //nolint:errcheck // write error checked via WriteWAV
	return s.WriteWAV(f)
}

// WriteWAV writes the sample as a WAV to a writer.
func (s *Sample) WriteWAV(w io.Writer) error {
	frameSize := s.Format.FrameSize()
	dataSize := uint32(s.FrameLength * frameSize)
	fileSize := 36 + dataSize // RIFF header (12) + fmt chunk (24) + data header (8) + data - 8

	// RIFF header
	write := func(data interface{}) error { return binary.Write(w, binary.LittleEndian, data) }

	if _, err := w.Write([]byte("RIFF")); err != nil {
		return err
	}
	if err := write(fileSize); err != nil {
		return err
	}
	if _, err := w.Write([]byte("WAVE")); err != nil {
		return err
	}

	// fmt chunk
	if _, err := w.Write([]byte("fmt ")); err != nil {
		return err
	}
	if err := write(uint32(16)); err != nil { // chunk size
		return err
	}
	if err := write(uint16(1)); err != nil { // PCM format
		return err
	}
	if err := write(uint16(s.Format.Channels)); err != nil {
		return err
	}
	if err := write(uint32(s.Format.SampleRate)); err != nil {
		return err
	}
	byteRate := uint32(s.Format.SampleRate * frameSize)
	if err := write(byteRate); err != nil {
		return err
	}
	if err := write(uint16(frameSize)); err != nil { // block align
		return err
	}
	if err := write(uint16(s.Format.BitsPerSample)); err != nil {
		return err
	}

	// data chunk
	if _, err := w.Write([]byte("data")); err != nil {
		return err
	}
	if err := write(dataSize); err != nil {
		return err
	}
	if _, err := w.Write(s.Data[:dataSize]); err != nil {
		return err
	}

	return nil
}
