#!/bin/sh
# trial-proxy.sh: build a file GOPROXY for a release candidate of MX Echo, before any tag exists.
#
# Usage: sh rows/trial-proxy.sh SHA N OUTDIR
#   SHA     a commit of the git repository of the current folder (run it inside the candidate's repository)
#   N       the release, like 7.1.0 (the proxy serves it as v7.1.0)
#   OUTDIR  the proxy's folder, used as GOPROXY=file://OUTDIR; the script writes only there and in its own temp folder
#
# One module per go.mod of the commit. Each gets, under OUTDIR/<escaped module path>/@v/:
#   list         the versions served, vN among them, once
#   vN.mod       a byte copy of the module's go.mod at SHA
#   vN.info      {"Version":"vN","Time":"<commit time, UTC>"}
#   vN.zip       the module zip: the files of the module's folder at SHA, minus every subfolder that holds its own
#                go.mod and every vendor/ folder, each entry named <module path>@vN/<file>. Go's own fetcher copies the
#                repository's LICENSE into a nested module that has none; so does this script. Whether the zip equals
#                the one Go builds from a tag byte for byte is row R1-07, measured after the tags, not here.
# Third-party modules are then copied from the local module cache (no network call: only cp) for every line of the
# modules' go.sum that does not name a module of the candidate, so a consumer can build offline.
# Symlinks are not put in a zip; the script says how many it skipped.
#
# Each module line prints its h1 as the shell computes it (Go's dirhash h1: sha256 of the sorted lines
# "<sha256>  <entry name>\n", base64); it is a convenience, not R1-07.
# Exit: 0 the tree is written, 2 usage, non-zero on any other error.

usage() { echo "usage: sh rows/trial-proxy.sh SHA N OUTDIR" >&2; exit 2; }
[ $# -eq 3 ] || usage
sha_in=$1 n=$2 out=$3

printf '%s\n' "$n" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "trial-proxy: N must be like 7.1.0, got: $n" >&2; exit 2; }
sha=$(git rev-parse -q --verify "$sha_in^{commit}") || { echo "trial-proxy: $sha_in is not a commit here" >&2; exit 2; }
v=v$n
mkdir -p "$out" || exit 1
out=$(cd "$out" && pwd) || exit 1

tmp=$(mktemp -d) || exit 1
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
tree=$tmp/tree
mkdir "$tree" "$tmp/z" || exit 1
git archive "$sha" | tar -x -C "$tree" || { echo "trial-proxy: git archive failed" >&2; exit 1; }

# escape: Go's case encoding of a path (A becomes !a)
escape() { printf '%s' "$1" | sed -e 's/[A-Z]/!&/g' | tr 'A-Z' 'a-z'; }
# put VERSION in LISTFILE once
list_add() { { [ -f "$1" ] && cat "$1"; echo "$2"; } | LC_ALL=C sort -u >"$1.new" && mv "$1.new" "$1"; }

time_utc=$(TZ=UTC git show -s --format=%cd --date=format-local:%Y-%m-%dT%H:%M:%SZ "$sha") || exit 1

nsym=$(find "$tree" -type l | wc -l | tr -d ' ')
[ "$nsym" -eq 0 ] || echo "trial-proxy: $nsym symlink(s) skipped (a module zip holds none)"

# modules: root folder and module path of every go.mod at SHA
git ls-tree -r --name-only "$sha" | grep -E '(^|/)go\.mod$' >"$tmp/gomods" || { echo "trial-proxy: no go.mod at $sha" >&2; exit 1; }
: >"$tmp/roots"
: >"$tmp/ownpaths"
while read -r gm; do
	root=$(dirname "$gm")
	mp=$(git show "$sha:$gm" | awk '$1=="module"{print $2; exit}' | tr -d '"')
	[ -n "$mp" ] || { echo "trial-proxy: no module line in $gm" >&2; exit 1; }
	printf '%s\t%s\n' "$root" "$mp" >>"$tmp/roots"
	echo "$mp" >>"$tmp/ownpaths"
done <"$tmp/gomods"

