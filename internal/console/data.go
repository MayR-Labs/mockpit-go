package console

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// MaxUpload is the largest file the console uploads into the data folder
const MaxUpload = 32 << 20

// maxListed caps how many data files the listing returns
const maxListed = 5000

type dataFile struct {
	Path     string    `json:"path"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// listData lists the files in the data folder (dot files and folders are
// skipped), for the console's file pickers and suggestions
func (c *Console) listData(w http.ResponseWriter) {
	set := c.srv.Set()
	dir := set.DataDir()
	files := []dataFile{}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != dir && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		if len(files) >= maxListed {
			return filepath.SkipAll
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		files = append(files, dataFile{Path: rel(dir, p), Size: info.Size(), Modified: info.ModTime()})
		return nil
	})
	writeJSON(w, http.StatusOK, map[string]any{"dir": rel(set.Dir, dir), "files": files, "maxUpload": MaxUpload})
}

// cleanDataPath turns a client path into a slash path inside the data folder,
// or reports why it can't be one
func cleanDataPath(name string) (string, error) {
	p := path.Clean(strings.ReplaceAll(name, "\\", "/"))
	switch {
	case name == "" || p == "." || p == "/":
		return "", errors.New("give the file a name")
	case path.IsAbs(p) || p == ".." || strings.HasPrefix(p, "../"):
		return "", errors.New("the path must stay inside the data folder")
	case strings.ContainsRune(p, 0):
		return "", errors.New("bad file name")
	}
	for _, part := range strings.Split(p, "/") {
		if strings.HasPrefix(part, ".") {
			return "", errors.New("file and folder names can't start with a dot")
		}
	}
	return p, nil
}

// putData writes the request body to ?path= inside the data folder. An
// existing file is replaced only with ?overwrite=1. The write goes through
// os.Root, so it can't leave the folder, and lands with a rename, so a
// running server never reads half a file.
func (c *Console) putData(w http.ResponseWriter, r *http.Request) {
	name, err := cleanDataPath(r.URL.Query().Get("path"))
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_path", err.Error())
		return
	}
	dir := c.srv.Set().DataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail(w, http.StatusInternalServerError, "error", err.Error())
		return
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		fail(w, http.StatusInternalServerError, "error", err.Error())
		return
	}
	defer root.Close()
	if d := path.Dir(name); d != "." {
		if err := root.MkdirAll(d, 0o755); err != nil {
			fail(w, http.StatusBadRequest, "bad_path", err.Error())
			return
		}
	}
	if st, err := root.Stat(name); err == nil {
		if st.IsDir() {
			fail(w, http.StatusConflict, "is_folder", name+" is a folder")
			return
		}
		if r.URL.Query().Get("overwrite") != "1" {
			fail(w, http.StatusConflict, "file_exists", name+" already exists")
			return
		}
	}
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	tmp := path.Join(path.Dir(name), "."+path.Base(name)+".upload-"+hex.EncodeToString(suffix))
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_path", err.Error())
		return
	}
	n, err := io.Copy(f, http.MaxBytesReader(w, r.Body, MaxUpload))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = root.Rename(tmp, name)
	}
	if err != nil {
		_ = root.Remove(tmp)
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "too_large", "files can be at most 32 MiB")
			return
		}
		fail(w, http.StatusInternalServerError, "error", err.Error())
		return
	}
	c.srv.Logf("📁 Uploaded %s (%d bytes) to the data folder from the console", name, n)
	writeJSON(w, http.StatusCreated, dataFile{Path: name, Size: n, Modified: time.Now()})
}
