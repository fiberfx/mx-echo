#!/bin/sh
# rung2.rows.sh: the rows group R2- of KAN rung mx-echo.rung.2 (stories mx-echo.3 and mx-echo.4), run on m5's darwin lane:
#   scripts/mxrc/mxrc run darwin --name mx-echo-rung-2 --deadline 20m -- sh <tree>/rows/rung2.rows.sh
# It reads the tree it lives in and never writes there: every violating case and every plant runs on a copy in a scratch
# folder (mktemp -d) made from `git archive HEAD` of the tree. It needs go and git on PATH; golangci-lint for the lint jobs
# (each is CNM without it, and the group goes on).
#
# mx's engine runs on Linux only (mx workflow and mx job exit 3 on macOS). Where a row names a workflow, it reads each
# step's job from mx.yml with rows/mxyml.sh (an awk reader: the row container has no yq), in the workflow's order, and runs
# the job's argv with the job's env in the folder of the
# tree: a substitute. Its verdict is the row's; the workflow's own pass or fail through the engine is a separate CNM row
# (R2-01w, R2-02w, R2-91w), never counted as a pass.
#
# Rows (R2-01..R2-03 are mx-echo.3's, R2-04..R2-08 mx-echo.4's, R2-90..R2-93 the head), each
# "ROW PASS|FAIL|CNM <id> <name> (<s>s)"; a plant is "ROW KILLED <id>p ..." when its fault turns its row red and
# "ROW SURVIVED <id>p ..." (bad) otherwise:
#   R2-01  good       a copy with a fixture nested module fixmod/ and its five jobs: row module-jobs passes, and workflow
#                     modules runs mod-fixmod with every job exiting 0      plant R2-01p: mod-fixmod and its step dropped
#   R2-02  violating  the fixture's test fails: mod-fixmod exits non-zero naming the module, so workflow modules fails, while
#                     the root's `go test -short ./...` (job test) exits 0; the failing test is the plant
#   R2-03  good       every job whose argv runs go or golangci-lint sets GOWORK=off, and the proxy the rows scripts staged
#                     holds every (module, version) of every go.sum            plant R2-03p: job vet without its env
#   R2-04  good       the root go.mod requires none of sqlite, x/sys and the nine indirect modules; the root's go mod graph
#                     names no modernc.org/ module; go mod tidy -diff is empty    plant R2-04p: a root test imports ownerstore/v7
#   R2-05  good       rows/ownerstore.rows.sh from the module ownerstore/v7: 41 rows pass, 11 mutants, 5 targets built with
#                     CGO_ENABLED=0                                         plant R2-05p: the script's own 11 mutants
#   R2-06  good       row store-name of rows/mx-echo.rows.sh passes, its patched copy found red   plant R2-06p: that copy
#   R2-07  violating  on a candidate copy at 7.1.0 (Version and the nested require), served by rows/trial-proxy.sh:
#                     the old .../v7/ownerstore fails; ownerstore/v7 pulls in the root, reqid alone fetches no modernc.org
#   R2-08  good       every link into mx-echo/ownerstore/ in the ecd_runtime specs resolves to a file of this tree
#                                                                           plant R2-08p: a copy with one target renamed
#   R2-90  head       rows/lockstep.sh exits 0
#   R2-91  head       every job of workflows check and modules: its argv exits 0
#   R2-92  head       rows/mx-echo.rows.sh and rows/ownerstore.rows.sh on m5 exit 0 (RESULT PASS)
#   R2-93  head       rows/rung1.rows.sh ends with bad 0
# The last line is "rows N bad B cnm C" (N lines, B = FAIL + SURVIVED, C = CNM); exit 1 when B > 0.
# Env: MX_ECHO_SHELL, the shell app for R2-90 (default /Users/jonny/dev/ecd/mercury/apps/mx-echo-shell; read only);
# MX_ECHO_SPECS, the records R2-08 reads (default /Users/jonny/dev/ecd/kan/specs/ecd_runtime; read only).
set -u
WT=$(cd "$(dirname "$0")/.." && pwd)
R=$WT/rows
S=$(mktemp -d) || exit 2
trap 'chmod -R u+w "$S" 2>/dev/null; rm -rf "$S"' EXIT
trap 'exit 1' HUP INT TERM
export GOWORK=off
for t in go git; do command -v $t >/dev/null 2>&1 || { echo "STOP: no $t on PATH"; exit 2; }; done
. "$R/mxyml.sh"
# rows/trial-proxy.sh (R2-07) writes its zips with zip, or with Perl's IO::Compress::Zip where zip is absent
command -v zip >/dev/null 2>&1 || command -v perl >/dev/null 2>&1 || { echo "STOP: neither zip nor perl on PATH"; exit 2; }
# the inputs folder of the rows scripts: MX_ECHO_INPUTS (a caller's staged proxy, as in a row container), else a scratch folder
IN=${MX_ECHO_INPUTS:-$S/in}
root=code.jonnify.com/mx-echo/v7
own=code.jonnify.com/mx-echo/ownerstore/v7
N=7.1.0
n=0 bad=0 cnm=0
echo "rung2: tree $WT at $(git -C "$WT" rev-parse HEAD); $(uname -sm); $(go version); $(date -u +%Y-%m-%dT%H:%M:%SZ)"

