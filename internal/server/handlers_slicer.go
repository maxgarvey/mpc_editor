package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/maxgarvey/mpc_editor/internal/audio"
	"github.com/maxgarvey/mpc_editor/internal/midi"
)

func (s *Server) handleSlicerPage(w http.ResponseWriter, r *http.Request) {
	data := s.slicerData()
	s.renderTemplate(w, "slicer_page.html", data)
}

func (s *Server) handleSlicerLoad(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path := s.resolvePath(r.FormValue("path"))
	if path == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}

	sample, err := audio.OpenWAV(path)
	if err != nil {
		http.Error(w, fmt.Sprintf("open WAV: %v", err), http.StatusBadRequest)
		return
	}

	s.session.Slicer = audio.NewSlicer(sample)
	s.session.SlicerPath = path

	s.session.Prefs.LastWAVPath = path
	if err := s.queries.UpdateAllPreferences(r.Context(), s.session.Prefs.ToDBParams()); err != nil {
		log.Printf("save preferences: %v", err)
	}

	data := s.slicerData()
	s.renderTemplate(w, "slicer.html", data)
}

func (s *Server) handleSlicerWaveform(w http.ResponseWriter, r *http.Request) {
	if s.session.Slicer == nil {
		http.Error(w, "no slicer active", http.StatusNotFound)
		return
	}

	buckets := parseIntParam(r, "width", 2000)
	if buckets < 100 {
		buckets = 100
	}
	if buckets > 4000 {
		buckets = 4000
	}

	slicer := s.session.Slicer
	channels := slicer.Sample().Channels()
	frameLen := slicer.Sample().FrameLength

	var chPeaks [][]audio.Peak
	for _, ch := range channels {
		chPeaks = append(chPeaks, audio.Peaks(ch, buckets))
	}

	type WaveformData struct {
		Channels    [][]audio.Peak `json:"channels"`
		Markers     []int          `json:"markers"`
		Selected    int            `json:"selected"`
		SampleRate  int            `json:"sampleRate"`
		FrameLength int            `json:"frameLength"`
		Sensitivity int            `json:"sensitivity"`
		Tempo       string         `json:"tempo"`
		Duration    string         `json:"duration"`
		MarkerCount int            `json:"markerCount"`
	}

	data := WaveformData{
		Channels:    chPeaks,
		Markers:     slicer.Starts(),
		Selected:    slicer.Selected(),
		SampleRate:  slicer.Sample().Format.SampleRate,
		FrameLength: frameLen,
		Sensitivity: slicer.Sensitivity(),
		Tempo:       formatTempo(slicer.Tempo()),
		Duration:    fmt.Sprintf("%.2fs", slicer.Seconds()),
		MarkerCount: slicer.Len(),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func (s *Server) handleSlicerSensitivity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.session.Slicer == nil {
		http.Error(w, "no slicer active", http.StatusNotFound)
		return
	}

	sens := parseIntParam(r, "sensitivity", audio.DefaultSensitivity)
	s.session.Slicer.SetSensitivity(sens)

	data := s.slicerData()
	s.renderTemplate(w, "slicer.html", data)
}

func (s *Server) handleSlicerMarker(w http.ResponseWriter, r *http.Request) {
	if s.session.Slicer == nil {
		http.Error(w, "no slicer active", http.StatusNotFound)
		return
	}

	slicer := s.session.Slicer

	// Parse action from URL: /slicer/marker/{action}
	action := strings.TrimPrefix(r.URL.Path, "/slicer/marker/")
	action = strings.TrimRight(action, "/")

	switch action {
	case "select":
		slicer.Select(parseIntParam(r, "index", 0))
	case "next":
		slicer.Step(1)
	case "prev":
		slicer.Step(-1)
	case "delete":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		slicer.Join()
	case "insert":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		slicer.Split()
	case "nudge":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		slicer.Nudge(parseIntParam(r, "ticks", 100))
	default:
		http.Error(w, "unknown marker action: "+action, http.StatusBadRequest)
		return
	}

	data := s.slicerData()
	s.renderTemplate(w, "slicer.html", data)
}

func (s *Server) handleSlicerExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.session.Slicer == nil {
		http.Error(w, "no slicer active", http.StatusNotFound)
		return
	}

	dir := r.FormValue("dir")
	if dir != "" {
		dir = s.resolvePath(dir)
	} else {
		// Default to same directory as the loaded WAV
		dir = filepath.Dir(s.session.SlicerPath)
	}
	prefix := r.FormValue("prefix")
	if prefix == "" {
		base := strings.TrimSuffix(filepath.Base(s.session.SlicerPath), filepath.Ext(s.session.SlicerPath))
		prefix = base + "_"
	}

	slicer := s.session.Slicer

	// Export WAV slices
	paths, err := slicer.Export(dir, prefix)
	if err != nil {
		http.Error(w, fmt.Sprintf("export slices: %v", err), http.StatusInternalServerError)
		return
	}

	// Export MIDI
	tempo := slicer.Tempo()
	if tempo > 0 {
		seq := midi.FromSlices(slicer.Starts(), slicer.Sample().FrameLength, slicer.Sample().Format.SampleRate, tempo)
		midiPath := filepath.Join(dir, prefix+"slices.mid")
		if err := seq.Save(midiPath); err != nil {
			http.Error(w, fmt.Sprintf("save MIDI: %v", err), http.StatusInternalServerError)
			return
		}
		paths = append(paths, midiPath)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"exported": len(paths),
		"dir":      dir,
		"files":    paths,
	})
}

// slicerData builds template data for the slicer page.
func (s *Server) slicerData() map[string]any {
	path := s.session.SlicerPath
	if path == "" {
		path = s.session.Prefs.LastWAVPath
	}
	data := map[string]any{
		"Active":    s.session.Slicer != nil,
		"Path":      path,
		"SampleDir": s.session.SampleDir,
	}

	if s.session.Slicer != nil {
		slicer := s.session.Slicer

		data["Sensitivity"] = slicer.Sensitivity()
		data["MarkerCount"] = slicer.Len()
		data["Selected"] = slicer.Selected()
		data["Duration"] = fmt.Sprintf("%.2fs", slicer.Seconds())
		data["Tempo"] = formatTempo(slicer.Tempo())
		data["FrameLength"] = slicer.Sample().FrameLength
		data["SampleRate"] = slicer.Sample().Format.SampleRate
		data["Channels"] = slicer.Sample().Format.Channels

		data["SelectedLocation"] = slicer.Starts()[slicer.Selected()]
	}

	return data
}

// formatTempo returns a human-readable BPM string, or empty if tempo is 0.
func formatTempo(tempo float64) string {
	if tempo > 0 {
		return fmt.Sprintf("%.2f BPM", tempo)
	}
	return ""
}
