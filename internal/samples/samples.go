// Package samples connects the names in a program with WAV files, and puts new files on pads.
package samples

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NameSize is the most letters the MPC has for a sample's name.
const NameSize = 16

// Ref is a sample as a program names it, and its file. FilePath is empty while no file is known.
type Ref struct {
	Name     string
	FilePath string
}

// Find looks for the file of a sample in one directory after the other.
func Find(name string, dirs ...string) *Ref {
	for _, dir := range dirs {
		if name == "" || dir == "" {
			continue
		}
		for _, ext := range [...]string{".wav", ".WAV", ".Wav"} {
			file := filepath.Join(dir, name+ext)
			if info, err := os.Stat(file); err == nil && !info.IsDir() {
				return &Ref{Name: name, FilePath: file}
			}
		}
	}
	return &Ref{Name: name}
}

// NameOf returns what the MPC can call a file: its name without the extension, cut to 16 letters.
func NameOf(path string) string {
	base := filepath.Base(path)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	return name[:min(len(name), NameSize)]
}

// Summary counts what became of the files of an import.
type Summary struct {
	Added     int // taken, also under a shorter name
	Shortened int
	Skipped   int // not WAV files
}

func (s Summary) String() string {
	parts := []string{fmt.Sprintf("Added %d", s.Added)}
	if s.Shortened > 0 {
		parts = append(parts, fmt.Sprintf("shortened %d to %d letters", s.Shortened, NameSize))
	}
	if s.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("skipped %d (not WAV)", s.Skipped))
	}
	return strings.Join(parts, ", ")
}

// FromFiles makes samples of the WAV files among paths.
func FromFiles(paths []string) (refs []*Ref, sum Summary) {
	for _, path := range paths {
		if !strings.EqualFold(filepath.Ext(path), ".wav") {
			sum.Skipped++
			continue
		}
		ref := &Ref{Name: NameOf(path), FilePath: path}
		if len(ref.Name)+len(filepath.Ext(path)) < len(filepath.Base(path)) {
			sum.Shortened++
		}
		sum.Added++
		refs = append(refs, ref)
	}
	return refs, sum
}

type place struct{ pad, layer int }

// Table remembers the samples of the open program by pad and layer. The zero Table is empty.
type Table struct {
	refs map[place]*Ref
}

// At returns the sample of a layer, or nil.
func (t *Table) At(pad, layer int) *Ref { return t.refs[place{pad, layer}] }

// Put sets the sample of a layer; nil takes it away.
func (t *Table) Put(pad, layer int, ref *Ref) {
	if ref == nil {
		delete(t.refs, place{pad, layer})
		return
	}
	if t.refs == nil {
		t.refs = map[place]*Ref{}
	}
	t.refs[place{pad, layer}] = ref
}

// Clear forgets all samples.
func (t *Table) Clear() { t.refs = nil }