# row VERDICT ID NAME START: one line, counted
row() {
	n=$((n + 1))
	case $1 in FAIL | SURVIVED) bad=$((bad + 1)) ;; CNM) cnm=$((cnm + 1)) ;; esac
	echo "ROW $1 $2 $3 ($(($(date +%s) - $4))s)"
}
# verdict OK: PASS when OK is 0, else FAIL; plant RC: KILLED when the row went red (RC non-zero), else SURVIVED
verdict() { if [ "$1" = 0 ]; then echo PASS; else echo FAIL; fi; }
plant() { if [ "$1" = 0 ]; then echo SURVIVED; else echo KILLED; fi; }
# show FILE [N]: the first N lines of a log, indented
show() { sed -n "1,${2:-30}s/^/    /p" "$1"; }
# has FILE TEXT...: every TEXT is in FILE
has() { f=$1; shift; for t in "$@"; do grep -qF -- "$t" "$f" || { echo "    missing: $t"; return 1; }; done; }
# copy DIR: the tree's HEAD unpacked in DIR
copy() { mkdir -p "$1" && git -C "$WT" archive HEAD | tar -x -C "$1"; }
# edit FILE SED-ARGS...: sed over FILE, in place (BSD and GNU)
edit() { f=$1; shift; sed "$@" "$f" >"$f.new" && mv "$f.new" "$f"; }

# runjob DIR YML JOB LOG: the job's env and argv from YML, run in DIR as the lane would run them; its exit status
runjob() {
	mxyml_argv "$2" "$3" >"$S/argv" || return 2
	(
		cd "$1" || exit 2
		set --
		while IFS= read -r a; do set -- "$@" "$a"; done <"$S/argv"
		env "$@"
	) >"$4" 2>&1
}
# workflow DIR YML WF TAG: every step's job of WF in order (substitute); prints one line per job, sets wfjobs, wfbad and
# wfcnm (the lint jobs not run: no golangci-lint on PATH), keeps each log as $S/TAG.JOB.log; returns 0 when every job run
# exited 0
workflow() {
	wfjobs= wfbad= wfcnm=
	mxyml_steps "$2" "$3" >"$S/steps" || return 2
	for j in $(cat "$S/steps"); do
		if mxyml_lint "$2" "$j" && ! command -v golangci-lint >/dev/null 2>&1; then
			echo "    job $j CNM (no golangci-lint on PATH)"
			wfcnm="$wfcnm $j"
			continue
		fi
		t=$(date +%s)
		runjob "$1" "$2" "$j" "$S/$4.$j.log"
		rc=$?
		echo "    job $j rc $rc ($(($(date +%s) - t))s)"
		wfjobs="$wfjobs $j"
		[ $rc = 0 ] || wfbad="$wfbad $j"
	done
	[ -z "$wfbad" ]
}
# engine DIR WF ID: the workflow through mx's engine; CNM where it refuses this OS, else PASS or FAIL by its exit status
engine() {
	t=$(date +%s)
	if ! command -v mx >/dev/null 2>&1; then
		row CNM "$3" "mx workflow $2: no mx on PATH; the substitute above is not the engine's verdict" "$t"
		return
	fi
	(cd "$1" && mx workflow "$2") >"$S/engine.log" 2>&1
	mrc=$?
	if [ $mrc = 3 ]; then
		echo "    mx workflow $2: rc 3: $(head -n 1 "$S/engine.log")"
		row CNM "$3" "mx workflow $2 exits 3 on $(uname -s) (the engine runs on Linux only); the substitute is not its verdict" "$t"
	else
		show "$S/engine.log" 10
		row "$(verdict $mrc)" "$3" "mx workflow $2 through the engine (rc $mrc)" "$t"
	fi
}

