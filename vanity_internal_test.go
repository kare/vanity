package vanity

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// vanishingIndex is a file system where index.html can be opened only once, as
// if it was removed in the middle of a request.
type vanishingIndex struct {
	http.FileSystem
	opened bool
}

func (v *vanishingIndex) Open(name string) (http.File, error) {
	if strings.HasSuffix(name, "/index.html") {
		if v.opened {
			return nil, fs.ErrNotExist
		}
		v.opened = true
	}
	return v.FileSystem.Open(name)
}

func TestNoListingWhenIndexPageVanishes(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"index.html", "secret.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := &vanishingIndex{FileSystem: http.Dir(dir)}
	rec := httptest.NewRecorder()
	http.FileServer(noListing{files}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !files.opened {
		t.Fatal("expected index.html to be opened")
	}
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected response status %v, but got %v", http.StatusInternalServerError, rec.Code)
	}
	if body := rec.Body.String(); strings.Contains(body, "secret.txt") {
		t.Errorf("expected no file names, but got %q", body)
	}
}

// countingFS counts the files that are open.
type countingFS struct {
	http.FileSystem
	open int
}

func (c *countingFS) Open(name string) (http.File, error) {
	f, err := c.FileSystem.Open(name)
	if err != nil {
		return nil, err
	}
	c.open++
	return &countedFile{File: f, fs: c}, nil
}

type countedFile struct {
	http.File
	fs *countingFS
}

func (f *countedFile) Close() error {
	f.fs.open--
	return f.File.Close()
}

func TestNoListingClosesFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"page/index.html", "odd/index.html/file", "files/file"} {
		name = filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := &countingFS{FileSystem: http.Dir(dir)}
	server := http.FileServer(noListing{files})
	tests := []struct {
		path   string
		status int
	}{
		{path: "/page/", status: http.StatusOK},
		{path: "/files/file", status: http.StatusOK},
		{path: "/files/", status: http.StatusNotFound},
		{path: "/odd/", status: http.StatusNotFound},
		{path: "/missing", status: http.StatusNotFound},
	}
	for _, test := range tests {
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, test.path, nil))
		if rec.Code != test.status {
			t.Errorf("%s: expected response status %v, but got %v", test.path, test.status, rec.Code)
		}
		if files.open != 0 {
			t.Errorf("%s: expected all files to be closed, but %d are open", test.path, files.open)
			files.open = 0
		}
	}
}
