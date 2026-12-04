#!/bin/sh

# Print the repository's module directories, one per line. go.work is the single
# source for membership. --public selects modules that contain an externally
# importable production package; command-only, test-only and internal-only modules
# are tested but not tagged. --each runs an argument vector inside every member.

set -eu

script_dir=$(dirname -- "$0")
root=$(CDPATH= cd -- "$script_dir/.." && pwd -P)
cd "$root"

case "${1-}" in
--each)
	shift
	[ "$#" -gt 0 ] || {
		echo "usage: scripts/modules.sh --each COMMAND [ARG...]" >&2
		exit 2
	}
	members=$(sh "$root/scripts/modules.sh")
	# Keep the caller's standard input for the command. Member names are literal paths.
	while IFS= read -r member <&3; do
		(cd -- "$root/$member" && "$@") 3<&- || {
			status=$?
			echo "modules.sh: $member: $1 exited with status $status" >&2
			exit "$status"
		}
	done 3<<EOF
$members
EOF
	exit 0
	;;
"") set -- -members ;;
--public) set -- -public ;;
*)
	echo "usage: scripts/modules.sh [--public | --each COMMAND [ARG...]]" >&2
	exit 2
	;;
esac

host_os=$(go env GOHOSTOS)
host_arch=$(go env GOHOSTARCH)
if ! GOOS="$host_os" GOARCH="$host_arch" GOWORK=off go run "$root/tooling/cmd/workspace/main.go" -root "$root" "$@"; then
	echo "modules.sh: cannot inspect workspace" >&2
	exit 2
fi
