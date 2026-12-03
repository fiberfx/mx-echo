#!/bin/sh
# rung4.rows.sh: the rows group R4- of KAN rung mx-echo.rung.4 (stories mx-echo.12, .13 and .14). It runs in the row
# container on ecd-120 (heavy), from /Users/jonny/dev/ecd, with the tree at /w (no .git) and the inputs at /w/inputs:
#   scripts/mxrc/mxrc run heavy --name mx-echo-rung-4 --deadline 30m --tree REV:/Users/jonny/dev/wt/mx-echo-r4 \
#     --in <staged>/gomod --in <copy of M>/ecd-docs -- sh rows/rung4.rows.sh
# (gomod staged on m5 by `sh rows/gomod-stage.sh <tree> <staged>/gomod`). Elsewhere it reads the folder above rows/.
# It never writes in the tree: a tree without .git is first committed in a scratch repository (fixed identity), and every
# row, rung 2's and rung 1's groups included, runs from there; the member rows run on copies made from `git archive HEAD`
# in a scratch folder (mktemp -d), and every plant changes only such a copy. It needs go, git, tar, awk and sed; mx.yml is
# read by rows/mxyml.sh (no yq); a lint job is CNM without golangci-lint. Go runs offline from the module proxy, with HOME, GOPATH
# and GOCACHE in the scratch folder.
#
# M, ECD's docs, is read through ECD_DOCS_DIR (default: the inputs' ecd-docs folder when it exists, else
# /Users/jonny/dev/ecd/mercury/apps/mx-echo-shell/public/media/ecd; read only). Where M is absent, a row that compares with
# M, and its plant, are CNM, never PASS; so is a row that needs another path the host lacks. The probes that compare with M
# live in rows/testdata/rung4/ (Go skips testdata folders, so they never build in the tree); a row copies a probe into its
# copy of the package. The unit tests of ecd/problem and ecd/problem/echoadapter read no path outside their package.
#
# Rows, each "ROW PASS|FAIL|KILLED|SURVIVED|CNM <id> <name> (<s>s)"; a plant is "KILLED" when its fault turns its row red
# and "SURVIVED" (bad) otherwise:
#   A12-01..A12-05  rows/ecd-layout.sh (mx-echo.12), its ROW lines relayed: the table, a nested module made from its row,
#                   no root package importing a nested module, the MIT header, the consumers; plants A12-01p, -02p, -04p, -04q, -05p
#   A13-01  good       Lookup equals M for the 44 codes not typed by IANA (probe catalogue_probe_test.go), and TestLookup
#                                                plant A13-01p: binding_failed's title changed in the catalogue
#   A13-02  good       TestNewErrorApplicationCodes: the six codes, empty and 256-byte details, Problem() = entry + detail
#                                                plant A13-02p: NewError without d.Detail = detail
#   A13-03  violating  TestNewErrorRefusals: operation_in_progress, no_such_code, 257 bytes, invalid UTF-8 -> *ConfigError
#   A13-04  good       go list -deps ./ecd/problem names only the standard library
#                                                plant A13-04p: a file importing github.com/fiberfx/mx-echo/v7
#   A14-01  good       the six codes through the adapter equal M's json (probe adapter_probe_test.go), and TestApplicationCodes
#                                                plant A14-01p: the adapter without its Cache-Control line
#   A14-02  good       TestMXProblemUnchanged: mx-echo's problems byte for byte as ProblemDetailsHTTPErrorHandler(false)
#                                                plant A14-02p: the mx-echo branch adds a code member (testdata/rung4/plant_mx.go)
#   A14-03  good       TestHeadAndKeptHeaders: HEAD and the kept headers; the mx-echo shape's HEAD is printed as a finding
#                                                plant A14-03p: writeProblem clears every header first
#   A14-04  violating  TestFallback: echo.ErrUnauthorized and errors.New("x") reach the fallback unchanged
#   A14-05  violating  TestConfigErrors: ToErrorHandler(nil) and Language(99)
#   A14-06  good       Example_problemAdapter passes, and its Output is the execution guide's first render, line for line
#                                                plant A14-06p: A14-01p's copy, where the Example must fail
#   R4-90   head       rows/lockstep.sh exits 0
#   R4-91   head       every job of workflows check and modules: its argv with its env exits 0 at the head (a substitute
#                      for mx's engine), and the jobs lockstep and ecd-layout (in no workflow); R4-91l: the lint jobs are
#                      CNM where golangci-lint is absent; R4-91w, the engine's own verdict, is CNM where mx refuses this OS
#   R4-92   head       rows/rung2.rows.sh (which reruns rung 1's group) ends with bad 0
#   R4-93   head       go vet and go test -race of ./ecd/...; and the rulings: echoadapter imports only the standard library,
#                      the root package and ecd/problem; go mod tidy -diff is empty; no go.mod exists under ecd/
#   R4-93g  head       since daa381d the root go.mod, go.sum and every root .go file are unchanged (CNM without that history)
# The last line is "rows N bad B cnm C" (N row lines, B = FAIL + SURVIVED, C = CNM); exit 1 when B > 0.
# Env: MX_ECHO_TREE (default /w; the folder above rows/ when /w holds no tree); MX_ECHO_REV, the revision a tree without
# .git was unpacked from (printed); MX_ECHO_INPUTS (default /w/inputs for the tree /w, else a scratch folder): its gomod
# folder is the module proxy, staged from the host's module cache when absent, and it is passed on to rung 2's group;
# MX_ECHO_GOCACHE; ECD_DOCS_DIR (M); MX_ECHO_SHELL, the shell app for R4-90 (default
# /Users/jonny/dev/ecd/mercury/apps/mx-echo-shell; absent: the gate says "not checked").
# RUNG4_HEAD=0 runs the member rows only, for a quick look; its last line says so and is never the group's result.
set -u
# the tree: MX_ECHO_TREE (default /w, as a row container unpacks it); when /w holds no tree, the folder above rows/ (m5)
WT=${MX_ECHO_TREE:-/w}
[ -n "${MX_ECHO_TREE:-}" ] || [ -f "$WT/go.mod" ] || WT=$(dirname "$0")/..
WT=$(cd "$WT" && pwd) || { echo "STOP: no tree at $WT"; exit 2; }
S=$(mktemp -d) || exit 2
trap 'chmod -R u+w "$S" 2>/dev/null; rm -rf "$S"' EXIT
trap 'exit 1' HUP INT TERM
export COPYFILE_DISABLE=1 # macOS tar: no ._ files in a copy
for t in go git tar awk sed; do command -v $t >/dev/null 2>&1 || { echo "STOP: no $t on PATH"; exit 2; }; done
# the inputs folder (MX_ECHO_INPUTS; default /w/inputs in a container, a scratch folder elsewhere); its gomod folder is
# the module proxy, as rows/mx-echo.rows.sh reads it, and the docs may come as its ecd-docs folder
I=${MX_ECHO_INPUTS:-}
[ -n "$I" ] || { if [ "$WT" = /w ]; then I=/w/inputs; else I=$S/inputs; fi; }
# a tree that is no git work tree (a row container unpacks it without .git) is committed in a scratch repository, with a
# fixed identity, and every row, rung 2's and rung 1's groups included, runs from there, so that their git archive HEAD and
# their candidates work; MX_ECHO_REV names the revision it was unpacked from
if git -C "$WT" rev-parse --verify -q HEAD >/dev/null 2>&1 && [ "$(git -C "$WT" rev-parse --show-toplevel 2>/dev/null)" = "$WT" ]; then
	REV=$(git -C "$WT" rev-parse HEAD)
