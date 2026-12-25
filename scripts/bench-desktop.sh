#!/usr/bin/env bash
# Desktop benchmark: builds this branch's desktop client, runs the fixed
# scenario in internal/bench N times under the current display, and writes
# results/<toolkit>-<n>.json. Compare two branches with scripts/bench-compare.
#
#   scripts/bench-desktop.sh [-n runs] [-o results-dir]
#
# Toolkit is detected from the tree: internal/gioui -> "gio", internal/ui -> "fyne".
# Fyne is run twice by default: "fyne" as shipped, and "fyne-tuned" built with
# -tags migrated_fynedo (Fyne's own switch for dropping its per-call goroutine
# checks). Set FYNE_TUNED=0 to skip the second one.
#
# Environment (all optional):
#   IRKKI_BENCH_SCALE            shrink line counts and durations (1 = full, 0.05 = smoke test)
#   IRKKI_BENCH_BACKLOG_BUDGET   seconds the backlog may take before the rest is
#                                loaded without measuring (default 150)
#   FYNE_TUNED                   0 to skip the migrated_fynedo Fyne build
#
# Nothing here touches the network, your configuration or your history: the
# client runs with HOME and XDG_* pointing at a temporary directory.
# Results land in results/ by default; that directory is not tracked.
set -euo pipefail

runs=3
out=results
while getopts "n:o:h" opt; do
	case $opt in
	n) runs=$OPTARG ;;
	o) out=$OPTARG ;;
	*) sed -n '2,19p' "$0"; exit 2 ;;
	esac
done

cd "$(dirname "$0")/.."
mkdir -p "$out"
out=$(cd "$out" && pwd)
bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT

if [ -d internal/gioui ]; then
	toolkit=gio
	echo "building gio client..."
	CGO_ENABLED=1 go build -tags gui -o "$bin/irkki-gio" ./cmd/irkki
	variants=(gio)
	exe_gio="$bin/irkki-gio"
else
	toolkit=fyne
	echo "building patched Fyne copy and the client..."
	modfile=$(go run ./scripts/bench-fynepatch "$bin/fyne")
	go build -tags fynebench -modfile="$modfile" -o "$bin/irkki-fyne" ./cmd/irkki
	variants=(fyne)
	exe_fyne="$bin/irkki-fyne"
	if [ "${FYNE_TUNED:-1}" != 0 ]; then
		go build -tags "fynebench migrated_fynedo" -modfile="$modfile" -o "$bin/irkki-fyne-tuned" ./cmd/irkki
		variants+=(fyne-tuned)
		exe_fyne_tuned="$bin/irkki-fyne-tuned"
	fi
fi

now_ns() {
	if command -v perl >/dev/null 2>&1; then
		perl -MTime::HiRes=time -e 'printf("%d\n", time()*1e9)'
	else
		echo 0
	fi
}

for n in $(seq 1 "$runs"); do
	for v in "${variants[@]}"; do
		exe_var="exe_${v//-/_}"
		exe=${!exe_var}
		json="$out/$v-$n.json"
		echo "== $v run $n/$runs -> $json"
		# T0 is taken just before exec so startup includes the Go runtime and
		# every package init; the client falls back to its own init time if 0.
		t0=$(now_ns)
		IRKKI_BENCH="$json" IRKKI_BENCH_T0_NS="$t0" "$exe" --gui
	done
done
echo "done: $out"
