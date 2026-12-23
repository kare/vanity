package vanity_test

import (
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kkn.fi/vanity/v2"
)

var addr = "https://kkn.fi"

func TestHTTPMethodsSupport(t *testing.T) {
	tests := []struct {
		method string
		status int
	}{
		{
			method: http.MethodGet,
			status: http.StatusOK,
		},
		{
			method: http.MethodHead,
			status: http.StatusOK,
		},
		{
			method: http.MethodPost,
			status: http.StatusMethodNotAllowed,
		},
		{
			method: http.MethodPut,
			status: http.StatusMethodNotAllowed,
		},
		{
			method: http.MethodDelete,
			status: http.StatusMethodNotAllowed,
		},
		{
			method: http.MethodTrace,
			status: http.StatusMethodNotAllowed,
		},
		{
			method: http.MethodOptions,
			status: http.StatusMethodNotAllowed,
		},
	}
	for _, test := range tests {
		t.Run(test.method, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(test.method, addr+"/gist?go-get=1", nil)
			rec := httptest.NewRecorder()
			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Error(err)
			}
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			if res.StatusCode != test.status {
				t.Errorf("Expecting status code %v for method '%v', but got %v", test.status, test.method, res.StatusCode)
			}
		})
	}
}

func TestDomainOptionGoTool(t *testing.T) {
	tests := []struct {
		name   string
		url    string
		result string
	}{
		{
			name:   "domain go.kkn.fi/vanity redirects to kkn.fi/vanity",
			url:    "https://go.kkn.fi/vanity?go-get=1",
			result: "kkn.fi/vanity git https://github.com/kare/vanity",
		},
		{
			name:   "domain go.kkn.fi/infra redirects to kkn.fi/infra",
			url:    "https://go.kkn.fi/infra?go-get=1",
			result: "kkn.fi/infra git https://github.com/kare/infra",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, test.url, nil)
			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.Domain("kkn.fi"),
			)
			if err != nil {
				t.Error(err)
			}
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			if res.StatusCode != http.StatusOK {
				t.Errorf("expected response status %v, but got %v", http.StatusOK, res.StatusCode)
			}
			body, _ := io.ReadAll(res.Body)
			if !strings.Contains(string(body), test.result) {
				t.Errorf("expecting\n%v be contained in\n%v", test.result, string(body))
			}
		})
	}
}
func TestDomainOptionBrowserGoDoc(t *testing.T) {
	tests := []struct {
		name   string
		url    string
		result string
	}{
		{
			name:   "domain go.kkn.fi/vanity redirects to kkn.fi/vanity",
			url:    "https://go.kkn.fi/vanity",
			result: `<a href="https://pkg.go.dev/kkn.fi/vanity">Temporary Redirect</a>.`,
		},
		{
			name:   "domain go.kkn.fi/infra redirects to kkn.fi/infra",
			url:    "https://go.kkn.fi/infra",
			result: `<a href="https://pkg.go.dev/kkn.fi/infra">Temporary Redirect</a>.`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, test.url, nil)
			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.Domain("kkn.fi"),
			)
			if err != nil {
				t.Error(err)
			}
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			if res.StatusCode != http.StatusTemporaryRedirect {
				t.Errorf("expected response status %v, but got %v", http.StatusTemporaryRedirect, res.StatusCode)
			}
			body, _ := io.ReadAll(res.Body)
			if !strings.Contains(string(body), test.result) {
				t.Errorf("expecting\n%v be contained in\n%v", test.result, string(body))
			}
		})
	}
}

func TestIndexPageNotFound(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		url  string
	}{
		{
			name: "with trailing slash",
			url:  "https://kkn.fi/",
		},
		{
			name: "without trailing slash",
			url:  "https://kkn.fi",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, test.url, nil)
			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.Log(log.New(io.Discard, "", 0)),
				vanity.StaticDir(dir, "/.static/"),
			)
			if err != nil {
				t.Error(err)
			}
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			if res.StatusCode != http.StatusNotFound {
				t.Errorf("%v: expected response status 404, but got %v\n", test.name, res.StatusCode)
			}
		})
	}
}

func TestIndexPageWithoutStaticDir(t *testing.T) {
	tests := []struct {
		name         string
		url          string
		moduleServer string
	}{
		{
			name: "with trailing slash",
			url:  "https://kkn.fi/",
		},
		{
			name: "without trailing slash",
			url:  "https://kkn.fi",
		},
		{
			name:         "github module server",
			url:          "https://kkn.fi/",
			moduleServer: "https://github.com/kare",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, test.url, nil)
			opts := []vanity.Option{
				vanity.VCSURL("https://github.com/kare"),
				vanity.Log(log.New(io.Discard, "", 0)),
			}
			if test.moduleServer != "" {
				opts = append(opts, vanity.ModuleServerURL(test.moduleServer))
			}
			srv, err := vanity.NewHandlerWithOptions(opts...)
			if err != nil {
				t.Fatal(err)
			}
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			if res.StatusCode != http.StatusNotFound {
				t.Errorf("%v: expected response status 404, but got %v", test.name, res.StatusCode)
			}
		})
	}
}

func TestIndexPageDoesNotFallThrough(t *testing.T) {
	// The GitHub module server redirect cannot handle the root path, so
	// falling through from the index page to the redirect would panic.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://kkn.fi/", nil)
	srv, err := vanity.NewHandlerWithOptions(
		vanity.VCSURL("https://github.com/kare"),
		vanity.StaticDir("testdata", "/.static/"),
		vanity.ModuleServerURL("https://github.com/kare"),
		vanity.Log(log.New(io.Discard, "", 0)),
	)
	if err != nil {
		t.Fatal(err)
	}
	srv.ServeHTTP(rec, req)
	res := rec.Result()
	if res.StatusCode != http.StatusOK {
		t.Errorf("expected response status 200, but got %v", res.StatusCode)
	}
	body, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(body), "<p>homepage</p>") {
		t.Errorf("expected index page body, but got:\n%s", body)
	}
}

