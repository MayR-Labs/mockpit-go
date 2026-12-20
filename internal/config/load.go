package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

// Format of a config file on disk
const (
	FormatJSON = "json"
	FormatYAML = "yaml"
)

// DefaultNames are looked for, in order, when no file is named
var DefaultNames = []string{"mockpit.yaml", "mockpit.yml", "mockpit.json"}

// Doc is one loaded file
type Doc struct {
	Path   string `json:"path"`
	Format string `json:"format"`
	Hash   string `json:"hash"`
	File   *File  `json:"-"`
}

// RouteRef points at a route and the file that holds it
type RouteRef struct {
	Route *Route
	Doc   int
	Index int
}

// ResourceRef points at a resource and the file that holds it
type ResourceRef struct {
	Resource *Resource
	Doc      int
	Index    int
}

// Set is every loaded file merged into one view
type Set struct {
	Docs      []*Doc
	Dir       string // folder of the first file: dataDir and .mockpit/ are relative to it
	Server    *Server
	Templates map[string]*Response
	Partials  map[string]string
	Routes    []RouteRef
	Resources []ResourceRef
}

// ErrNotFound means no config file was found
var ErrNotFound = errors.New("no mockpit.yaml or mockpit.json here (run `mockpit init`)")

// Find returns the default config file in dir
func Find(dir string) (string, error) {
	for _, n := range DefaultNames {
		p := filepath.Join(dir, n)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", ErrNotFound
}

// FormatOf returns the format implied by a file name
func FormatOf(path string) string {
	if strings.EqualFold(filepath.Ext(path), ".json") {
		return FormatJSON
	}
	return FormatYAML
}

// Load reads the named files (or the default one in the current folder) and
// every file they include, then merges them. It checks each file against the
// JSON Schema and the result for consistency.
func Load(paths []string) (*Set, error) { return LoadWith(paths, nil) }

// LoadWith is Load with some files' content replaced (keyed by absolute
// path), to check an edit before writing it
func LoadWith(paths []string, replace map[string][]byte) (*Set, error) {
	if len(paths) == 0 {
		p, err := Find(".")
		if err != nil {
			return nil, err
		}
		paths = []string{p}
	}
	s := &Set{Templates: map[string]*Response{}, Partials: map[string]string{}}
	seen := map[string]bool{}
	var load func(p string) error
	load = func(p string) error {
		abs, err := filepath.Abs(p)
		if err != nil {
			return err
		}
		if seen[abs] {
			return nil
		}
		seen[abs] = true
		var doc *Doc
		if data, ok := replace[abs]; ok {
			doc, err = docFrom(p, data)
		} else {
			doc, err = ReadDoc(p)
		}
		if err != nil {
			return err
		}
		s.Docs = append(s.Docs, doc)
		for _, inc := range doc.File.Include {
			pattern := inc
			if !filepath.IsAbs(pattern) {
				pattern = filepath.Join(filepath.Dir(p), inc)
			}
			matches, err := filepath.Glob(pattern)
			if err != nil {
				return fmt.Errorf("%s: include %q: %w", p, inc, err)
			}
			if len(matches) == 0 {
				return fmt.Errorf("%s: include %q matches no files", p, inc)
			}
			sort.Strings(matches)
			for _, m := range matches {
				if err := load(m); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, p := range paths {
		if err := load(p); err != nil {
			return nil, err
		}
	}
	s.Dir = filepath.Dir(s.Docs[0].Path)
	if err := s.merge(); err != nil {
		return nil, err
	}
	if errs := s.Check(); len(errs) > 0 {
		return nil, errs
	}
	return s, nil
}

func (s *Set) merge() error {
	for i, d := range s.Docs {
		f := d.File
		if f.Server != nil {
			if s.Server != nil {
				return fmt.Errorf("%s: only one file may have a server section (the first one does)", d.Path)
			}
			s.Server = f.Server
		}
		for name, t := range f.Templates {
			if _, dup := s.Templates[name]; dup {
				return fmt.Errorf("%s: template %q is defined twice", d.Path, name)
			}
			s.Templates[name] = t
		}
		for name, p := range f.Partials {
			if _, dup := s.Partials[name]; dup {
				return fmt.Errorf("%s: partial %q is defined twice", d.Path, name)
			}
			s.Partials[name] = p
		}
		for j, r := range f.Routes {
			s.Routes = append(s.Routes, RouteRef{Route: r, Doc: i, Index: j})
		}
		for j, r := range f.Resources {
			s.Resources = append(s.Resources, ResourceRef{Resource: r, Doc: i, Index: j})
		}
	}
	if s.Server == nil {
		s.Server = &Server{}
	}
	return nil
}

// DataDir returns the absolute data folder
func (s *Set) DataDir() string {
	d := DefaultDataDir
	if s.Server != nil && s.Server.DataDir != "" {
		d = s.Server.DataDir
	}
	if filepath.IsAbs(d) {
		return d
	}
	return filepath.Join(s.Dir, d)
}

// StateDirName is the folder next to the config that holds everything else
// mockpit uses: the data folder (committed) and the history database (not)
const StateDirName = ".mockpit"

// HistoryFile is the history database's name inside the state folder
const HistoryFile = "db.sqlite"

// StateDir returns the .mockpit folder
func (s *Set) StateDir() string { return filepath.Join(s.Dir, StateDirName) }

// HistoryPath returns the history database's path
func (s *Set) HistoryPath() string { return filepath.Join(s.StateDir(), HistoryFile) }

// ReadDoc reads and decodes one file
func ReadDoc(path string) (*Doc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return docFrom(path, data)
}

func docFrom(path string, data []byte) (*Doc, error) {
	format := FormatOf(path)
	f, err := Decode(data, format)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &Doc{Path: path, Format: format, Hash: Hash(data), File: f}, nil
}

// Hash identifies a file's content so writes can detect a stale base
func Hash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:8])
}

// ToJSON converts file content in either format to JSON, keeping key order
func ToJSON(data []byte, format string) ([]byte, error) {
	if format == FormatYAML {
		return yamlToJSON(data)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return []byte("{}"), nil
	}
	return data, nil
}

// Decode parses file content, checks it against the JSON Schema and returns it
func Decode(data []byte, format string) (*File, error) {
	js, err := ToJSON(data, format)
	if err != nil {
		return nil, err
	}
	return DecodeJSON(js)
}

// DecodeJSON checks JSON against the schema and decodes it strictly
func DecodeJSON(js []byte) (*File, error) {
	if err := CheckSchema(js); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(js))
	dec.DisallowUnknownFields()
	var f File
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	return &f, nil
}

// Encode renders a file in the given format: JSON with two-space indents,
// or block-style YAML with the same key order
func Encode(f *File, format string) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(f); err != nil {
		return nil, err
	}
	if format == FormatYAML {
		return jsonToYAML(buf.Bytes())
	}
	return buf.Bytes(), nil
}

// EncodeOver renders f in format like Encode; for YAML it keeps the
// comments of old, the content being replaced
func EncodeOver(f *File, format string, old []byte) ([]byte, error) {
	if format != FormatYAML || len(old) == 0 {
		return Encode(f, format)
	}
	js, err := Encode(f, FormatJSON)
	if err != nil {
		return nil, err
	}
	return jsonToYAMLKeeping(js, old)
}

// Save writes f to path in the path's format, atomically, keeping the
// comments of a YAML file it replaces
func Save(path string, f *File) error {
	old, _ := os.ReadFile(path)
	data, err := EncodeOver(f, FormatOf(path), old)
	if err != nil {
		return err
	}
	return utils.WriteFileAtomic(path, data, 0o644)
}
