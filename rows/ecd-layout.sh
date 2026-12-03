#!/bin/sh
# ecd-layout.sh: the rows A12-01 to A12-05 of story mx-echo.12, the layout of ecd/: one table of import paths
# (ecd/paths.tsv), root packages at github.com/fiberfx/mx-echo/v7/ecd/<pkg>, adapters as nested modules at
# github.com/fiberfx/mx-echo/ecd/<folder>/v7, and the MIT header. Run it from anywhere:
#   sh rows/ecd-layout.sh                          the tree as committed (git archive HEAD of the tree this file lives in)
#   ECD_LAYOUT_SRC=worktree sh rows/ecd-layout.sh  the working tree, uncommitted and untracked files included
#   MX_ECHO_TREE=/w sh /w/rows/ecd-layout.sh       a row container: the folder as unpacked (source dir when it has no git)
# It never writes in the tree: the tree is copied once into a scratch folder (mktemp -d), and every violating case and
# every plant runs on a copy of that copy. It needs go and tar (git for the sources head and worktree); Go runs offline: GOPROXY
# from the caller, else off (the host's module cache).
#
# Env: ECD_LAYOUT_SRC (head, the default, or worktree); ECD_DOCS_DIR, M, the docs the table is compared with (default
# /Users/jonny/dev/ecd/mercury/apps/mx-echo-shell/public/media/ecd; read only). Where M is absent, the row, or the part that
# compares with M, is CNM, never PASS.
#
# Rows, each "ROW PASS|FAIL|KILLED|SURVIVED|CNM <id> <name> (<s>s)"; a plant is KILLED when its fault turns its row red,
# SURVIVED (bad) otherwise:
#   A12-01  good       ecd/paths.tsv: the header and 32 rows, paths unique, module and folder agree with path (root rows at
#                      .../v7/ecd/<pkg>, nested rows at .../ecd/<folder>/v7), the set of m_path equals M's distinct
#                      echo.jonnify.com/ecd/ imports; and table and tree agree: every Go package folder under ecd/ has a
#                      row, and the module go list reports for a row's folder is the row's module
#                                                          plant A12-01p: a copy without the redisstore row
#   A12-02  good       a scratch nested module at ecd/audit/auditpg/, made from its table row, builds with the relative
#                      replace; rows/lockstep.sh lists it; module-jobs fails naming it until its five jobs exist, then passes
#                                                          plant A12-02p: the replace changed to ../..
#   A12-03  violating  rootimports (no root package imports a nested module; the root package echo imports nothing of ecd/;
#                      the root's go mod graph names no pgx, valkey-go, OTel, prometheus or MCP SDK) passes on the tree and
#                      fails on a copy where a root package ecd/audit imports the scratch auditpg module; no go.mod changes
#   A12-04  good       every Go file under ecd/ starts with // SPDX-License-Identifier: MIT then // SPDX-FileCopyrightText:
#                      © 2026 Jonnify, none holds the LabStack licence reference, and ecd/LICENSE is the MIT notice of Jonnify
#                                                          plant A12-04p: one file with the LabStack header
#                                                          plant A12-04q: one file without its copyright line
#   A12-05  violating  a scratch consumer of echo.jonnify.com/ecd/quota fails to build and names that path; a consumer of the
#                      tree's root ECD package builds and its go mod graph names none of the five families
#                                                          plant A12-05p: a copy whose root test imports a scratch nested
#                                                          module that requires pgx: the graph check names pgx
# The last line is "rows N bad B cnm C" (N row lines, B = FAIL + SURVIVED, C = CNM); exit 1 when B > 0.
set -u
WT=$(cd "$(dirname "$0")/.." && pwd)
# the tree: MX_ECHO_TREE (a row container passes /w), else the folder above rows/; its source: git when the tree is a
# git checkout (head), else the folder itself (dir: a row container unpacks the tree with no .git)
[ -z "${MX_ECHO_TREE:-}" ] || WT=$(cd "$MX_ECHO_TREE" && pwd) || exit 2
dflt=dir
command -v git >/dev/null 2>&1 && git -C "$WT" rev-parse --verify -q HEAD >/dev/null 2>&1 && dflt=head
SRC=${ECD_LAYOUT_SRC:-$dflt}
MDOC=${ECD_DOCS_DIR:-/Users/jonny/dev/ecd/mercury/apps/mx-echo-shell/public/media/ecd}
S=$(mktemp -d) || exit 2
trap 'chmod -R u+w "$S" 2>/dev/null; rm -rf "$S"' EXIT
trap 'exit 1' HUP INT TERM
# Go runs offline: GOPROXY from the caller (rows/rung4.rows.sh passes its file:// proxy), else off (the host's module cache)
export GOWORK=off GOPROXY=${GOPROXY:-off} GOSUMDB=off GOTOOLCHAIN=local GOFLAGS= COPYFILE_DISABLE=1
for t in go tar awk sed; do command -v $t >/dev/null 2>&1 || { echo "STOP: no $t on PATH"; exit 2; }; done
case $SRC in head | worktree) command -v git >/dev/null 2>&1 || { echo "STOP: no git on PATH for ECD_LAYOUT_SRC=$SRC"; exit 2; } ;; dir) ;; *) echo "STOP: ECD_LAYOUT_SRC is head, worktree or dir, not $SRC"; exit 2 ;; esac
ROOT=github.com/fiberfx/mx-echo/v7
MP=echo.jonnify.com/ecd/
FAMILIES="github.com/jackc/pgx github.com/valkey-io/valkey-go go.opentelemetry.io/otel github.com/prometheus/client_golang github.com/modelcontextprotocol/go-sdk"
MIT='// SPDX-License-Identifier: MIT'
COPYRIGHT='// SPDX-FileCopyrightText: © 2026 Jonnify'
LABSTACK='// SPDX-License-Identifier: LicenseRef-LabStack-Proprietary'
n=0 bad=0 cnm=0
rev=$( [ "$SRC" = dir ] && echo "(no git: the folder as found)" || git -C "$WT" rev-parse HEAD)
echo "ecd-layout: tree $WT at $rev, source $SRC; $(uname -sm); $(go version); GOPROXY=$GOPROXY; $(date -u +%Y-%m-%dT%H:%M:%SZ)"