else
	mkdir -p "$S/tree" && (cd "$WT" && tar -cf - --exclude=./inputs --exclude=./.git .) | tar -xf - -C "$S/tree" || { echo "STOP: could not copy $WT"; exit 2; }
	(cd "$S/tree" && git init -q && git add -A &&
		git -c user.name=rung4 -c user.email=rung4@example.invalid -c commit.gpgsign=false commit -qm "${MX_ECHO_REV:-the unpacked tree}") ||
		{ echo "STOP: could not commit the tree in a scratch repository"; exit 2; }
	REV="${MX_ECHO_REV:-(unnamed)} (unpacked at $WT without .git; committed in the scratch repository $S/tree as $(git -C "$S/tree" rev-parse HEAD))"
	WT=$S/tree
fi
R=$WT/rows
. "$R/mxyml.sh"
T=$R/testdata/rung4
# the proxy is staged from the host's module cache (copy only) when it does not exist, before HOME and GOPATH change. Go
# then runs offline from it, with HOME, GOPATH and GOCACHE in the scratch folder; MX_ECHO_INPUTS passes it to rung 2's
# group and its rows scripts, and MX_ECHO_MODCACHE to rows/trial-proxy.sh (a proxy folder has the layout of a module
# cache's download folder)
export GOWORK=off
if [ -d "$I/gomod" ]; then
	echo "proxy: $I/gomod exists, used as is"
