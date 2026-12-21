#!/usr/bin/env bash
# A single checkout owns the workspace checks for every selected release.
set -euo pipefail

MODULE_PATH=github.com/Tangerg/oolong
export GONOPROXY="$MODULE_PATH/*" GONOSUMDB="$MODULE_PATH/*"

script_dir=$(dirname "${BASH_SOURCE[0]}")
root=$(cd "$script_dir/.." && pwd -P)

step() { printf '\n== %s\n' "$*"; }
# quietly keeps a passing gate's output out of the release log and shows a
# failing gate's own diagnostics, which name the file, line or assertion.
quietly() {
	local output
	if ! output=$("$@" 2>&1); then
		printf '%s\n' "$output" >&2
		return 1
	fi
}
note() { printf '   %s\n' "$*"; }
die() {
	printf 'release: %s\n' "$*" >&2
	exit 1
}

cleanup_release() {
	local status=$?
	cd "$root" || exit 1
	if [[ -f "$candidate/.git" ]]; then
		git worktree remove --force "$candidate" || die "cannot remove release checkout: $candidate"
	else
		rmdir "$candidate" || die "cannot remove release directory: $candidate"
	fi
	exit "$status"
}

compatibility() {
	local module="$1" version="$2" previous base=none
	previous=$(scripts/module-tag.sh --latest "$module")
	[[ -z "$previous" ]] || base="${previous##*/}"
	(cd "$module" && GOWORK=off "$gorelease_bin" -base="$base" -version="$version") ||
		die "$module: $version is not a usable release against $base."
}

# An immutable tag is the only write this command owns. Failure never causes a
# tag deletion, movement, force push, dependency edit or unrelated branch push.
publish() {
	local module="$1" tag="$2" remote
	git tag -a "$tag" -m "$module ${tag##*/}. See CHANGELOG.md." "$head"
	git push --quiet --no-follow-tags origin "refs/tags/$tag"
	if ! remote=$(git ls-remote --tags origin "refs/tags/$tag^{}" | cut -f1); then
		die "cannot verify $tag on origin"
	fi
	[[ "$remote" == "$head" ]] || die "$tag does not point to $head on origin; inspect before any further release"
	note "published $tag at $head"
}

check_workspace() {
	local all_module_output directory manifest status unformatted fixes goos goarch
	if ! all_module_output=$(scripts/modules.sh); then die "cannot derive workspace modules"; fi
	local -a modules=()
	while IFS= read -r directory; do modules+=("$directory"); done <<<"$all_module_output"
	for directory in "${modules[@]}"; do
		manifest=$(GOWORK=off go -C "$directory" mod edit -print) || die "cannot inspect $directory/go.mod"
		if grep -q '^replace ' <<<"$manifest"; then
			die "$directory/go.mod contains a local replacement"
		else
			status=$?
			[[ "$status" == 1 ]] || die "cannot inspect $directory/go.mod"
		fi
	done
	scripts/sync-workspace.sh --check

	step "Gate"

	scripts/tools.sh check || die "release checkers do not match the committed tool pins."
	gorelease_bin=$(command -v gorelease)
	command -v npx >/dev/null || die "Node.js is required for a release. See CONTRIBUTING.md."

	for directory in "${modules[@]}"; do
		scripts/build-module.sh "$directory" && (cd "$directory" && go vet ./...) || die "$directory does not build or vet."
	done
	note "build and vet"

	for directory in "${modules[@]}"; do
		(cd "$directory" && quietly go test -race -count=1 ./...) || die "$directory has failing tests."
	done
	note "tests with the race detector"

	for directory in "${modules[@]}"; do
		(cd "$directory" && quietly golangci-lint run ./...) || die "$directory has lint findings."
	done
	note "golangci-lint"

	scripts/check-reachability.sh || die "callable code lacks executable coverage or private code is unreachable."
	note "callable code reachability"

	if ! unformatted=$(gofumpt -l .); then
		die "gofumpt could not inspect the repository."
	fi
	[[ -z "$unformatted" ]] || die "gofumpt would reformat: ${unformatted//$'\n'/ }"
	note "gofumpt"

	shfmt -d scripts || die "shfmt would reformat repository scripts."
	note "shfmt"

	for directory in "${modules[@]}"; do
		(cd "$directory" && quietly govulncheck ./...) || die "$directory has a reachable vulnerability."
	done
	note "govulncheck"

	quietly npm ci || die "documentation dependencies do not install from package-lock.json."
	quietly npm run docs:check || die "documentation audit, lint, or build failed."
	note "documentation"

	for directory in "${modules[@]}"; do
		if ! fixes=$(cd "$directory" && go fix -diff ./...); then
			die "$directory could not be inspected by go fix."
		fi
		[[ -z "$fixes" ]] ||
			die "$directory has modernizations go fix would apply."
	done
	note "go fix"

	# The floor is only honoured if the sources that only build elsewhere still compile.
	# This is where a platform-specific file quietly raises a module's declared minimum.
	for goos in windows darwin linux; do
		for directory in "${modules[@]}"; do
			GOOS="$goos" CGO_ENABLED=0 quietly scripts/build-module.sh --tests "$directory" ||
				die "$directory does not build for $goos, sources and tests included."
		done
	done
	note "windows, darwin and linux source sets"

	# WebAssembly is a library source-portability contract, not a claim that Oolong
	# owns a browser or WASI terminal adapter. Vet includes target-specific tests and
	# build proves every package can be consumed by an adapter supplied downstream.
	while read -r goos goarch; do
		for directory in "${modules[@]}"; do
			(cd "$directory" && GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 go vet ./... &&
				GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 "$candidate/scripts/build-module.sh" .) ||
				die "$directory does not build for $goos/$goarch."
		done
	done <<'EOF'
wasip1 wasm
js wasm
EOF
	note "WASI and JavaScript WebAssembly source sets"
}

