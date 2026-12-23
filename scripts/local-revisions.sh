#!/bin/sh

# Runs a command as if the commits of this checkout had been pushed: Go fetches this
# repository from the local object store, so a module can require an unpushed commit of
# another one by the pseudo-version it is going to have. A separate module cache keeps
# these versions out of the default one.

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
