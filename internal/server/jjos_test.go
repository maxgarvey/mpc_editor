package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxgarvey/mpc_editor/internal/pgm"
)

func post(t *testing.T, srv *Server, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	return w
}

// openJJOS opens a copy of a kit saved by JJOS2XL and returns its path.
func openJJOS(t *testing.T, srv *Server) string {
	t.Helper()
	path := filepath.Join(srv.session.WorkspacePath, "M1_KIT.PGM")
	if err := copyFileForTest(testdataPath("jjos/M1_KIT.PGM"), path); err != nil {
		t.Fatal(err)
	}
	if w := post(t, srv, "/program/open", url.Values{"path": {path}}); w.Code != http.StatusOK {
		t.Fatalf("open: %d %s", w.Code, w.Body)
	}
	return path
}

func reopen(t *testing.T, path string) *pgm.Program {
	t.Helper()
	p, err := pgm.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestJJOSPadPanel(t *testing.T) {
	srv := testServer(t)
	openJJOS(t, srv)
	req := httptest.NewRequest("GET", "/pad/15", http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	body := w.Body.String()
	for _, want := range []string{"M_BUZZHI", "Layer 3", `name="sustain"`, `name="release"`, `name="midi_note" value="51"`, ">Track<"} {
		if !strings.Contains(body, want) {
			t.Errorf("the panel lacks %q", want)
		}
	}
	for _, not := range []string{"Layer 4", `name="decay_mode"`} {
		if strings.Contains(body, not) {
			t.Errorf("the panel has %q, which JJOS doesn't", not)
		}
	}
	if w := post(t, srv, "/pad/layer/3", url.Values{"level": {"50"}}); w.Code != http.StatusBadRequest {
		t.Errorf("layer 4 = %d, want 400", w.Code)
	}
}

func TestJJOSEditIsSavedInItsPlace(t *testing.T) {
	srv := testServer(t)
	path := openJJOS(t, srv)
	// The sounds in the folder, so that their numbers stay as JJOS wrote them.
	for _, n := range []string{"M_A01", "M_A02", "M_A03", "M_A04", "M_A05", "M_A06", "M_A07", "M_A08", "M_BUZZHI", "M_BUZZLO", "M_TRIM"} {
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), n+".WAV"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := reopen(t, path)
	form := url.Values{"sustain": {"56"}, "release": {"78"}, "mixer_output": {"2"}, "midi_note": {"99"}, "decay_mode": {"1"}}
	if w := post(t, srv, "/pad/params", form); w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	after := reopen(t, path)
	pad := after.Pad(0)
	if pad.Get(pgm.Sustain) != 56 || pad.Get(pgm.Release) != 78 || pad.Get(pgm.Output) != 2 || pad.Note() != 36 {
		t.Errorf("sustain %d, release %d, output %d, note %d", pad.Get(pgm.Sustain), pad.Get(pgm.Release), pad.Get(pgm.Output), pad.Note())
	}
	if d := pgm.Diff(before.Bytes(), after.Bytes()); len(d) != 3 {
		t.Errorf("%d bytes changed, want 3: %+v", len(d), d)
	}
}

func TestJJOSSequenceNotes(t *testing.T) {
	srv := testServer(t)
	openJJOS(t, srv)
	padFor, m := srv.padForNoteFunc("M1_KIT.PGM"), srv.noteToPadMapFor("M1_KIT.PGM")
	for note, pad := range map[int]int{36: 0, 51: 15, 52: 16, 99: 63} {
		if got := padFor(byte(note)); got != pad || m[note] != pad {
			t.Errorf("note %d = pad %d and %d, want %d", note, got, m[note], pad)
		}
	}
	if n := srv.padToNote(0, "M1_KIT.PGM"); n != 36 {
		t.Errorf("A1 writes note %d, want 36", n)
	}
}

func TestJJOSWholeProgramActions(t *testing.T) {
	srv := testServer(t)
	openJJOS(t, srv)
	for _, a := range []string{"copy-settings-to-all", "chromatic-layout", "remove-all-samples"} {
		if w := post(t, srv, "/edit/"+a, nil); w.Code != http.StatusOK {
			t.Errorf("%s = %d", a, w.Code)
		}
	}
	p := srv.session.Program
	if !p.IsJJOS() || p.Pad(63).Note() != 99 || p.Pad(15).Layer(1).Sound() != "" {
		t.Error("the program isn't as expected afterwards")
	}
}
