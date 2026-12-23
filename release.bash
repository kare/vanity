#!/bin/bash

set -e -u -o pipefail

REMOTE="${REMOTE:-origin}"
BRANCH="${BRANCH:-main}"
NAME=$(basename "$0")

function usage() {
	echo "$NAME: Tag $MODULE, push the tag and create a GitHub release" 1>&2
	echo "Usage: $NAME [-h] [-n] semver" 1>&2
	echo "	-h Show help" 1>&2
	echo "	-n Dry run: validate and show the release notes, do not tag or push" 1>&2
	echo "Example: $NAME 2.0.0" 1>&2
}

function die() {
	echo "$NAME: error: $*" 1>&2
	exit 1
}

# Read go.mod from the repository that is tagged, which is the one of the
# current directory and not always the one of this script.
if ! root=$(git rev-parse --show-toplevel); then
	die "not in a git repository"
fi
cd "$root"
if ! MODULE=$(awk '$1 == "module" { print $2; exit }' go.mod); then
	die "could not read '$root/go.mod'"
fi
if test -z "$MODULE"; then
	die "no module path in '$root/go.mod'"
fi

dryrun=false
while getopts "hn" arg; do
	case $arg in
	n) # Dry run
		dryrun=true
	;;
	h|*) # Show help
		usage
		exit 1
	;;
	esac
done
shift $((OPTIND - 1))

version="${1-}"
if test -z "$version"; then
	usage
	exit 1
fi
# Accept both 1.2.3 and v1.2.3.
version="${version#v}"
tag="v${version}"

# Semantic Versioning 2.0.0, e.g. 1.2.3, 1.2.3-rc.1, 1.2.3+build.5
SEMVER_NUM='(0|[1-9][0-9]*)'
SEMVER_ID='(0|[1-9][0-9]*|[0-9]*[a-zA-Z-][0-9a-zA-Z-]*)'
SEMVER_RE="^${SEMVER_NUM}\\.${SEMVER_NUM}\\.${SEMVER_NUM}(-${SEMVER_ID}(\\.${SEMVER_ID})*)?(\\+[0-9a-zA-Z-]+(\\.[0-9a-zA-Z-]+)*)?$"
if ! [[ "$version" =~ $SEMVER_RE ]]; then
	die "version '$version' does not match the semver scheme 'X.Y.Z(-PRERELEASE)(+BUILD)'"
fi

# The module path must end in /vN from major version 2 on, and only then:
# https://go.dev/ref/mod#major-version-suffixes
major="${version%%.*}"
want_suffix=""
if test "$major" -ge 2; then
	want_suffix="/v${major}"
fi
module_suffix=""
if [[ "$MODULE" =~ /v[0-9]+$ ]]; then
	module_suffix="${BASH_REMATCH[0]}"
fi
if test "$module_suffix" != "$want_suffix"; then
	die "version '$version' needs the module path '${MODULE%"$module_suffix"}${want_suffix}', but go.mod has '$MODULE'"
fi

# GitHub shows a release as the latest one unless it is marked as a
# pre-release. Build metadata may contain a hyphen, so leave it out.
prerelease=false
if [[ "${version%%+*}" == *-* ]]; then
	prerelease=true
fi

# The GitHub release is created with the GitHub CLI; check it before tagging.
if ! command -v gh >/dev/null; then
	die "GitHub CLI 'gh' not found"
fi
if ! gh auth status >/dev/null 2>&1; then
	die "GitHub CLI is not authenticated, run 'gh auth login'"
fi

# Unstaged, staged and untracked changes all count as dirty.
if ! git diff --quiet || ! git diff --cached --quiet || test -n "$(git status --porcelain=v1)"; then
	die "git workspace is dirty"
fi

current_branch=$(git rev-parse --abbrev-ref HEAD)
if test "$current_branch" != "$BRANCH"; then
	die "wrong branch '$current_branch', release must be made from '$BRANCH'"
fi

if git rev-parse -q --verify "refs/tags/${tag}" >/dev/null; then
	die "tag '$tag' exists locally"
fi
if git ls-remote --exit-code --tags "$REMOTE" "refs/tags/${tag}" >/dev/null; then
	die "tag '$tag' exists in '$REMOTE'"
fi

if ! git fetch --quiet --tags "$REMOTE" "$BRANCH"; then
	die "could not fetch '$BRANCH' and the tags from '$REMOTE'"
fi
local_head=$(git rev-parse HEAD)
remote_head=$(git rev-parse FETCH_HEAD)
if test "$local_head" != "$remote_head"; then
	echo "$NAME: error: local '$BRANCH' (${local_head:0:7}) is not in sync with '$REMOTE/$BRANCH' (${remote_head:0:7})" 1>&2
	echo "$NAME: hint: run 'git pull --ff-only $REMOTE $BRANCH' or push local commits through a pull request" 1>&2
	exit 1
fi

# "Build" is the check that main requires: all checks with the Go version of
# go.mod.
build=$(gh api "repos/{owner}/{repo}/commits/${local_head}/check-runs?check_name=Build" \
	--jq '.check_runs[0] | .conclusion // .status // "missing"')
if test "$build" != "success"; then
	die "the check 'Build' of ${local_head:0:7} is '$build', not 'success'"
fi

# GitHub compares the release notes with the previous release, which can be a
# pre-release. The notes of a final version must cover everything since the
# last final version.
previous=""
if ! $prerelease; then
	final="v${version%%+*}"
	previous=$({ git tag --list --merged HEAD; echo "$final"; } |
		grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -u -V |
		awk -v final="$final" '$0 == final { print last } { last = $0 }')
fi

if $dryrun; then
	echo "$NAME: dry run: would tag ${local_head:0:7} as '$tag', push it to '$REMOTE' and create a GitHub release (pre-release: $prerelease) with these notes since '${previous:-the previous release}':" 1>&2
	# Release notes are generated from pull request labels (.github/release.yml).
	gh api --method POST "repos/{owner}/{repo}/releases/generate-notes" \
		-f tag_name="$tag" -f target_commitish="$local_head" \
		${previous:+-f previous_tag_name="$previous"} --jq .body
	exit 0
fi

git tag --annotate --message="Release ${MODULE} ${tag}" "$tag"
git push "$REMOTE" "refs/tags/${tag}"

# Release notes are generated from pull request labels (.github/release.yml).
# Creating the release starts the "Release created" workflow.
if ! gh release create "$tag" --verify-tag --title "$tag" --generate-notes \
	${previous:+--notes-start-tag="$previous"} --prerelease="$prerelease"; then
	echo "$NAME: error: tag '$tag' was pushed, but the GitHub release was not created" 1>&2
	echo "$NAME: hint: run 'gh release create $tag --verify-tag --title $tag --generate-notes ${previous:+--notes-start-tag=$previous }--prerelease=$prerelease'" 1>&2
	exit 1
fi
