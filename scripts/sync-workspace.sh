#!/bin/sh

set -eu
script_dir=$(dirname -- "$0")
root=$(CDPATH= cd -- "$script_dir/.." && pwd -P)
case "${1-}" in
"") set -- ;;
--check) set -- -check ;;
*)
	echo "usage: scripts/sync-workspace.sh [--check]" >&2
	exit 2
	;;
esac
GOWORK=off go run "$root/tooling/cmd/workspace/main.go" -root "$root" "$@"
