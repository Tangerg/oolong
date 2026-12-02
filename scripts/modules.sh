#!/bin/sh

# Print the repository's module directories, one per line. go.work is the single
# source for membership. --public selects modules that contain an externally
# importable production package; command-only, test-only and internal-only modules
# are tested but not tagged.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd -P)
cd "$root"

case "${1-}" in
"") set -- -members ;;
--public) set -- -public ;;
*)
	echo "usage: scripts/modules.sh [--public]" >&2
	exit 2
	;;
esac

host_os=$(go env GOHOSTOS)
host_arch=$(go env GOHOSTARCH)
if ! GOOS="$host_os" GOARCH="$host_arch" GOWORK=off go run "$root/ui/internal/cmd/workspace/main.go" -root "$root" "$@"; then
	echo "modules.sh: cannot inspect workspace" >&2
	exit 2
fi