# row VERDICT ID NAME START: one line, counted
row() {
	n=$((n + 1))
	case $1 in FAIL | SURVIVED) bad=$((bad + 1)) ;; CNM) cnm=$((cnm + 1)) ;; esac
	echo "ROW $1 $2 $3 ($(($(date +%s) - $4))s)"
}
# verdict RC: PASS when RC is 0, else FAIL; plant RC: KILLED when the row went red (RC non-zero), else SURVIVED
verdict() { if [ "$1" = 0 ]; then echo PASS; else echo FAIL; fi; }
plant() { if [ "$1" = 0 ]; then echo SURVIVED; else echo KILLED; fi; }
# show FILE [N]: the first N lines of a log, indented
show() { sed -n "1,${2:-20}s/^/    /p" "$1"; }

# copy DIR: the tree in DIR, from HEAD or from the working tree (ls-files names a deleted file too: tar skips it)
copy() {
	mkdir -p "$1" || return 1
	if [ "$SRC" = worktree ]; then
		git -C "$WT" ls-files -co --exclude-standard -z | (cd "$WT" && tar -cf - --null -T - 2>/dev/null) | tar -xf - -C "$1"
	elif [ "$SRC" = dir ]; then
		(cd "$WT" && tar -cf - --exclude=./inputs --exclude=./.git .) | tar -xf - -C "$1"
	else
		git -C "$WT" archive HEAD | tar -xf - -C "$1"
	fi
	[ -f "$1/go.mod" ]
}
# dup FROM TO: a scratch copy of a scratch copy
dup() { mkdir -p "$2" && (cd "$1" && tar -cf - .) | tar -xf - -C "$2"; }
# version DIR: the Version constant of DIR/version.go
version() { sed -n 's/^[[:space:]]*Version[[:space:]]*=[[:space:]]*"\([^"]*\)".*/\1/p' "$1/version.go" | head -n 1; }
# modsums DIR: the checksums of every go.mod and go.sum below DIR
modsums() { (cd "$1" && find . -type f \( -name go.mod -o -name go.sum \) | LC_ALL=C sort | xargs cksum); }

