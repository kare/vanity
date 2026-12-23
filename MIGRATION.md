# Migrating from v1 to v2

Most servers need only a new import path. The other changes matter if an option
has a value that never worked, or if you depend on one of the
[changed responses](#changed-responses).

## Steps
1. Upgrade to Go 1.26 or later.
2. Get the new version:
   ```bash
   go get kkn.fi/vanity/v2
   ```
3. Replace the import `"kkn.fi/vanity"` with `"kkn.fi/vanity/v2"`. The package
   name is still `vanity`.
4. Remove the old version:
   ```bash
   go mod tidy
   ```
5. Build and start the server. `NewHandlerWithOptions` returns an error for an
   option value that cannot work; see [Options](#options).
6. Check the [changed responses](#changed-responses).

A typical server changes only in its import:
```go
import "kkn.fi/vanity/v2"

srv, err := vanity.NewHandlerWithOptions(
	vanity.VCSURL("https://github.com/kare"),
	vanity.Domain("kkn.fi"),
)
```

## API
- `Option` is `func(*handler) error` instead of `func(http.Handler) error`. You
  can no longer write your own option, or call an option yourself. Pass the
  package's options to `NewHandlerWithOptions`, as before.
- `DefaultRobotsTxt` is a constant instead of a variable. Set the contents of
  `/robots.txt` with `RobotsTxt`.

## Options
`NewHandlerWithOptions` returns an error for these values. v1 accepted them, or
panicked for `nil`.

| Option | Not accepted | Use instead |
| --- | --- | --- |
| `VCSURL` | missing or empty | the address of your repositories, such as `https://github.com/kare` |
| | without a scheme or a host, such as `github.com/kare` or `https://:443/` | `https://github.com/kare` |
| | `git@github.com:kare` | `ssh://git@github.com/kare` |
| | a `file` URL | a URL with another scheme, such as `https` or `ssh` |
| | a fragment, such as `#top` | the URL without it |
| | white space | `%20` for a space that belongs to the URL |
| `VCS` | `bzr`, which Go 1.27 does not support | another version control system, or a module proxy with `mod` |
| | other unknown values, upper case letters and the empty value | `git`, `hg`, `svn`, `fossil` or `mod`; leave it out for `git` |
| | `mod`, if `VCSURL` is not an `http` or `https` URL | the `http` or `https` URL of the module proxy |
| `Domain` | a scheme, a port or a trailing slash, such as `https://kkn.fi/` | `kkn.fi` |
| | upper case letters in the host | lower case letters |
| | an internationalized name | the name in Punycode |
| | names that the `go` tool refuses, such as `example.com/con` or `example.com/go~1` | another path |
| `ModuleServerURL` | not an absolute `http` or `https` URL with a host | such as `https://docs.example.com/`; leave it out or empty for the default `https://pkg.go.dev/` |
| | a query or a fragment | the URL without it |
| | white space | `%20` for a space that belongs to the URL |
| `StaticDir` | a URL path without a leading slash, or the root `/` | such as `/static/` |
| | a URL path with empty or dot elements, such as `/a/../b` | the clean path, such as `/b` |
| `Log` | `nil` | leave it out to log to standard error |
| any | a `nil` option | leave it out |

Both URL options refuse an IPv6 address without brackets: write `http://[::1]/`.

An empty `Domain` is still accepted and means the host of the request.

## Changed responses

### Browser redirects
- v1 ignored a `ModuleServerURL` that was not on GitHub, and redirected to
  pkg.go.dev. v2 redirects to the import path under the address, such as
  `https://docs.example.com/kkn.fi/project`. To keep the redirects to
  pkg.go.dev, leave the option out.
- `http://github.com/`, `https://www.github.com/` and upper case letters in the
  host are recognized as GitHub too.
- Escaped characters in the path stay escaped.

### Domain from the request
v1 used the `Host` header of the request as it was, so the import path could have
a port, such as `kkn.fi:8080/project`. These apply only without the option
`Domain`:
- The port is left out, upper case letters become lower case, and one trailing
  dot is removed: `KKN.fi:8080` gives `kkn.fi`.
- A request gets `400 Bad Request` if it has no host that an import path can
  begin with, such as an IPv6 address or a name with an underscore. The front
  page, `/robots.txt`, static files and redirects to GitHub do not need the
  domain.

Set `Domain` to avoid both.

### Static files
- A directory without `index.html` gets `404 Not Found` instead of a list of its
  files. Add an `index.html`, or see
  [Keep the directory listing](#keep-the-directory-listing).
- The URL path matches whole path components: `/static` no longer matches
  `/staticcheck` or `/static-logo.png`. If you used it as a prefix of file names,
  move the files to a directory.
- With the URL path `/static`, a request for `/static` is redirected to
  `/static/`. With the URL path `/static/`, a request for `/static` still goes to
  the package `static`, as in v1.

### Module proxy
With `VCS("mod")` the `go-import` tag has only `VCSURL`, without a trailing
slash. v1 appended the repository name to it. If your proxy was set up to answer below that name, such
as `/project/kkn.fi/project/@v/list`, it must answer `/kkn.fi/project/@v/list`.

### Other requests
- `HEAD` is answered like `GET`, without the body. A handler set with
  `IndexPageHandler` gets `HEAD` requests too.
- `405 Method Not Allowed` has the header `Allow: GET, HEAD`.
- A path with dot segments, such as `/x/%2e%2e/y`, or with white space in the
  repository name gets `404 Not Found`.
- `go-get=1` is read only from the URL, not from the request body.
- `/robots.txt` is always served as `text/plain`.

## Keep the directory listing
Leave out `StaticDir`, and serve the directory next to the vanity handler. The
front page then needs `IndexPageHandler`:
```go
srv, err := vanity.NewHandlerWithOptions(
	vanity.VCSURL("https://github.com/kare"),
	vanity.Domain("kkn.fi"),
	vanity.IndexPageHandler(vanity.DefaultIndexPageHandler("public/index.html")),
)
if err != nil {
	log.Fatal(err)
}
files := http.FileServer(http.Dir("public"))
http.Handle("/static/", http.StripPrefix("/static/", files))
http.Handle("/", srv)
```