func TestBrowserGoDoc(t *testing.T) {
	tests := []struct {
		path         string
		moduleServer string
		result       string
	}{
		{
			path:         "/gist",
			moduleServer: "https://pkg.go.dev/",
			result:       "https://pkg.go.dev/kkn.fi/gist",
		},
		{
			path:         "/gist/",
			moduleServer: "https://pkg.go.dev",
			result:       "https://pkg.go.dev/kkn.fi/gist",
		},
		{
			path:         "/set",
			moduleServer: "https://pkg.go.dev",
			result:       "https://pkg.go.dev/kkn.fi/set",
		},
		{
			path:         "/cmd/kkn.fi-srv",
			moduleServer: "https://pkg.go.dev",
			result:       "https://pkg.go.dev/kkn.fi/cmd/kkn.fi-srv",
		},
		{
			path:         "/cmd/tcpproxy/",
			moduleServer: "https://pkg.go.dev",
			result:       "https://pkg.go.dev/kkn.fi/cmd/tcpproxy",
		},
		{
			path:         "/pkgabc/sub/foo",
			moduleServer: "https://pkg.go.dev",
			result:       "https://pkg.go.dev/kkn.fi/pkgabc/sub",
		},
		{
			path:         "/vanity",
			moduleServer: "",
			result:       "https://pkg.go.dev/kkn.fi/vanity",
		},
		{
			path:         "/cmd/healthcheck",
			moduleServer: "https://github.com/kare",
			result:       "https://github.com/kare/healthcheck",
		},
		{
			path:         "/vanity",
			moduleServer: "https://github.com/kare/",
			result:       "https://github.com/kare/vanity",
		},
		{
			path:         "/pkgabc/sub/foo",
			moduleServer: "https://github.com/kare",
			result:       "https://github.com/kare/pkgabc",
		},
		{
			path:         "/cmd/healthcheck/internal/probe",
			moduleServer: "https://github.com/kare",
			result:       "https://github.com/kare/healthcheck",
		},
		{
			path:         "/custom/sub/foo",
			moduleServer: "https://docs.example.com",
			result:       `"https://docs.example.com/kkn.fi/custom/sub/foo"`,
		},
		{
			path:         "/cmd/custom",
			moduleServer: "https://example.com/docs/",
			result:       `"https://example.com/docs/kkn.fi/cmd/custom"`,
		},
		// Only the names "." and ".." are special, not other names with dots.
		{
			path:         "/.github/sub",
			moduleServer: "https://github.com/kare",
			result:       `"https://github.com/kare/.github"`,
		},
		{
			path:         "/a..b/sub",
			moduleServer: "https://pkg.go.dev",
			result:       `"https://pkg.go.dev/kkn.fi/a..b/sub"`,
		},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, addr+test.path, nil)
			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.ModuleServerURL(test.moduleServer),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Error(err)
			}
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			if res.StatusCode != http.StatusTemporaryRedirect {
				t.Errorf("expected response status %v, but got %v", http.StatusTemporaryRedirect, res.StatusCode)
			}
			body, _ := io.ReadAll(res.Body)
			if !strings.Contains(string(body), test.result) {
				t.Errorf("expecting\n%v be contained in\n%v", test.result, string(body))
			}
		})
	}
}

func TestBrowserRedirectEscapesPath(t *testing.T) {
	const (
		pkgGoDev = "https://pkg.go.dev"
		custom   = "https://docs.example.com/go"
		github   = "https://github.com/kare"
	)
	tests := []struct {
		name         string
		path         string
		moduleServer string
		location     string
	}{
		{"pkg.go.dev question mark", "/proj%3Fa=b/x", pkgGoDev, "https://pkg.go.dev/kkn.fi/proj%3Fa=b/x"},
		{"pkg.go.dev hash", "/proj%23a/x", pkgGoDev, "https://pkg.go.dev/kkn.fi/proj%23a/x"},
		{"pkg.go.dev space", "/proj/a%20x", pkgGoDev, "https://pkg.go.dev/kkn.fi/proj/a%20x"},
		{"pkg.go.dev slash", "/proj%2Fa/x", pkgGoDev, "https://pkg.go.dev/kkn.fi/proj%2Fa/x"},
		{"custom question mark", "/proj%3Fa=b/x", custom, "https://docs.example.com/go/kkn.fi/proj%3Fa=b/x"},
		{"custom hash", "/proj%23a/x", custom, "https://docs.example.com/go/kkn.fi/proj%23a/x"},
		{"custom space", "/proj/a%20x", custom, "https://docs.example.com/go/kkn.fi/proj/a%20x"},
		{"custom slash", "/proj%2Fa/x", custom, "https://docs.example.com/go/kkn.fi/proj%2Fa/x"},
		{"github question mark", "/proj%3Fa=b/x", github, "https://github.com/kare/proj%3Fa=b"},
		{"github hash", "/proj%23a/x", github, "https://github.com/kare/proj%23a"},
		// The repository is the first component of the decoded path, so an
		// escaped slash ends its name.
		{"github slash", "/proj%2Fa/x", github, "https://github.com/kare/proj"},
		// An escaped percent sign must be neither decoded nor escaped again.
		{"pkg.go.dev percent sign", "/proj%253Fa/x", pkgGoDev, "https://pkg.go.dev/kkn.fi/proj%253Fa/x"},
		{"github percent sign", "/proj%253Fa/x", github, "https://github.com/kare/proj%253Fa"},
		// A line break must not reach the header.
		{"pkg.go.dev line break", "/proj/%0d%0aX:y", pkgGoDev, "https://pkg.go.dev/kkn.fi/proj/%0d%0aX:y"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.ModuleServerURL(test.moduleServer),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, addr+test.path, nil)
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			if res.StatusCode != http.StatusTemporaryRedirect {
				t.Errorf("expected response status %v, but got %v", http.StatusTemporaryRedirect, res.StatusCode)
			}
			if location := res.Header.Get("Location"); location != test.location {
				t.Errorf("expected location %q, but got %q", test.location, location)
			}
		})
	}
}

func TestDomainFromHost(t *testing.T) {
	const (
		browser = "/project/sub"
		goTool  = "/project/sub?go-get=1"
		tag     = `<meta name="go-import" content="kkn.fi/project git https://github.com/kare/project">`
	)
	tests := []struct {
		name     string
		host     string
		path     string
		status   int
		location string
		body     string
	}{
		{name: "browser", host: "kkn.fi", path: browser, status: http.StatusTemporaryRedirect, location: "https://pkg.go.dev/kkn.fi/project/sub"},
		{name: "browser with port", host: "kkn.fi:8080", path: browser, status: http.StatusTemporaryRedirect, location: "https://pkg.go.dev/kkn.fi/project/sub"},
		{name: "browser without host", path: browser, status: http.StatusBadRequest},
		{name: "browser with port only", host: ":8080", path: browser, status: http.StatusBadRequest},
		{name: "go tool", host: "kkn.fi", path: goTool, status: http.StatusOK, body: tag},
		{name: "go tool with port", host: "kkn.fi:8080", path: goTool, status: http.StatusOK, body: tag},
		{name: "go tool without host", path: goTool, status: http.StatusBadRequest},
		{name: "browser, upper case", host: "KKN.fi", path: browser, status: http.StatusTemporaryRedirect, location: "https://pkg.go.dev/kkn.fi/project/sub"},
		{name: "go tool, upper case", host: "KKN.fi:8080", path: goTool, status: http.StatusOK, body: tag},
		{name: "browser, trailing dot", host: "kkn.fi.", path: browser, status: http.StatusTemporaryRedirect, location: "https://pkg.go.dev/kkn.fi/project/sub"},
		{name: "go tool, trailing dot and port", host: "kkn.fi.:8080", path: goTool, status: http.StatusOK, body: tag},
		{name: "browser, two trailing dots", host: "kkn.fi..", path: browser, status: http.StatusBadRequest},
		{name: "browser, only a dot", host: ".", path: browser, status: http.StatusBadRequest},
		{name: "browser, two ports", host: "a:b:c", path: browser, status: http.StatusBadRequest},
		{name: "go tool, two ports", host: "a:b:c", path: goTool, status: http.StatusBadRequest},
		{name: "browser, dots", host: "..", path: browser, status: http.StatusBadRequest},
		{name: "browser, slash", host: "kkn.fi/x", path: browser, status: http.StatusBadRequest},
		{name: "go tool, IPv6 address", host: "[::1]:8080", path: goTool, status: http.StatusBadRequest},
		{name: "go tool, IPv4 address", host: "127.0.0.1:8080", path: "/x?go-get=1", status: http.StatusOK, body: `<meta name="go-import" content="127.0.0.1/x git https://github.com/kare/x">`},
		{name: "go tool, markup", host: `evil.example"><script>alert(1)</script>`, path: goTool, status: http.StatusBadRequest},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, test.path, nil)
			req.Host = test.host
			srv.ServeHTTP(rec, req)
			if rec.Code != test.status {
				t.Errorf("expected response status %v, but got %v", test.status, rec.Code)
			}
			if location := rec.Header().Get("Location"); location != test.location {
				t.Errorf("expected location %q, but got %q", test.location, location)
			}
			if body := rec.Body.String(); test.body != "" && body != test.body {
				t.Errorf("expected body %q, but got %q", test.body, body)
			}
		})
	}
}

