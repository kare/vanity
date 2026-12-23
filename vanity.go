// Package vanity is an HTTP handler for Go vanity import paths. It answers the go
// tool with a go-import meta tag that points to the source code repository, and
// redirects browsers to the package documentation.
//
// The first component of the request path names the repository, so with the VCS
// URL https://github.com/kare the import path kkn.fi/project/sub/package maps to
// https://github.com/kare/project. Below /cmd/ it is the second component:
// kkn.fi/cmd/tcpproxy maps to https://github.com/kare/tcpproxy. The path /cmd
// alone maps to a repository named cmd.
//
// The go tool fetches import paths over HTTPS, unless the user has allowed plain
// HTTP with GOINSECURE. Serve the handler over HTTPS or behind a proxy that does.
package vanity

import (
	"errors"
	"fmt"
	"html"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"
)

type (
	handler struct {
		log              Logger
		vcs              string
		vcsURL           string
		vcsScheme        string // scheme of vcsURL in lower case
		domain           string
		moduleServerURL  string
		gitHub           bool // moduleServerURL is GitHub, not a module server
		static           *staticDir
		indexPageHandler http.Handler
		robotsTxt        string
	}
	staticDir struct {
		uRLPath string
		files   http.Handler // serves the directory at the root path
		fs      http.Handler // serves the directory at uRLPath
	}
	// Option configures the handler that NewHandlerWithOptions returns. Options
	// are made with the functions of this package, such as VCSURL.
	Option func(*handler) error
	// Logger describes functions available for logging purposes.
	Logger interface {
		Printf(format string, v ...any)
	}
)

const (
	// mPkgGoDev is the default module server by Google.
	mPkgGoDev = "https://pkg.go.dev/"
)

// DefaultIndexPageHandler serves given indexFilePath over HTTP via http.ServeFile(w, r, name).
func DefaultIndexPageHandler(indexFilePath string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, indexFilePath)
	})
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The body is written for HEAD too: the net/http server discards it.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		// RFC 9110 requires the header in a 405 response.
		w.Header().Set("Allow", "GET, HEAD")
		status := http.StatusMethodNotAllowed
		http.Error(w, http.StatusText(status), status)
		return
	}

	if r.URL.Path != "" && !strings.HasPrefix(r.URL.Path, "/") {
		r = withLeadingSlash(r)
	}

	if h.static != nil && h.static.contains(r.URL.Path) {
		if r.URL.Path == h.static.uRLPath && !strings.HasSuffix(r.URL.Path, "/") {
			// Relative links in the index page resolve to the static files
			// only below a trailing slash. The location is relative, as in
			// http.FileServer; http.Redirect would make it absolute.
			target := url.URL{Path: path.Base(r.URL.Path) + "/", RawQuery: r.URL.RawQuery}
			w.Header().Set("Location", target.String())
			w.WriteHeader(http.StatusMovedPermanently)
			return
		}
		h.static.fs.ServeHTTP(w, r)
		return
	}

	if r.URL.Path == "/" || r.URL.Path == "" {
		if h.indexPageHandler != nil {
			h.indexPageHandler.ServeHTTP(w, r)
			return
		}
		if h.static != nil {
			h.static.files.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
		return
	}

	if r.URL.Path == "/robots.txt" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = fmt.Fprintf(w, "%s", h.robotsTxt)
		return
	}

	domain := h.domain
	if domain == "" {
		domain = requestDomain(r.Host)
	}
	// The parameter is read from the URL, because FormValue would also read the
	// request body.
	goTool := r.URL.Query().Get("go-get") == "1"
	// Redirects to GitHub do not use the domain.
	if domain == "" && (goTool || !h.gitHub) {
		status := http.StatusBadRequest
		http.Error(w, http.StatusText(status), status)
		return
	}
	// Respond to Go tool with vcs info meta tag
	if goTool {
		prefix, repo, ok := repoRoot(r.URL.Path)
		if !ok {
			http.NotFound(w, r)
			return
		}
		vcsroot := h.vcsURL + url.PathEscape(repo)
		if h.vcs == "mod" {
			// The URL of a module proxy is the same for all modules: the go
			// tool appends the module path to it.
			vcsroot = stripSuffixSlash(h.vcsURL)
		}
		// The import prefix must name the repository root, not the requested
		// subpackage: go get verifies it by fetching the root's meta tag. It
		// is not a URL but is compared with the import path, so it is not
		// percent-encoded.
		importRoot := domain + prefix + repo

		// The path and, without Domain(), the host come from the request:
		// escape them so they cannot break out of the attribute.
		content := html.EscapeString(fmt.Sprintf("%v %v %v", importRoot, h.vcs, vcsroot))
		metaTag := fmt.Sprintf(`<meta name="go-import" content="%v">`, content)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := w.Write([]byte(metaTag)); err != nil {
			h.log.Printf("vanity: i/o error writing go tool http response: %v", err)
		}
		return
	}

	// Redirect browsers to Go module site.
	_, repo, ok := repoRoot(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	url := h.browserURL(domain, r.URL.EscapedPath(), repo)
	http.Redirect(w, r, url, http.StatusTemporaryRedirect)
}

