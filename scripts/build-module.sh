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

# The host's null device covers libraries, commands and same-named test binaries
# without writing executable files into the source tree.
build_host=$(go env GOHOSTOS)
case "$build_host" in
windows) build_output=NUL ;;
*) build_output=/dev/null ;;
esac

go -C "$module" "$@" -o "$build_output" ./...