# ---- the head: the gate, the rows scripts, rung 1 --------------------------------------------------------------------
s=$(date +%s)
shell=${MX_ECHO_SHELL:-/Users/jonny/dev/ecd/mercury/apps/mx-echo-shell}
sh "$R/lockstep.sh" --shell "$shell" "$WT" >"$S/r90" 2>&1
rc=$?
show "$S/r90"
ok=1
[ $rc = 0 ] && has "$S/r90" "ownerstore/go.mod" "lockstep: ok " && ok=0
row "$(verdict $ok)" R2-90 "rows/lockstep.sh at the head exits 0, ownerstore/go.mod among its lines (rc $rc)" "$s"

# R2-92: both rows scripts on m5, one proxy staged from every go.sum and one build cache for both
s=$(date +%s)
mkdir -p "$IN" "$S/gocache"
MX_ECHO_TREE=$WT MX_ECHO_INPUTS=$IN MX_ECHO_GOCACHE=$S/gocache sh "$R/mx-echo.rows.sh" >"$S/mx.log" 2>&1
mrc=$?
MX_ECHO_TREE=$WT MX_ECHO_INPUTS=$IN MX_ECHO_GOCACHE=$S/gocache sh "$R/ownerstore.rows.sh" >"$S/os.log" 2>&1
orc=$?
for l in mx os; do
	echo "    $l: $(grep -c '^ROW PASS' "$S/$l.log") ROW PASS, $(grep -c '^ROW FAIL' "$S/$l.log") ROW FAIL; $(grep -E '^(proxy|staged|module):' "$S/$l.log" | tr '\n' ';' | cut -c1-220)"
	grep '^ROW FAIL' "$S/$l.log" | sed 's/^/    /'
	grep -E '^(total|RESULT)' "$S/$l.log" | sed 's/^/    /'
done
ok=1
[ $mrc = 0 ] && [ $orc = 0 ] && grep -q '^RESULT PASS' "$S/mx.log" && grep -q '^RESULT PASS' "$S/os.log" && ok=0
row "$(verdict $ok)" R2-92 "rows/mx-echo.rows.sh (rc $mrc) and rows/ownerstore.rows.sh (rc $orc) on m5 at the head" "$s"

s=$(date +%s)
sh "$R/rung1.rows.sh" >"$S/r93" 2>&1
rc=$?
grep -E '^ROW|candidate:' "$S/r93" | sed 's/^/    /'
last=$(tail -n 1 "$S/r93")
echo "    $last"
ok=1
[ $rc = 0 ] && printf '%s\n' "$last" | grep -Eq '^rows [0-9]+ bad 0 cnm [0-9]+$' && ok=0
row "$(verdict $ok)" R2-93 "rows/rung1.rows.sh at the head: $last (rc $rc)" "$s"

