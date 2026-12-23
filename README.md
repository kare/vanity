# kkn.fi/vanity
[![CI](https://github.com/kare/vanity/actions/workflows/ci.yaml/badge.svg)](https://github.com/kare/vanity/actions/workflows/ci.yaml)
[![Go Reference](https://pkg.go.dev/badge/kkn.fi/vanity/v2.svg)](https://pkg.go.dev/kkn.fi/vanity/v2)
[![GoReportCard](https://goreportcard.com/badge/kkn.fi/vanity/v2)](https://goreportcard.com/report/kkn.fi/vanity/v2)

Package vanity is an HTTP handler for Go vanity import paths. It answers the
`go` tool with a `go-import` meta tag that points to the source code
repository, and redirects browsers to the package documentation.

## Concepts
- **VCS** is the version control system, such as `git` or `hg`.
- **VCS URL** is the address under which the repositories are hosted, such as
  `https://github.com/kare`. The repository name is appended to it.
- **Domain** is the internet address where the vanity server is hosted, such as
  `kkn.fi`. It is taken from the HTTP request unless it is set with
  [`Domain`](https://pkg.go.dev/kkn.fi/vanity/v2#Domain).
- **Path** is the path of the Go package within the domain, such as
  `/cmd/tcpproxy` in `kkn.fi/cmd/tcpproxy`.

## Specification
- [Remote import paths](https://pkg.go.dev/cmd/go#hdr-Remote_import_paths) (`go help importpath`)
- [Finding a repository for a module path](https://go.dev/ref/mod#vcs-find)
- [Go 1.4 Custom Import Path Checking](https://docs.google.com/document/d/1jVFkZTcYbNLaTxXD9OcGfn7vYv5hWtPx9--lTx1gPMs/edit)

## Features
- Zero dependencies.
- Answers the `go` tool (`?go-get=1`) with a `go-import` meta tag for the
  repository root.
- Redirects browsers to the [pkg.go.dev](https://pkg.go.dev) module server by
  default. The module server URL is configurable.
- Maps every package to its repository root, so subpackages need no
  configuration:
	- The first path component names the repository: `kkn.fi/project/sub/package`
	  maps to `github.com/kare/project`.
	- Packages under `/cmd/` map to the repository named after the `/cmd/`
	  prefix: `kkn.fi/cmd/tcpproxy` maps to `github.com/kare/tcpproxy`. The path
	  `/cmd` alone maps to a repository named `cmd`.
	- A path that names no repository, such as `/cmd/`, or has dot segments, such
	  as `/x/%2e%2e/y`, gets `404 Not Found`.
- Serves only `GET` and `HEAD` requests; other methods get
  `405 Method Not Allowed`.

## Usage
```go
srv, err := vanity.NewHandlerWithOptions(
	vanity.VCSURL("https://github.com/kare"),
	vanity.Domain("kkn.fi"),
)
if err != nil {
	log.Fatal(err)
}
http.Handle("/", srv)
log.Fatal(http.ListenAndServe(":8080", nil))
```

With this configuration `go get kkn.fi/project/sub/package` fetches
`https://github.com/kare/project`, and a browser that opens
`https://kkn.fi/project/sub/package` is redirected to
`https://pkg.go.dev/kkn.fi/project/sub/package`.

The `go` tool fetches import paths over HTTPS, unless the user has allowed plain
HTTP with `GOINSECURE`. Serve the handler over HTTPS or behind a proxy that does.

### Mount under a path
To serve import paths such as `example.com/go/project`, set the domain with the
path and remove the path from the requests:
```go
srv, err := vanity.NewHandlerWithOptions(
	vanity.VCSURL("https://github.com/kare"),
	vanity.Domain("example.com/go"),
)
if err != nil {
	log.Fatal(err)
}
http.Handle("/go/", http.StripPrefix("/go", srv))
```

### Set the domain in production
Always set [`Domain`](https://pkg.go.dev/kkn.fi/vanity/v2#Domain) in production.
Without it the domain comes from the request's `Host` header, so a client can
make the server advertise import paths under any domain. Request values are
escaped, so this cannot inject markup, but behind a cache a spoofed response
could be served to other clients. An empty `Domain` is the same as none, so
check the value if it comes from the environment. A request without a host name
that is valid in an import path gets `400 Bad Request` if the response needs the
domain.

## Options
The handler is configured with [`Option`](https://pkg.go.dev/kkn.fi/vanity/v2#Option)s
passed to [`NewHandlerWithOptions`](https://pkg.go.dev/kkn.fi/vanity/v2#NewHandlerWithOptions):
- [`VCSURL`](https://pkg.go.dev/kkn.fi/vanity/v2#VCSURL) sets the VCS URL. Required:
  without it `NewHandlerWithOptions` returns an error. It must be an absolute URL,
  such as `https://github.com/kare` or `ssh://git@github.com/kare`, without a
  fragment and white space. The `go` tool does not support `file` URLs.
- [`VCS`](https://pkg.go.dev/kkn.fi/vanity/v2#VCS) sets the version control system:
  `git`, `hg`, `svn`, `fossil` or `mod`. Defaults to `git`. By default the `go` tool fetches public
  modules directly only from `git` and `hg` repositories; see
  [`GOVCS`](https://pkg.go.dev/cmd/go#hdr-Controlling_version_control_with_GOVCS).
  With `mod`,
  `VCSURL` is the address of a
  [Go module proxy](https://go.dev/ref/mod#serving-from-proxy), and the
  repository name is not appended to it. The address must be an `http` or `https`
  URL.
- [`Domain`](https://pkg.go.dev/kkn.fi/vanity/v2#Domain) sets the domain. Defaults to
  the request's host without the port; see [Set the domain in production](#set-the-domain-in-production).
  It must be a host name in lower case, without a scheme and a port. A path, such
  as `example.com/go`, is allowed when the handler is mounted under it.
- [`ModuleServerURL`](https://pkg.go.dev/kkn.fi/vanity/v2#ModuleServerURL) sets where
  browsers are redirected:
	- `https://pkg.go.dev/` (default) redirects to the package's documentation.
	- `https://github.com/YOUR_USERNAME/` redirects to the package's repository.
	  `http`, `www.github.com` and upper case letters in the host work too.
	- Any other URL, such as `https://docs.example.com/`, redirects to the
	  package's import path under it: `https://docs.example.com/kkn.fi/project`.

  The URL must be an absolute `http` or `https` URL without a query, a fragment
  and white space; otherwise `NewHandlerWithOptions` returns an error.
- [`Log`](https://pkg.go.dev/kkn.fi/vanity/v2#Log) sets the
  [`Logger`](https://pkg.go.dev/kkn.fi/vanity/v2#Logger), which is compatible with
  the standard [`log.Logger`](https://pkg.go.dev/log#Logger). Defaults to
  standard error.
- [`StaticDir`](https://pkg.go.dev/kkn.fi/vanity/v2#StaticDir) serves a directory of
  static files, such as images and CSS, under a URL path. The URL path matches
  whole path components: `/static` does not match `/staticcheck`. It must begin
  with a slash, must not be the root `/` and must not have empty or dot
  components, as in `/a//b` and `/a/../b`. The directory must be readable and searchable (`r-x`) by user, group and others; otherwise
  `NewHandlerWithOptions` returns
  [`ErrNotReadable`](https://pkg.go.dev/kkn.fi/vanity/v2#ErrNotReadable). A
  directory without `index.html` gets `404 Not Found`; its files are not listed.
  Symbolic links are followed, also out of the directory.
- [`IndexPageHandler`](https://pkg.go.dev/kkn.fi/vanity/v2#IndexPageHandler) sets the
  handler for the front page `/`. Defaults to `index.html` in the static
  directory. Without either, `/` gets `404 Not Found`.
- [`RobotsTxt`](https://pkg.go.dev/kkn.fi/vanity/v2#RobotsTxt) sets the contents of
  [`/robots.txt`](https://www.robotstxt.org). Defaults to
  [`DefaultRobotsTxt`](https://pkg.go.dev/kkn.fi/vanity/v2#DefaultRobotsTxt), which
  allows only the front page and static files under `/.static/`.

## Installation
Requires Go 1.26 or later.

```bash
go get kkn.fi/vanity/v2
```

To upgrade from v1, see [Migrating from v1 to v2](MIGRATION.md).

## Development
New features and bug fixes must include unit tests.

### Bugs
- Search [GitHub Issues](https://github.com/kare/vanity/issues) for existing
  bugs, or open a new issue to report one.
- To fix a bug, open a [pull request](https://github.com/kare/vanity/pulls).
- Report security vulnerabilities privately, not in issues; see the
  [security policy](SECURITY.md).

### New features
1. Open a [GitHub Issue](https://github.com/kare/vanity/issues) to discuss or
   propose a new feature.
1. Open a pull request for a feature that has already been discussed.

### Pull requests
Pull requests are squash merged, so the title becomes the commit message on
`main`. Write it in the [Conventional Commits](https://www.conventionalcommits.org)
form `type: subject`, for example `fix: return 404 for paths without a
repository`. The type sets the pull request's label, and release notes group
changes by these labels:

| Type | Label | Release notes section |
| --- | --- | --- |
| any with `!`, such as `fix!` | also `breaking` | Breaking Changes |
| `feat` | `enhancement` | New Features |
| `fix` | `bug` | Bug Fixes |
| `docs` | `documentation` | Documentation |
| `ci` | `ci` | Continuous Integration |
| `test` | `test` | Testing |
| `build` | `build` | Build |
| `refactor`, other | `refactor`, none | Other Changes |

### Build, test and tools
The [`Makefile`](Makefile) runs the Go compiler, tests and tools.

Run all checks and tests:
```bash
make test
```
This checks the format, `go mod tidy`, `go vet` and `staticcheck`, and runs the
tests with the race detector. It changes no files. CI runs the same command.

Run `gofmt` with simplification:
```bash
make fmt
```
Run `staticcheck`:
```bash
make staticcheck
```
Search for known vulnerabilities with `govulncheck`:
```bash
make vulncheck
```
The versions of both tools are in [`tools/go.mod`](tools/go.mod), which
Dependabot updates.

Run each fuzz test for 30 seconds, or for another time with `FUZZTIME=5m`:
```bash
make fuzz
```
A failing input is saved in `testdata/fuzz`. Commit it with the fix, so that
`make test` runs it from then on.

`make vulncheck` and `make fuzz` also run in CI once a week.

Show test coverage in a browser:
```bash
make cover
```

### Releases
Releases are made from an up-to-date `main` with
[`release.bash`](release.bash). Check first with a dry run:
```bash
./release.bash -n 2.0.0
```
A version with a pre-release part, such as `2.0.0-rc.1`, becomes a pre-release on
GitHub and is not shown as the latest release. The script, also in a dry
run, stops if the check `Build` of the commit has not passed. The release notes
of a final version cover everything since the last final version, also after
release candidates.