func TestRequestWithoutHost(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		status   int
		location string
	}{
		{name: "index page", path: "/", status: http.StatusOK},
		{name: "robots.txt", path: "/robots.txt", status: http.StatusOK},
		{name: "static file", path: "/.static/", status: http.StatusOK},
		{name: "browser to GitHub", path: "/project/sub", status: http.StatusTemporaryRedirect, location: "https://github.com/kare/project"},
		{name: "go tool", path: "/project?go-get=1", status: http.StatusBadRequest},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.ModuleServerURL("https://github.com/kare"),
				vanity.StaticDir("testdata", "/.static/"),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, test.path, nil)
			req.Host = ""
			srv.ServeHTTP(rec, req)
			if rec.Code != test.status {
				t.Errorf("expected response status %v, but got %v", test.status, rec.Code)
			}
			if location := rec.Header().Get("Location"); location != test.location {
				t.Errorf("expected location %q, but got %q", test.location, location)
			}
		})
	}
}

func TestDomainOptionWithoutHost(t *testing.T) {
	srv, err := vanity.NewHandlerWithOptions(
		vanity.VCSURL("https://github.com/kare"),
		vanity.Domain("kkn.fi"),
	)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/project", nil)
	req.Host = ""
	srv.ServeHTTP(rec, req)
	const want = "https://pkg.go.dev/kkn.fi/project"
	if location := rec.Header().Get("Location"); location != want {
		t.Errorf("expected location %q, but got %q", want, location)
	}
}

// unreadBody is a request body that must not be read.
type unreadBody struct{ t *testing.T }

func (b unreadBody) Read([]byte) (int, error) {
	b.t.Error("request body was read")
	return 0, io.EOF
}

func TestRequestBodyIsNotRead(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		status int
	}{
		{name: "browser", path: "/gist", status: http.StatusTemporaryRedirect},
		{name: "go tool", path: "/gist?go-get=1", status: http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, addr+test.path, unreadBody{t})
			req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
			srv.ServeHTTP(rec, req)
			if rec.Code != test.status {
				t.Errorf("expected response status %v, but got %v", test.status, rec.Code)
			}
		})
	}
}

func TestVCSURLRequired(t *testing.T) {
	tests := []struct {
		name string
		opts []vanity.Option
	}{
		{name: "not set"},
		{name: "empty", opts: []vanity.Option{vanity.VCSURL("")}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if _, err := vanity.NewHandlerWithOptions(test.opts...); err == nil {
				t.Error("expected an error without a VCS URL")
			}
		})
	}
}

func TestVCSURLValidation(t *testing.T) {
	tests := []struct {
		name  string
		value string
		valid bool
	}{
		{name: "https", value: "https://github.com/kare", valid: true},
		{name: "ssh", value: "ssh://git@github.com/kare", valid: true},
		{name: "git+ssh", value: "git+ssh://git@example.com/kare", valid: true},
		{name: "port", value: "https://git.example.com:8443/kare", valid: true},
		{name: "IPv6 host", value: "http://[::1]/kare", valid: true},
		{name: "escaped space", value: "https://example.com/a%20b", valid: true},
		{name: "blank", value: " "},
		{name: "without scheme", value: "github.com/kare"},
		{name: "without scheme, port", value: "localhost:8080/kare"},
		{name: "without host", value: "https:///kare"},
		{name: "host without scheme", value: "//github.com/kare"},
		{name: "port without host", value: "https://:443/kare"},
		{name: "file", value: "file://example.com/kare"},
		{name: "file, upper case", value: "FILE://example.com/kare"},
		{name: "path only", value: "/"},
		{name: "scp syntax", value: "git@github.com:kare"},
		{name: "IPv6 host without brackets", value: "http://::1/kare"},
		{name: "two ports", value: "https://example.com:80:80/kare"},
		{name: "fragment", value: "https://github.com/kare#top"},
		{name: "query", value: "https://example.com/git?p=", valid: true},
		{name: "space in path", value: "https://example.com/a b"},
		{name: "trailing space", value: "https://github.com/kare "},
		{name: "no-break space", value: "https://example.com/a\u00a0b"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL(test.value),
			)
			if test.valid && err != nil {
				t.Errorf("expected %q to be valid, but got error: %v", test.value, err)
			}
			if !test.valid && err == nil {
				t.Errorf("expected an error for %q", test.value)
			}
		})
	}
}

func TestModuleProxyURLValidation(t *testing.T) {
	tests := []struct {
		name  string
		opts  []vanity.Option
		valid bool
	}{
		{name: "https", opts: []vanity.Option{vanity.VCS("mod"), vanity.VCSURL("https://proxy.example.com")}, valid: true},
		{name: "http, upper case", opts: []vanity.Option{vanity.VCS("mod"), vanity.VCSURL("HTTP://proxy.example.com")}, valid: true},
		{name: "ssh", opts: []vanity.Option{vanity.VCS("mod"), vanity.VCSURL("ssh://git@example.com/kare")}},
		{name: "ssh, type last", opts: []vanity.Option{vanity.VCSURL("ssh://git@example.com/kare"), vanity.VCS("mod")}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := vanity.NewHandlerWithOptions(test.opts...)
			if test.valid && err != nil {
				t.Errorf("expected a valid URL, but got error: %v", err)
			}
			if !test.valid && err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestVCSValidation(t *testing.T) {
	tests := []struct {
		name  string
		value string
		valid bool
	}{
		{name: "git", value: "git", valid: true},
		{name: "hg", value: "hg", valid: true},
		{name: "svn", value: "svn", valid: true},
		{name: "bzr", value: "bzr"},
		{name: "fossil", value: "fossil", valid: true},
		{name: "mod", value: "mod", valid: true},
		{name: "empty", value: ""},
		{name: "unknown", value: "cvs"},
		{name: "upper case", value: "Git"},
		{name: "space", value: "git "},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.VCS(test.value),
			)
			if test.valid && err != nil {
				t.Errorf("expected %q to be valid, but got error: %v", test.value, err)
			}
			if !test.valid && err == nil {
				t.Errorf("expected an error for %q", test.value)
			}
		})
	}
}

