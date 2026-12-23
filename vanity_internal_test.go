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