# ---- mx-echo.3: jobs per module --------------------------------------------------------------------------------------
# fixture DIR: a nested module fixmod/ in DIR (a passing test), with its five jobs and steps added to DIR/mx.yml in the
# file's flow style, as a developer adds them
fixture() {
	d=$1
	mkdir -p "$d/fixmod"
	printf 'module code.jonnify.com/mx-echo/fixmod/v7\n\ngo 1.27.4\n' >"$d/fixmod/go.mod"
	printf '// Package fixmod is the fixture module of rung 2.\npackage fixmod\n\n// One returns 1.\nfunc One() int { return 1 }\n' >"$d/fixmod/fix.go"
	printf 'package fixmod\n\nimport "testing"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal("One is not 1")\n\t}\n}\n' >"$d/fixmod/fix_test.go"
	awk '
		function job(name, argv) {
			print "  " name ":"; print "    argv: " argv; print "    env: {GOWORK: \"off\"}"
			print "    worker: go"; print "    requires: {load: heavy}"
		}
		{ print }
		/^jobs:$/ {
			job("lint-fixmod", "[sh, -c, \"cd fixmod && exec golangci-lint run ./...\"]")
			job("vet-fixmod", "[go, -C, fixmod, vet, ./...]")
			job("race-fixmod", "[go, -C, fixmod, test, -race, ./...]")
			job("tidy-fixmod", "[go, -C, fixmod, mod, tidy, -diff]")
			job("mod-fixmod", "[go, -C, fixmod, test, ./...]")
		}
		/^  [a-z]+:$/ { wf = $1 }
		/^    steps:$/ && wf == "check:" {
			print "      - {id: lint-fixmod, job: lint-fixmod}"
			print "      - {id: vet-fixmod, job: vet-fixmod, needs: [lint-fixmod]}"
			print "      - {id: race-fixmod, job: race-fixmod, needs: [vet-fixmod]}"
			print "      - {id: tidy-fixmod, job: tidy-fixmod}"
		}
		/^    steps:$/ && wf == "modules:" { print "      - {id: fixmod, job: mod-fixmod}" }
	' "$d/mx.yml" >"$d/mx.yml.new" && mv "$d/mx.yml.new" "$d/mx.yml"
}
# modjobs DIR LOG: row module-jobs of DIR's own rows/mx-echo.rows.sh on DIR
modjobs() { MX_ECHO_TREE=$1 MX_ECHO_INPUTS=$S/none ROWS=module-jobs sh "$1/rows/mx-echo.rows.sh" >"$2" 2>&1; }

s=$(date +%s)
c1=$S/c1
copy "$c1" && fixture "$c1"
modjobs "$c1" "$S/r01m"
mj=$?
grep -E '^module-jobs|^ROW' "$S/r01m" | sed 's/^/    /'
workflow "$c1" "$c1/mx.yml" modules r01
wf=$?
ok=1
[ $mj = 0 ] && [ $wf = 0 ] && case "$wfjobs " in *" mod-fixmod "*) ok=0 ;; esac
row "$(verdict $ok)" R2-01 "a fixture nested module with its jobs: module-jobs passes, workflow modules runs mod-fixmod, every job exits 0 (substitute)" "$s"
engine "$c1" modules R2-01w

s=$(date +%s)
c1p=$S/c1p
copy "$c1p" && fixture "$c1p"
awk '/^  mod-fixmod:$/ { skip = 5 } skip > 0 { skip--; next } /job: mod-fixmod/ { next } { print }' "$c1p/mx.yml" >"$c1p/mx.yml.new" && mv "$c1p/mx.yml.new" "$c1p/mx.yml"
modjobs "$c1p" "$S/r01p"
prc=$?
grep -E '^module-jobs|^ROW' "$S/r01p" | sed 's/^/    /'
ok=0
[ $prc != 0 ] && grep -q '^module-jobs: fixmod: no job of workflow modules runs go -C fixmod test' "$S/r01p" && ok=1
row "$(plant $ok)" R2-01p "mod-fixmod and its step dropped from mx.yml: module-jobs fails naming fixmod (rc $prc)" "$s"

s=$(date +%s)
printf 'package fixmod\n\nimport "testing"\n\nfunc TestOne(t *testing.T) {\n\tt.Fatal("the planted failure of rung 2")\n}\n' >"$c1/fixmod/fix_test.go"
workflow "$c1" "$c1/mx.yml" modules r02
wf=$?
show "$S/r02.mod-fixmod.log" 8
runjob "$c1" "$c1/mx.yml" test "$S/r02.test.log"
trc=$?
echo "    job test (go test -short ./... at the root of the copy) rc $trc"
ok=1
[ $wf != 0 ] && [ "$wfbad" = " mod-fixmod" ] && grep -q "^FAIL[[:space:]]*code.jonnify.com/mx-echo/fixmod/v7" "$S/r02.mod-fixmod.log" && [ $trc = 0 ] && ok=0
row "$(verdict $ok)" R2-02 "the fixture's failing test: mod-fixmod exits non-zero naming the module and workflow modules fails (failed:$wfbad), while the root's go test ./... exits $trc (substitute)" "$s"
engine "$c1" modules R2-02w

