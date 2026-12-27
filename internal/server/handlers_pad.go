package server

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/maxgarvey/mpc_editor/internal/audio"
	"github.com/maxgarvey/mpc_editor/internal/pgm"
	"github.com/maxgarvey/mpc_editor/internal/samples"
)

func (s *Server) handlePadSelect(w http.ResponseWriter, r *http.Request) {
	// Extract pad index from /pad/{index}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/pad/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.Error(w, "pad index required", http.StatusBadRequest)
		return
	}

	idx, err := strconv.Atoi(parts[0])
	if err != nil || idx < 0 || idx >= 64 {
		http.Error(w, "invalid pad index", http.StatusBadRequest)
		return
	}

	s.session.SelectedPad = idx

	// Return pad params partial
	s.renderTemplate(w, "pad_params.html", s.padParamsData())
}

// padFields are the settings of a pad by their names in the form.
var padFields = map[string]pgm.Field{
	"voice_overlap": pgm.Overlap,
	"mute_group":    pgm.MuteGroup,
	"attack":        pgm.Attack,
	"decay":         pgm.Decay,
	"decay_mode":    pgm.DecayFrom,
	"sustain":       pgm.Sustain,
	"release":       pgm.Release,
	"filter1_type":  pgm.Filter1,
	"filter1_freq":  pgm.Cutoff1,
	"filter1_res":   pgm.Resonance1,
	"mixer_level":   pgm.PadLevel,
	"mixer_pan":     pgm.Pan,
	"mixer_output":  pgm.Output,
}

func (s *Server) handlePadParams(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "parse form: "+err.Error(), http.StatusBadRequest)
		return
	}
	idx := s.session.SelectedPad
	pad := s.session.Program.Pad(idx)

	// A value that is out of range, or that this kind of program doesn't have, changes nothing.
	for name, field := range padFields {
		if n, err := strconv.Atoi(r.FormValue(name)); err == nil {
			_ = pad.Set(field, n)
		}
	}
	if n, err := strconv.Atoi(r.FormValue("midi_note")); err == nil {
		pad.SetNote(n)
	}

	trigger := hxTriggerInvalidatePad(idx)
	if s.session.FilePath != "" {
		if err := saveProgram(s.session.Program, s.session.FilePath); err != nil {
			log.Printf("save program: %v", err)
		} else {
			trigger = hxTriggerInvalidatePadSaved(idx)
		}
	}

	w.Header().Set("HX-Trigger", trigger)
	s.renderTemplate(w, "pad_params.html", s.padParamsData())
}

func (s *Server) handleLayerUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "parse form: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Parse layer index from /pad/layer/{index}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/pad/layer/"), "/")
	if len(parts) == 0 {
		http.Error(w, "layer index required", http.StatusBadRequest)
		return
	}
	layerIdx, err := strconv.Atoi(parts[0])
	padIdx := s.session.SelectedPad
	if err != nil || layerIdx < 0 || layerIdx >= s.session.Program.Pad(padIdx).Layers() {
		http.Error(w, "invalid layer index", http.StatusBadRequest)
		return
	}

	layer := s.session.Program.Pad(padIdx).Layer(layerIdx)

	if _, ok := r.Form["sample_name"]; ok {
		name := r.FormValue("sample_name")
		if len(name) > 16 {
			name = name[:16]
		}
		_ = layer.SetSound(name)
		if name == "" {
			s.session.Samples.Put(padIdx, layerIdx, nil)
		} else {
			samples.Audible(s.session.Program.Pad(padIdx), layer)
			pgmDir := filepath.Dir(s.session.FilePath)

			// Find the source sample, then copy it to the program's directory.
			sampleLibrary := filepath.Join(s.session.WorkspacePath, "sample_library")
			ref := samples.Find(name, pgmDir, s.session.SampleDir, sampleLibrary, s.session.WorkspacePath)
			if ref.FilePath != "" {
				localPath := filepath.Join(pgmDir, name+".wav")
				if _, err := os.Stat(localPath); os.IsNotExist(err) {
					if err := audio.NormalizeWAVForMPC(ref.FilePath, localPath); err != nil {
						log.Printf("normalize sample %s: %v", name, err)
					} else {
						s.recordLibraryLinkIfApplicable(r.Context(), ref.FilePath, localPath)
					}
				}
				// Update ref to point to local copy.
				ref.FilePath = localPath
			}
			s.session.Samples.Put(padIdx, layerIdx, ref)
		}
	}
	if v := r.FormValue("level"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			_ = layer.Set(pgm.Level, n)
		}
	}
	if v := r.FormValue("tuning"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			_ = layer.SetSemitones(f)
		}
	}
	if v := r.FormValue("play_mode"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			_ = layer.Set(pgm.PlayMode, n)
		}
	}

	trigger := hxTriggerInvalidatePad(padIdx)
	if s.session.FilePath != "" {
		if err := saveProgram(s.session.Program, s.session.FilePath); err != nil {
			log.Printf("save program: %v", err)
		} else {
			trigger = hxTriggerInvalidatePadSaved(padIdx)
		}
	}

	w.Header().Set("HX-Trigger", trigger)
	s.renderTemplate(w, "pad_params.html", s.padParamsData())
}

func (s *Server) handlePadGrid(w http.ResponseWriter, r *http.Request) {
	bank := parseIntParam(r, "bank", s.session.SelectedPad/16)
	s.renderTemplate(w, "pad_grid.html", s.padGridData(r.Context(), bank))
}

func (s *Server) handlePadParamsPartial(w http.ResponseWriter, r *http.Request) {
	s.renderTemplate(w, "pad_params.html", s.padParamsData())
}
