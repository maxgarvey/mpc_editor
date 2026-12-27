package server

import (
	"context"
	"encoding/json"
	"path/filepath"

	"github.com/maxgarvey/mpc_editor/internal/pgm"
)

// PadInfo holds display data for a single pad in the grid.
type PadInfo struct {
	Index      int
	Name       string
	Selected   bool
	Display    int
	HasSample  bool
	LayerCount int
	Color      string // CSS color from sample catalog, "" if none
	IsLinked   bool   // true if at least one layer sample is a library copy
}

// padGridData builds template data for the pad grid.
// Pads are ordered top-to-bottom to match the MPC1000 physical layout:
// row 4 (pads 13-16) at top, row 1 (pads 1-4) at bottom.
func (s *Server) padGridData(ctx context.Context, bank int) map[string]any {
	colorMap := s.sampleColorMap(ctx)

	// Build library link map for the current program directory.
	var linkedMap map[string]string // copy_path → library_path
	var pgmDirPrefix string         // relative dir of the program + "/", "" at workspace root
	if s.session.FilePath != "" {
		pgmDir := filepath.Dir(s.session.FilePath)
		if relPgmDir, err := filepath.Rel(s.session.WorkspacePath, pgmDir); err == nil {
			if relPgmDir != "." {
				pgmDirPrefix = relPgmDir + "/"
			}
			linkedMap = s.sampleLinkedMap(ctx, pgmDirPrefix)
		}
	}

	start := bank * 16
	pads := make([]PadInfo, 16)
	for uiPos := range pads {
		// Map UI position to pad index: top row = pads 13-16, bottom row = pads 1-4.
		uiRow := uiPos / 4
		i := (3-uiRow)*4 + (uiPos % 4)
		idx := start + i
		name := s.session.PadName(idx)
		pad := s.session.Program.Pad(idx)
		layerCount := 0
		var padColor string
		var isLinked bool
		for j := range pad.Layers() {
			layerName := pad.Layer(j).Sound()
			if layerName != "" {
				layerCount++
				if padColor == "" {
					padColor = colorMap[sampleKey(layerName)]
				}
				if !isLinked && linkedMap != nil {
					if _, ok := linkedMap[pgmDirPrefix+layerName+".wav"]; ok {
						isLinked = true
					}
				}
			}
		}
		pads[uiPos] = PadInfo{
			Index:      idx,
			Name:       name,
			Selected:   idx == s.session.SelectedPad,
			Display:    i + 1,
			HasSample:  name != "",
			LayerCount: layerCount,
			Color:      padColor,
			IsLinked:   isLinked,
		}
	}

	return map[string]any{
		"Pads":        pads,
		"Bank":        bank,
		"BankLabel":   string(rune('A' + bank)),
		"SelectedPad": s.session.SelectedPad,
	}
}

// LayerInfo holds display data for a sample layer.
type LayerInfo struct {
	Index      int
	SampleName string
	Level      int
	Tuning     float64
	PlayMode   int
}

// envelopeJSON is what the player needs. Only JJOS programs have sustain and release.
func envelopeJSON(pad pgm.Pad, jjos bool) map[string]any {
	out := map[string]any{"attack": pad.Get(pgm.Attack), "decay": pad.Get(pgm.Decay), "decayMode": pad.Get(pgm.DecayFrom)}
	if jjos {
		out["sustain"], out["release"] = pad.Get(pgm.Sustain), pad.Get(pgm.Release)
	}
	return out
}

// padParamsData builds template data for the pad parameter panel.
func (s *Server) padParamsData() map[string]any {
	idx := s.session.SelectedPad
	pad := s.session.Program.Pad(idx)

	layers := make([]LayerInfo, pad.Layers())
	for i := range layers {
		l := pad.Layer(i)
		layers[i] = LayerInfo{
			Index:      i,
			SampleName: l.Sound(),
			Level:      l.Get(pgm.Level),
			Tuning:     l.Semitones(),
			PlayMode:   l.Get(pgm.PlayMode),
		}
	}

	layerCountTotal := 0
	for _, l := range layers {
		if l.SampleName != "" {
			layerCountTotal++
		}
	}

	embedLayers := make([]map[string]any, len(layers))
	for i, l := range layers {
		embedLayers[i] = map[string]any{
			"index":     l.Index,
			"level":     l.Level,
			"tuning":    l.Tuning,
			"playMode":  l.PlayMode,
			"hasSample": l.SampleName != "",
		}
	}
	embedData := map[string]any{
		"padIndex": idx,
		"layers":   embedLayers,
		"envelope": envelopeJSON(pad, s.session.Program.IsJJOS()),
		"filter1": map[string]any{
			"type":      pad.Get(pgm.Filter1),
			"freq":      pad.Get(pgm.Cutoff1),
			"resonance": pad.Get(pgm.Resonance1),
		},
		"mixer": map[string]any{
			"level": pad.Get(pgm.PadLevel),
			"pan":   pad.Get(pgm.Pan),
		},
	}
	padParamsJSON, _ := json.Marshal(embedData)

	return map[string]any{
		"PadIndex":        idx,
		"PadDisplay":      (idx % 16) + 1,
		"BankLabel":       string(rune('A' + idx/16)),
		"Layers":          layers,
		"LayerCountTotal": layerCountTotal,
		"VoiceOverlap":    pad.Get(pgm.Overlap),
		"MuteGroup":       pad.Get(pgm.MuteGroup),
		"MIDINote":        pad.Note(),
		"Attack":          pad.Get(pgm.Attack),
		"Decay":           pad.Get(pgm.Decay),
		"DecayMode":       pad.Get(pgm.DecayFrom),
		"JJOS":            s.session.Program.IsJJOS(),
		"Sustain":         pad.Get(pgm.Sustain),
		"Release":         pad.Get(pgm.Release),
		"Filter1Type":     pad.Get(pgm.Filter1),
		"Filter1Freq":     pad.Get(pgm.Cutoff1),
		"Filter1Res":      pad.Get(pgm.Resonance1),
		"Filter2Type":     pad.Get(pgm.Filter2),
		"Filter2Freq":     pad.Get(pgm.Cutoff2),
		"Filter2Res":      pad.Get(pgm.Resonance2),
		"MixerLevel":      pad.Get(pgm.PadLevel),
		"MixerPan":        pad.Get(pgm.Pan),
		"MixerOutput":     pad.Get(pgm.Output),
		"PadParamsJSON":   string(padParamsJSON),
	}
}