else
	echo "proxy: $I/gomod does not exist, staging it from the host's module cache"
	sh "$R/gomod-stage.sh" "$WT" "$I/gomod" >"$S/stage.log" 2>&1 || { sed 's/^/    /' "$S/stage.log" | head -n 10; echo "STOP: staging the proxy failed"; exit 2; }
	grep '^staged:' "$S/stage.log" | sed 's/^/    /'
fi
mkdir -p "$S/home" "$S/gopath" "${MX_ECHO_GOCACHE:-$S/gocache}"
export HOME=$S/home GOPATH=$S/gopath GOCACHE=${MX_ECHO_GOCACHE:-$S/gocache}
export GOTOOLCHAIN=local GOSUMDB=off GOPRIVATE= GONOSUMDB= GONOPROXY= GOPROXY="file://$I/gomod" GOFLAGS=-modcacherw
export MX_ECHO_INPUTS=$I MX_ECHO_MODCACHE=$I/gomod
# M: ECD_DOCS_DIR, else the inputs' ecd-docs folder when it exists, else the mercury checkout
MDOC=${ECD_DOCS_DIR:-}
[ -n "$MDOC" ] || { if [ -d "$I/ecd-docs" ]; then MDOC=$I/ecd-docs; else MDOC=/Users/jonny/dev/ecd/mercury/apps/mx-echo-shell/public/media/ecd; fi; }
export ECD_DOCS_DIR=$MDOC # the ecd-layout job of R4-91 reads it too
BASE=daa381d5189adfd4412d980b35d1a490a9a802c8
PROB=./ecd/problem
ADPT=./ecd/problem/echoadapter
n=0 bad=0 cnm=0
echo "rung4: tree $WT at $REV; $(uname -sm); $(go version); GOPROXY=$GOPROXY; $(date -u +%Y-%m-%dT%H:%M:%SZ); M $MDOC $([ -d "$MDOC/examples/problems" ] && echo present || echo ABSENT)"

# row VERDICT ID NAME START: one line, counted
row() {
	n=$((n + 1))
	case $1 in FAIL | SURVIVED) bad=$((bad + 1)) ;; CNM) cnm=$((cnm + 1)) ;; esac
	echo "ROW $1 $2 $3 ($(($(date +%s) - $4))s)"
}
# verdict OK: PASS when OK is 0, else FAIL; plant OK: KILLED when OK is 1 (the fault turned the row red), else SURVIVED
verdict() { if [ "$1" = 0 ]; then echo PASS; else echo FAIL; fi; }
plant() { if [ "$1" = 1 ]; then echo KILLED; else echo SURVIVED; fi; }
# show FILE [N]: the first N lines of a log, indented
show() { sed -n "1,${2:-20}s/^/    /p" "$1"; }
# copy DIR: the tree's HEAD unpacked in DIR
copy() { mkdir -p "$1" && git -C "$WT" archive HEAD | tar -x -C "$1" && [ -f "$1/go.mod" ]; }
# edit FILE SED-ARGS...: sed over FILE, in place (BSD and GNU)
edit() { f=$1; shift; sed "$@" "$f" >"$f.new" && mv "$f.new" "$f"; }
# gt DIR PKG RUN LOG: go test -v -count=1 -run RUN PKG in DIR (offline, from the proxy); its exit status
gt() { (cd "$1" && go test -count=1 -v -run "$3" "$2") >"$4" 2>&1; }
# failed LOG: the failing tests and the lines that say why
failed() { grep -E -e '--- FAIL|^FAIL|_test\.go:[0-9]+:' "$1" | grep -v -e 'a1301: .*equal$' -e 'a1401: .* equals ' | sed -n '1,12s/^/    /p'; }
# mpresent: M holds the files the M rows read
mpresent() { [ -f "$MDOC/pages/problems/index.md" ] && [ -d "$MDOC/examples/problems" ] && [ -f "$MDOC/pages/guides/execution.md" ]; }

B=$S/base
copy "$B" || { echo "STOP: could not copy the tree to $B"; exit 2; }

# ---- mx-echo.12: rows/ecd-layout.sh, its rows relayed ----------------------------------------------------------------
s=$(date +%s)
MX_ECHO_TREE=$WT ECD_DOCS_DIR=$MDOC sh "$R/ecd-layout.sh" >"$S/a12.log" 2>&1
lrc=$?
grep -E '^(ecd-layout|tree copy):' "$S/a12.log" | sed 's/^/    /'
grep '^ROW ' "$S/a12.log" >"$S/a12.rows"
while IFS= read -r l; do
	n=$((n + 1))
	case $(printf '%s\n' "$l" | cut -d ' ' -f 2) in FAIL | SURVIVED) bad=$((bad + 1)) ;; CNM) cnm=$((cnm + 1)) ;; esac
	echo "$l"
