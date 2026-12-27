package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/maxgarvey/mpc_editor/internal/db"
	"github.com/maxgarvey/mpc_editor/internal/pgm"
	"github.com/maxgarvey/mpc_editor/internal/seq"
)

// sessionPgmRelPath returns the workspace-relative path of the currently loaded session program,
// or "" if no program is loaded or the path cannot be made relative.
func (s *Server) sessionPgmRelPath() string {
	if s.session.FilePath == "" || s.session.Program == nil {
		return ""
	}
	if rel, err := filepath.Rel(s.session.WorkspacePath, s.session.FilePath); err == nil {
		return rel
	}
	return ""
}

// loadProgramFor loads the program at pgmRelPath (workspace-relative), falling back to the
// session program when pgmRelPath is empty or the file cannot be opened.
func (s *Server) loadProgramFor(pgmRelPath string) *pgm.Program {
	if pgmRelPath != "" {
		if p, err := openProgram(s.resolvePath(pgmRelPath)); err == nil {
			return p
		}
	}
	return s.session.Program
}

// mappedPads says how many pads are looked up by their own notes. The others take the
// chromatic default, which is right for Akai's layout but one off for JJOS.
func mappedPads(prog *pgm.Program) int {
	if prog.IsJJOS() {
		return pgm.Pads
	}
	return min(pgm.Pads, 16)
}

// noteToPadMapFor builds a MIDI note → pad index map using the selected or session program.
func (s *Server) noteToPadMapFor(pgmRelPath string) map[int]int {
	prog := s.loadProgramFor(pgmRelPath)
	if prog == nil {
		return nil
	}
	m := make(map[int]int, pgm.Pads)
	for i := range mappedPads(prog) {
		note := prog.Pad(i).Note()
		if note == 0 {
			note = 35 + i // uninitialized pad → chromatic default
		}
		m[note] = i
	}
	return m
}

// padSampleNamesSlice returns the first non-empty layer sample name for the first n pads
// of the program at pgmRelPath. Returns empty names if pgmRelPath is "" or unreadable.
func (s *Server) padSampleNamesSlice(pgmRelPath string, n int) []string {
	names := make([]string, n)
	if pgmRelPath == "" {
		return names
	}
	prog, _ := openProgram(s.resolvePath(pgmRelPath))
	if prog == nil {
		return names
	}
	for i := range min(pgm.Pads, n) {
		pad := prog.Pad(i)
		for j := range pad.Layers() {
			if name := pad.Layer(j).Sound(); name != "" {
				names[i] = name
				break
			}
		}
	}
	return names
}

func (s *Server) allPadSampleNames(pgmRelPath string) []string {
	return s.padSampleNamesSlice(pgmRelPath, 64)
}

// allPadColors returns a CSS color string for each of the 64 pads of the program
// at pgmRelPath. Entry is "" when the pad has no assigned color.
func (s *Server) allPadColors(ctx context.Context, pgmRelPath string) []string {
	colors := make([]string, 64)
	if pgmRelPath == "" {
		return colors
	}
	prog, _ := openProgram(s.resolvePath(pgmRelPath))
	if prog == nil {
		return colors
	}
	colorMap := s.sampleColorMap(ctx)
	if len(colorMap) == 0 {
		return colors
	}
	for i := range min(pgm.Pads, 64) {
		pad := prog.Pad(i)
		for j := range pad.Layers() {
			name := pad.Layer(j).Sound()
			if name != "" {
				if css := colorMap[sampleKey(name)]; css != "" {
					colors[i] = css
					break
				}
			}
		}
	}
	return colors
}

func (s *Server) padSampleNames(pgmRelPath string) [16]string {
	var arr [16]string
	copy(arr[:], s.padSampleNamesSlice(pgmRelPath, 16))
	return arr
}

// padToNote returns the MIDI note for a Bank A pad using the selected or session program,
// falling back to the chromatic default (padIndex + 35).
func (s *Server) padToNote(padIndex int, pgmRelPath string) byte {
	prog := s.loadProgramFor(pgmRelPath)
	if prog != nil && padIndex < pgm.Pads {
		if note := prog.Pad(padIndex).Note(); note != 0 {
			return byte(note)
		}
	}
	return byte(padIndex + 35)
}

