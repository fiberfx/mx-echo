#!/bin/sh
# rung1.rows.sh: the rows group R1- of KAN rung mx-echo.rung.1 (stories mx-echo.1 and mx-echo.2), run on m5's darwin lane:
#   scripts/mxrc/mxrc run darwin --name mx-echo-rung-1 --deadline 20m -- sh <tree>/rows/rung1.rows.sh
# It reads the tree it lives in and never writes there: every violating case and every plant runs on a copy in a
# scratch folder (mktemp -d), made from `git archive HEAD` of the tree.
#
# Rows (R1-01..R1-04 are mx-echo.1's, R1-05..R1-08 mx-echo.2's), each "ROW PASS|FAIL|CNM <id> <name> (<s>s)"; a plant
# is "ROW KILLED <id>p ..." when its planted fault turns its row red and "ROW SURVIVED <id>p ..." (bad) otherwise:
#   R1-01  good       rows/lockstep.sh at the tree exits 0, one line per source, the shell line `not checked` or the pin
#   R1-02  violating  a copy whose ownerstore/go.mod requires the root at v7.1.0: exit 1 naming the file and both
#                     values, and no file of the copy changes            plant R1-01p: the gate skips nested go.mod files
#   R1-03  violating  a fixture shell whose pin, or whose content label, differs from Version: exit 1 naming the shell
#                     file; pin and label equal: exit 0                  plant R1-03p: the gate compares mx-echo files only
#   R1-04  good       `mx job lockstep` exits as the gate does; where mx's engine refuses macOS (exit 3) the row is CNM,
#                     and the job's argv read from mx.yml runs as a named substitute that is not counted as a pass
#   R1-05  good       a candidate copy with ownerstore/go.mod at .../ownerstore/v7 requiring the root at v7.1.0: the file
#                     proxy of rows/trial-proxy.sh serves both, and a consumer importing reqid and ownerstore downloads
#                     and builds offline                                plant R1-05p: the tree lacks ownerstore's zip
#   R1-06  violating  the same copy with the module path .../v7/ownerstore: Go refuses v7.1.0 (Go's own message)
#   R1-07  good       after the tags only: CNM in this rung (h1 parity with Go's own zipper needs the tags)
#   R1-08  violating  the changelog row passes on an entry with a line per changed module, and fails naming the module
#                     when it omits ownerstore or ratemem                 plant R1-08p: the row checks only the heading
# The last line is "rows N bad B cnm C" (N lines, B = FAIL + SURVIVED, C = CNM); exit 1 when B > 0.
# Env MX_ECHO_SHELL: the shell app for R1-01 (default /Users/jonny/dev/ecd/mercury/apps/mx-echo-shell; read only).
set -u
WT=$(cd "$(dirname "$0")/.." && pwd)
R=$WT/rows
S=$(mktemp -d) || exit 2
trap 'chmod -R u+w "$S" 2>/dev/null; rm -rf "$S"' EXIT HUP INT TERM
N=7.1.0
n=0 bad=0 cnm=0
echo "rung1: tree $WT at $(git -C "$WT" rev-parse HEAD); $(uname -sm); $(date -u +%Y-%m-%dT%H:%M:%SZ)"

# row VERDICT ID NAME START: one line, counted
row() {
	n=$((n + 1))
	case $1 in FAIL | SURVIVED) bad=$((bad + 1)) ;; CNM) cnm=$((cnm + 1)) ;; esac
	echo "ROW $1 $2 $3 ($(($(date +%s) - $4))s)"
}
# verdict OK: PASS when OK is 0, else FAIL; plant RC: KILLED when the row went red (RC non-zero), else SURVIVED
verdict() { if [ "$1" = 0 ]; then echo PASS; else echo FAIL; fi; }
plant() { if [ "$1" = 0 ]; then echo SURVIVED; else echo KILLED; fi; }
# show FILE: the log of a case, indented
show() { sed -n '1,30s/^/    /p' "$1"; }
# has FILE TEXT...: every TEXT is in FILE
has() { f=$1; shift; for t in "$@"; do grep -qF -- "$t" "$f" || { echo "    missing: $t"; return 1; }; done; }
gitc() { git -c user.name=rung1 -c user.email=rung1@example.invalid -c commit.gpgsign=false "$@"; }
# copy DIR: the tree's HEAD unpacked in DIR
copy() { mkdir -p "$1" && git -C "$WT" archive HEAD | tar -x -C "$1"; }
sums() { (cd "$1" && find . -type f ! -path './.git/*' -exec shasum -a 256 {} + | LC_ALL=C sort); }