// withLeadingSlash returns a copy of r with a slash before the path, which
// http.StripPrefix removes if its prefix ends with a slash.
func withLeadingSlash(r *http.Request) *http.Request {
	r2 := r.WithContext(r.Context())
	u := *r.URL
	u.Path = "/" + u.Path
	if u.RawPath != "" {
		u.RawPath = "/" + u.RawPath
	}
	r2.URL = &u
	return r2
}

// requestDomain returns the domain in the Host header host. It is empty if an
// import path cannot begin with it. Host names are not case sensitive, but
// import paths are and have the host in lower case.
func requestDomain(host string) string {
	// An import path cannot contain a port.
	domain := strings.ToLower((&url.URL{Host: host}).Hostname())
	// A fully qualified name can end with a dot, but an import path has none.
	domain = strings.TrimSuffix(domain, ".")
	if strings.Contains(domain, "/") || !isImportPrefix(domain) {
		return ""
	}
	return domain
}

// noListing is a file system for http.FileServer that hides the directories
// without an index page. The file server would list their files.
type noListing struct {
	http.FileSystem
}

func (n noListing) Open(name string) (http.File, error) {
	f, err := n.FileSystem.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && info.IsDir() && !n.hasIndexPage(name) {
		err = fs.ErrNotExist
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if info.IsDir() {
		return unlistableDir{f}, nil
	}
	return f, nil
}

// unlistableDir is a directory whose files cannot be listed. The file server
// opens the index page again after noListing has found it, and would list the
// directory if the page was removed in between.
type unlistableDir struct {
	http.File
}

func (unlistableDir) Readdir(int) ([]fs.FileInfo, error) {
	return nil, fs.ErrPermission
}

func (n noListing) hasIndexPage(dir string) bool {
	f, err := n.FileSystem.Open(path.Join(dir, "index.html"))
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	return err == nil && !info.IsDir()
}

// contains reports whether the request path is the static URL path or below it.
// Without a trailing slash "/static" contains "/static/a.css", but not
// "/staticcheck".
func (s *staticDir) contains(path string) bool {
	rest, ok := strings.CutPrefix(path, s.uRLPath)
	return ok && (rest == "" || strings.HasSuffix(s.uRLPath, "/") || strings.HasPrefix(rest, "/"))
}

// repoRoot splits a request path into the import path prefix ("/" or
// "/cmd/") and the repository name, which is the first path component after
// the prefix. ok is false when the path names no repository or has dot segments.
func repoRoot(path string) (prefix, repo string, ok bool) {
	prefix = "/"
	const cmd = "/cmd/"
	if strings.HasPrefix(path, cmd) {
		path = path[len(cmd):]
		prefix = cmd
	}
	components := pathComponents(path)
	if len(components) == 0 {
		return "", "", false
	}
	// Clients resolve dot segments in URLs, so these would lead to another
	// package or to a parent of the repository.
	if slices.Contains(components, ".") || slices.Contains(components, "..") {
		return "", "", false
	}
	// The go tool splits the go-import tag at white space, and no repository of
	// a Go package has it in its name.
	if hasSpace(components[0]) {
		return "", "", false
	}
	return prefix, components[0], true
}

// isCleanPath reports whether p, without one trailing slash, has no empty and no
// dot elements. http.ServeMux redirects requests for other paths to a clean one.
func isCleanPath(p string) bool {
	return path.Clean(p) == strings.TrimSuffix(p, "/")
}

func pathComponents(path string) []string {
	f := func(c rune) bool {
		return c == '/'
	}
	return strings.FieldsFunc(path, f)
}

// isGitHub reports whether u is an address of GitHub. Host names are not case
// sensitive, and GitHub redirects http and www to https://github.com/.
func isGitHub(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	return host == "github.com" || host == "www.github.com"
}

func (h *handler) browserURL(domain, path, repo string) string {
	// domain = kkn.fi
	// path = /foo/bar (escaped)
	// repo = foo (decoded)

	if h.gitHub {
		return stripSuffixSlash(h.moduleServerURL) + "/" + url.PathEscape(repo)
	}
	return h.moduleServerURL + domain + path
}

func stripSuffixSlash(s string) string {
	if strings.HasSuffix(s, "/") {
		return s[0 : len(s)-1]
	}
	return s
}

// NewHandlerWithOptions returns an HTTP handler that answers the go tool with a
// go-import meta tag and redirects browsers to a Go module server or to the
// package's repository. The option VCSURL is required. If an option is invalid,
// NewHandlerWithOptions returns an error.
func NewHandlerWithOptions(opts ...Option) (http.Handler, error) {
	v := &handler{
		log:             log.New(os.Stderr, "", log.LstdFlags),
		vcs:             "git",
		moduleServerURL: mPkgGoDev,
		robotsTxt:       DefaultRobotsTxt,
	}
	for _, option := range opts {
		if option == nil {
			return nil, errors.New("vanity: option is nil")
		}
		if err := option(v); err != nil {
			return nil, err
		}
	}
	if v.vcsURL == "" {
		return nil, errors.New("vanity: vcs url is not set")
	}
	// Checked here, because the options can be in any order.
	if v.vcs == "mod" && v.vcsScheme != "http" && v.vcsScheme != "https" {
		return nil, fmt.Errorf("vanity: vcs url %q is not an http or https url, which the version control type mod needs", v.vcsURL)
	}
	return v, nil
}

// VCS sets the version control type: git, hg, svn, fossil or mod. The type mod
// means that the URL set with VCSURL is the address of a Go module proxy.
func VCS(vcs string) Option {
	return func(v *handler) error {
		switch vcs {
		case "git", "hg", "svn", "fossil", "mod":
			v.vcs = vcs
			return nil
		default:
			return fmt.Errorf("vanity: unknown version control type %q: want git, hg, svn, fossil or mod", vcs)
		}
	}
}

// isImportPrefix reports whether an import path can begin with domain: a host
// name, optionally followed by a path, such as example.com/go. The rules are
// those of the go tool for module paths, except that the host needs no dot, so
// that localhost can be used in tests.
func isImportPrefix(domain string) bool {
	for i, elem := range strings.Split(domain, "/") {
		isHost := i == 0
		if elem == "" || strings.HasPrefix(elem, ".") || strings.HasSuffix(elem, ".") {
			return false
		}
		if isReservedName(elem) {
			return false
		}
		if isHost && strings.HasPrefix(elem, "-") {
			return false
		}
		for _, c := range elem {
			switch {
			case 'a' <= c && c <= 'z', '0' <= c && c <= '9', c == '.', c == '-':
			case !isHost && ('A' <= c && c <= 'Z' || c == '_' || c == '~'):
			default:
				return false
			}
		}
	}
	return true
}

// isReservedName reports whether the go tool refuses elem in a module path,
// because Windows gives a special meaning to its part before the first dot: a
// device, such as con, or a short file name, such as go~1.
func isReservedName(elem string) bool {
	short, _, _ := strings.Cut(strings.ToLower(elem), ".")
	switch short {
	case "con", "prn", "aux", "nul":
		return true
	}
	if len(short) == 4 && (strings.HasPrefix(short, "com") || strings.HasPrefix(short, "lpt")) &&
		'1' <= short[3] && short[3] <= '9' {
		return true
	}
	i := strings.LastIndexByte(short, '~')
	return i >= 0 && i < len(short)-1 && strings.Trim(short[i+1:], "0123456789") == ""
}

func hasSpace(s string) bool {
	return strings.ContainsFunc(s, unicode.IsSpace)
}

func addSuffixSlash(s string) string {
	if strings.HasSuffix(s, "/") {
		return s
	}
	return s + "/"
}

// VCSURL sets the VCS repository url address. It is required and must be an
// absolute URL with a host, without a fragment and white space, and not a file
// URL. The repository name is appended to it, unless the version control type is
// mod, which needs an http or https URL.
func VCSURL(vcsURL string) Option {
	return func(v *handler) error {
		if vcsURL == "" {
			return errors.New("vanity: vcs url is empty")
		}
		u, err := url.Parse(vcsURL)
		if err != nil {
			return fmt.Errorf("vanity: vcs url: %w", err)
		}
		if u.Scheme == "" || u.Hostname() == "" {
			return fmt.Errorf("vanity: vcs url %q is not an absolute url with a host", vcsURL)
		}
		// The go tool refuses these in a go-import tag.
		if u.Scheme == "file" {
			return fmt.Errorf("vanity: vcs url %q is a file url", vcsURL)
		}
		// The repository name is appended to the URL, so it would end up in the
		// fragment, which is not sent to the server.
		if strings.Contains(vcsURL, "#") {
			return fmt.Errorf("vanity: vcs url %q has a fragment", vcsURL)
		}
		// The go tool splits the go-import tag at white space.
		if hasSpace(vcsURL) {
			return fmt.Errorf("vanity: vcs url %q has white space", vcsURL)
		}
		v.vcsURL = addSuffixSlash(vcsURL)
		v.vcsScheme = u.Scheme
		return nil
	}
}

// Domain sets the hostname of the vanity server. Domain defaults to HTTP request
// hostname in lower case and without the port. An empty domain means the default
// too. If the request has no hostname that an import path can begin with, such as
// an IPv6 address, requests that need the domain get 400 Bad Request.
//
// The domain must be a host name with only lower case ASCII letters, digits,
// dots and hyphens, without a scheme and a port. Write an internationalized name
// in Punycode. The domain can have a path, such as example.com/go, when the
// handler is mounted under that path with http.StripPrefix. The path can have
// ASCII letters, digits and the characters - . _ ~ but no trailing slash. Names
// that the go tool refuses because of Windows, such as con and go~1, are not
// allowed.
func Domain(domain string) Option {
	return func(v *handler) error {
		if domain != "" && !isImportPrefix(domain) {
			return fmt.Errorf("vanity: invalid domain %q: want a lower case host name, optionally with a path, such as example.com or example.com/go", domain)
		}
		v.domain = domain
		return nil
	}
}

// Log sets the logger used by vanity package's error logger. It must not be nil.
func Log(l Logger) Option {
	return func(v *handler) error {
		if l == nil {
			return errors.New("vanity: logger is nil")
		}
		v.log = l
		return nil
	}
}

// ModuleServerURL sets Go module server address for browser redirect. Browsers
// are redirected to the package's import path under the address, or to the
// package's repository if the host is github.com or www.github.com. If
// moduleServerURL is empty, the default https://pkg.go.dev/ is used. Otherwise
// it must be an absolute http or https URL with a host, without a query, a
// fragment and white space.
func ModuleServerURL(moduleServerURL string) Option {
	return func(v *handler) error {
		if moduleServerURL == "" {
			v.moduleServerURL = mPkgGoDev
			v.gitHub = false
			return nil
		}
		u, err := url.Parse(moduleServerURL)
		if err != nil {
			return fmt.Errorf("vanity: module server url: %w", err)
		}
		if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			return fmt.Errorf("vanity: module server url %q is not an absolute http or https url with a host", moduleServerURL)
		}
		// The import path is appended to the URL, so it would end up in the
		// query or the fragment.
		if strings.ContainsAny(moduleServerURL, "?#") {
			return fmt.Errorf("vanity: module server url %q has a query or a fragment", moduleServerURL)
		}
		if hasSpace(moduleServerURL) {
			return fmt.Errorf("vanity: module server url %q has white space", moduleServerURL)
		}
		v.moduleServerURL = addSuffixSlash(moduleServerURL)
		v.gitHub = isGitHub(u)
		return nil
	}
}