// padForNoteFunc returns a closure mapping MIDI note → Bank A pad index (0-15)
// using the selected or session program, with chromatic fallback.
func (s *Server) padForNoteFunc(pgmRelPath string) func(note byte) int {
	prog := s.loadProgramFor(pgmRelPath)
	if prog != nil {
		m := make(map[byte]int, 16)
		for i := range mappedPads(prog) {
			note := prog.Pad(i).Note()
			if note == 0 {
				note = 35 + i // uninitialized pad → chromatic default
			}
			m[byte(note)] = i
		}
		return func(note byte) int {
			if idx, ok := m[note]; ok {
				return idx
			}
			if idx := int(note) - 35; idx >= 0 && idx < 64 {
				return idx
			}
			return 0
		}
	}
	return func(note byte) int {
		if idx := int(note) - 35; idx >= 0 && idx < 64 {
			return idx
		}
		return 0
	}
}

// handleSequenceEventEdit applies a single edit (toggle/move/update) to a sequence
// and re-renders the grid partial.
func (s *Server) handleSequenceEventEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "parse form: "+err.Error(), http.StatusBadRequest)
		return
	}

	seqPath := s.resolvePath(r.FormValue("path"))
	if seqPath == "" {
		http.Error(w, "path required", http.StatusBadRequest)
		return
	}
	pgmRelPath := r.FormValue("pgm")
	action := r.FormValue("action")

	sequence, err := seq.Open(seqPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	gp, tsig, division, meter := gridParamsFor(r, sequence)

	padForNote := s.padForNoteFunc(pgmRelPath)

	// tickForBarStep converts a 1-indexed display bar and 0-indexed step to a sequence tick.
	tickForBarStep := func(bar, step int) uint32 {
		if bar < 1 {
			bar = 1
		}
		return uint32((bar-1)*gp.TicksPerBar) + uint32(step*gp.TicksPerStep)
	}

	padToNoteFn := func(pad int) byte { return s.padToNote(pad, pgmRelPath) }

	switch action {
	case "toggle":
		bar := parseIntParam(r, "bar", 1)
		padIndex := parseIntParam(r, "pad", 0)
		step := parseIntParam(r, "step", 0)
		velocity := parseIntParam(r, "velocity", 100)
		duration := parseIntParam(r, "duration", 23)
		targetTick := tickForBarStep(bar, step)
		if rawTick := parseIntParam(r, "tick", -1); rawTick >= 0 {
			targetTick = uint32(rawTick)
		}
		sequence.Events = seqToggle(sequence.Events, targetTick, padIndex,
			s.padToNote(padIndex, pgmRelPath), velocity, duration, padForNote)

	case "move":
		fromTick := tickForBarStep(parseIntParam(r, "from_bar", 1), parseIntParam(r, "from_step", 0))
		toTick := tickForBarStep(parseIntParam(r, "to_bar", 1), parseIntParam(r, "to_step", 0))
		if raw := parseIntParam(r, "from_tick", -1); raw >= 0 {
			fromTick = uint32(raw)
		}
		if raw := parseIntParam(r, "to_tick", -1); raw >= 0 {
			toTick = uint32(raw)
		}
		toPad := parseIntParam(r, "to_pad", 0)
		sequence.Events = seqMove(sequence.Events,
			fromTick, parseIntParam(r, "from_pad", 0),
			toTick, toPad, s.padToNote(toPad, pgmRelPath),
			padForNote)

	case "delete":
		targetTick := tickForBarStep(parseIntParam(r, "bar", 1), parseIntParam(r, "step", 0))
		sequence.Events = seqDelete(sequence.Events, targetTick, parseIntParam(r, "pad", 0), padForNote)

	case "update":
		targetTick := tickForBarStep(parseIntParam(r, "bar", 1), parseIntParam(r, "step", 0))
		sequence.Events = seqUpdate(sequence.Events, targetTick, parseIntParam(r, "pad", 0),
			parseIntParam(r, "velocity", 100), parseIntParam(r, "duration", 23), padForNote)

	case "multi_delete":
		targets, err := parseMultiTargets(r)
		if err != nil {
			http.Error(w, "events: "+err.Error(), http.StatusBadRequest)
			return
		}
		sequence.Events = seqMultiDelete(sequence.Events, targets, gp.TicksPerStep, padForNote)

	case "multi_move":
		targets, err := parseMultiMoveTargets(r)
		if err != nil {
			http.Error(w, "events: "+err.Error(), http.StatusBadRequest)
			return
		}
		sequence.Events = seqMultiMove(sequence.Events, targets, gp.TicksPerStep, padForNote, padToNoteFn)

	case "multi_update":
		targets, err := parseMultiTargets(r)
		if err != nil {
			http.Error(w, "events: "+err.Error(), http.StatusBadRequest)
			return
		}
		sequence.Events = seqMultiUpdate(sequence.Events, targets, gp.TicksPerStep,
			parseIntParam(r, "velocity", 100), parseIntParam(r, "duration", 23), padForNote)

	case "quantize":
		qTicks := max(parseIntParam(r, "quantize_ticks", seq.TicksPerStep), 1)
		sourceTick := tickForBarStep(parseIntParam(r, "bar", 1), parseIntParam(r, "step", 0))
		sequence.Events = seqQuantizeOne(sequence.Events, sourceTick, parseIntParam(r, "pad", 0), qTicks, padForNote)

	case "multi_quantize":
		targets, err := parseMultiTargets(r)
		if err != nil {
			http.Error(w, "events: "+err.Error(), http.StatusBadRequest)
			return
		}
		qTicks := max(parseIntParam(r, "quantize_ticks", seq.TicksPerStep), 1)
		sequence.Events = seqMultiQuantize(sequence.Events, targets, gp.TicksPerStep, qTicks, padForNote)

	default:
		http.Error(w, "unknown action: "+action, http.StatusBadRequest)
		return
	}

	if err := seq.WriteEvents(seqPath, sequence); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Re-open to confirm round-trip.
	sequence, err = seq.Open(seqPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	grid := seq.BuildGrid(sequence, s.noteToPadMapFor(pgmRelPath), gp)
	names := s.padSampleNames(pgmRelPath)
	for i := range grid.BankAPadRows {
		grid.BankAPadRows[i].SampleName = names[i]
	}

	data := SequenceViewData{
		Path:      seqPath,
		FileName:  filepath.Base(seqPath),
		BPM:       sequence.BPM,
		Bars:      sequence.Bars,
		Loop:      sequence.Loop,
		Version:   sequence.Version,
		Grid:      grid,
		PadColors: s.padColorsFor(r.Context(), pgmRelPath),
		PGMPath:   pgmRelPath,
		PGMFiles:  s.pgmFilesInWorkspace(),
		TSig:      tsig,
		Division:  division,
		MeterNote: meter,
	}
	s.renderTemplate(w, "sequence_grid.html", data)
}

// quantizeTick rounds tick to the nearest multiple of qTicks.
func quantizeTick(tick uint32, qTicks int) uint32 {
	q := uint32(qTicks)
	return uint32(math.Round(float64(tick)/float64(q))) * q
}

// pgmFilesInWorkspace returns the workspace-relative paths of all PGM files in the catalog.
func (s *Server) pgmFilesInWorkspace() []string {
	files, err := s.queries.ListFilesByType(context.Background(), "pgm")
	if err != nil {
		return nil
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	return paths
}

// SequenceViewData holds template data for the sequence step grid page.
type SequenceViewData struct {
	Path      string
	FileName  string // base name only, e.g. "Sequence01.SEQ"
	Error     string
	BPM       float64
	Bars      int
	Loop      bool
	Version   string
	Grid      *seq.StepGrid
	FileID    int64
	Tags      []db.FileTag
	OOBSwap   bool       // true when this data is used for an HTMX out-of-band swap
	PadColors [16]string // CSS colors indexed by Bank A pad index (0-15), "" if none
	PGMPath   string     // currently selected program for note mapping
	PGMFiles  []string   // all PGM files in workspace for the picker
	TSig      string     // time signature, e.g. "4_4"
	Division  string     // step division in ticks, e.g. "24" for 16th notes
	MeterNote string     // non-empty when the sequence changes time signature part-way
}

// padColorsFor builds a [16]string of CSS colors for Bank A pads of the program at pgmRelPath.
func (s *Server) padColorsFor(ctx context.Context, pgmRelPath string) [16]string {
	var colors [16]string
	prog := s.loadProgramFor(pgmRelPath)
	if prog == nil {
		return colors
	}
	colorMap := s.sampleColorMap(ctx)
	if len(colorMap) == 0 {
		return colors
	}
	for i := range min(pgm.Pads, 16) {
		pad := prog.Pad(i)
		for j := range pad.Layers() {
			name := pad.Layer(j).Sound()
			if name != "" {
				if css := colorMap[sampleKey(name)]; css != "" {
					colors[i] = css
					break
				}
			}
		}
	}
	return colors
}

// gridParamsFor picks the grid's time signature and step division.
// An explicit "tsig" form value wins; otherwise the time signature comes from
// the length of the sequence's first bar in its clock map (4/4 if it matches
// none of the editor's choices). It returns the params, the tsig and division
// strings for the template, and a note to show when the sequence changes time
// signature part-way (the grid can only draw one).
func gridParamsFor(r *http.Request, sequence *seq.Sequence) (gp seq.GridParams, tsig, division, note string) {
	tsig = r.FormValue("tsig")
	if tsig == "" && sequence != nil {
		tsig = seq.TimeSignatureForBarTicks(sequence.BarLength(1))
	}
	if tsig == "" {
		tsig = "4_4"
	}
	var num, denom int
	if _, err := fmt.Sscanf(tsig, "%d_%d", &num, &denom); err != nil || num < 1 || denom < 1 {
		num, denom, tsig = 4, 4, "4_4"
	}
	division = r.FormValue("division")
	if division == "" {
		division = "24"
	}
	divTicks, err := strconv.Atoi(division)
	if err != nil || divTicks < 1 {
		divTicks, division = seq.TicksPerStep, "24"
	}
	return seq.NewGridParams(num, denom, divTicks), tsig, division, meterNote(sequence)
}

// meterNote describes the time signature changes in a mixed-meter sequence,
// or returns "" when every bar has the same length.
func meterNote(sequence *seq.Sequence) string {
	if sequence == nil {
		return ""
	}
	changes := sequence.MeterChanges()
	if len(changes) < 2 {
		return ""
	}
	parts := make([]string, len(changes))
	for i, c := range changes {
		name := strings.Replace(seq.TimeSignatureForBarTicks(c.Ticks), "_", "/", 1)
		if name == "" {
			name = fmt.Sprintf("%d ticks", c.Ticks)
		}
		parts[i] = fmt.Sprintf("bar %d %s", c.Bar, name)
	}
	return "Time signature changes (" + strings.Join(parts, ", ") +
		"). The grid shows a single time signature, so its bar lines stop matching the MPC's after the first change; note positions are still exact."
}

func (s *Server) handleSequencePage(w http.ResponseWriter, r *http.Request) {
	path := s.resolvePath(r.FormValue("path"))
	if path == "" {
		s.renderTemplate(w, "sequence_page.html", SequenceViewData{Error: "path is required"})
		return
	}

	sequence, err := seq.Open(path)
	if err != nil {
		s.renderTemplate(w, "sequence_page.html", SequenceViewData{
			Path:  path,
			Error: err.Error(),
		})
		return
	}

	pgmRelPath := r.FormValue("pgm")
	gp, tsig, division, meter := gridParamsFor(r, sequence)
	grid := seq.BuildGrid(sequence, s.noteToPadMapFor(pgmRelPath), gp)
	names := s.padSampleNames(pgmRelPath)
	for i := range grid.BankAPadRows {
		grid.BankAPadRows[i].SampleName = names[i]
	}

	data := SequenceViewData{
		Path:      path,
		FileName:  filepath.Base(path),
		BPM:       sequence.BPM,
		Bars:      sequence.Bars,
		Loop:      sequence.Loop,
		Version:   sequence.Version,
		Grid:      grid,
		PadColors: s.padColorsFor(r.Context(), pgmRelPath),
		PGMPath:   pgmRelPath,
		PGMFiles:  s.pgmFilesInWorkspace(),
		TSig:      tsig,
		Division:  division,
		MeterNote: meter,
	}

	// If HTMX request, render just the grid partial.
	if r.Header.Get("HX-Request") == "true" {
		s.renderTemplate(w, "sequence_grid.html", data)
		return
	}

	s.renderTemplate(w, "sequence_page.html", data)
}

// sequenceEventJSON is one note event for the JSON playback endpoint.
type sequenceEventJSON struct {
	Step          int    `json:"step"`
	Track         int    `json:"track"`
	Note          int    `json:"note"`
	PadIndex      int    `json:"padIndex"`
	Velocity      int    `json:"velocity"`
	DurationSteps int    `json:"durationSteps"`
	Tick          int    `json:"tick"`                // exact tick offset from range start
	DurationTicks int    `json:"durationTicks"`       // exact duration in ticks
	Variation     string `json:"variation,omitempty"` // Note Variation label, e.g. "Tune +90"
}

// sequenceEventsResponse is the JSON payload for /sequence/events.
type sequenceEventsResponse struct {
	BPM            float64             `json:"bpm"`
	StepsPerBar    int                 `json:"stepsPerBar"`
	TicksPerStep   int                 `json:"ticksPerStep"`
	BeatsPerBar    int                 `json:"beatsPerBar"`
	Bars           int                 `json:"bars"`
	CurrentBar     int                 `json:"currentBar"`
	TotalTicks     int                 `json:"totalTicks"`
	Events         []sequenceEventJSON `json:"events"`
	PadSampleNames []string            `json:"padSampleNames,omitempty"`
	PadColors      []string            `json:"padColors,omitempty"`
}

func (s *Server) handleSequenceEvents(w http.ResponseWriter, r *http.Request) {
	path := s.resolvePath(r.FormValue("path"))
	if path == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}

	sequence, err := seq.Open(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	gp, _, _, _ := gridParamsFor(r, sequence)

	// bar=0 means "all bars"; any other value plays that specific bar only.
	bar := parseIntParam(r, "bar", 0)
	fileTotalTicks := sequence.TotalTicks()
	displayBars := fileTotalTicks / gp.TicksPerBar
	if fileTotalTicks%gp.TicksPerBar != 0 {
		displayBars++
	}
	if bar < 0 || bar > displayBars {
		bar = 0
	}

	noteToPad := s.noteToPadMapFor(r.FormValue("pgm"))
	padForNote := func(note int) int {
		if noteToPad != nil {
			if idx, ok := noteToPad[note]; ok {
				return idx
			}
		}
		// Chromatic fallback: MPC default assigns note 35=A1, 36=A2, ... 98=D16.
		if idx := note - 35; idx >= 0 && idx < 64 {
			return idx
		}
		return 0
	}

	var tickStart, tickEnd uint32
	if bar == 0 {
		tickStart = 0
		tickEnd = uint32(fileTotalTicks)
	} else {
		tickStart = uint32((bar - 1) * gp.TicksPerBar)
		tickEnd = tickStart + uint32(gp.TicksPerBar)
	}

	var events []sequenceEventJSON
	for _, ev := range sequence.Events {
		if !ev.IsNote() {
			continue
		}
		if ev.Tick < tickStart || ev.Tick >= tickEnd {
			continue
		}
		// When playing all bars, step is the global step index across the whole sequence.
		// When playing a single bar, step is the 0-indexed step within that bar.
		step := int(ev.Tick-tickStart) / gp.TicksPerStep
		durSteps := max(int(ev.Duration)/gp.TicksPerStep, 1)
		events = append(events, sequenceEventJSON{
			Step:          step,
			Track:         ev.Track,
			Note:          int(ev.Note),
			PadIndex:      padForNote(int(ev.Note)),
			Velocity:      int(ev.Velocity),
			DurationSteps: durSteps,
			Tick:          int(ev.Tick - tickStart),
			DurationTicks: int(ev.Duration),
			Variation:     seq.VariationLabel(ev.VariationType, ev.VariationValue),
		})
	}

	resp := sequenceEventsResponse{
		BPM:            sequence.BPM,
		StepsPerBar:    gp.StepsPerBar,
		TicksPerStep:   gp.TicksPerStep,
		BeatsPerBar:    gp.BeatsPerBar,
		Bars:           displayBars,
		CurrentBar:     bar,
		TotalTicks:     int(tickEnd - tickStart),
		Events:         events,
		PadSampleNames: s.allPadSampleNames(r.FormValue("pgm")),
		PadColors:      s.allPadColors(r.Context(), r.FormValue("pgm")),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleSequenceUpdate(w http.ResponseWriter, r *http.Request) {
	path := s.resolvePath(r.FormValue("path"))
	if path == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}

	sequence, err := seq.Open(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	newBPM := sequence.BPM
	if v, err := strconv.ParseFloat(r.FormValue("bpm"), 64); err == nil && v >= 20 && v <= 300 {
		newBPM = v
	}
	newBars := sequence.Bars
	if v, err := strconv.Atoi(r.FormValue("bars")); err == nil && v >= 1 && v <= 999 {
		newBars = v
	}

	// Resolve catalog entry unconditionally so we can return updated tags.
	var fileID int64
	workspace := s.session.WorkspacePath
	if relPath, err2 := filepath.Rel(workspace, path); err2 == nil {
		if f, err2 := s.queries.GetFileByPath(r.Context(), relPath); err2 == nil {
			fileID = f.ID
		}
	}

	if newBPM != sequence.BPM || newBars != sequence.Bars {
		if err := seq.PatchFile(path, newBPM, newBars); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// Re-read the patched file so our in-memory state matches disk exactly.
		if s2, err2 := seq.Open(path); err2 == nil {
			sequence = s2
		} else {
			sequence.BPM = newBPM
			sequence.Bars = newBars
		}
		// Update DB catalog and auto-tags.
		if fileID != 0 {
			_ = s.queries.UpsertSeqMeta(r.Context(), db.UpsertSeqMetaParams{
				FileID:  fileID,
				Bpm:     sequence.BPM,
				Bars:    int64(sequence.Bars),
				Version: sequence.Version,
			})
			_ = s.queries.RemoveAutoTags(r.Context(), fileID)
			if sequence.BPM > 0 {
				_ = s.queries.AddFileTag(r.Context(), db.AddFileTagParams{
					FileID: fileID, TagKey: "bpm",
					TagValue: fmt.Sprintf("%d", int(math.Round(sequence.BPM))),
					Auto:     true,
				})
			}
			if sequence.Bars > 0 {
				_ = s.queries.AddFileTag(r.Context(), db.AddFileTagParams{
					FileID: fileID, TagKey: "bars",
					TagValue: fmt.Sprintf("%d", sequence.Bars),
					Auto:     true,
				})
			}
		}
	}

	pgmRelPath := r.FormValue("pgm")
	gp, tsig, division, meter := gridParamsFor(r, sequence)
	grid := seq.BuildGrid(sequence, s.noteToPadMapFor(pgmRelPath), gp)
	names := s.padSampleNames(pgmRelPath)
	for i := range grid.BankAPadRows {
		grid.BankAPadRows[i].SampleName = names[i]
	}

	var tags []db.FileTag
	if fileID != 0 {
		tags, _ = s.queries.ListFileTags(r.Context(), fileID)
	}

	data := SequenceViewData{
		Path:      path,
		FileName:  filepath.Base(path),
		BPM:       sequence.BPM,
		Bars:      sequence.Bars,
		Loop:      sequence.Loop,
		Version:   sequence.Version,
		Grid:      grid,
		FileID:    fileID,
		Tags:      tags,
		PadColors: s.padColorsFor(r.Context(), pgmRelPath),
		PGMPath:   pgmRelPath,
		PGMFiles:  s.pgmFilesInWorkspace(),
		TSig:      tsig,
		Division:  division,
		MeterNote: meter,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.templates.ExecuteTemplate(w, "sequence_grid.html", data); err != nil {
		log.Printf("template sequence_grid.html: %v", err)
		return
	}
	if fileID != 0 {
		oobData := SequenceViewData{FileID: fileID, Tags: tags, OOBSwap: true}
		if err := s.templates.ExecuteTemplate(w, "tags_section.html", oobData); err != nil {
			log.Printf("template tags_section.html (oob): %v", err)
		}
	}
}

func (s *Server) handleSequenceToggleLoop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	path := s.resolvePath(r.FormValue("path"))
	if path == "" {
		http.Error(w, "path required", http.StatusBadRequest)
		return
	}
	sequence, err := seq.Open(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	newLoop := !sequence.Loop
	if err := seq.PatchLoop(path, newLoop); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if newLoop {
		fmt.Fprint(w, `{"loop":true}`)
	} else {
		fmt.Fprint(w, `{"loop":false}`)
	}
}

func (s *Server) handleSequenceNew(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		http.Error(w, "invalid name", http.StatusBadRequest)
		return
	}
	if len(name) > 16 {
		http.Error(w, "name too long (max 16 characters)", http.StatusBadRequest)
		return
	}
	dir := strings.TrimSpace(r.FormValue("dir"))
	if dir == "" {
		if s.session.FilePath != "" {
			dir = filepath.Dir(s.session.FilePath)
		} else {
			dir = s.session.WorkspacePath
		}
	} else {
		dir = s.resolvePath(dir)
	}
	if err := s.validateWithinWorkspace(dir); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		http.Error(w, fmt.Sprintf("create dir: %v", err), http.StatusInternalServerError)
		return
	}
	seqPath := filepath.Join(dir, name+".SEQ")
	pgmName := ""
	if s.session.FilePath != "" {
		pgmName = filepath.Base(s.session.FilePath)
	}
	data := seq.Create(120.0, 1, name, pgmName, false, nil)
	if err := os.WriteFile(seqPath, data, 0o644); err != nil {
		http.Error(w, fmt.Sprintf("write sequence: %v", err), http.StatusInternalServerError)
		return
	}
	go func() {
		if _, err := s.scanner.ScanWorkspace(s.session.WorkspacePath); err != nil {
			log.Printf("post-sequence-new scan: %v", err)
		}
	}()
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"seq_abs":%q}`, seqPath)
}