# gowork YML: the jobs whose argv runs go or golangci-lint and whose env lacks GOWORK=off (none: exit 0)
gowork() {
	mxyml_gowork "$1" >"$S/gowork" || return 2
	[ ! -s "$S/gowork" ]
}
# staged DIR PROXY: every (module, version) of every go.sum under DIR (outside .git) is in PROXY: its .mod, and its .zip
# where a line is not the go.mod line; the tree's own modules are left out
staged() {
	(cd "$1" && find . -name .git -prune -o -name go.sum -type f -print) | sort >"$S/sums"
	: >"$S/pins"
	while read -r f; do awk 'NF >= 2 { v = $2; z = 1; if (sub(/\/go\.mod$/, "", v)) z = 0; print $1 "\t" v "\t" z }' "$1/$f" >>"$S/pins"; done <"$S/sums"
	k=0 m=0
	LC_ALL=C sort -u "$S/pins" >"$S/pins.u"
	while IFS="	" read -r p v z; do
		case $p in code.jonnify.com/mx-echo/*) continue ;; esac
		e=$(printf '%s' "$p" | sed -e 's/[A-Z]/!&/g' | tr 'A-Z' 'a-z')
		ev=$(printf '%s' "$v" | sed -e 's/[A-Z]/!&/g' | tr 'A-Z' 'a-z')
		if [ -f "$2/$e/@v/$ev.mod" ] && { [ "$z" = 0 ] || [ -f "$2/$e/@v/$ev.zip" ]; }; then k=$((k + 1)); else m=$((m + 1)); echo "    not staged: $p@$v (zip needed: $z)"; fi
	done <"$S/pins.u"
	echo "    go.sum files: $(tr '\n' ' ' <"$S/sums"); pins staged $k, missing $m"
	[ $m = 0 ] && [ $k -gt 0 ]
}
s=$(date +%s)
gowork "$WT/mx.yml"
g=$?
echo "    jobs without GOWORK=off: $(tr '\n' ' ' <"$S/gowork")(rc $g)"
staged "$WT" "$IN/gomod"
p=$?
grep -q "modernc.org/sqlite" "$WT/ownerstore/go.sum" && [ -d "$IN/gomod/modernc.org/sqlite/@v" ] && echo "    sqlite, pinned only in ownerstore/go.sum, is staged"
ok=1
[ $g = 0 ] && [ $p = 0 ] && ok=0
row "$(verdict $ok)" R2-03 "every Go job sets GOWORK=off, and the staged proxy holds every pin of every go.sum" "$s"

s=$(date +%s)
mxyml_dropenv "$WT/mx.yml" vet >"$S/mx.r03p.yml"
gowork "$S/mx.r03p.yml"
g=$?
echo "    jobs without GOWORK=off: $(tr '\n' ' ' <"$S/gowork")(rc $g)"
ok=0
[ $g != 0 ] && grep -qx vet "$S/gowork" && ok=1
row "$(plant $ok)" R2-03p "job vet without its env: the GOWORK check fails naming vet" "$s"

# ---- mx-echo.4: ownerstore as its own module -------------------------------------------------------------------------
# r04 DIR: 0 when DIR's root go.mod requires none of the eleven modules, its graph names no modernc.org/ module and
# go mod tidy -diff is empty (offline: GOPROXY=off, the module cache only)
r04() {
	req=$(grep -n -E '^[[:space:]]*(require[[:space:]]+)?(modernc\.org/(sqlite|libc|mathutil|memory)|golang\.org/x/(sys|exp)|github\.com/(dustin/go-humanize|google/uuid|mattn/go-isatty|ncruces/go-strftime|remyoudompheng/bigfft))[[:space:]]' "$1/go.mod")
	gm=$(cd "$1" && GOPROXY=off go mod graph 2>"$S/graph.err" | grep -c 'modernc\.org/')
	(cd "$1" && GOPROXY=off go mod tidy -diff) >"$S/tidy.diff" 2>&1
	td=$?
	echo "    go.mod lines of the eleven: $(printf '%s' "$req" | grep -c .); graph lines naming modernc.org/: $gm; tidy -diff rc $td"
	[ -z "$req" ] || printf '%s\n' "$req" | sed 's/^/      /'
	echo "    x/sys in the graph: $(cd "$1" && GOPROXY=off go mod graph 2>/dev/null | grep -c ' golang.org/x/sys@') edge(s) (allowed: x/net's go.mod requires it)"
	[ $td = 0 ] || show "$S/tidy.diff" 10
	[ -z "$req" ] && [ "$gm" = 0 ] && [ $td = 0 ]
}
s=$(date +%s)
r04 "$WT"
row "$(verdict $?)" R2-04 "the root go.mod requires none of sqlite, x/sys and the nine; its graph names no modernc.org/; tidy -diff is empty" "$s"

s=$(date +%s)
c4=$S/c4
copy "$c4"
printf 'package echo_test\n\nimport (\n\t"testing"\n\n\t_ "%s"\n)\n\nfunc TestPlantedOwnerstore(t *testing.T) {}\n' "$own" >"$c4/planted_ownerstore_test.go"
(cd "$c4" && go mod edit -require="$own@v7.0.2" -replace="$own=./ownerstore" && GOPROXY=off GOFLAGS=-mod=mod go mod tidy) >"$S/r04p.tidy" 2>&1
echo "    the plant: a root test imports $own; require and replace it, go mod tidy rc $?"
r04 "$c4"
row "$(plant $?)" R2-04p "a root test importing ownerstore/v7 brings sqlite back and turns R2-04 red" "$s"

s=$(date +%s)
pass=$(grep -c '^ROW PASS' "$S/os.log") fail=$(grep -c '^ROW FAIL' "$S/os.log")
mut=$(grep -c '^ROW PASS mutant-' "$S/os.log") bld=$(grep -c '^ROW PASS build: CGO_ENABLED=0 ' "$S/os.log")
echo "    $(grep '^module:' "$S/os.log" | cut -c1-120)"
echo "    rows pass $pass, fail $fail; mutants killed $mut of 11; targets built with CGO_ENABLED=0 $bld of 5"
ok=1
[ "$pass" = 41 ] && [ "$fail" = 0 ] && [ "$bld" = 5 ] && grep -q "^module: $own;" "$S/os.log" && ok=0
row "$(verdict $ok)" R2-05 "rows/ownerstore.rows.sh from the module ownerstore/v7: $pass rows pass, five targets built with CGO_ENABLED=0" "$s"
s=$(date +%s)
k=1
[ "$mut" = 11 ] && [ "$(grep -c '^ROW FAIL mutant-' "$S/os.log")" = 0 ] && k=0
row "$(plant $((1 - k)))" R2-05p "the script's own 11 mutants each turn their test red ($mut of 11)" "$s"

s=$(date +%s)
grep -E '^store-name:|^ROW [A-Z]+ store-name' "$S/mx.log" | sed 's/^/    /'
ok=1
grep -q '^ROW PASS store-name' "$S/mx.log" && grep -q '^store-name: the tree: 0 lines' "$S/mx.log" && ok=0
row "$(verdict $ok)" R2-06 "row store-name of rows/mx-echo.rows.sh passes at the head" "$s"
s=$(date +%s)
k=0
grep -q '^store-name: a copy with one line put back: 1 lines (red)' "$S/mx.log" && k=1
row "$(plant $k)" R2-06p "store-name's copy with ownerstore/testdata/contract/SOURCE.txt patched is found red" "$s"

# R2-07: the release candidate at N: Version and both nested modules' root requirements read N
# selected MODULE: check the consumer's selection (including any replacement), checksum and actual download.
selected() {
	[ -s "$GOMODCACHE/cache/download/$1/@v/v$N.zip" ] &&
		awk -v m="$1" -v v="v$N" '$1 == m && $2 == v && $3 ~ /^h1:./ { found=1 } END { exit !found }' go.sum ||
		{ echo "      expected $1 v$N in the cache and go.sum"; return 1; }
	got=$(go list -mod=readonly -m "$1") || return 1
	echo "      selected $got"
	[ "$got" = "$1 v$N" ]
}
# consumer NAME IMPORT REQUIRE: each starts with exactly one requirement and an empty module cache.
consumer() (
	export GOMODCACHE=$S/mc.$1
	mkdir "$S/$1" "$GOMODCACHE" && cd "$S/$1" || exit 2
	printf 'package main\n\nimport _ "%s"\n\nfunc main() {}\n' "$2" >main.go || exit 2
	printf 'module example.invalid/consumer\n\ngo 1.27.4\n\nrequire %s v%s\n' "$3" "$N" >go.mod || exit 2
	# -mod=mod could discover the root at latest even if the published requirement were missing.
	if [ "$3" = "$own" ]; then
		awk -v m="$root" -v v="v$N" '
			$1 == "require" && $2 == "(" { block=1; next }
			$1 == ")" { block=0 }
			($1 == "require" && $2 == m && $3 == v) || (block && $1 == m && $2 == v) { found=1 }
			END { exit !found }
		' "$S/out7/$own/@v/v$N.mod" || { echo "    served $own must require $root v$N"; exit 1; }
	fi
	go build ./... </dev/null >"$S/r07$1" 2>&1
	rc=$?
	echo "    $2: go build rc $rc"
	if [ $rc != 0 ] || [ "$1" = old ]; then
		sed '/^go: downloading/d; s/^/      /' "$S/r07$1"
		exit "$rc"
	fi
	selected "$3" || exit 1
	case $1 in
	new) selected "$root" ;;
	reqid)
		# Scan the private download cache as well as go.sum. An unrelated x/sys edge is allowed.
		find "$GOMODCACHE/cache/download" -name modernc.org -print >"$S/modernc" || exit 1
		[ ! -s "$S/modernc" ] && awk '/^modernc[.]org\// { exit 1 }' go.sum ||
			{ echo "      reqid: modernc.org in cache or go.sum"; exit 1; }
		echo "      reqid: no modernc.org in cache or go.sum" ;;
	esac
)
r07() (
	c7=$S/c7
	unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_COMMON_DIR
	export HOME=$S/home7 GOPATH=$S/gopath7 GOCACHE=$S/gocache TMPDIR=$S XDG_CONFIG_HOME=$S/home7
	export GOENV=off GO111MODULE=on GOWORK=off GOTOOLCHAIN=local GOFLAGS='-mod=mod -modcacherw' GOSUMDB=off
	export GOPRIVATE= GONOPROXY= GONOSUMDB= GOPROXY="file://$S/out7" MX_ECHO_MODCACHE=$IN/gomod
	mkdir "$c7" "$HOME" "$GOPATH" && mkdir -p "$GOCACHE" || exit 1
	# Check both sides of the archive transfer, even on shells without pipefail.
	git -C "$WT" archive -o "$S/c7.tar" HEAD && tar -xf "$S/c7.tar" -C "$c7" || exit 1
	edit "$c7/version.go" "s|^\([[:space:]]*Version[[:space:]]*=[[:space:]]*\)\"[^\"]*\"|\1\"$N\"|" || exit 1
	for gm in ownerstore/go.mod middleware/ratemem/go.mod; do
		edit "$c7/$gm" -e "s|^\([[:space:]]*\)$root v[^[:space:]]*|\1$root v$N|" \
			-e "s|^require $root v[^[:space:]]*|require $root v$N|" || exit 1
	done
	sh "$R/lockstep.sh" "$c7" >"$S/r07lock" 2>&1 &&
		grep -Fxq "ownerstore/go.mod: v$N" "$S/r07lock" && grep -Fxq "middleware/ratemem/go.mod: v$N" "$S/r07lock" &&
		grep -Fxq "version.go: $N" "$S/r07lock" && grep -Fxq "lockstep: ok $N" "$S/r07lock" ||
		{ show "$S/r07lock"; exit 1; }
	echo "    candidate: lockstep: ok $N"
	cd "$c7" && git init -q && git add -A &&
		git -c user.name=rung2 -c user.email=rung2@example.invalid -c commit.gpgsign=false commit -qm "candidate $N" || exit 1
	sha7=$(git rev-parse --verify HEAD) || exit 1
	sh "$R/trial-proxy.sh" "$sha7" "$N" "$S/out7" >"$S/r07t" 2>&1 &&
		grep -Eq '^staged: [1-9][0-9]* modules, 0 missing$' "$S/r07t" || { show "$S/r07t"; exit 1; }
	grep -E '^(module|staged|trial-proxy)' "$S/r07t" | sed 's/^/    /'
	staged "$c7" "$S/out7" || exit 1

	consumer old "$root/ownerstore" "$root"
	orc=$?
	consumer new "$own" "$own"
	nrc=$?
	consumer reqid "$root/reqid" "$root"
	qrc=$?
	[ $orc != 0 ] && grep -Fq -e "does not contain package $root/ownerstore" \
		-e "no required module provides package $root/ownerstore" "$S/r07old" && [ $nrc = 0 ] && [ $qrc = 0 ]
)
s=$(date +%s)
r07
row "$(verdict $?)" R2-07 "at $N the old path $root/ownerstore fails, $own resolves the root, and reqid builds without modernc.org" "$s"

# r08 TREE: every link into mx-echo/ownerstore/ in the specs resolves to a file of TREE
specs=${MX_ECHO_SPECS:-/Users/jonny/dev/ecd/kan/specs/ecd_runtime}
r08() {
	grep -rn -o -E '\([^()<> ]*mx-echo/ownerstore/[^()<> #]*' "$specs" >"$S/links" 2>/dev/null
	total=$(grep -c . "$S/links") broken=0
	while IFS= read -r l; do
		rel=${l##*mx-echo/}
		[ -e "$1/$rel" ] || { broken=$((broken + 1)); echo "    broken: ${l%%:(*} -> mx-echo/$rel"; }
	done <"$S/links"
	echo "    links into mx-echo/ownerstore/ in $specs: $total, broken $broken (resolved against $1)"
	[ "$total" -gt 0 ] && [ $broken = 0 ]
}
s=$(date +%s)
if [ -d "$specs" ]; then
	r08 "$WT"
	row "$(verdict $?)" R2-08 "every link into mx-echo/ownerstore/ in the ecd_runtime specs resolves to a file of the tree" "$s"
	s=$(date +%s)
	c8=$S/c8
	copy "$c8" && mv "$c8/ownerstore/doc.go" "$c8/ownerstore/doc.go.renamed"
	r08 "$c8" >"$S/r08p"
	prc=$?
	show "$S/r08p"
	ok=0
	[ $prc != 0 ] && grep -q 'broken: .*-> mx-echo/ownerstore/doc.go$' "$S/r08p" && ok=1
	row "$(plant $ok)" R2-08p "a copy with ownerstore/doc.go renamed: R2-08 fails naming the link" "$s"
else
	row CNM R2-08 "no specs folder $specs" "$s"
fi

# R2-91: every job of workflows check and modules at the head (substitute), then the engine
s=$(date +%s)
workflow "$WT" "$WT/mx.yml" check r91c
a=$?
cb=$wfbad
cc=$wfcnm
workflow "$WT" "$WT/mx.yml" modules r91m
b=$?
for j in $cb $wfbad; do echo "    $j:"; show "$S/r91c.$j.log" 10 2>/dev/null; show "$S/r91m.$j.log" 10 2>/dev/null; done
row "$(verdict $((a + b)))" R2-91 "every job of workflows check and modules exits 0 at the head (substitute; failed:$cb$wfbad)" "$s"
[ -z "$cc$wfcnm" ] || row CNM R2-91l "the lint jobs of the head ($cc$wfcnm): no golangci-lint on PATH; the other jobs counted in R2-91" "$s"
engine "$WT" check R2-91w

echo "rows $n bad $bad cnm $cnm"
[ $bad = 0 ]
