#!/bin/sh

# Run a command with the workspace off, as if every commit in this checkout had
# already been pushed. Fetches of this repository resolve from the local object
# store, so a consumer can require an unpushed lower-module commit by the
# pseudo-version and checksum it will have once pushed, and the coordinated
# change can be verified before one push publishes all of it. Only this
# repository bypasses the module proxy and checksum database, and a separate
# module cache keeps unpublished versions out of the default one.

set -eu

if [ "$#" -eq 0 ]; then
	echo "usage: scripts/local-revisions.sh COMMAND [ARG...]" >&2
	exit 2
fi

script_dir=$(dirname -- "$0")
root=$(CDPATH= cd -- "$script_dir/.." && pwd -P)
objects=$(git -C "$root" rev-parse --path-format=absolute --git-common-dir)
module=$(GOWORK=off go -C "$root/ui" list -m)
repository=${module%/ui}

append() {
	current=$(go env "$1")
	printf '%s' "${current:+$current,}$2"
}

GOPRIVATE=$(append GOPRIVATE "$repository")
GONOPROXY=$(append GONOPROXY "$repository")
GONOSUMDB=$(append GONOSUMDB "$repository")
GOFLAGS="$(go env GOFLAGS) -modcacherw"
GOMODCACHE="${TMPDIR:-/tmp}/oolong-local-revisions"
count=${GIT_CONFIG_COUNT:-0}
export GOPRIVATE GONOPROXY GONOSUMDB GOFLAGS GOMODCACHE
export "GIT_CONFIG_KEY_$count=url.file://$objects.insteadOf"
export "GIT_CONFIG_VALUE_$count=https://$repository"
export GIT_CONFIG_COUNT=$((count + 1))
export GOWORK=off
exec "$@"