func TestDomainValidation(t *testing.T) {
	tests := []struct {
		name  string
		value string
		valid bool
	}{
		{name: "domain", value: "kkn.fi", valid: true},
		{name: "empty", value: "", valid: true},
		{name: "localhost", value: "localhost", valid: true},
		{name: "path", value: "example.com/go", valid: true},
		{name: "scheme", value: "https://kkn.fi"},
		{name: "port", value: "kkn.fi:8080"},
		{name: "trailing slash", value: "kkn.fi/"},
		{name: "path only", value: "/go"},
		{name: "digits and hyphen", value: "my-host1.example.com", valid: true},
		{name: "upper case", value: "KKN.fi"},
		{name: "not ASCII", value: "m\u00fcnchen.example.com"},
		{name: "punycode", value: "xn--mnchen-3ya.example.com", valid: true},
		{name: "invalid character", value: "kkn<x.fi"},
		{name: "leading hyphen", value: "-kkn.fi"},
		{name: "underscore", value: "k_n.fi"},
		{name: "path with all allowed characters", value: "example.com/-Go_1.x~y", valid: true},
		{name: "double slash in path", value: "example.com//go"},
		{name: "dot segment in path", value: "example.com/.."},
		{name: "trailing dot in path", value: "example.com/go."},
		{name: "query in path", value: "example.com/go?x=1"},
		{name: "fragment in path", value: "example.com/go#x"},
		{name: "escape in path", value: "example.com/a%20b"},
		{name: "not ASCII in path", value: "example.com/\u00e9"},
		{name: "Windows device in path", value: "example.com/con"},
		{name: "Windows device with extension in path", value: "example.com/AUX.x"},
		{name: "numbered Windows device in path", value: "example.com/lpt9"},
		{name: "Windows device as host", value: "nul.example.com"},
		{name: "Windows short name in path", value: "example.com/go~1"},
		{name: "like a Windows device", value: "com.example.com/console/com0/com10", valid: true},
		{name: "like a Windows short name", value: "example.com/~/go~/go~1x/a.b~1", valid: true},
		{name: "leading dot", value: ".kkn.fi"},
		{name: "trailing dot", value: "kkn.fi."},
		{name: "user info", value: "kare@kkn.fi"},
		{name: "query", value: "kkn.fi?x=1"},
		{name: "fragment", value: "kkn.fi#x"},
		{name: "blank", value: " "},
		{name: "trailing space", value: "kkn.fi "},
		{name: "space in path", value: "kkn.fi/a b"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.Domain(test.value),
			)
			if test.valid && err != nil {
				t.Errorf("expected %q to be valid, but got error: %v", test.value, err)
			}
			if !test.valid && err == nil {
				t.Errorf("expected an error for %q", test.value)
			}
		})
	}
}

func TestStaticDirURLPathValidation(t *testing.T) {
	tests := []struct {
		name  string
		value string
		valid bool
	}{
		{name: "path", value: "/static", valid: true},
		{name: "trailing slash", value: "/static/", valid: true},
		{name: "two components", value: "/a/b", valid: true},
		{name: "empty", value: ""},
		{name: "root", value: "/"},
		{name: "only slashes", value: "//"},
		{name: "without leading slash", value: "static"},
		{name: "name with dots", value: "/.static/a..b", valid: true},
		{name: "two leading slashes", value: "//static"},
		{name: "two trailing slashes", value: "/static//"},
		{name: "empty element", value: "/a//b"},
		{name: "dot element", value: "/static/."},
		{name: "dot dot element", value: "/a/../b"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.StaticDir("testdata", test.value),
			)
			if test.valid && err != nil {
				t.Errorf("expected %q to be valid, but got error: %v", test.value, err)
			}
			if !test.valid && err == nil {
				t.Errorf("expected an error for %q", test.value)
			}
		})
	}
}

func TestNilOptions(t *testing.T) {
	tests := []struct {
		name string
		opt  vanity.Option
	}{
		{name: "option", opt: nil},
		{name: "logger", opt: vanity.Log(nil)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			defer func() {
				if r := recover(); r != nil {
					t.Errorf("expected an error, but got panic: %v", r)
				}
			}()
			if _, err := vanity.NewHandlerWithOptions(vanity.VCSURL("https://github.com/kare"), test.opt); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestDomainWithPath(t *testing.T) {
	h, err := vanity.NewHandlerWithOptions(
		vanity.VCSURL("https://github.com/kare"),
		vanity.Domain("example.com/go"),
		vanity.Log(log.New(io.Discard, "", 0)),
	)
	if err != nil {
		t.Fatal(err)
	}
	srv := http.StripPrefix("/go", h)

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://example.com/go/foo/bar?go-get=1", nil))
	tag := `<meta name="go-import" content="example.com/go/foo git https://github.com/kare/foo">`
	if got := rec.Body.String(); got != tag {
		t.Errorf("expected meta tag %q, but got %q", tag, got)
	}

	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://example.com/go/foo/bar", nil))
	const location = "https://pkg.go.dev/example.com/go/foo/bar"
	if got := rec.Header().Get("Location"); got != location {
		t.Errorf("expected location %q, but got %q", location, got)
	}
}

func TestStripPrefix(t *testing.T) {
	h, err := vanity.NewHandlerWithOptions(
		vanity.VCSURL("https://github.com/kare"),
		vanity.Domain("example.com/go"),
		vanity.StaticDir("testdata", "/static"),
		vanity.Log(log.New(io.Discard, "", 0)),
	)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		path     string
		status   int
		location string
		body     string
	}{
		{path: "/go/", status: http.StatusOK, body: "<p>homepage</p>"},
		{path: "/go/foo/bar", status: http.StatusTemporaryRedirect, location: "https://pkg.go.dev/example.com/go/foo/bar"},
		{path: "/go/foo/a%2Fb", status: http.StatusTemporaryRedirect, location: "https://pkg.go.dev/example.com/go/foo/a%2Fb"},
		{path: "/go/foo/bar?go-get=1", status: http.StatusOK, body: `content="example.com/go/foo git https://github.com/kare/foo"`},
		{path: "/go/cmd/x?go-get=1", status: http.StatusOK, body: `content="example.com/go/cmd/x git https://github.com/kare/x"`},
		{path: "/go/robots.txt", status: http.StatusOK, body: vanity.DefaultRobotsTxt},
		{path: "/go/static", status: http.StatusMovedPermanently, location: "static/"},
		{path: "/go/static/", status: http.StatusOK, body: "<p>homepage</p>"},
	}
	for _, prefix := range []string{"/go", "/go/"} {
		mux := http.NewServeMux()
		mux.Handle("/go/", http.StripPrefix(prefix, h))
		for _, test := range tests {
			t.Run(prefix+" "+test.path, func(t *testing.T) {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, "https://example.com"+test.path, nil)
				mux.ServeHTTP(rec, req)
				if rec.Code != test.status {
					t.Errorf("expected response status %v, but got %v", test.status, rec.Code)
				}
				if location := rec.Header().Get("Location"); location != test.location {
					t.Errorf("expected location %q, but got %q", test.location, location)
				}
				if body := rec.Body.String(); !strings.Contains(body, test.body) {
					t.Errorf("expected body to contain %q, but got %q", test.body, body)
				}
			})
		}
	}
}

func TestOptionErrorsNameValidValues(t *testing.T) {
	tests := []struct {
		name string
		opt  vanity.Option
		want string
	}{
		{name: "vcs", opt: vanity.VCS("cvs"), want: "want git, hg, svn, fossil or mod"},
		{name: "domain", opt: vanity.Domain("https://kkn.fi"), want: "want a lower case host name, optionally with a path, such as example.com or example.com/go"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := vanity.NewHandlerWithOptions(vanity.VCSURL("https://github.com/kare"), test.opt)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("expected error to contain %q, but got %q", test.want, err)
			}
		})
	}
}