# ---- mx-echo.1: the lockstep gate -------------------------------------------------------------------------------------
sed '/# plant:R1-01p/d' "$R/lockstep.sh" >"$S/lockstep.R1-01p.sh"
sed '/# plant:R1-03p/d' "$R/lockstep.sh" >"$S/lockstep.R1-03p.sh"

s=$(date +%s)
shell=${MX_ECHO_SHELL:-/Users/jonny/dev/ecd/mercury/apps/mx-echo-shell}
sh "$R/lockstep.sh" --shell "$shell" "$WT" >"$S/r01" 2>&1; rc=$?
show "$S/r01"
ok=1
[ $rc = 0 ] && has "$S/r01" "version.go: " "lockstep: ok " && grep -Eq '^(shell: not checked|shell pin )' "$S/r01" && ok=0
row "$(verdict $ok)" R1-01 "lockstep at the tree exits 0, one line per source (rc $rc)" "$s"

# r02 GATE: the R1-02 case with GATE; 0 when the gate behaves as R1-02 requires
r02() {
	c=$S/r02.copy; rm -rf "$c"; copy "$c"
	printf 'module code.jonnify.com/mx-echo/ownerstore/v7\n\ngo 1.27.4\n\nrequire code.jonnify.com/mx-echo/v7 v7.1.0\n\nreplace code.jonnify.com/mx-echo/v7 => ../\n' >"$c/ownerstore/go.mod"
	sums "$c" >"$S/r02.before"
	sh "$1" "$c" >"$S/r02" 2>&1; rc=$?
	show "$S/r02"
	sums "$c" | cmp -s - "$S/r02.before" || { echo "    the copy changed"; return 1; }
	[ $rc = 1 ] && has "$S/r02" "ownerstore/go.mod" "v7.1.0" "7.0.2" "MISMATCH"
}
s=$(date +%s); r02 "$R/lockstep.sh"; row "$(verdict $?)" R1-02 "a nested go.mod at v7.1.0 beside 7.0.2 exits 1 naming it, the copy unchanged" "$s"
s=$(date +%s); r02 "$S/lockstep.R1-01p.sh"; row "$(plant $?)" R1-01p "a gate that skips nested go.mod files turns R1-02 red" "$s"

# r03 GATE: the R1-03 cases with GATE (pin differs; label differs; both agree)
r03() {
	f=$S/r03.shell; rm -rf "$f"; mkdir -p "$f/tools" "$f/public/content/mx-echo/v7"
	page=$f/public/content/mx-echo/v7/a.md
	printf 'v7.0.3\n' >"$f/tools/mx-echo.pin"; printf '<!-- mx-echo-label: v7.0.2 -->\n# a\n' >"$page"
	sh "$1" --shell "$f" "$WT" >"$S/r03a" 2>&1; ra=$?
	printf 'v7.0.2\n' >"$f/tools/mx-echo.pin"; printf '<!-- mx-echo-label: v7.0.3 -->\n# a\n' >"$page"
	sh "$1" --shell "$f" "$WT" >"$S/r03b" 2>&1; rb=$?
	printf '<!-- mx-echo-label: v7.0.2 -->\n# a\n' >"$page"
	sh "$1" --shell "$f" "$WT" >"$S/r03c" 2>&1; rc=$?
	echo "    pin v7.0.3 (rc $ra):"; grep -F MISMATCH "$S/r03a" | sed 's/^/    /'
	echo "    label v7.0.3 (rc $rb):"; grep -F MISMATCH "$S/r03b" | sed 's/^/    /'
	echo "    both v7.0.2 (rc $rc): $(tail -n 1 "$S/r03c")"
	[ $ra = 1 ] && has "$S/r03a" "MISMATCH $f/tools/mx-echo.pin: v7.0.3" &&
		[ $rb = 1 ] && has "$S/r03b" "MISMATCH $page: v7.0.3" && [ $rc = 0 ]
}
s=$(date +%s); r03 "$R/lockstep.sh"; row "$(verdict $?)" R1-03 "a shell pin or content label other than Version exits 1 naming the shell file" "$s"
s=$(date +%s); r03 "$S/lockstep.R1-03p.sh"; row "$(plant $?)" R1-03p "a gate that compares only mx-echo files turns R1-03 red" "$s"

# R1-04: mx job lockstep, once; the job's argv from mx.yml as a named substitute where the engine refuses this OS
s=$(date +%s)
argv=$(awk '/^  lockstep:/ { j = 1; next } j && /^  [a-z]/ { exit } j && /argv:/ { sub(/.*argv: *\[/, ""); sub(/\].*/, ""); gsub(/, */, " "); print; exit }' "$WT/mx.yml")
(cd "$WT" && sh rows/lockstep.sh --shell ../mercury/apps/mx-echo-shell) >/dev/null 2>&1; gate=$?
if ! command -v mx >/dev/null 2>&1; then
	row CNM R1-04 "mx job lockstep: no mx on PATH" "$s"
