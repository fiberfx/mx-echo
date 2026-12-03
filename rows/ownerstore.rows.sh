#!/bin/sh
# ownerstore.rows.sh: the rows of package ownerstore (module github.com/fiberfx/mx-echo/ownerstore/v7, the SQLite owner store),
# for flow:row-container and for m5.
#
# In the row container it starts in /w, where the tree of the revision is unpacked, and its exit status is the result. The
# container is offline: the Go toolchain comes with the image (mx-trafikist-toolchain:go1.27.4-rust1.100.0-r2) and the module graph
# comes from the inputs folder, a file:// module proxy at go.sum's pins: /w/inputs/gomod (mx-echo-sqlite-in).
#
# It also runs on m5 (macOS: BSD sed, tar and grep, no /w). The environment says where:
#   MX_ECHO_TREE     the tree (default /w)
#   MX_ECHO_INPUTS   the inputs folder (default /w/inputs); its gomod folder is the module proxy. When that does not exist,
#                    rows/gomod-stage.sh stages it from the host's module cache (copy only, no network) before HOME and
#                    GOPATH change; when it exists (the container, or an earlier script of the same caller) it is used as is
#   MX_ECHO_GOCACHE  the Go build cache (default: a folder of the scratch folder), so one caller shares one cache across
#                    this script and rows/mx-echo.rows.sh
# Every temporary file lives in one folder made by mktemp -d and removed at exit; HOME, GOPATH and GOCACHE are inside it.
#
# Rows, each "ROW PASS|FAIL name (seconds)":
#   modules       go mod download from the proxy, in the folder OS_DIR below
#   gofmt         gofmt -l ownerstore is empty
#   vet           go vet . in ownerstore/ with CGO_ENABLED=0, for linux, windows and darwin
#   test          go test . in ownerstore/ with CGO_ENABLED=0: every test passes
#   race          go test -race . in ownerstore/ with cgo on
#   build         CGO_ENABLED=0 go build . in ownerstore/ for linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64
#   no-cgo        no dependency outside the standard library has cgo files (the standard library's net and os/user
#                 use cgo only when it is on, and every build above runs with it off)
#   vectors       TestOutcomeVectors checks all 36 steps of outcomes.tsv; TestRowsMapping holds
#   rows.tsv      each required check of rows.tsv passes through the test it is mapped to (16 rows)
#   mutant-*      a copy of the tree with one line changed turns the named test red (11 mutants)
# Exit 0 only when every row passed.
set -u
# Where ownerstore's Go commands run, and the package they name: OS_DIR relative to the tree, OS_PKG relative to OS_DIR.
# ownerstore is its own module, so every go command runs in its folder and names the package at that folder's root. Its
# go.mod replaces the root module with ../, so the tree (or a copy of it) holds both.
OS_DIR=ownerstore
OS_PKG=.

TREE=${MX_ECHO_TREE:-/w}
I=${MX_ECHO_INPUTS:-/w/inputs}
export COPYFILE_DISABLE=1 # macOS tar: no ._ files in a copy
cd "$TREE" || exit 2
T=$(mktemp -d) || exit 2
trap 'chmod -R u+w "$T" 2>/dev/null; rm -rf "$T"' EXIT
trap 'exit 1' HUP INT TERM

# portable helpers: CPU count, sha256, in-place sed
ncpu() { nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo '?'; }
sha256() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1"; else shasum -a 256 "$1"; fi; }
# sed_file EXPR FILE: sed EXPR over FILE, in place
sed_file() { sed "$1" "$2" >"$2.new" && mv "$2.new" "$2"; }

fails=0
t0=$(date +%s)

command -v go >/dev/null || { echo "RESULT could-not-measure: no go in the image"; exit 4; }
[ -f "$OS_DIR/go.mod" ] || { echo "STOP: no go.mod in $OS_DIR of the tree"; exit 2; }
# the module proxy: stage it from the host's module cache when the inputs hold none, before HOME and GOPATH change
if [ -d "$I/gomod" ]; then
	echo "proxy: $I/gomod exists, used as is"
else
	echo "proxy: $I/gomod does not exist, staging it from the host's module cache"
	sh "$TREE/rows/gomod-stage.sh" "$TREE" "$I/gomod" || { rm -rf "$I/gomod"; echo "STOP: staging the proxy failed"; exit 2; }
fi
mkdir -p "$T/home" "$T/gopath" "${MX_ECHO_GOCACHE:-$T/gocache}"
export HOME=$T/home GOPATH=$T/gopath GOCACHE=${MX_ECHO_GOCACHE:-$T/gocache}
export GOTOOLCHAIN=local GOSUMDB=off GOWORK=off GOPRIVATE= GONOSUMDB=
export GOPROXY="file://$I/gomod" GOFLAGS='-modcacherw -mod=readonly'
export LANG=C.UTF-8 LC_ALL=C.UTF-8