func TestModuleServerURLInvalid(t *testing.T) {
	tests := []struct {
		name         string
		moduleServer string
	}{
		{name: "without scheme", moduleServer: "docs.example.com"},
		{name: "unsupported scheme", moduleServer: "ftp://docs.example.com"},
		{name: "without host", moduleServer: "https://"},
		{name: "port without host", moduleServer: "https://:443/"},
		{name: "space in path", moduleServer: "https://docs.example.com/a b"},
		{name: "trailing space", moduleServer: "https://docs.example.com/ "},
		{name: "path only", moduleServer: "/"},
		{name: "query", moduleServer: "https://docs.example.com/?x=1"},
		{name: "fragment", moduleServer: "https://docs.example.com/#top"},
		{name: "unparsable", moduleServer: "https://docs.example.com/%zz"},
		{name: "IPv6 host without brackets", moduleServer: "http://::1/"},
		{name: "two ports", moduleServer: "https://docs.example.com:80:80/"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.ModuleServerURL(test.moduleServer),
			)
			if err == nil {
				t.Errorf("expected an error for module server URL %q", test.moduleServer)
			}
		})
	}
}

func TestPathWithoutRepository(t *testing.T) {
	tests := []struct {
		name         string
		path         string
		moduleServer string
	}{
		{name: "browser empty path, pkg.go.dev", path: "//"},
		{name: "browser empty path, github", path: "//", moduleServer: "https://github.com/kare"},
		{name: "browser cmd only, github", path: "/cmd/", moduleServer: "https://github.com/kare"},
		{name: "go tool empty path", path: "//?go-get=1"},
		{name: "go tool cmd only", path: "/cmd/?go-get=1"},
		// http.ServeMux redirects literal dot segments to a clean path before
		// they reach the handler, but passes escaped ones on.
		{name: "browser dot, pkg.go.dev", path: "/./x"},
		{name: "browser dot dot, pkg.go.dev", path: "/../x"},
		{name: "browser escaped dot dot, pkg.go.dev", path: "/%2e%2e/x"},
		{name: "browser cmd dot dot, pkg.go.dev", path: "/cmd/../x"},
		{name: "browser dot, custom", path: "/./x", moduleServer: "https://docs.example.com/go"},
		{name: "browser dot dot, custom", path: "/../x", moduleServer: "https://docs.example.com/go"},
		{name: "browser escaped dot dot, custom", path: "/%2e%2e/x", moduleServer: "https://docs.example.com/go"},
		{name: "browser cmd dot dot, custom", path: "/cmd/../x", moduleServer: "https://docs.example.com/go"},
		{name: "browser dot, github", path: "/./x", moduleServer: "https://github.com/kare"},
		{name: "browser dot dot, github", path: "/../x", moduleServer: "https://github.com/kare"},
		{name: "browser escaped dot dot, github", path: "/%2e%2e/x", moduleServer: "https://github.com/kare"},
		{name: "browser escaped dot dot and slash, github", path: "/%2e%2e%2fx", moduleServer: "https://github.com/kare"},
		{name: "browser cmd dot dot, github", path: "/cmd/../x", moduleServer: "https://github.com/kare"},
		{name: "browser dot dot after repository", path: "/a/../../x"},
		{name: "browser escaped dot dot after repository", path: "/a/%2e%2e/%2e%2e/x", moduleServer: "https://docs.example.com/go"},
		{name: "browser escaped slash and dot dot, github", path: "/a%2F..%2Fx", moduleServer: "https://github.com/kare"},
		{name: "browser dot at the end", path: "/a/."},
		{name: "go tool dot dot after repository", path: "/a/../x?go-get=1"},
		{name: "browser space", path: "/%20x"},
		{name: "browser line break, github", path: "/proj%0d%0aX:y/x", moduleServer: "https://github.com/kare"},
		{name: "go tool space", path: "/%20x?go-get=1"},
		{name: "go tool no-break space, cmd", path: "/cmd/a%C2%A0b?go-get=1"},
		{name: "go tool dot", path: "/./x?go-get=1"},
		{name: "go tool dot dot", path: "/../x?go-get=1"},
		{name: "go tool escaped dot dot", path: "/%2e%2e/x?go-get=1"},
		{name: "go tool cmd dot dot", path: "/cmd/../x?go-get=1"},
		{name: "browser cmd dot, github", path: "/cmd/.", moduleServer: "https://github.com/kare"},
		{name: "go tool cmd dot", path: "/cmd/.?go-get=1"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			opts := []vanity.Option{
				vanity.VCSURL("https://github.com/kare"),
				vanity.Log(log.New(io.Discard, "", 0)),
			}
			if test.moduleServer != "" {
				opts = append(opts, vanity.ModuleServerURL(test.moduleServer))
			}
			srv, err := vanity.NewHandlerWithOptions(opts...)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, addr+test.path, nil)
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			if res.StatusCode != http.StatusNotFound {
				t.Errorf("expected response status 404, but got %v", res.StatusCode)
			}
		})
	}
}

func TestGoTool(t *testing.T) {
	tests := []struct {
		path   string
		vcs    string
		vcsURL string
		result string
	}{
		{
			path:   "/gist?go-get=1",
			vcs:    "hg",
			vcsURL: "https://bitbucket.org/kare/",
			result: "kkn.fi/gist hg https://bitbucket.org/kare/gist",
		},
		{
			path:   "/set/?go-get=1",
			vcs:    "hg",
			vcsURL: "https://bitbucket.org/kare",
			result: "kkn.fi/set hg https://bitbucket.org/kare/set",
		},
		{
			path:   "/cmd/kkn.fi-srv?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare/",
			result: "kkn.fi/cmd/kkn.fi-srv git https://github.com/kare/kkn.fi-srv",
		},
		{
			path:   "/cmd/kkn.fi-srv/?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/cmd/kkn.fi-srv git https://github.com/kare/kkn.fi-srv",
		},
		{
			path:   "/pkgabc/sub/foo?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/pkgabc git https://github.com/kare/pkgabc",
		},
		{
			path:   "/pkgabc/sub/foo/?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/pkgabc git https://github.com/kare/pkgabc",
		},
		{
			path:   "/pkgabc/sub?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/pkgabc git https://github.com/kare/pkgabc",
		},
		{
			path:   "/cmd/kkn.fi-srv/internal/foo?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/cmd/kkn.fi-srv git https://github.com/kare/kkn.fi-srv",
		},
		{
			path:   "/lib%2B%2B/sub?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/lib++ git https://github.com/kare/lib++",
		},
		// Only the names "." and ".." are special, not other names with dots.
		{
			path:   "/.github/sub?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/.github git https://github.com/kare/.github",
		},
		{
			path:   "/a..b/sub?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/a..b git https://github.com/kare/a..b",
		},
		// The repository name is escaped in the repository URL, so that clients
		// do not resolve it to a parent of the repository. The import prefix
		// is not a URL and stays decoded.
		{
			path:   "/%252e%252e?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/%2e%2e git https://github.com/kare/%252e%252e",
		},
		{
			path:   "/..%3fx?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/..?x git https://github.com/kare/..%3Fx",
		},
		{
			path:   "/..%23x?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/..#x git https://github.com/kare/..%23x",
		},
		{
			path:   "/cmd/%252e%252e?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/cmd/%2e%2e git https://github.com/kare/%252e%252e",
		},
		{
			path:   "/cmd/..%3fx?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/cmd/..?x git https://github.com/kare/..%3Fx",
		},
		{
			path:   "/cmd/..%23x?go-get=1",
			vcs:    "git",
			vcsURL: "https://github.com/kare",
			result: "kkn.fi/cmd/..#x git https://github.com/kare/..%23x",
		},
		{
			path:   "/lib%2B%2B?go-get=1",
			vcs:    "git",
			vcsURL: "ssh://git@github.com/kare",
			result: "kkn.fi/lib++ git ssh://git@github.com/kare/lib++",
		},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, addr+test.path, nil)
			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCS(test.vcs),
				vanity.VCSURL(test.vcsURL),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Error(err)
			}
			srv.ServeHTTP(rec, req)

			res := rec.Result()
			body, _ := io.ReadAll(res.Body)
			// Compare the whole body, so that escaping or any other change
			// to the output of ordinary requests is caught.
			expected := fmt.Sprintf(`<meta name="go-import" content="%v">`, test.result)
			if string(body) != expected {
				t.Errorf("expecting url '%v' body to be:\n%v, but got:\n%v", test.path, expected, string(body))
			}
			if ct := res.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
				t.Errorf("expected text/html content type, but got %q", ct)
			}

			if res.StatusCode != http.StatusOK {
				t.Errorf("expected response status 200, but got %v", res.StatusCode)
			}
		})
	}
}

