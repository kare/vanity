package vanity_test

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"kkn.fi/vanity/v2"
)

func tmpdir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	// Restore permissions so that t.TempDir cleanup can remove the directory.
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	return dir
}

func integrationTest(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test")
	}
}

func TestStaticDirPermissionsIntegration(t *testing.T) {
	integrationTest(t)
	tests := []struct {
		name        string
		permissions fs.FileMode
		wantErr     bool
	}{
		{name: "no permissions", permissions: 0000, wantErr: true},
		{name: "all exec permissions", permissions: 0111, wantErr: true},
		{name: "all write permissions", permissions: 0222, wantErr: true},
		{name: "all read permissions without exec", permissions: 0444, wantErr: true},
		{name: "other read permissions", permissions: 0004, wantErr: true},
		{name: "group read permissions", permissions: 0040, wantErr: true},
		{name: "user read permissions", permissions: 0400, wantErr: true},
		{name: "other lacks exec", permissions: 0554, wantErr: true},
		{name: "group lacks exec", permissions: 0545, wantErr: true},
		{name: "user lacks exec", permissions: 0455, wantErr: true},
		{name: "all read and exec permissions", permissions: 0555, wantErr: false},
		{name: "typical permissions", permissions: 0755, wantErr: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			path := tmpdir(t)
			index := "<p>homepage</p>"
			if err := os.WriteFile(filepath.Join(path, "index.html"), []byte(index), 0o644); err != nil {
				t.Fatalf("error while writing index.html: %v", err)
			}
			if err := os.Chmod(path, testCase.permissions); err != nil {
				t.Fatalf("error while setting tmp dir permissions: %v", err)
			}

			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.StaticDir(path, "/files/"),
			)
			if (err != nil) != testCase.wantErr {
				t.Errorf("expecting error: %v, got '%v'", testCase.wantErr, err)
				return
			}
			if err != nil {
				if !errors.Is(err, vanity.ErrNotReadable) {
					t.Errorf("expecting ErrNotReadable, got '%v'", err)
				}
				return
			}
			// An accepted directory must be able to serve its files.
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "https://kkn.fi/", nil)
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			body, _ := io.ReadAll(res.Body)
			if res.StatusCode != http.StatusOK || string(body) != index {
				t.Errorf("%v: expected 200 and index page, but got %v: %s", testCase.name, res.StatusCode, body)
			}
		})
	}
}

func TestStaticDirIntegration(t *testing.T) {
	integrationTest(t)
	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{
			name:    "local directory not found",
			path:    "/not/found",
			wantErr: true,
		},
		{
			name:    "local directory found",
			path:    "/tmp",
			wantErr: false,
		},
		{
			name:    "directory is a file",
			path:    "/etc/passwd",
			wantErr: true,
		},
		{
			name:    "directory doesn't have read permissions",
			path:    "",
			wantErr: true,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "https://kkn.fi", nil)
			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.StaticDir(testCase.path, "/files/"),
			)
			if (err != nil) != testCase.wantErr {
				t.Errorf("expecting error: %v, got '%v'", testCase.wantErr, err)
				return
			}
			if srv == nil {
				return
			}
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			if res.StatusCode != http.StatusNotFound {
				t.Errorf("%v: expected response status 404, but got %v\n", testCase.name, res.StatusCode)
			}
		})
	}
}
