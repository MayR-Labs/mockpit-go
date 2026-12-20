// Package bundle appends a mock (config, data files and run flags, as a zip)
// to a copy of the mockpit binary, and finds it again at startup. The result
// is one executable that serves that mock with nothing else installed.
//
// Layout: binary | zip | 8-byte zip length (little endian) | magic. On macOS
// the code signature comes after that: the old one is stripped, __LINKEDIT is
// grown to cover the payload, and the file is signed again (ad hoc).
package bundle

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/macho"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const magic = "MOCKPIT-BUNDLE01"

// ManifestName is the manifest's name inside the zip
const ManifestName = "mockpit-bundle.json"

// Manifest lists the config files (relative to the zip root) and the run flags
type Manifest struct {
	Files []string `json:"files"`
	Args  []string `json:"args"`
}

// Build returns base with the zip appended. When base is Mach-O its
// signature is removed and __LINKEDIT made to cover the payload; the caller
// signs the file again (codesign -s -). isMachO reports that.
func Build(base, payload []byte) (out []byte, isMachO bool, err error) {
	if f, err := macho.NewFile(bytes.NewReader(base)); err == nil {
		f.Close()
		if base, err = stripSignature(base); err != nil {
			return nil, true, err
		}
		isMachO = true
	}
	var buf bytes.Buffer
	buf.Write(base)
	buf.Write(payload)
	var n [8]byte
	binary.LittleEndian.PutUint64(n[:], uint64(len(payload)))
	buf.Write(n[:])
	buf.WriteString(magic)
	out = buf.Bytes()
	if isMachO {
		if err := growLinkedit(out); err != nil {
			return nil, true, err
		}
	}
	return out, isMachO, nil
}

const (
	lcSegment64     = 0x19
	lcCodeSignature = 0x1d
	machHeader64    = 32
)

// loadCommands walks a 64-bit little-endian Mach-O's load commands
func loadCommands(b []byte, fn func(off int, cmd uint32) bool) error {
	if len(b) < machHeader64 || binary.LittleEndian.Uint32(b) != 0xfeedfacf {
		return errors.New("only 64-bit Mach-O binaries are supported")
	}
	n := binary.LittleEndian.Uint32(b[16:])
	off := machHeader64
	for range n {
		if off+8 > len(b) {
			return errors.New("truncated Mach-O load commands")
		}
		cmd, size := binary.LittleEndian.Uint32(b[off:]), binary.LittleEndian.Uint32(b[off+4:])
		if !fn(off, cmd) {
			return nil
		}
		off += int(size)
	}
	return nil
}

func linkedit(b []byte) (off int, err error) {
	off = -1
	err = loadCommands(b, func(o int, cmd uint32) bool {
		if cmd == lcSegment64 && strings.TrimRight(string(b[o+8:o+24]), "\x00") == "__LINKEDIT" {
			off = o
			return false
		}
		return true
	})
	if err == nil && off < 0 {
		err = errors.New("no __LINKEDIT segment")
	}
	return off, err
}

// stripSignature removes LC_CODE_SIGNATURE and the signature bytes
func stripSignature(b []byte) ([]byte, error) {
	b = append([]byte(nil), b...)
	sig, dataoff := -1, 0
	if err := loadCommands(b, func(o int, cmd uint32) bool {
		if cmd == lcCodeSignature {
			sig, dataoff = o, int(binary.LittleEndian.Uint32(b[o+8:]))
			return false
		}
		return true
	}); err != nil {
		return nil, err
	}
	if sig < 0 {
		return b, nil
	}
	size := binary.LittleEndian.Uint32(b[sig+4:])
	ncmds, sizeofcmds := binary.LittleEndian.Uint32(b[16:]), binary.LittleEndian.Uint32(b[20:])
	end := machHeader64 + int(sizeofcmds)
	if sig+int(size) != end {
		return nil, errors.New("the code signature is not the last load command")
	}
	clear(b[sig:end])
	binary.LittleEndian.PutUint32(b[16:], ncmds-1)
	binary.LittleEndian.PutUint32(b[20:], sizeofcmds-size)
	b = b[:dataoff]
	return b, growLinkedit(b)
}