func TestGoToolEscapesMetaTag(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{
			name: "path",
			url:  `https://kkn.fi/x%22%3E%3Cscript%3Ealert(1)%3C/script%3E?go-get=1`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, test.url, nil)
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			body, _ := io.ReadAll(res.Body)
			if strings.Contains(string(body), "<script>") {
				t.Errorf("expected request values to be escaped, but got:\n%s", body)
			}
			if !strings.Contains(string(body), "&#34;&gt;&lt;script&gt;") {
				t.Errorf("expected escaped value in body, but got:\n%s", body)
			}
			if ct := res.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
				t.Errorf("expected text/html content type, but got %q", ct)
			}
		})
	}
}

func TestStaticDir(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{
			name: "with trailing slash",
			url:  "https://kkn.fi/",
		},
		{
			name: "without trailing slash",
			url:  "https://kkn.fi",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, test.url, nil)
			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.StaticDir("testdata", "/dir"),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Error(err)
			}
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			if res.StatusCode != http.StatusOK {
				t.Errorf("%v: expected response status 200, but got %v", test.name, res.StatusCode)
			}

			body, _ := io.ReadAll(res.Body)
			expected := `<!doctype html>
<html lang="en">
  <head>
    <title></title>
  </head>
  <body>
    <p>homepage</p>
  </body>
</html>
`
			if string(body) != expected {
				t.Errorf("%v: expecting body to match:\n'%v', but got:\n'%s'", test.name, expected, body)
			}
		})
	}
}

func TestModuleServerURLGitHubForms(t *testing.T) {
	tests := []struct {
		name            string
		moduleServerURL string
		want            string
	}{
		{name: "https", moduleServerURL: "https://github.com/kare", want: "https://github.com/kare/foo"},
		{name: "http", moduleServerURL: "http://github.com/kare", want: "http://github.com/kare/foo"},
		{name: "www", moduleServerURL: "https://www.github.com/kare/", want: "https://www.github.com/kare/foo"},
		{name: "upper case host", moduleServerURL: "https://GitHub.com/kare/", want: "https://GitHub.com/kare/foo"},
		{name: "upper case scheme", moduleServerURL: "HTTPS://github.com/kare", want: "HTTPS://github.com/kare/foo"},
		{name: "port", moduleServerURL: "https://github.com:443/kare", want: "https://github.com:443/kare/foo"},
		{name: "other subdomain", moduleServerURL: "https://docs.github.com/", want: "https://docs.github.com/kkn.fi/foo/bar"},
		{name: "longer host", moduleServerURL: "https://github.com.example.com/", want: "https://github.com.example.com/kkn.fi/foo/bar"},
		{name: "user info", moduleServerURL: "https://github.com@example.com/", want: "https://github.com@example.com/kkn.fi/foo/bar"},
		{name: "path", moduleServerURL: "https://example.com/github.com/", want: "https://example.com/github.com/kkn.fi/foo/bar"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.ModuleServerURL(test.moduleServerURL),
				vanity.Domain("kkn.fi"),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, addr+"/foo/bar", nil)
			srv.ServeHTTP(rec, req)
			if rec.Code != http.StatusTemporaryRedirect {
				t.Errorf("expected response status %v, but got %v", http.StatusTemporaryRedirect, rec.Code)
			}
			if got := rec.Header().Get("Location"); got != test.want {
				t.Errorf("expected location %q, but got %q", test.want, got)
			}
		})
	}
}

func TestModuleServerURLLastValueWins(t *testing.T) {
	tests := []struct {
		name string
		urls []string
		want string
	}{
		{name: "GitHub, then default", urls: []string{"https://github.com/kare", ""}, want: "https://pkg.go.dev/kkn.fi/foo/bar"},
		{name: "GitHub, then other", urls: []string{"https://github.com/kare", "https://docs.example.com"}, want: "https://docs.example.com/kkn.fi/foo/bar"},
		{name: "other, then GitHub", urls: []string{"https://docs.example.com", "https://github.com/kare"}, want: "https://github.com/kare/foo"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			opts := []vanity.Option{
				vanity.VCSURL("https://github.com/kare"),
				vanity.Domain("kkn.fi"),
				vanity.Log(log.New(io.Discard, "", 0)),
			}
			for _, u := range test.urls {
				opts = append(opts, vanity.ModuleServerURL(u))
			}
			srv, err := vanity.NewHandlerWithOptions(opts...)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, addr+"/foo/bar", nil)
			srv.ServeHTTP(rec, req)
			if got := rec.Header().Get("Location"); got != test.want {
				t.Errorf("expected location %q, but got %q", test.want, got)
			}
		})
	}
}

func TestModuleServerURLGitHubWithoutHost(t *testing.T) {
	srv, err := vanity.NewHandlerWithOptions(
		vanity.VCSURL("https://github.com/kare"),
		vanity.ModuleServerURL("http://www.github.com/kare"),
		vanity.Log(log.New(io.Discard, "", 0)),
	)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/foo/bar", nil)
	req.Host = ""
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusTemporaryRedirect {
		t.Errorf("expected response status %v, but got %v", http.StatusTemporaryRedirect, rec.Code)
	}
	const want = "http://www.github.com/kare/foo"
	if got := rec.Header().Get("Location"); got != want {
		t.Errorf("expected location %q, but got %q", want, got)
	}
}

func TestHeadMatchesGet(t *testing.T) {
	h, err := vanity.NewHandlerWithOptions(
		vanity.VCSURL("https://github.com/kare"),
		vanity.Domain("kkn.fi"),
		vanity.StaticDir("testdata", "/static"),
		vanity.Log(log.New(io.Discard, "", 0)),
	)
	if err != nil {
		t.Fatal(err)
	}
	// The HTTP server leaves out the body, so a recorder is not enough.
	srv := httptest.NewServer(h)
	defer srv.Close()
	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	fetch := func(t *testing.T, method, path string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res, string(body)
	}

	tests := []struct {
		path   string
		status int
	}{
		{path: "/", status: http.StatusOK},
		{path: "/robots.txt", status: http.StatusOK},
		{path: "/foo?go-get=1", status: http.StatusOK},
		{path: "/foo", status: http.StatusTemporaryRedirect},
		{path: "/static", status: http.StatusMovedPermanently},
		{path: "/static/", status: http.StatusOK},
		{path: "/static/missing", status: http.StatusNotFound},
		{path: "/cmd/?go-get=1", status: http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			get, _ := fetch(t, http.MethodGet, test.path)
			head, body := fetch(t, http.MethodHead, test.path)
			if get.StatusCode != test.status || head.StatusCode != test.status {
				t.Errorf("expected response status %v, but got %v for GET and %v for HEAD", test.status, get.StatusCode, head.StatusCode)
			}
			if body != "" {
				t.Errorf("expected no body for HEAD, but got %q", body)
			}
			for _, name := range []string{"Content-Type", "Location"} {
				if g, h := get.Header.Get(name), head.Header.Get(name); g != h {
					t.Errorf("expected %s %q as for GET, but got %q", name, g, h)
				}
			}
			// The length can be left out for HEAD, as http.Redirect does.
			const length = "Content-Length"
			if g, h := get.Header.Get(length), head.Header.Get(length); h != "" && g != h {
				t.Errorf("expected %s %q as for GET, but got %q", length, g, h)
			}
		})
	}
}