echo "env: $(uname -sm); $(go version); $(ncpu) CPUs seen; GOPROXY=$GOPROXY; gcc: $(command -v gcc cc 2>/dev/null | tr '\n' ' ')"
echo "module: $(sed -n 's/^module //p' "$OS_DIR/go.mod"); go.mod sha256 $(sha256 "$OS_DIR/go.mod" | cut -c1-16), go.sum $(sha256 "$OS_DIR/go.sum" | cut -c1-16)"
echo "files: $(ls ownerstore | tr '\n' ' ')"

# row NAME RC START: one line with the verdict and the seconds since START
row() {
	s=$(($(date +%s) - $3))
	if [ "$2" = 0 ]; then echo "ROW PASS $1 (${s} s)"; else echo "ROW FAIL $1 (rc $2, ${s} s)"; fails=$((fails + 1)); fi
}
show() { cut -c1-300 "$1" | grep -v -e '^go: downloading' -e '^ok ' -e '^?  ' | head -"${2:-40}"; }
# copytree DIR: a copy of the tree in DIR, without the inputs and the repository (on m5 the worktree's .git is a file)
copytree() { mkdir -p "$1" && tar -cf - --exclude=./inputs --exclude=./.git . | tar -xf - -C "$1"; }

s=$(date +%s)
CGO_ENABLED=0 go -C "$OS_DIR" mod download >"$T/dl.log" 2>&1
r=$?
show "$T/dl.log" 10
row "modules: go mod download from the offline proxy" $r "$s"

s=$(date +%s)
gofmt -l ownerstore >"$T/fmt.log" 2>&1
r=$?
[ -s "$T/fmt.log" ] && { cat "$T/fmt.log"; r=1; }
row "gofmt -l ownerstore is empty" $r "$s"

for target in linux/amd64 windows/amd64 darwin/arm64; do
	s=$(date +%s)
	CGO_ENABLED=0 GOOS=${target%/*} GOARCH=${target#*/} go -C "$OS_DIR" vet "$OS_PKG" >"$T/vet.log" 2>&1
	r=$?
	show "$T/vet.log"
	row "vet: CGO_ENABLED=0 go vet $OS_PKG for $target" $r "$s"
done

s=$(date +%s)
CGO_ENABLED=0 go -C "$OS_DIR" test -count=1 -timeout 12m -v "$OS_PKG" >"$T/test.log" 2>&1
r=$?
grep -E '^(--- |ok|FAIL|panic)|_test.go:[0-9]+:' "$T/test.log" | cut -c1-300 | grep -v '^--- PASS' | head -80
echo "tests: $(grep -c '^--- PASS' "$T/test.log") pass, $(grep -c '^--- FAIL' "$T/test.log") fail, $(grep -c '^--- SKIP' "$T/test.log") skip (top level)"
[ $r = 0 ] || { echo "BEGIN-LOG test"; head -c 60000 "$T/test.log"; echo "END-LOG test"; }
row "test: CGO_ENABLED=0 go test $OS_PKG" $r "$s"

s=$(date +%s)
CGO_ENABLED=1 go -C "$OS_DIR" test -race -count=1 -timeout 20m -v "$OS_PKG" >"$T/race.log" 2>&1
r=$?
grep -E '^(--- FAIL|ok|FAIL|panic)|_test.go:[0-9]+:|WARNING: DATA RACE' "$T/race.log" | cut -c1-300 | head -60
[ $r = 0 ] || { echo "BEGIN-LOG race"; head -c 60000 "$T/race.log"; echo "END-LOG race"; }
row "race: go test -race $OS_PKG with cgo on" $r "$s"

for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do
	s=$(date +%s)
	CGO_ENABLED=0 GOOS=${target%/*} GOARCH=${target#*/} go -C "$OS_DIR" build "$OS_PKG" >"$T/build.log" 2>&1
	r=$?
	show "$T/build.log"
	row "build: CGO_ENABLED=0 go build $OS_PKG for $target" $r "$s"
done

s=$(date +%s)
CGO_ENABLED=1 go -C "$OS_DIR" list -deps -f '{{if and .CgoFiles (not .Standard)}}{{.ImportPath}}{{end}}' "$OS_PKG" >"$T/cgodeps.log" 2>&1
r=$?
CGO_ENABLED=1 go -C "$OS_DIR" list -deps -f '{{.ImportPath}} {{join .Imports " "}}' "$OS_PKG" 2>/dev/null | grep -w runtime/cgo | cut -d' ' -f1 | tr '\n' ' ' >"$T/cgoimp.log"
echo "packages with cgo files outside the standard library: $(grep -c . "$T/cgodeps.log"); standard packages that import runtime/cgo when cgo is on (net, os/user: optional there): $(cat "$T/cgoimp.log")"
[ -s "$T/cgodeps.log" ] && { cat "$T/cgodeps.log"; r=1; }
row "no-cgo: no dependency of ownerstore outside the standard library has cgo files" $r "$s"

s=$(date +%s)
r=0
top=$(grep -c -- '^--- PASS: TestOutcomeVectors ' "$T/test.log")
sub=$(grep -c -- '--- PASS: TestOutcomeVectors/' "$T/test.log")
echo "outcome vectors: $top top-level pass, $sub passing runs (13 cases; the 4 cases with an io-at-commit fault run for both landings)"
[ "$top" = 1 ] && [ "$sub" = 17 ] || r=1
grep -q -- '--- PASS: TestRowsMapping ' "$T/test.log" || r=1
row "vectors: TestOutcomeVectors checks all 36 steps, TestRowsMapping holds" $r "$s"

