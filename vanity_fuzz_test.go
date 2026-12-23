package vanity_test

import (
	"bufio"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"kkn.fi/vanity/v2"
)

// goImport returns the content of the go-import tag in body. It fails the test
// if body has anything but one meta element.
func goImport(t *testing.T, body string) string {
	t.Helper()
	content, hasPrefix := strings.CutPrefix(body, `<meta name="go-import" content="`)
	content, hasSuffix := strings.CutSuffix(content, `">`)
	if !hasPrefix || !hasSuffix || strings.ContainsAny(content, `<>"`) {
		t.Fatalf("want one go-import meta element, got %q", body)
	}
	return html.UnescapeString(content)
}

// escapeNonASCII escapes s in the same way as http.Redirect.
func escapeNonASCII(s string) string {
	var b strings.Builder
	for i := range len(s) {
		if s[i] < utf8.RuneSelf {
			b.WriteByte(s[i])
		} else {
			fmt.Fprintf(&b, "%%%02x", s[i])
		}
	}
	return b.String()
}

// readRequest parses a GET request as the net/http server does. ok is false if
// the server would reject it.
func readRequest(target, host string) (r *http.Request, ok bool) {
	// The server allows only these characters in the Host header. The host of
	// an absolute target can have others.
	invalid := func(c rune) bool {
		isAlnum := 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
		return !isAlnum && !strings.ContainsRune("!$%&'()*+,-.:;=[]_~", c)
	}
	if strings.ContainsFunc(host, invalid) || strings.ContainsAny(target, "\r\n") {
		return nil, false
	}
	raw := "GET " + target + " HTTP/1.1\r\nHost: " + host + "\r\n\r\n"
	r, err := http.ReadRequest(bufio.NewReader(strings.NewReader(raw)))
	return r, err == nil
}

// Hosts that an import path can begin with, but for the names of Windows devices.
var (
	validHost  = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9-])?$`)
	deviceName = regexp.MustCompile(`^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\.|$)`)
)

func FuzzServeHTTP(f *testing.F) {
	f.Add("/", "kkn.fi", false, false)
	f.Add("/robots.txt", "kkn.fi", false, false)
	f.Add("/vanity", "kkn.fi:8080", false, false)
	f.Add("/vanity/sub?go-get=1", "[::1]:8080", false, false)
	f.Add("/cmd/vanity?go-get=1", "", true, false)
	f.Add("/%22%3E%3Cscript%3E?go-get=1", "kkn.fi", false, true)
	f.Add("/a%23b/c%20d?go-get=1", "kkn.fi", false, false)
	f.Add("/a/%2e%2e/%2e%2e/x", "kkn.fi", false, false)
	f.Add("/a%3Fb", "kkn.fi", false, true)
	f.Add("/vanity", "a:b:c", false, false)
	f.Add("/vanity", "kkn.fi.:80", false, false)
	f.Add("/vanity?go-get=1", "KKN.fi", false, false)
	f.Add("//example.com/%2e%2e", "", false, true)
	f.Add("/../vanity?go-get=1", "kkn.fi", false, false)
	f.Add("/vanity?go-get=1", "", false, true)
	f.Add(`http://a"b<c>/vanity?go-get=1`, "kkn.fi", false, false)
	f.Add("http://%C3%A4%FF/vanity", "kkn.fi", false, false)
	f.Fuzz(func(t *testing.T, target, host string, setDomain, gitHub bool) {
		r, ok := readRequest(target, host)
		// A path without a leading slash is possible only as "*".
		if !ok || r.URL.Path != "" && !strings.HasPrefix(r.URL.Path, "/") {
			t.Skip()
		}
		opts := []vanity.Option{vanity.VCSURL("https://vcs.example/kare")}
		domain := strings.TrimSuffix(strings.ToLower((&url.URL{Host: r.Host}).Hostname()), ".")
		if !validHost.MatchString(domain) || deviceName.MatchString(domain) {
			domain = ""
		}
		if setDomain {
			domain = "kkn.fi"
			opts = append(opts, vanity.Domain(domain))
		}
		if gitHub {
			opts = append(opts, vanity.ModuleServerURL("https://github.com/kare/"))
		}
		h, err := vanity.NewHandlerWithOptions(opts...)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		// The repository is the first path component, or the second after cmd.
		prefix, path := "/", r.URL.Path
		if rest, isCmd := strings.CutPrefix(path, "/cmd/"); isCmd {
			prefix, path = "/cmd/", rest
		}
		repo, _, _ := strings.Cut(strings.TrimLeft(path, "/"), "/")

		hasDots := strings.Contains(path+"/", "/./") || strings.Contains(path+"/", "/../")

		goTool := r.URL.Query().Get("go-get") == "1"
		var wantCode int
		switch {
		case r.URL.Path == "/robots.txt":
			wantCode = http.StatusOK
		case r.URL.Path == "/" || r.URL.Path == "":
			wantCode = http.StatusNotFound
		case domain == "" && (goTool || !gitHub):
			wantCode = http.StatusBadRequest
		case repo == "" || repo == "." || repo == ".." || hasDots || len(strings.Fields("x"+repo+"x")) > 1:
			wantCode = http.StatusNotFound
		case goTool:
			wantCode = http.StatusOK
		default:
			wantCode = http.StatusTemporaryRedirect
		}
		if w.Code != wantCode {
			t.Fatalf("status is %d, want %d", w.Code, wantCode)
		}

		switch w.Code {
		case http.StatusOK:
			if r.URL.Path == "/robots.txt" {
				return
			}
			want := domain + prefix + repo + " git https://vcs.example/kare/" + url.PathEscape(repo)
			got := goImport(t, w.Body.String())
			if got != want {
				t.Errorf("go-import is %q, want %q", got, want)
			}
			if len(strings.Fields(got)) != 3 {
				t.Errorf("go-import %q does not have three fields", got)
			}
		case http.StatusTemporaryRedirect:
			want := "https://pkg.go.dev/" + escapeNonASCII(domain) + r.URL.EscapedPath()
			if gitHub {
				want = "https://github.com/kare/" + url.PathEscape(repo)
			}
			if got := w.Header().Get("Location"); got != want {
				t.Errorf("redirect to %q, want %q", got, want)
			}
		}
	})
}