func TestHeadWithoutHost(t *testing.T) {
	srv, err := vanity.NewHandlerWithOptions(
		vanity.VCSURL("https://github.com/kare"),
		vanity.Log(log.New(io.Discard, "", 0)),
	)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodHead, "/foo", nil)
	req.Host = ""
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected response status %v, but got %v", http.StatusBadRequest, rec.Code)
	}
}

func TestIndexPageHandlerGetsHead(t *testing.T) {
	var method string
	index := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
	})
	srv, err := vanity.NewHandlerWithOptions(
		vanity.VCSURL("https://github.com/kare"),
		vanity.IndexPageHandler(index),
		vanity.Log(log.New(io.Discard, "", 0)),
	)
	if err != nil {
		t.Fatal(err)
	}
	srv.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodHead, addr+"/", nil))
	if method != http.MethodHead {
		t.Errorf("expected the index page handler to get %v, but got %q", http.MethodHead, method)
	}
}

func TestAllowHeader(t *testing.T) {
	tests := []struct {
		method string
		path   string
		status int
		want   string
	}{
		{method: http.MethodPost, path: "/", status: http.StatusMethodNotAllowed, want: "GET, HEAD"},
		{method: http.MethodPost, path: "/gist", status: http.StatusMethodNotAllowed, want: "GET, HEAD"},
		{method: http.MethodHead, path: "/gist", status: http.StatusTemporaryRedirect, want: ""},
		{method: http.MethodOptions, path: "/gist?go-get=1", status: http.StatusMethodNotAllowed, want: "GET, HEAD"},
		{method: http.MethodPost, path: "/robots.txt", status: http.StatusMethodNotAllowed, want: "GET, HEAD"},
		{method: http.MethodDelete, path: "/static/a.css", status: http.StatusMethodNotAllowed, want: "GET, HEAD"},
		{method: http.MethodGet, path: "/gist", status: http.StatusTemporaryRedirect, want: ""},
	}
	for _, test := range tests {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			t.Parallel()

			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.StaticDir("testdata", "/static/"),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(test.method, addr+test.path, nil)
			srv.ServeHTTP(rec, req)
			if rec.Code != test.status {
				t.Errorf("expected response status %v, but got %v", test.status, rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != test.want {
				t.Errorf("expected Allow header %q, but got %q", test.want, got)
			}
		})
	}
}

func TestModuleProxy(t *testing.T) {
	tests := []struct {
		name   string
		vcsURL string
		path   string
		want   string
	}{
		{name: "root", vcsURL: "https://proxy.example.com", path: "/foo", want: "kkn.fi/foo mod https://proxy.example.com"},
		{name: "trailing slash", vcsURL: "https://proxy.example.com/", path: "/foo", want: "kkn.fi/foo mod https://proxy.example.com"},
		{name: "proxy path", vcsURL: "https://example.com/proxy", path: "/foo", want: "kkn.fi/foo mod https://example.com/proxy"},
		{name: "subpackage", vcsURL: "https://proxy.example.com", path: "/foo/bar", want: "kkn.fi/foo mod https://proxy.example.com"},
		{name: "cmd", vcsURL: "https://proxy.example.com", path: "/cmd/foo", want: "kkn.fi/cmd/foo mod https://proxy.example.com"},
		{name: "major version", vcsURL: "https://proxy.example.com", path: "/foo/v2", want: "kkn.fi/foo mod https://proxy.example.com"},
		{name: "cmd, major version", vcsURL: "https://proxy.example.com", path: "/cmd/foo/v2", want: "kkn.fi/cmd/foo mod https://proxy.example.com"},
		{name: "escaped proxy path", vcsURL: "https://example.com/a%2Fb", path: "/foo", want: "kkn.fi/foo mod https://example.com/a%2Fb"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCS("mod"),
				vanity.VCSURL(test.vcsURL),
				vanity.Domain("kkn.fi"),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, addr+test.path+"?go-get=1", nil)
			srv.ServeHTTP(rec, req)
			want := `<meta name="go-import" content="` + test.want + `">`
			if got := rec.Body.String(); got != want {
				t.Errorf("expected meta tag %q, but got %q", want, got)
			}
		})
	}
}

func TestMercurial(t *testing.T) {
	srv, err := vanity.NewHandlerWithOptions(
		vanity.VCS("hg"),
		vanity.VCSURL("https://hg.example.com/kare"),
		vanity.Domain("kkn.fi"),
		vanity.Log(log.New(io.Discard, "", 0)),
	)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, addr+"/foo/bar?go-get=1", nil)
	srv.ServeHTTP(rec, req)
	want := `<meta name="go-import" content="kkn.fi/foo hg https://hg.example.com/kare/foo">`
	if got := rec.Body.String(); got != want {
		t.Errorf("expected meta tag %q, but got %q", want, got)
	}
}

func TestStaticDirPathBoundary(t *testing.T) {
	tests := []struct {
		name    string
		urlPath string
		path    string
		status  int
	}{
		{name: "directory", urlPath: "/static", path: "/static", status: http.StatusMovedPermanently},
		{name: "directory with slash", urlPath: "/static", path: "/static/", status: http.StatusOK},
		{name: "missing file", urlPath: "/static", path: "/static/missing", status: http.StatusNotFound},
		{name: "package", urlPath: "/static", path: "/staticcheck", status: http.StatusTemporaryRedirect},
		{name: "package, go tool", urlPath: "/static", path: "/staticcheck/sub?go-get=1", status: http.StatusOK},
		{name: "slash, directory", urlPath: "/static/", path: "/static/", status: http.StatusOK},
		{name: "slash, missing file", urlPath: "/static/", path: "/static/missing", status: http.StatusNotFound},
		{name: "slash, package", urlPath: "/static/", path: "/staticcheck", status: http.StatusTemporaryRedirect},
		{name: "slash, bare path", urlPath: "/static/", path: "/static", status: http.StatusTemporaryRedirect},
		{name: "prefixed file name", urlPath: "/static", path: "/staticindex.html", status: http.StatusTemporaryRedirect},
		{name: "missing file, go tool", urlPath: "/static", path: "/static/x?go-get=1", status: http.StatusNotFound},
		{name: "two components, package", urlPath: "/a/b", path: "/a/bc", status: http.StatusTemporaryRedirect},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.StaticDir("testdata", test.urlPath),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, addr+test.path, nil)
			srv.ServeHTTP(rec, req)
			if rec.Code != test.status {
				t.Errorf("expected response status %v, but got %v", test.status, rec.Code)
			}
		})
	}
}