# one proxy entry per module
while IFS="	" read -r root mp; do
	d=$out/$(escape "$mp")/@v
	mkdir -p "$d" || exit 1
	git show "$sha:$(if [ "$root" = . ]; then echo go.mod; else echo "$root/go.mod"; fi)" >"$d/$v.mod" || exit 1
	printf '{"Version":"%s","Time":"%s"}\n' "$v" "$time_utc" >"$d/$v.info"
	list_add "$d/list" "$v"

	base=$tree
	[ "$root" = . ] || base=$tree/$root
	# files of the module: no vendor/ folder, no subfolder with its own go.mod, no symlink
	(cd "$base" && find . -type d -name vendor -prune -o -type d ! -name . -exec test -e '{}/go.mod' \; -prune -o -type f -print) |
		sed 's|^\./||' | LC_ALL=C sort >"$tmp/files"
	# a nested module without a LICENSE gets the repository's, as Go's own fetcher does
	extra=
	if [ "$root" != . ] && [ ! -f "$base/LICENSE" ] && [ -f "$tree/LICENSE" ]; then extra=1; fi

	z=$tmp/z/$mp@$v
	rm -rf "$tmp/z"; mkdir -p "$z"
	(cd "$base" && tar -cf - -T "$tmp/files") | (cd "$z" && tar -xf -) || exit 1
	[ -z "$extra" ] || cp "$tree/LICENSE" "$z/LICENSE"
	rm -f "$d/$v.zip"
	(cd "$tmp/z" && find "$mp@$v" -type f | LC_ALL=C sort) >"$tmp/names"
	if command -v zip >/dev/null 2>&1; then
		(cd "$tmp/z" && zip -q -X -D -r "$d/$v.zip" "$mp@$v") || { echo "trial-proxy: zip failed for $mp" >&2; exit 1; }
	else
		# no zip (the row container): Perl's core IO::Compress::Zip writes the same entries, files only, no extra fields
		(cd "$tmp/z" && perl -MIO::Compress::Zip=zip,\$ZipError -e 'my $o = shift; my @f = <STDIN>; chomp @f; zip(\@f => $o, Minimal => 1, BinModeIn => 1) or die "zip: $ZipError\n"' "$d/$v.zip" <"$tmp/names") ||
			{ echo "trial-proxy: zip (perl) failed for $mp" >&2; exit 1; }
	fi
	nfiles=$(wc -l <"$tmp/names" | tr -d ' ')
	nentries=$(unzip -Z1 "$d/$v.zip" | wc -l | tr -d ' ')
	[ "$nfiles" = "$nentries" ] || { echo "trial-proxy: $mp: $nfiles files but $nentries zip entries" >&2; exit 1; }
	h1=h1:$(cd "$tmp/z" && tr '\n' '\0' <"$tmp/names" | xargs -0 shasum -a 256 | shasum -a 256 | cut -d' ' -f1 | perl -ne 'chomp; print pack("H*", $_)' | base64)
	bytes=$(wc -c <"$d/$v.zip" | tr -d ' ')
	echo "module $mp"
	echo "  root $root  files $nfiles  zip $bytes bytes"
	echo "  h1 (shell) $h1"
done <"$tmp/roots"

# third-party modules from the local module cache: copy only, no network
# MX_ECHO_MODCACHE: a folder with the layout of a module cache's cache/download (a staged proxy is one), else the host's
cache=${MX_ECHO_MODCACHE:-$(go env GOMODCACHE)/cache/download}
: >"$tmp/pins"
while read -r gm; do
	root=$(dirname "$gm")
	git show "$sha:$root/go.sum" 2>/dev/null | awk 'NF>=2{ver=$2; z=1; if (sub(/\/go\.mod$/, "", ver)) z=0; print $1 "\t" ver "\t" z}' >>"$tmp/pins"
done <"$tmp/gomods"
# a module whose zip line is present anywhere needs its zip; one with only go.mod lines needs only its .mod
LC_ALL=C sort "$tmp/pins" | awk -F'\t' '{k=$1 FS $2; if (!(k in z)) {order[++c]=k; z[k]=0} if ($3==1) z[k]=1} END{for (i=1;i<=c;i++) print order[i] FS z[order[i]]}' >"$tmp/want"
k=0 m=0
: >"$tmp/missing"
while IFS="	" read -r p ver needzip; do
	grep -qxF "$p" "$tmp/ownpaths" && continue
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
echo "trial-proxy: $v of $sha served at file://$out"