else
	(cd "$WT" && mx job lockstep) >"$S/r04" 2>&1; mrc=$?
	show "$S/r04"
	if [ $mrc = 3 ]; then
		echo "    substitute, the job's argv from mx.yml: $argv"
		# shellcheck disable=SC2086
		(cd "$WT" && $argv) >"$S/r04s" 2>&1; src=$?
		show "$S/r04s"
		echo "    substitute rc $src, gate rc $gate (not counted as a pass)"
		row CNM R1-04 "mx job lockstep exits 3 on $(uname -s) (the engine runs on Linux only); substitute argv rc $src = gate rc $gate" "$s"
	elif [ $mrc = $gate ]; then
		row PASS R1-04 "mx job lockstep exits as the gate does (rc $mrc)" "$s"
	else
		row FAIL R1-04 "mx job lockstep rc $mrc, the gate rc $gate" "$s"
	fi
fi

# ---- mx-echo.2: the file-proxy trial and the release rows -------------------------------------------------------------
# candidate DIR MODPATH CHANGELOG-MODULES...: a scratch repo of the tree (tag v7.0.2), then the release candidate commit:
# version.go's Version and both nested modules' requirements read N together (the lockstep gate agrees), the
# tree's own ownerstore/go.mod declares MODPATH (go.sum is the tree's own), and CHANGELOG.md opens the N entry with a line
# for each CHANGELOG-MODULE. Since rung 2 ownerstore has its own go.mod and go.sum, and the root's go.sum holds no sqlite.
candidate() {
	d=$1 mp=$2; shift 2
	copy "$d" && (cd "$d" && git init -q && gitc add -A && gitc commit -qm base && git tag v7.0.2) || return 1
	[ -f "$d/ownerstore/go.mod" ] && [ -f "$d/ownerstore/go.sum" ] || { echo "    the tree has no ownerstore/go.mod and go.sum"; return 1; }
	sed "s|^module .*|module $mp|" "$d/ownerstore/go.mod" >"$S/gm" && mv "$S/gm" "$d/ownerstore/go.mod" || return 1
	grep -Fxq "module $mp" "$d/ownerstore/go.mod" || return 1
	for gm in ownerstore/go.mod middleware/ratemem/go.mod; do
		sed -e "s|^\([[:space:]]*\)$root v[^[:space:]]*|\1$root v$N|" \
			-e "s|^require $root v[^[:space:]]*|require $root v$N|" "$d/$gm" >"$S/gm" && mv "$S/gm" "$d/$gm" || return 1
	done
	sed "s|^\([[:space:]]*Version[[:space:]]*=[[:space:]]*\)\"[^\"]*\"|\1\"$N\"|" "$d/version.go" >"$S/vg" && mv "$S/vg" "$d/version.go" || return 1
	sh "$R/lockstep.sh" "$d" >"$S/lock" 2>&1 &&
		grep -Fxq "ownerstore/go.mod: v$N" "$S/lock" && grep -Fxq "middleware/ratemem/go.mod: v$N" "$S/lock" &&
		grep -Fxq "lockstep: ok $N" "$S/lock" || { show "$S/lock"; return 1; }
	sed -n '$s/^/    candidate: /p' "$S/lock"
	{
		echo "# Changelog"; echo; echo "## MX Echo v$N — 2026-12-03"; echo
		for m in "$@"; do echo "- \`$m\`: Changed: the rung 1 fixture."; done
		sed 1d "$d/CHANGELOG.md"
	} >"$S/cl" && mv "$S/cl" "$d/CHANGELOG.md"
	(cd "$d" && gitc add -A && gitc commit -qm "candidate $N")
}
root=code.jonnify.com/mx-echo/v7
own=code.jonnify.com/mx-echo/ownerstore/v7
mem=code.jonnify.com/mx-echo/middleware/ratemem/v7

s=$(date +%s)
ok=1
if candidate "$S/c5" "$own" "$root" "$own" "$mem"; then
	sha5=$(git -C "$S/c5" rev-parse HEAD)
	(cd "$S/c5" && sh "$R/trial-proxy.sh" "$sha5" "$N" "$S/out5") >"$S/r05t" 2>&1; trc=$?
	show "$S/r05t"
	(cd "$S/c5" && ROWS="trial-fetch path-scheme" sh "$R/release.rows.sh" "$S/out5" "$sha5" "$N" v7.0.2) >"$S/r05" 2>&1; rrc=$?
	show "$S/r05"
	inroot=$(unzip -Z1 "$S/out5/$root/@v/v$N.zip" | grep -c "^$root@v$N/ownerstore/")
	echo "    root zip entries under ownerstore/: $inroot"
	[ $trc = 0 ] && [ $rrc = 0 ] && [ "$inroot" = 0 ] && has "$S/r05" "ROW PASS trial-fetch" "ROW PASS path-scheme" && ok=0