# checktable DIR M: the problems of DIR/ecd/paths.tsv, one line each; M is the docs folder (empty: not compared, exit 3
# when that is all that is missing); exit 0 none, 1 a problem, 3 only the comparison with M could not be made
checktable() {
	t=$1/ecd/paths.tsv
	[ -f "$t" ] || { echo "table: $t does not exist"; return 1; }
	LC_ALL=C awk -F'\t' -v root="$ROOT" -v mp="$MP" '
	function bad(m) { print "table: " m; nbad++ }
	NR == 1 {
		if ($0 != "m_path\tpath\tmodule\tfolder") bad("the header is not m_path, path, module, folder (tab separated)")
		next
	}
	{
		rows++
		if (NF != 4) { bad("line " NR " has " NF " columns, not 4"); next }
		m = $1; p = $2; mod = $3; f = $4
		if (index(m, mp) != 1) { bad(m ": m_path does not start with " mp); next }
		rest = substr(m, length(mp) + 1)
		if (m < prev) bad(m ": rows are not sorted by m_path (after " prev ")")
		prev = m
		if (m in seenm) bad(m ": m_path appears twice"); seenm[m] = 1
		if (p in seenp) bad(p ": path appears twice (" m ")"); seenp[p] = 1
		last = rest; sub(/.*\//, "", last)
		plast = f; sub(/.*\//, "", plast)
		if (mod == root) {
			nroot++
			if (p != root "/ecd/" rest) bad(m ": root row path is " p ", want " root "/ecd/" rest)
			if (f != "ecd/" rest) bad(m ": root row folder is " f ", want ecd/" rest)
		} else {
			nnest++; mods[mod] = 1
			x = mod
			if (x !~ /^github\.com\/fiberfx\/mx-echo\/ecd\/.+\/v7$/) { bad(m ": nested module " mod " is not github.com/fiberfx/mx-echo/ecd/<folder>/v7"); next }
			sub(/^github\.com\/fiberfx\/mx-echo\//, "", x); sub(/\/v7$/, "", x)
			if (p == mod) want = x
			else if (index(p, mod "/") == 1) want = x substr(p, length(mod) + 1)
			else { bad(m ": nested path " p " is not its module " mod " or a package of it"); next }
			if (f != want) bad(m ": nested row folder is " f ", want " want)
			if (p != mod && substr(p, length(mod) + 2) != substr(f, length(x) + 2)) bad(m ": sub-package of " p " does not match folder " f)
		}
		if (plast != last && rest != "quota/redisstore") bad(m ": the last element of folder is " plast ", not " last " (only quota/redisstore is renamed, to valkeystore)")
		if (rest == "quota/redisstore" && plast != "valkeystore") bad(m ": the Valkey ruling names it valkeystore, the folder ends in " plast)
	}
	END {
		for (k in mods) nmods++
		if (rows != 32) bad("the table has " rows + 0 " rows, want 32")
		if (nroot != 21) bad("the table has " nroot + 0 " root rows, want 21")
		if (nnest != 11 || nmods != 10) bad("the table has " nnest + 0 " nested rows in " nmods + 0 " modules, want 11 in 10")
		exit nbad > 0
	}' "$t"
	r=$?
	# the set of m_path equals the set of imports of M's examples
	if [ -z "$2" ] || [ ! -d "$2/examples" ]; then
		echo "table: M is absent ($2/examples): the table is not compared with M's imports"
		[ $r = 0 ] && return 3
		return 1
	fi
	grep -rhE '^[[:space:]]*(import[[:space:]]+)?([A-Za-z_.][A-Za-z0-9_]*[[:space:]]+)?"echo\.jonnify\.com/ecd/[^"]*"[[:space:]]*(//.*)?$' --include='*.go' "$2/examples" |
		sed -E 's/^[^"]*"([^"]*)".*/\1/' | LC_ALL=C sort -u >"$S/m.set"
	awk -F'\t' 'NR > 1 { print $1 }' "$t" | LC_ALL=C sort -u >"$S/t.set"
	[ -s "$S/m.set" ] || { echo "table: no ECD import found in $2/examples"; return 1; }
	comm -23 "$S/m.set" "$S/t.set" | sed 's/^/table: M imports, the table has no row for: /'
	comm -13 "$S/m.set" "$S/t.set" | sed 's/^/table: a row that M does not import: /'
	[ "$(comm -3 "$S/m.set" "$S/t.set" | wc -l)" -eq 0 ] || r=1
	return $r
}
# checktree DIR: table and tree agree: every Go package folder under DIR/ecd has a row, and for a row whose folder holds Go
# files, the module go list reports for it is the row's module; exit 0 or 1, one problem per line
checktree() {
	d=$1
	rc=0
	(cd "$d" && find ecd -type d \( -name testdata -o -name '_*' -o -name '.?*' \) -prune -o -name '*.go' -type f -print) | sed 's|/[^/]*$||' | LC_ALL=C sort -u >"$S/tree.folders"
	awk -F'\t' 'NR > 1 { print $4 }' "$d/ecd/paths.tsv" | LC_ALL=C sort -u >"$S/table.folders"
	for f in $(comm -23 "$S/tree.folders" "$S/table.folders"); do echo "tree: $f holds Go files and has no row in ecd/paths.tsv"; rc=1; done
	k=0
	while IFS="	" read -r m p mod f; do
		grep -qx "$f" "$S/tree.folders" || continue
		k=$((k + 1))
		got=$(go -C "$d/$f" list -e -f '{{if .Module}}{{.Module.Path}}{{end}}' . 2>/dev/null)
		if [ "$got" != "$mod" ]; then echo "tree: $f is in module ${got:-(none)}, the row $m says $mod"; rc=1; fi
	done <"$d/ecd/paths.tsv"
	echo "tree: $(wc -l <"$S/tree.folders" | tr -d ' ') Go package folders under ecd/, $k of them checked against go list -m"
	return $rc
}

# graphfam DIR: the go mod graph of DIR names none of the five third-party families (pgx, valkey-go, OTel, prometheus, the
# MCP SDK); one line per module found; exit 0 none, 1 some, 2 the graph could not be read
graphfam() {
	(cd "$1" && go mod graph) >"$S/graph.out" 2>"$S/graph.err" || { echo "graph: go mod graph failed in $1: $(head -n 3 "$S/graph.err" | tr '\n' ' ')"; return 2; }
	awk -v fams="$FAMILIES" '
	BEGIN { nf = split(fams, fam, " ") }
	{ for (c = 1; c <= 2; c++) { m = $c; sub(/@.*/, "", m); for (i = 1; i <= nf; i++) if (m == fam[i] || index(m, fam[i] "/") == 1) { v = $c; if (!(v in seen)) { seen[v] = 1; print "graph: go mod graph names " v " (" fam[i] ")" } } } }
	' "$S/graph.out" >"$S/graph.hits"
	cat "$S/graph.hits"
	[ ! -s "$S/graph.hits" ]
}
# rootimports DIR: the root module of DIR keeps its rule; one line per violation; exit 0 none, 1 some, 2 not measured.
#  1. no root package, test and external test included, imports a path under a nested module of ecd/paths.tsv
#  2. the root package echo imports no path under ROOT/ecd/
#  3. the root's go mod graph names none of the five families
rootimports() {
	d=$1
	awk -F'\t' -v root="$ROOT" 'NR > 1 && $3 != root { print $3 }' "$d/ecd/paths.tsv" | LC_ALL=C sort -u >"$S/nested.mods"
	[ -s "$S/nested.mods" ] || { echo "rootimports: no nested module in $d/ecd/paths.tsv"; return 2; }
	(cd "$d" && go list -e -f '{{.ImportPath}} {{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}' ./...) >"$S/imports.out" 2>"$S/imports.err" || { echo "rootimports: go list failed: $(head -n 3 "$S/imports.err" | tr '\n' ' ')"; return 2; }
	[ -s "$S/imports.out" ] || { echo "rootimports: go list printed no package"; return 2; }
	awk -v root="$ROOT" -v modsfile="$S/nested.mods" '
	BEGIN { while ((getline m < modsfile) > 0) mods[++nm] = m; close(modsfile) }
	{
		imp = $1
		for (i = 2; i <= NF; i++) {
			for (k = 1; k <= nm; k++)
				if ($i == mods[k] || index($i, mods[k] "/") == 1) { key = imp SUBSEP $i; if (!(key in seen)) { seen[key] = 1; print "rootimports: root package " imp " imports " $i ", a package of the nested module " mods[k]; bad++ } }
			if (imp == root && index($i, root "/ecd/") == 1) { key = imp SUBSEP $i; if (!(key in seen)) { seen[key] = 1; print "rootimports: the root package " imp " imports " $i ", a package of ecd/"; bad++ } }
		}
		pk++
	}
	END { print "rootimports: " pk " root packages read, " bad + 0 " forbidden imports"; exit bad > 0 }' "$S/imports.out"
	r=$?
	graphfam "$d"
	g=$?
	[ $g = 2 ] && return 2
	[ $r != 0 ] || [ $g != 0 ] && return 1
	return 0
}
# nested DIR FOLDER: a scratch nested module at DIR/FOLDER, made from FOLDER's row of the table: its go.mod declares the
# row's module, requires the root at DIR's Version and replaces it with the relative path to the root; one package file
# with the MIT header imports the root's ecd/problem, so the replace matters; go.sum is the root's
nested() {
	d=$1 f=$2
	mod=$(awk -F'\t' -v f="$f" 'NR > 1 && $4 == f { print $3; exit }' "$d/ecd/paths.tsv")
	[ -n "$mod" ] && [ "$mod" != "$ROOT" ] || { echo "nested: $f is no nested module row of the table"; return 1; }
	up=$(printf '%s\n' "$f" | awk -F/ '{ for (i = 1; i <= NF; i++) printf "%s%s", (i > 1 ? "/" : ""), ".." }')
	pkg=${f##*/}
	mkdir -p "$d/$f" || return 1
	printf 'module %s\n\ngo 1.27.4\n\nrequire %s v%s\n\nreplace %s => %s\n' "$mod" "$ROOT" "$(version "$d")" "$ROOT" "$up" >"$d/$f/go.mod"
	cp "$d/go.sum" "$d/$f/go.sum"
	printf '%s\n%s\n\n// Package %s is the scratch package of an ecd-layout row.\npackage %s\n\nimport "%s/ecd/problem"\n\n// Kind makes the replace matter: the package builds only where the root is found.\nvar Kind problem.Details\n' "$MIT" "$COPYRIGHT" "$pkg" "$pkg" "$ROOT" >"$d/$f/$pkg.go"
}
# addjobs DIR FOLDER: the five jobs and workflow steps of a nested module in DIR/mx.yml, as the header of mx.yml says
addjobs() {
	awk -v f="$2" -v sfx="$(printf '%s' "$2" | tr / -)" '
	function job(name, argv) {
		print "  " name ":"; print "    argv: " argv; print "    env: {GOWORK: \"off\"}"
		print "    worker: go"; print "    requires: {load: heavy}"
	}
	{ print }
	/^jobs:$/ {
		job("lint-" sfx, "[sh, -c, \"cd " f " && exec golangci-lint run ./...\"]")
		job("vet-" sfx, "[go, -C, " f ", vet, ./...]")
		job("race-" sfx, "[go, -C, " f ", test, -race, ./...]")
		job("tidy-" sfx, "[go, -C, " f ", mod, tidy, -diff]")
		job("mod-" sfx, "[go, -C, " f ", test, ./...]")
	}
	/^  [a-z]+:$/ { wf = $1 }
	/^    steps:$/ && wf == "check:" {
		print "      - {id: lint-" sfx ", job: lint-" sfx "}"
		print "      - {id: vet-" sfx ", job: vet-" sfx ", needs: [lint-" sfx "]}"
		print "      - {id: race-" sfx ", job: race-" sfx ", needs: [vet-" sfx "]}"
		print "      - {id: tidy-" sfx ", job: tidy-" sfx "}"
	}
	/^    steps:$/ && wf == "modules:" { print "      - {id: " sfx ", job: mod-" sfx "}" }
	' "$1/mx.yml" >"$1/mx.yml.new" && mv "$1/mx.yml.new" "$1/mx.yml"
}
# modjobs DIR LOG: row module-jobs of DIR's own rows/mx-echo.rows.sh on DIR
modjobs() { MX_ECHO_TREE=$1 MX_ECHO_INPUTS=$S/none ROWS=module-jobs sh "$1/rows/mx-echo.rows.sh" >"$2" 2>&1; }

# ---- the tree --------------------------------------------------------------------------------------------------------
B=$S/base
copy "$B" || { echo "STOP: could not copy the tree $WT ($SRC) to $B"; exit 2; }
ver=$(version "$B")
echo "tree copy: $(find "$B/ecd" -name '*.go' -type f 2>/dev/null | wc -l | tr -d ' ') Go files under ecd/, Version $ver, ecd/paths.tsv $([ -f "$B/ecd/paths.tsv" ] && echo present || echo absent)"
[ -n "$ver" ] || { echo "STOP: no Version in $B/version.go"; exit 2; }

# without the table no other row has a subject: one red row and the last line (commit the table, or ECD_LAYOUT_SRC=worktree)
if [ ! -f "$B/ecd/paths.tsv" ]; then
	row FAIL A12-01 "ecd/paths.tsv is not in the tree ($SRC); the other rows are not run" "$(date +%s)"
	echo "rows $n bad $bad cnm $cnm"
	exit 1
fi

# ---- A12-01: the table -----------------------------------------------------------------------------------------------
s=$(date +%s)
checktable "$B" "$MDOC" >"$S/a01.t"
trc=$?
show "$S/a01.t" 30
checktree "$B" >"$S/a01.r" 2>&1
rrc=$?
show "$S/a01.r" 30
if [ $trc = 1 ] || [ $rrc != 0 ]; then
	v=FAIL
elif [ $trc = 3 ]; then
	v=CNM
else
	v=PASS
fi
row $v A12-01 "ecd/paths.tsv has the header and 32 rows, each path unique, module and folder agree with path, m_path equals M's ECD imports, and table and tree agree (table rc $trc, tree rc $rrc)" "$s"

s=$(date +%s)
if [ $trc = 3 ] && [ ! -d "$MDOC/examples" ]; then
	row CNM A12-01p "plant: a copy without the redisstore row names it, found by the comparison with M, and M is absent ($MDOC)" "$s"
else
	P=$S/p01
	dup "$B" "$P"
	awk -F'\t' '$1 != "echo.jonnify.com/ecd/quota/redisstore"' "$P/ecd/paths.tsv" >"$P/ecd/paths.tsv.new" && mv "$P/ecd/paths.tsv.new" "$P/ecd/paths.tsv"
	checktable "$P" "$MDOC" >"$S/a01p.t"
	prc=$?
	show "$S/a01p.t" 8
	ok=0
	[ $prc = 1 ] && grep -qF "echo.jonnify.com/ecd/quota/redisstore" "$S/a01p.t" && ok=1
	row "$(plant $ok)" A12-01p "a copy without the redisstore row: the table check fails naming echo.jonnify.com/ecd/quota/redisstore (rc $prc)" "$s"
fi

# ---- A12-02: a nested module made from its row ----------------------------------------------------------------------
s=$(date +%s)
F=ecd/audit/auditpg
C=$S/c02
dup "$B" "$C"
nested "$C" "$F" || echo "    nested: could not make the scratch module"
go -C "$C/$F" build ./... >"$S/a02.build" 2>&1
brc=$?
show "$S/a02.build" 8
echo "    go -C $F build ./... rc $brc ($(sed -n 's/^module //p' "$C/$F/go.mod"), replace $(sed -n 's/^replace .* => //p' "$C/$F/go.mod"))"
sh "$C/rows/lockstep.sh" "$C" >"$S/a02.lock" 2>&1
lrc=$?
grep -E "^$F/go.mod|^lockstep" "$S/a02.lock" | sed 's/^/    /'
modjobs "$C" "$S/a02.mj0"
m0=$?
grep '^module-jobs' "$S/a02.mj0" | sed 's/^/    /' | head -n 7
addjobs "$C" "$F"
modjobs "$C" "$S/a02.mj1"
m1=$?
grep '^module-jobs' "$S/a02.mj1" | sed 's/^/    /' | tail -n 2
ok=1
[ $brc = 0 ] && [ $lrc = 0 ] && grep -qx "$F/go.mod: v$ver" "$S/a02.lock" &&
	[ $m0 != 0 ] && grep -qF "module-jobs: $F: no job" "$S/a02.mj0" && [ $m1 = 0 ] && ok=0
row "$(verdict $ok)" A12-02 "a scratch nested module at $F made from its row: the build passes with the relative replace (rc $brc), lockstep lists it (rc $lrc), module-jobs fails naming it before its five jobs (rc $m0) and passes after (rc $m1)" "$s"

s=$(date +%s)
P=$S/p02
dup "$B" "$P"
nested "$P" "$F"
sed 's|^replace \(.*\) => \.\./\.\./\.\.$|replace \1 => ../..|' "$P/$F/go.mod" >"$P/$F/go.mod.new" && mv "$P/$F/go.mod.new" "$P/$F/go.mod"
go -C "$P/$F" build ./... >"$S/a02p.build" 2>&1
prc=$?
show "$S/a02p.build" 4
echo "    replace now: $(sed -n 's/^replace .* => //p' "$P/$F/go.mod")"
ok=0
[ $prc != 0 ] && ok=1
row "$(plant $ok)" A12-02p "the copy's replace changed to ../..: the build fails (rc $prc)" "$s"

# ---- A12-03: a root package never imports a nested module ------------------------------------------------------------
s=$(date +%s)
rootimports "$B" >"$S/a03.tree"
t3=$?
sed 's/^/    tree: /' "$S/a03.tree"
V=$S/c03
dup "$B" "$V"
nested "$V" "$F"
mkdir -p "$V/ecd/audit"
printf '%s\n%s\n\n// Package audit is the scratch root package of row A12-03: it imports the scratch nested module.\npackage audit\n\nimport _ "github.com/fiberfx/mx-echo/%s/v7"\n' "$MIT" "$COPYRIGHT" "$F" >"$V/ecd/audit/audit.go"
modsums "$V" >"$S/a03.before"
rootimports "$V" >"$S/a03.bad"
b3=$?
modsums "$V" >"$S/a03.after"
sed 's/^/    violating: /' "$S/a03.bad"
same=0
cmp -s "$S/a03.before" "$S/a03.after" && same=1
echo "    go.mod and go.sum files before and after: $([ $same = 1 ] && echo identical || echo CHANGED) ($(wc -l <"$S/a03.before" | tr -d ' ') files)"
ok=1
[ $t3 = 0 ] && [ $b3 = 1 ] && [ $same = 1 ] &&
	grep -qF "$ROOT/ecd/audit imports github.com/fiberfx/mx-echo/$F/v7" "$S/a03.bad" && ok=0
row "$(verdict $ok)" A12-03 "rootimports passes on the tree (rc $t3) and fails on a copy where root package ecd/audit imports the nested $F module, naming both (rc $b3); no go.mod changed" "$s"

# ---- A12-04: the licence header --------------------------------------------------------------------------------------
# checkheader DIR: every Go file under DIR/ecd starts with the MIT line, then the copyright line; none holds the LabStack
# licence reference; DIR/ecd/LICENSE starts with The MIT License (MIT) and holds Copyright (c) 2026 Jonnify
checkheader() {
	rc=0
	k=0
	for f in $(cd "$1" && find ecd -name '*.go' -type f | LC_ALL=C sort); do
		k=$((k + 1))
		[ "$(head -n 1 "$1/$f")" = "$MIT" ] || { echo "header: $f starts $(head -n 1 "$1/$f" | cut -c1-70), not $MIT"; rc=1; }
		[ "$(sed -n 2p "$1/$f")" = "$COPYRIGHT" ] || { echo "header: $f line 2 is $(sed -n 2p "$1/$f" | cut -c1-70), not $COPYRIGHT"; rc=1; }
	done
	grep -rl 'LicenseRef-LabStack' "$1/ecd" 2>/dev/null | sed "s|^$1/|header: |; s|\$| holds the LabStack licence reference|" | tee "$S/lab.out"
	[ -s "$S/lab.out" ] && rc=1
	if [ -f "$1/ecd/LICENSE" ]; then
		[ "$(head -n 1 "$1/ecd/LICENSE")" = "The MIT License (MIT)" ] || { echo "header: ecd/LICENSE does not start with The MIT License (MIT)"; rc=1; }
		grep -qxF "Copyright (c) 2026 Jonnify" "$1/ecd/LICENSE" || { echo "header: ecd/LICENSE lacks the line Copyright (c) 2026 Jonnify"; rc=1; }
	else
		echo "header: ecd/LICENSE is missing"
		rc=1
	fi
	echo "header: $k Go files under ecd/"
	return $rc
}
s=$(date +%s)
checkheader "$B" >"$S/a04.out"
h4=$?
show "$S/a04.out" 10
grep -q '^header: [1-9][0-9]* Go files' "$S/a04.out" || h4=1
row "$(verdict $h4)" A12-04 "every Go file under ecd/ starts with $MIT then $COPYRIGHT, none holds the LabStack licence reference, and ecd/LICENSE is the MIT notice of Jonnify (rc $h4)" "$s"

s=$(date +%s)
P=$S/p04
dup "$B" "$P"
victim=$(cd "$P" && find ecd -name '*.go' -type f | LC_ALL=C sort | head -n 1)
ok=0
if [ -n "$victim" ]; then
	{ printf '%s\n' "$LABSTACK"; tail -n +2 "$P/$victim"; } >"$P/$victim.new" && mv "$P/$victim.new" "$P/$victim"
	checkheader "$P" >"$S/a04p.out"
	prc=$?
	show "$S/a04p.out" 6
	[ $prc != 0 ] && grep -qF "header: $victim" "$S/a04p.out" && ok=1
fi
row "$(plant $ok)" A12-04p "$victim with the LabStack header: the row fails naming it" "$s"

s=$(date +%s)
P=$S/p04q
dup "$B" "$P"
victim=$(cd "$P" && find ecd -name '*.go' -type f | LC_ALL=C sort | tail -n 1)
ok=0
if [ -n "$victim" ]; then
	sed 2d "$P/$victim" >"$P/$victim.new" && mv "$P/$victim.new" "$P/$victim"
	checkheader "$P" >"$S/a04q.out"
	qrc=$?
	show "$S/a04q.out" 6
	[ $qrc != 0 ] && grep -qF "header: $victim line 2" "$S/a04q.out" && ok=1
fi
row "$(plant $ok)" A12-04q "$victim without its copyright line: the row fails naming it" "$s"

# ---- A12-05: the consumers -------------------------------------------------------------------------------------------
# consumer DIR IMPORT [REPLACE]: a scratch module example.invalid/consumer in DIR importing IMPORT, requiring the root at
# the tree's Version and replacing it with REPLACE when REPLACE is given; go.sum is the root's
consumer() {
	mkdir -p "$1"
	{ printf 'module example.invalid/consumer\n\ngo 1.27.4\n'; [ -z "${3:-}" ] || printf '\nrequire %s v%s\n\nreplace %s => %s\n' "$ROOT" "$ver" "$ROOT" "$3"; } >"$1/go.mod"
	cp "$B/go.sum" "$1/go.sum"
	printf 'package consumer\n\nimport _ "%s"\n' "$2" >"$1/consumer.go"
}
s=$(date +%s)
consumer "$S/k1" "echo.jonnify.com/ecd/quota"
go -C "$S/k1" build ./... >"$S/a05.old" 2>&1
orc=$?
show "$S/a05.old" 4
good=$ROOT/ecd/problem
[ -d "$B/ecd/quota" ] && good=$ROOT/ecd/quota
consumer "$S/k2" "$good" "$B"
go -C "$S/k2" build ./... >"$S/a05.new" 2>&1
nrc=$?
show "$S/a05.new" 4
graphfam "$S/k2" >"$S/a05.graph"
grc=$?
show "$S/a05.graph" 4
echo "    old path: build rc $orc; $good: build rc $nrc, graph rc $grc ($(go -C "$S/k2" mod graph 2>/dev/null | wc -l | tr -d ' ') edges)"
ok=1
[ $orc != 0 ] && grep -qF "echo.jonnify.com/ecd/quota" "$S/a05.old" && [ $nrc = 0 ] && [ $grc = 0 ] && ok=0
row "$(verdict $ok)" A12-05 "a consumer of echo.jonnify.com/ecd/quota fails to build naming it (rc $orc); a consumer of $good builds (rc $nrc) and its go mod graph names none of the five families (rc $grc)" "$s"

# the plant: the root requires a scratch nested module (replace => ./ecd/audit/auditpg) that requires pgx v5.10.0, and a root
# test imports it; the root's go mod graph then names pgx. pgx itself is a stand-in folder (_pgx, a go.mod only) that the
# root replaces it with, so the plant needs neither the network nor pgx in a module cache or proxy; the copy is scratch
s=$(date +%s)
P=$S/p05
dup "$B" "$P"
nested "$P" "$F"
mkdir -p "$P/_pgx" && printf 'module github.com/jackc/pgx/v5\n\ngo 1.27.4\n' >"$P/_pgx/go.mod"
printf '\nrequire github.com/jackc/pgx/v5 v5.10.0\n' >>"$P/$F/go.mod"
printf '\nrequire github.com/fiberfx/mx-echo/%s/v7 v%s\n\nreplace github.com/fiberfx/mx-echo/%s/v7 => ./%s\n\nreplace github.com/jackc/pgx/v5 v5.10.0 => ./_pgx\n' "$F" "$ver" "$F" "$F" >>"$P/go.mod"
printf '%s\n%s\n\npackage echo_test\n\nimport _ "github.com/fiberfx/mx-echo/%s/v7"\n' "$MIT" "$COPYRIGHT" "$F" >"$P/plant_nested_test.go"
GOFLAGS=-mod=mod graphfam "$P" >"$S/a05p.out"
prc=$?
show "$S/a05p.out" 5
ok=0
[ $prc = 1 ] && grep -qF "github.com/jackc/pgx" "$S/a05p.out" && ok=1
row "$(plant $ok)" A12-05p "a root test importing the scratch nested module that requires pgx v5.10.0: the graph check fails naming github.com/jackc/pgx (rc $prc)" "$s"

echo "rows $n bad $bad cnm $cnm"
[ $bad = 0 ]
