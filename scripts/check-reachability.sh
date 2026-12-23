#!/usr/bin/env bash

# A finding on an exported function asks for a test or an example of it. It is no
# reason to remove the function.

set -euo pipefail

script_dir=$(dirname "${BASH_SOURCE[0]}")
root=$(cd "$script_dir/.." && pwd -P)
cd "$root"

command -v deadcode >/dev/null || {
	echo "deadcode is required; install the pinned version from CONTRIBUTING.md" >&2
	exit 2
}

failed=false
modules=$(scripts/modules.sh)
for goos in linux darwin windows; do
	while IFS= read -r module; do
		findings=$(cd "$module" && GOOS="$goos" CGO_ENABLED=0 deadcode -test ./...)
		if [[ -n "$findings" ]]; then
			printf '%s (%s):\n%s\n' "$module" "$goos" "$findings" >&2
			failed=true
		fi
	done <<<"$modules"
done

if $failed; then
	exit 1
fi