func FuzzURLOptions(f *testing.F) {
	f.Add("https://github.com/kare", "", "")
	f.Add("https://github.com/kare/", "https://github.com/kare/", "kkn.fi")
	f.Add("ssh://git@example.com:22/kare", "http://localhost:8080/go", "example.com/go")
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
		if domain == "" {
			domain = "kkn.fi"
		}
		if moduleServerURL == "" {
			moduleServerURL = "https://pkg.go.dev/"
		}

		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://kkn.fi/repo/sub?go-get=1", nil))
		got := goImport(t, w.Body.String())
		want := domain + "/repo git " + strings.TrimSuffix(vcsURL, "/") + "/repo"
		if got != want {
			t.Errorf("go-import is %q, want %q", got, want)
		}
		if len(strings.Fields(got)) != 3 || strings.Contains(got, "#") {
			t.Errorf("go-import %q does not name a repository", got)
		}

		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://kkn.fi/repo/sub", nil))
		moduleServer, err := url.Parse(moduleServerURL)
		if err != nil {
			t.Fatal(err)
		}
		path := "/" + domain + "/repo/sub"
		if name := strings.ToLower(moduleServer.Hostname()); name == "github.com" || name == "www.github.com" {
			path = "/repo"
		}
		want = escapeNonASCII(strings.TrimSuffix(moduleServerURL, "/") + path)
		got = w.Header().Get("Location")
		if got != want {
			t.Errorf("redirect to %q, want %q", got, want)
		}
		// The path must not end up in the query or the fragment.
		location, err := url.Parse(got)
		if err != nil {
			t.Fatalf("redirect to an invalid URL: %v", err)
		}
		if !strings.HasSuffix(location.Path, path) {
			t.Errorf("the path of the redirect to %q does not end with %q", got, path)
		}
	})
}