check_module() {
	local module="$1" tag="$2" candidate_head candidate_status
	step "Check $tag"
	(cd "$module" && GOWORK=off go mod tidy -diff && GOWORK=off go test -count=1 ./...) ||
		die "$module is not independently consumable with its declared dependency versions"
	compatibility "$module" "${tag##*/}"
	candidate_head=$(git rev-parse HEAD)
	[[ "$candidate_head" == "$head" ]] || die "release checks changed the candidate commit"
	candidate_status=$(git status --porcelain)
	[[ -z "$candidate_status" ]] || die "release checks changed the committed candidate"
}

main() {
	local usage="usage: scripts/release.sh [--execute] MODULE [MODULE ...]"
	local execute=false branch worktree_status upstream public module tag status i duplicates
	local -a tags=()
	case "${1-}" in
	--help | -h)
		echo "$usage"; return
		;;
	--execute)
		execute=true; shift
		;;
	esac
	[[ $# -gt 0 ]] || die "$usage"
	local -a selected=("$@")
	duplicates=$(printf '%s\n' "$@" | sort | uniq -d)
	[[ -z "$duplicates" ]] || die "duplicate module: $duplicates"

	cd "$root"
	step "Preflight"
	branch=$(git rev-parse --abbrev-ref HEAD)
	[[ "$branch" == main ]] || die "release from main, not $branch"
	worktree_status=$(git status --porcelain)
	[[ -z "$worktree_status" ]] || die "commit reviewed changes before releasing"
	git fetch --quiet origin --tags
	head=$(git rev-parse HEAD)
	upstream=$(git rev-parse origin/main)
	[[ "$head" == "$upstream" ]] || die "main and origin/main differ"

	# Every gate reads the commit that will own the tag, even while another editor
	# or agent changes the caller's worktree. Build outputs live only in this checkout.
	candidate=$(mktemp -d "${TMPDIR:-/tmp}/oolong-release.XXXXXX")
	trap cleanup_release EXIT
	git worktree add --quiet --detach "$candidate" "$head"
	cd "$candidate"

	public=$(scripts/modules.sh --public)
	for module in "$@"; do
		[[ "$module" != *$'\n'* ]] && grep -Fxq -- "$module" <<<"$public" || die "$module is not a public workspace module"
		tag=$(scripts/ledger-section.sh "$module")
		[[ "$tag" != Unreleased ]] || die "CHANGELOG.md needs an unpublished version for $module"
		if git ls-remote --exit-code --tags origin "refs/tags/$tag" >/dev/null; then
			die "$tag already exists on origin"
		else
			status=$?
			[[ "$status" == 2 ]] || die "cannot inspect remote tags"
		fi
		tags+=("$tag")
		note "$tag at $head"
	done

	check_workspace
	go -C tooling run ./cmd/apiledger -root .. -- "${tags[@]}" ||
		die "an incompatible exported API change lacks an exact migration entry."
	note "breaking API migration ledger"
	for i in "${!selected[@]}"; do
		check_module "${selected[i]}" "${tags[i]}"
	done
	if ! $execute; then
		note "Checks complete. No tags created."
		return
	fi

	# Check the whole batch before writing any tags. Push individually so even
	# a batch of four or more tags triggers each published consumer check.
	for i in "${!selected[@]}"; do
		publish "${selected[i]}" "${tags[i]}"
	done
}

# Sourcing only defines the release steps, so tests drive the same functions bash parses.
if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
	main "$@"
fi