# rowcheck CHECK TEST: the required check of rows.tsv passes through the test it is mapped to
rowcheck() {
	s=$(date +%s)
	grep -q -- "--- PASS: $2 " "$T/test.log"
	row "rows.tsv $1 -> $2" $? "$s"
}
rowcheck settings_equal_class_d1 TestClassReadBack/D1
rowcheck settings_equal_class_d2 TestClassReadBack/D2
rowcheck settings_mismatch_refuses TestClassPlant
rowcheck declared_class_reported TestDeclaredClassReported
rowcheck d1_survives_kill9 TestKillKeepsWrite/D1
rowcheck d2_ack_after_sync TestD2NoAckAfterFailedSync
rowcheck open_missing_refuses TestOpenMissing
rowcheck open_does_not_migrate TestOpenDoesNotMigrate
rowcheck create_failed_leaves_none TestCreateFailedLeavesNone
rowcheck second_writer_refused TestSecondOwner
rowcheck recovery_reports_position TestRecoveryReport
rowcheck recovery_torn_tail_discarded TestRecoveryTornTail
rowcheck seq_no_gap_10000 TestSeqContiguous
rowcheck feed_row_in_transaction TestFeedRowInTransaction
rowcheck cursor_below_retention_gap TestCursorGap
rowcheck cursor_wrong_lineage TestCursorWrongLineage

# mutant NAME FILE FROM TO TESTS FAIL: a copy of the tree with one line of FILE changed must turn the tests red, the
# line FAIL ("--- FAIL: ...") must be among the output, and the change must be exactly one line. FILE is relative to the
# tree; FROM and TO are sed patterns (\& is a literal &).
mutant() {
	s=$(date +%s)
	rm -rf "$T/mut"
	copytree "$T/mut"
	sed_file "s/$3/$4/" "$T/mut/$2"
	d=$(diff "$2" "$T/mut/$2" | grep -c '^>')
	CGO_ENABLED=0 go -C "$T/mut/$OS_DIR" test -count=1 -timeout 8m -v -run "^($5)\$" "$OS_PKG" >"$T/mutant.log" 2>&1
	rc=$?
	grep -E '^(--- FAIL|ok|FAIL)|_test.go:[0-9]+:|\[build failed\]|^# ' "$T/mutant.log" | cut -c1-260 | head -8
	if [ "$d" = 1 ] && [ $rc != 0 ] && grep -q -- "--- FAIL: $6" "$T/mutant.log" && ! grep -q -e '\[build failed\]' -e '^# ' "$T/mutant.log"; then
		row "$1: the planted fault in $2 turns $6 red" 0 "$s"
	else
		echo "mutant: lines changed $d, go test rc $rc"
		row "$1: the planted fault in $2 turns $6 red" 1 "$s"
	fi
	rm -rf "$T/mut"
}
O='TestOutcomeVectors|TestClassify'
mutant mutant-absent ownerstore/write.go 'ON CONFLICT (id) DO NOTHING' 'ON CONFLICT (id) DO UPDATE SET value = excluded.value' "$O" TestOutcomeVectors/create_twice
mutant mutant-revision ownerstore/write.go 'AND rev = ?3' 'AND ?3 = ?3' "$O" TestOutcomeVectors/stale_update
mutant mutant-bound ownerstore/write.go 'len(value) > MaxValue' 'len(value) > MaxValue+1' "$O" TestOutcomeVectors/oversized
mutant mutant-commit-io ownerstore/classify.go 'outcome: Unknown, poison: true' 'outcome: Refused, poison: true' "$O" TestOutcomeVectors/io_commit_readback
mutant mutant-poison ownerstore/store.go 's.poison = cause' '_ = cause' "$O" TestOutcomeVectors/poisoned_handle
mutant mutant-reopen ownerstore/store.go 'if s.poisoned() == nil \&\& s.r != nil {' 'if s.r != nil {' "$O" TestOutcomeVectors/poisoned_handle
mutant mutant-settings ownerstore/store.go 'if gotSync != wantSync {' 'if false {' TestClassPlant TestClassPlant
mutant mutant-no-create ownerstore/store.go 'openMode = "rw"' 'openMode = "rwc"' TestOpenMissing TestOpenMissing
mutant mutant-owner-lock ownerstore/store.go 'lk, err := lockFile(abs + ".lock")' 'lk, _ := lockFile(abs + ".lock")' TestSecondOwner TestSecondOwner
mutant mutant-after ownerstore/read.go 'WHERE id > ?1 ORDER' 'WHERE id >= ?1 ORDER' TestScanPaging TestScanPaging
mutant mutant-seq ownerstore/write.go 'SET seq = seq + 1' 'SET seq = seq + 2' TestSeqContiguous TestSeqContiguous

echo "total $(($(date +%s) - t0)) s"
if [ $fails = 0 ]; then echo "RESULT PASS"; exit 0; fi
echo "RESULT FAIL ($fails rows)"
exit 1
