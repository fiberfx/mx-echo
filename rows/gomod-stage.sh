#!/bin/sh
# gomod-stage.sh: stage a file GOPROXY for the offline rows, from the host's module cache.
#
# Usage: sh rows/gomod-stage.sh TREE OUTDIR
#   TREE    the unpacked tree of the repository
#   OUTDIR  the proxy's folder, used as GOPROXY=file://OUTDIR (created; written only there and in a temp folder)
#
# The pins come from every go.sum of TREE: the go.sum of each module folder, and any other go.sum the tree holds (each is
# named, "module" or "other"). A module folder is a folder with a go.mod, found by find, relative to the root; the folders
# Go's ./... ignores are left out: any path with a component .git, vendor, testdata, or one that starts with _ or "."
# (a go.mod there is a fixture, not a module of the repository).
#
# Copy only, no network: for each (module, version) the .info, .mod and .zip are copied from `go env GOMODCACHE`/cache/download
# as rows/trial-proxy.sh does (paths case-escaped; the zip only where a go.sum line is not the go.mod line; a `list` file).
# A module whose path is a module of TREE (the root or a nested module) is skipped: the tree is its source.
# Prints `staged: K modules, M missing` and each missing one. Exit: 0 all staged, 1 any missing, 2 usage or no go.
usage() { echo "usage: sh rows/gomod-stage.sh TREE OUTDIR" >&2; exit 2; }
[ $# -eq 2 ] || usage
[ -d "$1" ] || usage
tree=$(cd "$1" && pwd) || exit 2
mkdir -p "$2" || exit 2
out=$(cd "$2" && pwd) || exit 2
command -v go >/dev/null || { echo "gomod-stage: no go on PATH" >&2; exit 2; }
cache=$(go env GOMODCACHE)/cache/download
[ -d "$cache" ] || { echo "gomod-stage: no module cache at $cache" >&2; exit 2; }

tmp=$(mktemp -d) || exit 2
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

# escape: Go's case encoding of a path (A becomes !a)
escape() { printf '%s' "$1" | sed -e 's/[A-Z]/!&/g' | tr 'A-Z' 'a-z'; }
# list_add LISTFILE VERSION: put VERSION in LISTFILE once
list_add() { { [ -f "$1" ] && cat "$1"; echo "$2"; } | LC_ALL=C sort -u >"$1.new" && mv "$1.new" "$1"; }

# module folders, relative to the root ("." is the root), sorted
(cd "$tree" && find . \( -name .git -o -name vendor -o -name testdata -o -name '_*' -o -name '.?*' \) -prune -o -name go.mod -type f -print) |
	sed -e 's|/go\.mod$||' -e 's|^\./||' | LC_ALL=C sort >"$tmp/folders"
[ -s "$tmp/folders" ] || { echo "gomod-stage: no go.mod in $tree" >&2; exit 2; }
echo "module folders: $(tr '\n' ' ' <"$tmp/folders")"

# the module path of each module folder: the tree's own modules, never fetched
: >"$tmp/own"
while read -r f; do
	awk '$1=="module"{print $2; exit}' "$tree/$f/go.mod" | tr -d '"' >>"$tmp/own"
done <"$tmp/folders"

# every go.sum of the tree (not the proxy itself, not .git)
skip=./.none
case $out in "$tree"/*) skip=.${out#"$tree"} ;; esac
(cd "$tree" && find . -name .git -prune -o -path "$skip" -prune -o -name go.sum -type f -print) | sed 's|^\./||' | LC_ALL=C sort >"$tmp/sums"
: >"$tmp/pins"
while read -r gs; do
	d=$(dirname "$gs")
	if grep -qxF "$d" "$tmp/folders"; then kind=module; else kind=other; fi
	echo "go.sum: $gs ($kind)"
	awk 'NF>=2{ver=$2; z=1; if (sub(/\/go\.mod$/, "", ver)) z=0; print $1 "\t" ver "\t" z}' "$tree/$gs" >>"$tmp/pins"
done <"$tmp/sums"
# a module whose zip line is present anywhere needs its zip; one with only go.mod lines needs only its .mod
LC_ALL=C sort "$tmp/pins" | awk -F'\t' '{k=$1 FS $2; if (!(k in z)) {order[++c]=k; z[k]=0} if ($3==1) z[k]=1} END{for (i=1;i<=c;i++) print order[i] FS z[order[i]]}' >"$tmp/want"

k=0 m=0
: >"$tmp/missing"
while IFS="	" read -r p ver needzip; do
	grep -qxF "$p" "$tmp/own" && continue
	ep=$(escape "$p") ev=$(escape "$ver")
	src=$cache/$ep/@v
	d=$out/$ep/@v
	mkdir -p "$d" || exit 1
	lack=
	for ext in info mod zip; do
		if [ -f "$src/$ev.$ext" ]; then
			cp "$src/$ev.$ext" "$d/$ev.$ext" && chmod u+w "$d/$ev.$ext"
		else
			case $ext in
			mod) lack="$lack .mod" ;;
			zip) [ "$needzip" = 1 ] && lack="$lack .zip" ;;
			esac
		fi
	done
	[ -f "$d/$ev.mod" ] && list_add "$d/list" "$ver"
	if [ -n "$lack" ]; then
		m=$((m + 1))
		echo "$p@$ver (lacks$lack)" >>"$tmp/missing"
	else
		k=$((k + 1))
	fi
done <"$tmp/want"
echo "staged: $k modules, $m missing"
while read -r line; do echo "  missing $line"; done <"$tmp/missing"
[ "$m" = 0 ]