fi
row "$(verdict $ok)" R1-05 "the file proxy serves the root and ownerstore/v7 at v$N; a consumer of reqid and ownerstore builds offline" "$s"

s=$(date +%s)
cp -R "$S/out5" "$S/out5p" && rm -f "$S/out5p/$own/@v/v$N.zip"
(cd "$S/c5" && ROWS=trial-fetch sh "$R/release.rows.sh" "$S/out5p" "$sha5" "$N" v7.0.2) >"$S/r05p" 2>&1; prc=$?
show "$S/r05p"
grep -q "ROW PASS trial-fetch" "$S/r05p"; row "$(plant $?)" R1-05p "a tree without ownerstore's zip turns trial-fetch red (rc $prc)" "$s"

s=$(date +%s)
ok=1
if candidate "$S/c6" "$root/ownerstore" "$root" "$root/ownerstore" "$mem"; then
	sha6=$(git -C "$S/c6" rev-parse HEAD)
	(cd "$S/c6" && sh "$R/trial-proxy.sh" "$sha6" "$N" "$S/out6") >"$S/r06t" 2>&1; trc=$?
	(cd "$S/c6" && ROWS=path-scheme sh "$R/release.rows.sh" "$S/out6" "$sha6" "$N" v7.0.2) >"$S/r06" 2>&1; rrc=$?
	show "$S/r06"
	[ $trc = 0 ] && [ $rrc = 1 ] && has "$S/r06" "ROW FAIL path-scheme" "$root/ownerstore@v$N: invalid version: should be v0 or v1, not v7" && ok=0
fi
row "$(verdict $ok)" R1-06 "served as $root/ownerstore@v$N, Go refuses the version" "$s"

s=$(date +%s)
(cd "$S/c5" && ROWS=tag-h1 sh "$R/release.rows.sh" "$S/out5" "$sha5" "$N" v7.0.2) >"$S/r07" 2>&1
show "$S/r07"
if grep -q "^ROW CNM tag-h1" "$S/r07"; then v7=CNM; else v7=FAIL; fi
row $v7 R1-07 "tag-h1: no tag v$N; the Sum from GOPROXY=direct is compared after the Operator's go" "$s"

# r08 SCRIPT: the changelog row passes on c5 and names only the omitted module in each bad entry.
r08() {
	(cd "$S/c5" && ROWS=changelog sh "$1" "$S/out5" "$sha5" "$N" v7.0.2) >"$S/r08a" 2>&1; ra=$?
	(cd "$S/c8" && ROWS=changelog sh "$1" "$S/out5" "$sha8" "$N" v7.0.2) >"$S/r08b" 2>&1; rb=$?
	(cd "$S/c8mem" && ROWS=changelog sh "$1" "$S/out5" "$sha8mem" "$N" v7.0.2) >"$S/r08c" 2>&1; rc=$?
	echo "    entry with all three lines (rc $ra):"; show "$S/r08a"
	echo "    entry without ownerstore (rc $rb):"; show "$S/r08b"
	echo "    entry without ratemem (rc $rc):"; show "$S/r08c"
	[ $ra = 0 ] && has "$S/r08a" "ROW PASS changelog" "$own" "$mem" &&
		[ $rb = 1 ] && has "$S/r08b" "ROW FAIL changelog" "$own" && ! grep -Fq "$mem" "$S/r08b" &&
		[ $rc = 1 ] && has "$S/r08c" "ROW FAIL changelog" "$mem" && ! grep -Fq "$own" "$S/r08c"
}
s=$(date +%s)
candidate "$S/c8" "$own" "$root" "$mem" && sha8=$(git -C "$S/c8" rev-parse HEAD) || exit 1
candidate "$S/c8mem" "$own" "$root" "$own" && sha8mem=$(git -C "$S/c8mem" rev-parse HEAD) || exit 1
r08 "$R/release.rows.sh"; row "$(verdict $?)" R1-08 "a 7.1.0 entry that omits a changed module fails the changelog row naming it" "$s"
s=$(date +%s)
sed '/# plant:R1-08p/d' "$R/release.rows.sh" >"$S/release.R1-08p.sh"
r08 "$S/release.R1-08p.sh"; row "$(plant $?)" R1-08p "a changelog row that checks only the heading turns R1-08 red" "$s"

echo "rows $n bad $bad cnm $cnm"
[ $bad = 0 ]
