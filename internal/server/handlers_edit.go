package server

import (
	"errors"
	"log"
	"net/http"

	"github.com/maxgarvey/mpc_editor/internal/pgm"
)

// handleRemoveAllSamples clears all sample names from all pads/layers.
func (s *Server) handleRemoveAllSamples(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	prog := s.session.Program
	for i := 0; i < pgm.Pads; i++ {
		pad := prog.Pad(i)
		for j := range pad.Layers() {
			_ = pad.Layer(j).SetSound("")
		}
	}
	s.session.Samples.Clear()

	s.renderCurrentPGMDetail(w, r)
}

// handleChromaticLayout assigns consecutive MIDI notes to pads (B0, C1, C#1, ...).
func (s *Server) handleChromaticLayout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	prog := s.session.Program
	for i := 0; i < pgm.Pads; i++ {
		prog.Pad(i).SetNote(35 + i) // B0 = 35, C1 = 36, ...
	}

	s.renderCurrentPGMDetail(w, r)
}

// handleCopySettingsToAll copies the selected pad's parameters to all other pads.
// Excludes: sample name, tuning, MIDI note.
func (s *Server) handleCopySettingsToAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	prog := s.session.Program
	src := prog.Pad(s.session.SelectedPad)

	for i := range pgm.Pads {
		dst := prog.Pad(i)
		own := prog.Clone().Pad(i) // its sounds and their tuning stay
		dst.CopyFrom(src)
		for k := range dst.Layers() {
			err := errors.Join(dst.Layer(k).SetSound(own.Layer(k).Sound()), dst.Layer(k).SetSemitones(own.Layer(k).Semitones()))
			if err != nil {
				log.Printf("copy settings to pad %d: %v", i+1, err)
			}
		}
	}

	s.renderCurrentPGMDetail(w, r)
}

// handleProfileSwitch changes the active MPC profile.
func (s *Server) handleProfileSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	s.session.Prefs.Profile = knownProfile(r.FormValue("profile"))
	if err := s.queries.UpdateAllPreferences(r.Context(), s.session.Prefs.ToDBParams()); err != nil {
		log.Printf("save preferences: %v", err)
	}

	w.Header().Set("HX-Redirect", "/")
	w.WriteHeader(http.StatusOK)
}
