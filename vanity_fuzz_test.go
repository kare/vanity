package vanity_test

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"unicode"

	"kkn.fi/vanity/v2"
)

// goImport returns the fields of the go-import tag in body. It fails the test
// if body has anything but one meta element.
func goImport(t *testing.T, body string) []string {
	t.Helper()
	content, hasPrefix := strings.CutPrefix(body, `<meta name="go-import" content="`)
	content, hasSuffix := strings.CutSuffix(content, `">`)
	if !hasPrefix || !hasSuffix || strings.ContainsAny(content, `<>"`) {
		t.Fatalf("want one go-import meta element, got %q", body)
	}
	return strings.Fields(html.UnescapeString(content))
}

// validHost reports whether the net/http server accepts host as a Host header.
func validHost(host string) bool {
	return !strings.ContainsFunc(host, func(c rune) bool {
		isAlnum := 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
		return !isAlnum && !strings.ContainsRune("!$%&'()*+,-.:;=[]_~", c)
	})
}

func FuzzServeHTTP(f *testing.F) {
	f.Add("/", "kkn.fi", false, false)
	f.Add("/robots.txt", "kkn.fi", false, false)
	f.Add("/vanity", "kkn.fi:8080", false, false)
	f.Add("/vanity/sub?go-get=1", "[::1]:8080", false, false)
	f.Add("/cmd/vanity?go-get=1", "", true, false)
	f.Add("/%22%3E%3Cscript%3E?go-get=1", "kkn.fi", false, true)
	f.Add("//example.com/%2e%2e", "", false, true)
	f.Fuzz(func(t *testing.T, target, host string, setDomain, gitHub bool) {
		// The net/http server parses the request in the same way.
		u, err := url.ParseRequestURI(target)
		if err != nil || !validHost(host) {
			t.Skip()
		}
		opts := []vanity.Option{vanity.VCSURL("https://vcs.example/kare")}
		if setDomain {
			opts = append(opts, vanity.Domain("kkn.fi"))
		}
		moduleServer := "https://pkg.go.dev/"
		if gitHub {
			moduleServer = "https://github.com/kare/"
			opts = append(opts, vanity.ModuleServerURL(moduleServer))
		}
		h, err := vanity.NewHandlerWithOptions(opts...)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, &http.Request{Method: http.MethodGet, URL: u, Host: host})

		switch w.Code {
		case http.StatusOK:
			if u.Path == "/robots.txt" {
				return
			}
			fields := goImport(t, w.Body.String())
			// White space in the path adds fields to the tag. An import path
			// cannot have any, so the go tool never sends such a request.
			if strings.ContainsFunc(u.Path, unicode.IsSpace) {
				return
			}
			if len(fields) != 3 || fields[1] != "git" || !strings.HasPrefix(fields[2], "https://vcs.example/kare/") {
				t.Errorf("go-import fields are %q", fields)
			}
		case http.StatusTemporaryRedirect:
			if location := w.Header().Get("Location"); !strings.HasPrefix(location, moduleServer) {
				t.Errorf("redirect leaves %s: %q", moduleServer, location)
			}
		case http.StatusBadRequest, http.StatusNotFound:
		default:
			t.Errorf("unexpected status %d", w.Code)
		}
	})
}

func FuzzURLOptions(f *testing.F) {
	f.Add("https://github.com/kare", "", "")
	f.Add("https://github.com/kare/", "https://github.com/kare/", "kkn.fi")
	f.Add("ssh://git@example.com:22/kare", "http://localhost:8080", "example.com/go")
	f.Add("https://example.com/?repo=", "https://WWW.GitHub.com", "localhost")
	f.Add("https://example.com/#a", "", "")
	f.Add("https://example.com/", "https://example.com/?q", "")
	f.Add("https://example.com/", "", "https://kkn.fi")
	f.Fuzz(func(t *testing.T, vcsURL, moduleServerURL, domain string) {
		h, err := vanity.NewHandlerWithOptions(
			vanity.VCSURL(vcsURL),
			vanity.ModuleServerURL(moduleServerURL),
			vanity.Domain(domain),
		)
		if err != nil {
			if h != nil {
				t.Errorf("got a handler and the error %v", err)
			}
			return
		}

		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://kkn.fi/repo/sub?go-get=1", nil))
		if domain == "" {
			domain = "kkn.fi"
		}
		fields := goImport(t, w.Body.String())
		if len(fields) != 3 || fields[0] != domain+"/repo" || fields[2] != strings.TrimSuffix(vcsURL, "/")+"/repo" {
			t.Fatalf("go-import fields are %q", fields)
		}
		if strings.Contains(fields[2], "#") {
			t.Errorf("the repository name is in the fragment of %q", fields[2])
		}

		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://kkn.fi/repo/sub", nil))
		if moduleServerURL == "" {
			moduleServerURL = "https://pkg.go.dev/"
		}
		want, err := url.Parse(moduleServerURL)
		if err != nil {
			t.Fatal(err)
		}
		got, err := url.Parse(w.Header().Get("Location"))
		if err != nil {
			t.Fatalf("redirect to an invalid URL: %v", err)
		}
		if got.Scheme != want.Scheme || got.Host != want.Host {
			t.Errorf("redirect to %s, want the server of %s", got, want)
		}
	})
}
