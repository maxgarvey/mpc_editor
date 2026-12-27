package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/maxgarvey/mpc_editor/internal/pgm"
)

func TestHandleRemoveAllSamples(t *testing.T) {
	srv := testServer(t)
	openTestProgram(t, srv)

	req := httptest.NewRequest("POST", "/edit/remove-all-samples", http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if w.Header().Get("HX-Redirect") != "" {
		t.Error("expected partial HTML response, not HX-Redirect")
	}
	if !strings.Contains(w.Body.String(), "detail-pgm") {
		t.Error("response body should contain PGM detail HTML")
	}
}

func TestHandleRemoveAllSamples_MethodNotAllowed(t *testing.T) {
	srv := testServer(t)
	openTestProgram(t, srv)

	req := httptest.NewRequest("GET", "/edit/remove-all-samples", http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}

func TestHandleChromaticLayout(t *testing.T) {
	srv := testServer(t)
	openTestProgram(t, srv)

	req := httptest.NewRequest("POST", "/edit/chromatic-layout", http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if w.Header().Get("HX-Redirect") != "" {
		t.Error("expected partial HTML response, not HX-Redirect")
	}
	// Verify MIDI note was set
	if srv.session.Program.Pad(0).Note() != 35 {
		t.Errorf("pad 0 MIDI note = %d, want 35", srv.session.Program.Pad(0).Note())
	}
}

func TestHandleChromaticLayout_MethodNotAllowed(t *testing.T) {
	srv := testServer(t)
	openTestProgram(t, srv)

	req := httptest.NewRequest("GET", "/edit/chromatic-layout", http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}

func TestHandleCopySettingsToAll(t *testing.T) {
	srv := testServer(t)
	openTestProgram(t, srv)

	p := srv.session.Program
	src, dst := p.Pad(srv.session.SelectedPad), p.Pad(2) // pad 3 has a sample, tuned, on layer 1
	if err := errors.Join(src.Set(pgm.Attack, 12), src.Layer(0).Set(pgm.Level, 34)); err != nil {
		t.Fatal(err)
	}
	name, tune, note := dst.Layer(0).Sound(), dst.Layer(0).Semitones(), dst.Note()
	defer func() {
		if l := dst.Layer(0); dst.Get(pgm.Attack) != 12 || l.Get(pgm.Level) != 34 || l.Sound() != name || l.Semitones() != tune || dst.Note() != note || name == "" {
			t.Error("the settings weren't copied, or the sample, its tuning or the note were, too")
		}
	}()

	req := httptest.NewRequest("POST", "/edit/copy-settings-to-all", http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
	if w.Header().Get("HX-Redirect") != "" {
		t.Error("expected partial HTML response, not HX-Redirect")
	}
}

func TestHandleCopySettingsToAll_MethodNotAllowed(t *testing.T) {
	srv := testServer(t)
	openTestProgram(t, srv)

	req := httptest.NewRequest("GET", "/edit/copy-settings-to-all", http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}

func TestHandleProfileSwitch_MPC500(t *testing.T) {
	srv := testServer(t)

	form := url.Values{"profile": {"MPC500"}}
	req := httptest.NewRequest("POST", "/edit/profile", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestHandleProfileSwitch_MethodNotAllowed(t *testing.T) {
	srv := testServer(t)

	req := httptest.NewRequest("GET", "/edit/profile", http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}