func TestStaticDirDoesNotListDirectories(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"empty", "files", "page", "odd/index.html"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"secret.txt", "files/secret.txt", "page/index.html", "odd/index.html/secret.txt"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("content of "+f), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	srv, err := vanity.NewHandlerWithOptions(
		vanity.VCSURL("https://github.com/kare"),
		vanity.StaticDir(dir, "/static/"),
		vanity.Log(log.New(io.Discard, "", 0)),
	)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		path   string
		status int
		body   string
	}{
		{name: "root", path: "/static/", status: http.StatusNotFound},
		{name: "directory", path: "/static/files/", status: http.StatusNotFound},
		{name: "directory without slash", path: "/static/files", status: http.StatusNotFound},
		{name: "empty directory", path: "/static/empty/", status: http.StatusNotFound},
		{name: "index.html is a directory", path: "/static/odd/", status: http.StatusNotFound},
		{name: "file", path: "/static/files/secret.txt", status: http.StatusOK, body: "content of files/secret.txt"},
		{name: "index page", path: "/static/page/", status: http.StatusOK, body: "content of page/index.html"},
		{name: "index page without slash", path: "/static/page", status: http.StatusMovedPermanently},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, addr+test.path, nil))
			if rec.Code != test.status {
				t.Errorf("expected response status %v, but got %v", test.status, rec.Code)
			}
			body := rec.Body.String()
			if test.body != "" && body != test.body {
				t.Errorf("expected body %q, but got %q", test.body, body)
			}
			if test.body == "" && strings.Contains(body, "secret.txt") {
				t.Errorf("expected no file names, but got %q", body)
			}
		})
	}
}

func TestIndexPageDoesNotListDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "index.html"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html", "secret.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	srv, err := vanity.NewHandlerWithOptions(
		vanity.VCSURL("https://github.com/kare"),
		vanity.StaticDir(dir, "/static/"),
		vanity.Log(log.New(io.Discard, "", 0)),
	)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, addr+"/", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected response status %v, but got %v", http.StatusNotFound, rec.Code)
	}
	if body := rec.Body.String(); strings.Contains(body, "secret.txt") {
		t.Errorf("expected no file names, but got %q", body)
	}
}

func TestStaticDirHidesDirectoryWithoutIndex(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "files", "secret.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("files", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	srv, err := vanity.NewHandlerWithOptions(
		vanity.VCSURL("https://github.com/kare"),
		vanity.StaticDir(dir, "/static/"),
		vanity.Log(log.New(io.Discard, "", 0)),
	)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		method string
		path   string
		header http.Header
	}{
		{name: "HEAD", method: http.MethodHead, path: "/static/files/"},
		{name: "range", method: http.MethodGet, path: "/static/files/", header: http.Header{"Range": {"bytes=0-1"}}},
		{name: "if modified since", method: http.MethodGet, path: "/static/files/", header: http.Header{"If-Modified-Since": {"Fri, 01 Jan 2100 00:00:00 GMT"}}},
		{name: "double slash", method: http.MethodGet, path: "/static//files//"},
		{name: "dot segments", method: http.MethodGet, path: "/static/files/../files/"},
		{name: "escaped dot segments", method: http.MethodGet, path: "/static/files/%2e%2e/files/"},
		{name: "escaped slash", method: http.MethodGet, path: "/static/files%2F"},
		{name: "symbolic link", method: http.MethodGet, path: "/static/link/"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(test.method, addr+test.path, nil)
			maps.Copy(req.Header, test.header)
			srv.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Errorf("expected response status %v, but got %v", http.StatusNotFound, rec.Code)
			}
			if body := rec.Body.String(); strings.Contains(body, "secret.txt") {
				t.Errorf("expected no file names, but got %q", body)
			}
		})
	}
}

func TestStaticDirRedirectsToSlash(t *testing.T) {
	tests := []struct {
		name     string
		urlPath  string
		path     string
		location string
	}{
		// The location is relative, so that it also works behind a proxy that
		// strips a path prefix.
		{name: "directory", urlPath: "/static", path: "/static", location: "static/"},
		{name: "query", urlPath: "/static", path: "/static?v=1", location: "static/?v=1"},
		{name: "two components", urlPath: "/a/b", path: "/a/b", location: "b/"},
		{name: "escaped", urlPath: "/a b?", path: "/a%20b%3F", location: "a%20b%3F/"},
		{name: "escaped query", urlPath: "/static", path: "/static?x=a%0d%0ab&y=//example.com", location: "static/?x=a%0d%0ab&y=//example.com"},
		{name: "escaped letter", urlPath: "/static", path: "/%73tatic", location: "static/"},
		{name: "not a scheme", urlPath: "/a:b", path: "/a:b", location: "./a:b/"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.StaticDir("testdata", test.urlPath),
				vanity.Log(log.New(io.Discard, "", 0)),
			)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, addr+test.path, nil)
			srv.ServeHTTP(rec, req)
			if rec.Code != http.StatusMovedPermanently {
				t.Errorf("expected response status %v, but got %v", http.StatusMovedPermanently, rec.Code)
			}
			if location := rec.Header().Get("Location"); location != test.location {
				t.Errorf("expected location %q, but got %q", test.location, location)
			}
		})
	}
}

func TestRobotsTxt(t *testing.T) {
	tests := []struct {
		name  string
		value string
	}{
		{
			name:  "GET default /robots.txt",
			value: ``,
		},
		{
			name:  "GET custom /robots.txt",
			value: `robots are here`,
		},
		{
			name:  "GET /robots.txt that looks like HTML",
			value: `<!-- robots are here -->`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "https://kkn.fi/robots.txt", nil)
			srv, err := vanity.NewHandlerWithOptions(
				vanity.VCSURL("https://github.com/kare"),
				vanity.RobotsTxt(test.value),
			)
			if err != nil {
				t.Error(err)
			}
			srv.ServeHTTP(rec, req)
			res := rec.Result()
			if res.StatusCode != http.StatusOK {
				t.Errorf("%v: expected response status 200, but got %v", test.name, res.StatusCode)
			}
			if ct := res.Header.Get("Content-Type"); ct != "text/plain; charset=utf-8" {
				t.Errorf("expected plain text content type, but got %q", ct)
			}

			body, _ := io.ReadAll(res.Body)
			expected := vanity.DefaultRobotsTxt
			if test.value != "" {
				expected = test.value
			}
			if string(body) != expected {
				t.Errorf("%v: expecting body to match:\n'%v', but got:\n'%s'", test.name, expected, body)
			}
		})
	}
}

func TestRobotsTxtDefaultWithoutOption(t *testing.T) {
	srv, err := vanity.NewHandlerWithOptions(vanity.VCSURL("https://github.com/kare"))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://kkn.fi/robots.txt", nil)
	srv.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Result().Body)
	if string(body) != vanity.DefaultRobotsTxt {
		t.Errorf("expecting default robots.txt:\n'%v', but got:\n'%s'", vanity.DefaultRobotsTxt, body)
	}
}

func ExampleNewHandlerWithOptions() {
	errorLog := log.New(os.Stderr, "vanity: ", log.Ldate|log.Ltime|log.LUTC)
	srv, err := vanity.NewHandlerWithOptions(
		vanity.ModuleServerURL("https://pkg.go.dev"),
		vanity.VCSURL("https://github.com/kare"),
		vanity.VCS("git"),
		vanity.Domain("go.kkn.fi"),
		vanity.Log(errorLog),
		vanity.StaticDir("testdata", "/.static/"),
		vanity.IndexPageHandler(vanity.DefaultIndexPageHandler("testdata/index.html")),
	)
	if err != nil {
		log.Fatal(err)
	}
	http.Handle("/", srv)
	// Output:
}