// growLinkedit makes __LINKEDIT end where the file ends
func growLinkedit(b []byte) error {
	o, err := linkedit(b)
	if err != nil {
		return err
	}
	fileoff := binary.LittleEndian.Uint64(b[o+40:])
	filesize := uint64(len(b)) - fileoff
	binary.LittleEndian.PutUint64(b[o+48:], filesize)
	binary.LittleEndian.PutUint64(b[o+32:], (filesize+0x3fff)&^0x3fff) // vmsize, 16 KiB pages
	return nil
}

// Find returns the payload appended to the executable at path, or nil
func Find(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	end := st.Size()
	if mf, err := macho.NewFile(f); err == nil {
		for _, l := range mf.Loads {
			raw := l.Raw()
			if len(raw) >= 12 && binary.LittleEndian.Uint32(raw) == lcCodeSignature {
				end = int64(binary.LittleEndian.Uint32(raw[8:]))
			}
		}
		mf.Close()
	}
	// codesign may pad before the signature, so look a little back
	win := min(end, 4096)
	tail := make([]byte, win)
	if _, err := f.ReadAt(tail, end-win); err != nil {
		return nil, err
	}
	i := bytes.LastIndex(tail, []byte(magic))
	if i < 8 {
		return nil, nil
	}
	footer := end - win + int64(i) // where the magic starts
	n := int64(binary.LittleEndian.Uint64(tail[i-8 : i]))
	start := footer - 8 - n
	if n <= 0 || start < 0 {
		return nil, errors.New("corrupt bundle")
	}
	out := make([]byte, n)
	_, err = f.ReadAt(out, start)
	return out, err
}

// Extract unpacks the payload into a folder under the user cache (once per
// payload) and returns the manifest with absolute file paths
func Extract(payload []byte) (*Manifest, string, error) {
	sum := sha256.Sum256(payload)
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	dir := filepath.Join(cache, "mockpit", "bundles", hex.EncodeToString(sum[:8]))
	zr, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return nil, "", fmt.Errorf("bundle: %w", err)
	}
	var m Manifest
	done := filepath.Join(dir, ".complete")
	_, statErr := os.Stat(done)
	for _, zf := range zr.File {
		if zf.Name == ManifestName {
			if err := readJSON(zf, &m); err != nil {
				return nil, "", err
			}
			continue
		}
		if statErr == nil {
			continue
		}
		p := filepath.Join(dir, filepath.FromSlash(zf.Name))
		if !strings.HasPrefix(p, dir+string(filepath.Separator)) {
			return nil, "", fmt.Errorf("bundle: bad path %q", zf.Name)
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return nil, "", err
		}
		if err := writeFile(zf, p); err != nil {
			return nil, "", err
		}
	}
	if statErr != nil {
		if err := os.WriteFile(done, nil, 0o644); err != nil {
			return nil, "", err
		}
	}
	for i, f := range m.Files {
		m.Files[i] = filepath.Join(dir, filepath.FromSlash(f))
	}
	return &m, dir, nil
}

func readJSON(zf *zip.File, v any) error {
	r, err := zf.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	return json.NewDecoder(r).Decode(v)
}

func writeFile(zf *zip.File, p string) error {
	r, err := zf.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.Create(p)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, r); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

// Zip packs files (absolute path -> name in the zip) and the manifest
func Zip(files map[string]string, m Manifest) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for abs, name := range files {
		data, err := os.ReadFile(abs)
		if err != nil {
			return nil, err
		}
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
	}
	w, err := zw.Create(ManifestName)
	if err != nil {
		return nil, err
	}
	if err := json.NewEncoder(w).Encode(m); err != nil {
		return nil, err
	}
	err = zw.Close()
	return buf.Bytes(), err
}
