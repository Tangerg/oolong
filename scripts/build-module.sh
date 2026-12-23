#!/bin/sh

set -eu

if [ "$#" -eq 1 ] && [ "$1" != --tests ]; then
	module=$1
	set -- build
elif [ "$#" -eq 2 ] && [ "$1" = --tests ]; then
	module=$2
	set -- test -c
else
	echo "usage: scripts/build-module.sh [--tests] MODULE" >&2
	exit 2
fi

# Go discards the binaries when -o names the null device of the host.
build_host=$(go env GOHOSTOS)
case "$build_host" in
windows) build_output=NUL ;;
*) build_output=/dev/null ;;
esac

go -C "$module" "$@" -o "$build_output" ./...