// ErrNotReadable is returned by StaticDir when the directory is not readable
// and searchable (r-x) by user, group and others.
var ErrNotReadable = errors.New("vanity: static dir path directory is not readable")

// StaticDir serves a file system directory over HTTP. path is the local file
// system path of the directory. URLPath is the URL path to serve it under: both
// "/static" and "/static/" serve the files below /static/, and neither matches
// /staticcheck. Only "/static" also redirects the path /static to /static/.
// URLPath must begin with a slash, must not be the root "/" and must not have
// empty or dot elements, as in "/a//b" and "/a/../b". The files of a directory
// are not listed: without index.html it gets 404 Not Found. Symbolic links are
// followed, also out of the directory, as in http.Dir.
func StaticDir(path, URLPath string) Option {
	return func(v *handler) error {
		// Request paths begin with a slash, and the root would hide all packages.
		if !strings.HasPrefix(URLPath, "/") || strings.Trim(URLPath, "/") == "" {
			return fmt.Errorf("vanity: static dir url path %q is not a path below /", URLPath)
		}
		if !isCleanPath(URLPath) {
			return fmt.Errorf("vanity: static dir url path %q has an empty or a dot element", URLPath)
		}
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("vanity: static dir path stat error: %w", err)
		}
		if !info.IsDir() {
			return errors.New("vanity: static dir path is not a directory")
		}
		// The server must be able to list the directory (read) and open files
		// in it (exec, i.e. search) for user, group and others.
		const readAndSearch = 0o555
		if info.Mode().Perm()&readAndSearch != readAndSearch {
			return ErrNotReadable
		}
		server := http.FileServer(noListing{http.Dir(path)})
		v.static = &staticDir{
			uRLPath: URLPath,
			files:   server,
			fs:      http.StripPrefix(URLPath, server),
		}
		return nil
	}
}

// IndexPageHandler sets a handler for index.html page. It gets GET and HEAD
// requests.
func IndexPageHandler(index http.Handler) Option {
	return func(v *handler) error {
		v.indexPageHandler = index
		return nil
	}
}

// DefaultRobotsTxt is the default value for /robots.txt file. It allows only the
// front page and the files below /.static/: set another value with RobotsTxt if
// StaticDir uses another URL path.
const DefaultRobotsTxt = `user-agent: *
Allow: /$
Allow: /.static/*$
Disallow: /`

// RobotsTxt takes in a value for robots.txt. Without this option, or if value
// is empty, the value of `DefaultRobotsTxt` is used.
func RobotsTxt(robotsTxt string) Option {
	return func(v *handler) error {
		if robotsTxt != "" {
			v.robotsTxt = robotsTxt
		} else {
			v.robotsTxt = DefaultRobotsTxt
		}
		return nil
	}
}