done <"$S/a12.rows"
last=$(tail -n 1 "$S/a12.log")
echo "    ecd-layout.sh: $last (rc $lrc)"
if ! printf '%s\n' "$last" | grep -Eq '^rows [0-9]+ bad [0-9]+ cnm [0-9]+$' || { [ $lrc != 0 ] && ! grep -Eq '^ROW (FAIL|SURVIVED) ' "$S/a12.log"; }; then
	show "$S/a12.log" 40
	row FAIL A12 "rows/ecd-layout.sh did not end with its result line, or exited $lrc without a red row" "$s"
fi

# ---- mx-echo.13: ecd/problem -----------------------------------------------------------------------------------------
s=$(date +%s)
if mpresent; then
	c=$S/c1301
	copy "$c" && cp "$T/catalogue_probe_test.go" "$c/ecd/problem/zz_rows_catalogue_probe_test.go"
	ECD_DOCS_DIR=$MDOC gt "$c" $PROB '^(TestRowsA1301Catalogue|TestLookup)$' "$S/a1301"
	rc=$?
	grep -E 'a1301: (M disagrees|[a-z_]+: IANA|[0-9]+ catalogue)' "$S/a1301" | sed 's/^[[:space:]]*[a-z_]*_test\.go:[0-9]*: /    /'
	[ $rc = 0 ] || failed "$S/a1301"
	ok=1
	[ $rc = 0 ] && grep -q 'a1301: 46 catalogue codes in M.s index, 2 IANA, 44 compared' "$S/a1301" && ok=0
	row "$(verdict $ok)" A13-01 "Lookup gives the type, status, code and English title of M's example for each of the 44 codes not typed by IANA, and TestLookup passes (rc $rc)" "$s"

	s=$(date +%s)
	edit "$c/ecd/problem/catalogue.go" 's/"binding_failed":\([[:space:]]*\){Title: "Bad Request"/"binding_failed":\1{Title: "Bad Requests"/'
	grep -q '"binding_failed":.*Title: "Bad Requests"' "$c/ecd/problem/catalogue.go" || echo "    plant: the title of binding_failed was not changed"
	ECD_DOCS_DIR=$MDOC gt "$c" $PROB '^TestRowsA1301Catalogue$' "$S/a1301p"
	prc=$?
	grep 'a1301: binding_failed:' "$S/a1301p" | sed -n '1,2s/^[[:space:]]*/    /p'
	ok=0
	[ $prc != 0 ] && grep -q 'a1301: binding_failed: Lookup gives' "$S/a1301p" && ok=1
	row "$(plant $ok)" A13-01p "binding_failed's title changed in the catalogue: A13-01 fails naming binding_failed (rc $prc)" "$s"
else
	row CNM A13-01 "M is absent ($MDOC): the catalogue is not compared with M's files" "$s"
	row CNM A13-01p "M is absent ($MDOC): the plant's row cannot be measured" "$s"
fi

s=$(date +%s)
gt "$B" $PROB '^TestNewErrorApplicationCodes$' "$S/a1302"
rc=$?
[ $rc = 0 ] || failed "$S/a1302"
row "$(verdict $rc)" A13-02 "NewError succeeds for the six application codes with an empty and a 256-byte detail, and Problem() is the catalogue entry plus the detail (rc $rc)" "$s"
s=$(date +%s)
c=$S/c1302
copy "$c"
edit "$c/ecd/problem/problem.go" '/^[[:space:]]*d\.Detail = detail[[:space:]]*$/d'
echo "    plant: d.Detail = detail lines left: $(grep -c 'd\.Detail = detail' "$c/ecd/problem/problem.go")"
gt "$c" $PROB '^TestNewErrorApplicationCodes$' "$S/a1302p"
prc=$?
failed "$S/a1302p" | head -n 3
ok=0
[ $prc != 0 ] && grep -q -e '--- FAIL: TestNewErrorApplicationCodes' "$S/a1302p" && ok=1
row "$(plant $ok)" A13-02p "NewError without d.Detail = detail: TestNewErrorApplicationCodes fails (rc $prc)" "$s"

s=$(date +%s)
gt "$B" $PROB '^TestNewErrorRefusals$' "$S/a1303"
rc=$?
[ $rc = 0 ] || failed "$S/a1303"
row "$(verdict $rc)" A13-03 "NewError refuses operation_in_progress, no_such_code, a 257-byte and an invalid UTF-8 detail with *problem.ConfigError naming the field and no *Error (rc $rc)" "$s"

# stdonly DIR: go list -deps of ecd/problem in DIR names no package outside the standard library but itself
stdonly() {
	(cd "$1" && go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' $PROB) >"$S/deps" 2>&1 || { show "$S/deps" 5; return 2; }
	grep -v -x -e '' -e 'github.com/fiberfx/mx-echo/v7/ecd/problem' "$S/deps" >"$S/deps.bad"
	echo "    packages outside the standard library: $(tr '\n' ' ' <"$S/deps.bad")($(grep -c . "$S/deps.bad"))"
	[ ! -s "$S/deps.bad" ]
}
s=$(date +%s)
stdonly "$B"
row "$(verdict $?)" A13-04 "go list -deps ./ecd/problem names only the standard library" "$s"
s=$(date +%s)
c=$S/c1304
copy "$c"
printf '// SPDX-License-Identifier: MIT\n\npackage problem\n\nimport _ "github.com/fiberfx/mx-echo/v7"\n' >"$c/ecd/problem/zz_plant_root.go"
stdonly "$c"
prc=$?
ok=0
[ $prc = 1 ] && grep -qx 'github.com/fiberfx/mx-echo/v7' "$S/deps.bad" && ok=1
row "$(plant $ok)" A13-04p "a file importing github.com/fiberfx/mx-echo/v7: A13-04 fails naming it (rc $prc)" "$s"

# ---- mx-echo.14: ecd/problem/echoadapter -----------------------------------------------------------------------------
s=$(date +%s)
CC='h.Set(echo.HeaderCacheControl, "no-store")'
if mpresent; then
	c=$S/c1401
	copy "$c" && cp "$T/adapter_probe_test.go" "$c/ecd/problem/echoadapter/zz_rows_adapter_probe_test.go"
	ECD_DOCS_DIR=$MDOC gt "$c" $ADPT '^(TestRowsA1401ApplicationCodes|TestApplicationCodes)$' "$S/a1401"
	rc=$?
	grep 'a1401: .* equals ' "$S/a1401" | sed 's/^[[:space:]]*[a-z_]*_test\.go:[0-9]*: /    /'
	[ $rc = 0 ] || failed "$S/a1401"
	ok=1
	[ $rc = 0 ] && [ "$(grep -c 'a1401: .* equals ' "$S/a1401")" = 6 ] && ok=0
	row "$(verdict $ok)" A14-01 "each of the six application codes through the adapter: status, Content-Type, Cache-Control no-store, Content-Language en and the body equal M's json, members in the order type, title, status, code; TestApplicationCodes passes (rc $rc)" "$s"

	s=$(date +%s)
	echo "    plant: lines '$CC' before: $(grep -cF "$CC" "$c/ecd/problem/echoadapter/echoadapter.go")"
	grep -vF "$CC" "$c/ecd/problem/echoadapter/echoadapter.go" >"$S/ea.go" && cp "$S/ea.go" "$c/ecd/problem/echoadapter/echoadapter.go"
	echo "    plant: lines after: $(grep -cF "$CC" "$c/ecd/problem/echoadapter/echoadapter.go")"
	ECD_DOCS_DIR=$MDOC gt "$c" $ADPT '^TestRowsA1401ApplicationCodes$' "$S/a1401p"
	prc=$?
	failed "$S/a1401p" | head -n 2
	ok=0
	[ $prc != 0 ] && grep -q 'a1401: binding_failed: differs .*Cache-Control ""' "$S/a1401p" && ok=1
	row "$(plant $ok)" A14-01p "the adapter without its Cache-Control line: A14-01 fails naming Cache-Control (rc $prc)" "$s"
	P01=$c
else
	row CNM A14-01 "M is absent ($MDOC): the six responses are not compared with M's files" "$s"
	row CNM A14-01p "M is absent ($MDOC): the plant's row cannot be measured" "$s"
	P01=
fi

s=$(date +%s)
gt "$B" $ADPT '^TestMXProblemUnchanged$' "$S/a1402"
rc=$?
[ $rc = 0 ] || failed "$S/a1402"
row "$(verdict $rc)" A14-02 "*echo.ProblemError (with Detail and Instance, and zero) and an echo.ProblemErrorer, GET and HEAD: status, headers and body bytes equal those of echo.ProblemDetailsHTTPErrorHandler(false) (rc $rc)" "$s"
s=$(date +%s)
c=$S/c1402
copy "$c"
edit "$c/ecd/problem/echoadapter/echoadapter.go" 's/echo\.ProblemDetailsHTTPErrorHandler(false)/plantedMX()/'
cp "$T/plant_mx.go" "$c/ecd/problem/echoadapter/zz_plant_mx.go"
echo "    plant: plantedMX() calls: $(grep -c 'plantedMX()' "$c/ecd/problem/echoadapter/echoadapter.go")"
gt "$c" $ADPT '^TestMXProblemUnchanged$' "$S/a1402p"
prc=$?
failed "$S/a1402p" | head -n 3
ok=0
[ $prc != 0 ] && grep -q -e '--- FAIL: TestMXProblemUnchanged' "$S/a1402p" && ok=1
row "$(plant $ok)" A14-02p "the mx-echo branch adds a code member: TestMXProblemUnchanged fails (rc $prc)" "$s"

s=$(date +%s)
gt "$B" $ADPT '^TestHeadAndKeptHeaders$' "$S/a1403"
rc=$?
[ $rc = 0 ] || failed "$S/a1403"
f=$(grep -o 'mx-echo shape: GET body length [0-9]*, HEAD Content-Length header "[^"]*"' "$S/a1403")
echo "    FINDING (mx-echo's own handler, not patched here): $f"
row "$(verdict $rc)" A14-03 "HEAD of an ECD problem: no body, Content-Length of the GET body; WWW-Authenticate, Allow and Retry-After survive for both shapes, none added; HEAD of an mx-echo problem has no body (rc $rc)" "$s"
s=$(date +%s)
c=$S/c1403
copy "$c"
edit "$c/ecd/problem/echoadapter/echoadapter.go" 's/^\([[:space:]]*\)h := c\.Response()\.Header()$/\1h := c.Response().Header(); for k := range h { delete(h, k) }/'
echo "    plant: writeProblem clears the headers: $(grep -c 'for k := range h { delete(h, k) }' "$c/ecd/problem/echoadapter/echoadapter.go") line"
gt "$c" $ADPT '^TestHeadAndKeptHeaders$' "$S/a1403p"
prc=$?
failed "$S/a1403p" | head -n 3
ok=0
[ $prc != 0 ] && grep -q -e '--- FAIL: TestHeadAndKeptHeaders' "$S/a1403p" && ok=1
row "$(plant $ok)" A14-03p "writeProblem clears every header before writing: TestHeadAndKeptHeaders fails (rc $prc)" "$s"

s=$(date +%s)
gt "$B" $ADPT '^TestFallback$' "$S/a1404"
rc=$?
[ $rc = 0 ] || failed "$S/a1404"
row "$(verdict $rc)" A14-04 "echo.ErrUnauthorized and errors.New(\"x\") reach the fallback as the same value and the adapter writes nothing (rc $rc)" "$s"

s=$(date +%s)
gt "$B" $ADPT '^TestConfigErrors$' "$S/a1405"
rc=$?
[ $rc = 0 ] || failed "$S/a1405"
row "$(verdict $rc)" A14-05 "ToErrorHandler(nil) and Language(99) return a nil handler and *problem.ConfigError naming fallback and Render.Language (rc $rc)" "$s"

# output FILE: the lines of the first // Output: block after the line holding FUNC, without their comment marks
output() {
	awk -v fn="$2" -v max="$3" '
		index($0, fn) { inf = 1 }
		inf && /\/\/ Output:/ { on = 1; next }
		on && k < max && /^[[:space:]]*\/\// { sub(/^[[:space:]]*\/\/ ?/, ""); print; k++; next }
		on { exit }
	' "$1"
}
s=$(date +%s)
if mpresent; then
	output "$MDOC/pages/guides/execution.md" 'func ExampleMiddlewareConfig_ToMiddleware_problemAdapter' 7 >"$S/m.out"
	output "$B/ecd/problem/echoadapter/example_test.go" 'func Example_problemAdapter' 100 >"$S/e.out"
	gt "$B" $ADPT '^Example_problemAdapter$' "$S/a1406"
	rc=$?
	[ $rc = 0 ] || failed "$S/a1406"
	echo "    the guide's first render ($(grep -c . "$S/m.out") lines): $(head -n 1 "$S/m.out")"
	same=1
	[ "$(grep -c . "$S/m.out")" = 7 ] && cmp -s "$S/m.out" "$S/e.out" && same=0
	[ $same = 0 ] || { echo "    the Example's Output differs from the guide's:"; diff "$S/m.out" "$S/e.out" | sed -n '1,10s/^/      /p'; }
	ok=1
	[ $rc = 0 ] && [ $same = 0 ] && ok=0
	row "$(verdict $ok)" A14-06 "Example_problemAdapter passes (rc $rc) and its Output is the execution guide's first render of ExampleMiddlewareConfig_ToMiddleware_problemAdapter, line for line" "$s"
	s=$(date +%s)
	if [ -n "$P01" ]; then
		gt "$P01" $ADPT '^Example_problemAdapter$' "$S/a1406p"
		prc=$?
		grep -A2 -e '--- FAIL: Example_problemAdapter' "$S/a1406p" | sed -n '1,3s/^/    /p'
		ok=0
		[ $prc != 0 ] && grep -q -e '--- FAIL: Example_problemAdapter' "$S/a1406p" && ok=1
		row "$(plant $ok)" A14-06p "A14-01p's copy, without Cache-Control: Example_problemAdapter fails (rc $prc)" "$s"
	else
		row CNM A14-06p "A14-01p's copy was not made" "$s"
	fi
else
	row CNM A14-06 "M is absent ($MDOC): the guide's output is not read" "$s"
	row CNM A14-06p "M is absent ($MDOC): the plant's row cannot be measured" "$s"
fi

# ---- the head: the gate, the jobs, rung 2, ./ecd/... -----------------------------------------------------------------
if [ "${RUNG4_HEAD:-1}" = 0 ]; then
	echo "rows $n bad $bad cnm $cnm (RUNG4_HEAD=0: the head rows R4-90 to R4-93 were not run; not a result of the group)"
	[ $bad = 0 ]
	exit
fi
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
# workflow DIR YML WF TAG: every step's job of WF in order (substitute, mx.yml read by rows/mxyml.sh); one line per job;
# sets wfbad, and wfcnm (the lint jobs not run: no golangci-lint on PATH); 0 when every job run exited 0
workflow() {
	wfbad= wfcnm=
	mxyml_steps "$2" "$3" >"$S/steps" || return 2
	for j in $(cat "$S/steps"); do
		if mxyml_lint "$2" "$j" && ! command -v golangci-lint >/dev/null 2>&1; then
			echo "    job $j CNM (no golangci-lint on PATH)"
			wfcnm="$wfcnm $j"
			continue
		fi
		t=$(date +%s)
		runjob "$1" "$2" "$j" "$S/$4.$j.log"
		jrc=$?
		echo "    job $j rc $jrc ($(($(date +%s) - t))s)"
		[ $jrc = 0 ] || wfbad="$wfbad $j"
	done
	[ -z "$wfbad" ]
}

s=$(date +%s)
shell=${MX_ECHO_SHELL:-/Users/jonny/dev/ecd/mercury/apps/mx-echo-shell}
sh "$R/lockstep.sh" --shell "$shell" "$WT" >"$S/r90" 2>&1
rc=$?
show "$S/r90"
ok=1
[ $rc = 0 ] && grep -q '^lockstep: ok ' "$S/r90" && ok=0
row "$(verdict $ok)" R4-90 "rows/lockstep.sh at the head exits 0 (rc $rc)" "$s"

s=$(date +%s)
workflow "$WT" "$WT/mx.yml" check r91c
a=$?
cb=$wfbad
cc=$wfcnm
workflow "$WT" "$WT/mx.yml" modules r91m
b=$?
# the two jobs of no workflow: the gate and the ecd/ layout rows
xbad=
for j in lockstep ecd-layout; do
	t=$(date +%s)
	runjob "$WT" "$WT/mx.yml" "$j" "$S/r91x.$j.log"
	jrc=$?
	echo "    job $j rc $jrc ($(($(date +%s) - t))s): $(tail -n 1 "$S/r91x.$j.log")"
	[ $jrc = 0 ] || { xbad="$xbad $j"; show "$S/r91x.$j.log" 10; }
done
for j in $cb $wfbad; do echo "    $j:"; show "$S/r91c.$j.log" 10 2>/dev/null; show "$S/r91m.$j.log" 10 2>/dev/null; done
ok=$((a + b))
[ -z "$xbad" ] || ok=1
row "$(verdict $ok)" R4-91 "every job of workflows check and modules, and the jobs lockstep and ecd-layout, exits 0 at the head (substitute; failed:$cb$wfbad$xbad)" "$s"
[ -z "$cc$wfcnm" ] || row CNM R4-91l "the lint jobs of the head ($cc$wfcnm): no golangci-lint on PATH; the other jobs counted in R4-91" "$s"
s=$(date +%s)
if ! command -v mx >/dev/null 2>&1; then
	row CNM R4-91w "mx workflow check: no mx on PATH; the substitute above is not the engine's verdict" "$s"
else
	(cd "$WT" && mx workflow check) >"$S/engine.log" 2>&1
	mrc=$?
	if [ $mrc = 3 ]; then
		echo "    mx workflow check: rc 3: $(head -n 1 "$S/engine.log")"
		row CNM R4-91w "mx workflow check exits 3 on $(uname -s) (the engine runs on Linux only); the substitute is not its verdict" "$s"
	else
		show "$S/engine.log" 10
		row "$(verdict $mrc)" R4-91w "mx workflow check through the engine (rc $mrc)" "$s"
	fi
fi

s=$(date +%s)
sh "$R/rung2.rows.sh" >"$S/r92" 2>&1
rc=$?
# every row of rung 2's group, and of rung 1's inside its R2-93 (indented there), and the lines of its failing jobs
grep -E '^ *ROW |^    (job |rung1:|candidate:)' "$S/r92" | sed 's/^/    /'
last=$(tail -n 1 "$S/r92")
echo "    $(grep -c '^ROW ' "$S/r92") rows; $last"
ok=1
[ $rc = 0 ] && printf '%s\n' "$last" | grep -Eq '^rows [0-9]+ bad 0 cnm [0-9]+$' && ok=0
if grep -q "^STOP: " "$S/r92"; then
	row CNM R4-92 "rows/rung2.rows.sh stopped before its rows: $(grep -m 1 "^STOP: " "$S/r92")" "$s"
else
	row "$(verdict $ok)" R4-92 "rows/rung2.rows.sh (rung 1's group included) at the head: $last (rc $rc)" "$s"
fi

s=$(date +%s)
(cd "$WT" && go vet ./ecd/...) >"$S/r93v" 2>&1
vrc=$?
(cd "$WT" && go test -count=1 -race ./ecd/...) >"$S/r93t" 2>&1
trc=$?
show "$S/r93v" 10
show "$S/r93t" 20
(cd "$WT" && go list -f '{{join .Imports "\n"}}' $ADPT) >"$S/r93i" 2>&1
irc=$?
odd=$(grep '\.' "$S/r93i" | grep -v -x -e 'github.com/fiberfx/mx-echo/v7' -e 'github.com/fiberfx/mx-echo/v7/ecd/problem' | tr '\n' ' ')
(cd "$WT" && go mod tidy -diff) >"$S/r93d" 2>&1
drc=$?
[ $drc = 0 ] || show "$S/r93d" 10
nested=$(cd "$WT" && find ecd -name go.mod -type f | tr '\n' ' ')
echo "    vet rc $vrc; test -race rc $trc; echoadapter imports outside the standard library, the root and ecd/problem: ${odd:-none} (rc $irc); tidy -diff rc $drc"
echo "    go.mod files under ecd/: ${nested:-none}"
ok=1
[ $vrc = 0 ] && [ $trc = 0 ] && [ $irc = 0 ] && [ -z "$odd" ] && [ $drc = 0 ] && [ -z "$nested" ] && ok=0
row "$(verdict $ok)" R4-93 "go vet and go test -race of ./ecd/... pass; echoadapter imports only the standard library, the root and ecd/problem; tidy -diff is empty; ecd/ holds no go.mod" "$s"

# R4-93g: since the rung's base the root module's go.mod, go.sum and root .go files are unchanged (git history needed)
s=$(date +%s)
if git -C "$WT" cat-file -e "$BASE^{commit}" 2>/dev/null; then
	rootchg=$(git -C "$WT" diff --name-only "$BASE" HEAD -- go.mod go.sum ':(glob)*.go' | tr '\n' ' ')
	echo "    root go.mod, go.sum and root .go files changed since $BASE: ${rootchg:-none}"
	ok=1
	[ -z "$rootchg" ] && ok=0
	row "$(verdict $ok)" R4-93g "the root go.mod, go.sum and every root .go file are unchanged since the rung's base" "$s"
else
	row CNM R4-93g "the rung's base $BASE is not in this repository's history (a container tree is committed without history)" "$s"
fi

echo "rows $n bad $bad cnm $cnm"
[ $bad = 0 ]
