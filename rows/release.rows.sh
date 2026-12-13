#!/bin/sh
# release.rows.sh: the rows of a release candidate of MX Echo, run before any tag exists.
#
# Usage: sh rows/release.rows.sh OUTDIR SHA N PREVTAG
#   OUTDIR   the file proxy that rows/trial-proxy.sh wrote for SHA and N
#   SHA      the candidate commit; run this script inside the candidate's git repository
#   N        the release, like 7.1.0
#   PREVTAG  the tag of the previous release, like v7.0.2 (the changelog row diffs it with SHA)
# Env: ROWS selects the rows, default "trial-fetch path-scheme changelog tag-h1".
#
# Rows, each "ROW PASS|FAIL|CNM name (seconds)", a short reason below it on FAIL or CNM:
#   trial-fetch  a scratch consumer requires every module served under OUTDIR whose list holds vN and whose path starts
#                with code.jonnify.com/mx-echo, imports one package of each, and `go mod download` of each and
#                `go build ./...` succeed, with nothing but OUTDIR as the module source
#   path-scheme  `go mod download -json` of each such module at vN succeeds; each Path@Version and Sum is printed. The
#                refusal of a module path that does not fit its version is Go's own; no check of paths is made here
#   changelog    every module with a changed file between PREVTAG and SHA has its own line in the CHANGELOG.md entry of
#                vN at SHA: a line that starts with "- `<module path>`:"
#   tag-h1       with the tag vN present, the Sum of each module fetched direct equals the trial's; without it CNM
#                (it runs after the Operator's go). With a tag it is unexercised so far: nothing here may create one.
# Env TRIAL_ROOT_PKG: the package the consumer imports from the root module (default code.jonnify.com/mx-echo/v7/reqid).
#
# The trial environment of every Go call: GOPROXY=file://OUTDIR with no ",direct", GOSUMDB=off, GOFLAGS=-mod=mod,
# GOWORK=off, GOTOOLCHAIN=local, GOPRIVATE, GONOPROXY and GONOSUMDB empty (GOPRIVATE would imply GONOPROXY and bypass the
# proxy), and a fresh GOMODCACHE, so nothing is read but OUTDIR. The user's GOCACHE (the build cache, which fetches
# nothing) is kept, so building modernc.org/sqlite stays fast.
# Exit: 0 no row FAILed, 1 a row FAILed, 2 usage.

usage() { echo "usage: sh rows/release.rows.sh OUTDIR SHA N PREVTAG" >&2; exit 2; }
[ $# -eq 4 ] || usage
out=$1 sha_in=$2 n=$3 prev=$4
[ -d "$out" ] || { echo "release.rows: no proxy folder $out" >&2; exit 2; }
printf '%s\n' "$n" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "release.rows: N must be like 7.1.0" >&2; exit 2; }
sha=$(git rev-parse -q --verify "$sha_in^{commit}") || { echo "release.rows: $sha_in is not a commit here" >&2; exit 2; }
out=$(cd "$out" && pwd)
v=v$n
rootmod=code.jonnify.com/mx-echo/v7
fibermods=code.jonnify.com/mx-echo
ROWS=${ROWS:-"trial-fetch path-scheme changelog tag-h1"}

tmp=$(mktemp -d) || exit 1
trap 'chmod -R u+w "$tmp" 2>/dev/null; rm -rf "$tmp"' EXIT HUP INT TERM

# The trial runs with GOTOOLCHAIN=local, so the go on PATH must itself be Go 1.27.4. Where the go on PATH is older and
# switches toolchains by itself (a developer Mac), find the 1.27.4 toolchain the way Go does, from the user's module
# cache with no proxy (GOPROXY=off: nothing is fetched), and put its bin first on PATH. In the row container the
# image's go is 1.27.4 already and this changes nothing.
mkdir "$tmp/tc"
printf 'module tc\n\ngo 1.27.4\n' >"$tmp/tc/go.mod"
goroot=$(cd "$tmp/tc" && GOPROXY=off GOFLAGS= GOWORK=off GOTOOLCHAIN=auto go env GOROOT 2>/dev/null)
[ -x "$goroot/bin/go" ] && PATH=$goroot/bin:$PATH
export PATH
echo "release.rows: $(go version)"

# gotrial MODCACHE CMD...: a Go call in the trial environment
gotrial() {
	mc=$1; shift
	env GOPROXY="file://$out" GOSUMDB=off GOFLAGS=-mod=mod GOWORK=off GOTOOLCHAIN=local \
		GOPRIVATE= GONOPROXY= GONOSUMDB= GOMODCACHE="$mc" "$@" </dev/null
}
# newcache: a fresh, empty module cache
newcache() { d=$(mktemp -d "$tmp/mc.XXXXXX") && echo "$d"; }
# note TEXT...: a line of the reason of the current row
note() { printf '  %s\n' "$*" >>"$tmp/reason"; }
# notefile FILE: the first lines of a file, as reason
notefile() { sed -n '1,8s/^/  /p' "$1" >>"$tmp/reason"; }
unescape() {
	printf '%s' "$1" | awk '{ s = $0; r = ""; while ((i = index(s, "!")) > 0) { r = r substr(s, 1, i - 1) toupper(substr(s, i + 1, 1)); s = substr(s, i + 2) } print r s }'
}
# served: the fiberfx modules of OUTDIR whose list holds vN, one path per line
served() {
	(cd "$out" && find . -path '*/@v/list' -type f) | sed -e 's|^\./||' -e 's|/@v/list$||' | while read -r d; do
		grep -qx "$v" "$out/$d/@v/list" || continue
		p=$(unescape "$d")
		case $p in "$fibermods"*) echo "$p" ;; esac
	done | LC_ALL=C sort
}
# sum_of PROXY MOD: the Sum Go reports for MOD@vN fetched from PROXY, in a fresh cache
sum_of() {
	mc=$(newcache) || return 1
	env GOPROXY="$1" GOSUMDB=off GOFLAGS=-mod=mod GOWORK=off GOTOOLCHAIN=local GOPRIVATE= GONOPROXY= GONOSUMDB= GOMODCACHE="$mc" \
		go mod download -json "$2@$v" 2>/dev/null | sed -n 's/^[[:space:]]*"Sum": "\(.*\)",*$/\1/p'
}

row_trial_fetch() {
	served >"$tmp/mods"
	[ -s "$tmp/mods" ] || { note "no module of $fibermods is served at $v under $out"; return 1; }
	cons=$tmp/consumer
	rm -rf "$cons"; mkdir "$cons"
	{
		echo "module trial.example/consumer"
		echo
		echo "go 1.27.4"
		echo
		echo "require ("
		while read -r m; do printf '\t%s %s\n' "$m" "$v"; done <"$tmp/mods"
		echo ")"
	} >"$cons/go.mod"
	{
		echo "package main"
		echo
		echo "import ("
		while read -r m; do
			if [ "$m" = "$rootmod" ]; then printf '\t_ "%s"\n' "${TRIAL_ROOT_PKG:-$rootmod/reqid}"; else printf '\t_ "%s"\n' "$m"; fi
		done <"$tmp/mods"
		echo ")"
		echo
		echo "func main() {}"
	} >"$cons/main.go"
	mc=$(newcache) || return 1
	bad=0
	# the downloads run outside the consumer, so a module is blamed only for its own refusal, not for a bad go.mod of another
	while read -r m; do
		if ! (cd "$tmp" && gotrial "$mc" go mod download "$m@$v") >"$tmp/dl" 2>&1; then
			bad=1; note "go mod download $m@$v failed:"; notefile "$tmp/dl"
		fi
	done <"$tmp/mods"
	if [ $bad -eq 0 ]; then
		if ! (cd "$cons" && gotrial "$mc" go build ./...) >"$tmp/build" 2>&1; then
			bad=1; note "go build ./... failed:"; notefile "$tmp/build"
		fi
	fi
	return $bad
}

row_path_scheme() {
	served >"$tmp/mods"
	[ -s "$tmp/mods" ] || { note "no module of $fibermods is served at $v under $out"; return 1; }
	bad=0
	while read -r m; do
		mc=$(newcache) || return 1
		if (cd "$tmp" && gotrial "$mc" go mod download -json "$m@$v") >"$tmp/dl" 2>&1; then
			path=$(sed -n 's/^[[:space:]]*"Path": "\(.*\)",*$/\1/p' "$tmp/dl")
			ver=$(sed -n 's/^[[:space:]]*"Version": "\(.*\)",*$/\1/p' "$tmp/dl")
			sum=$(sed -n 's/^[[:space:]]*"Sum": "\(.*\)",*$/\1/p' "$tmp/dl")
			echo "  $path@$ver $sum"
		else
			bad=1; note "go mod download -json $m@$v failed:"
			grep -v '^[[:space:]]*[{}"]' "$tmp/dl" | sed -n '1,8s/^/  /p' >>"$tmp/reason"
			sed -n 's/^[[:space:]]*"Error": "\(.*\)",*$/\1/p' "$tmp/dl" | sed 's/^/  Error: /' >>"$tmp/reason"
		fi
	done <"$tmp/mods"
	return $bad
}

# has_line MODULE: the entry holds a line that starts with "- `MODULE`:"
has_line() { awk -v p="- \`$1\`:" 'index($0, p) == 1 { f = 1 } END { exit !f }' "$tmp/block"; }

row_changelog() {
	git rev-parse -q --verify "$prev^{commit}" >/dev/null || { note "previous tag $prev does not resolve here"; return 2; }
	# module roots at SHA, deepest first by folder length
	git ls-tree -r --name-only "$sha" | grep -E '(^|/)go\.mod$' | while read -r gm; do
		printf '%s\t%s\n' "$(dirname "$gm")" "$(git show "$sha:$gm" | awk '$1=="module"{print $2; exit}' | tr -d '"')"
	done >"$tmp/roots"
	git diff --no-renames --name-only "$prev..$sha" | awk -F'\t' -v rootsfile="$tmp/roots" '
		BEGIN { while ((getline line < rootsfile) > 0) { split(line, f, "\t"); r[++c] = f[1]; mp[c] = f[2] } }
		{ best = 0; len = -1
		  for (i = 1; i <= c; i++) {
			if (r[i] == "." && len < 0) { best = i; len = 0 }
			else if (r[i] != "." && index($0, r[i] "/") == 1 && length(r[i]) > len) { best = i; len = length(r[i]) }
		  }
		  if (best) seen[mp[best]] = 1 }
		END { for (m in seen) print m }' | grep "^$fibermods/" | LC_ALL=C sort >"$tmp/changed" # unreleased modules (examples) need no line
	git show "$sha:CHANGELOG.md" >"$tmp/changelog" 2>/dev/null || { note "no CHANGELOG.md at $sha"; return 1; }
	nre=$(printf '%s' "$n" | sed 's/\./[.]/g')
	if ! awk -v re="^## .*v$nre([^0-9]|\$)" '
		/^## / { if (inb) exit; if (!done && $0 ~ re) { inb = 1; done = 1; next } }
		inb { print }
		END { exit (done ? 0 : 1) }' "$tmp/changelog" >"$tmp/block"; then
		note "no entry for $v"; return 1
	fi
	mods=$(cat "$tmp/changed")
	missing=
	for mp in $mods; do has_line "$mp" || missing="$missing $mp"; done # plant:R1-08p
	if [ -n "$missing" ]; then
		note "the entry for $v has no line for:"
		for mp in $missing; do note "$mp"; done
		return 1
	fi
	echo "  entry for $v names $(wc -l <"$tmp/changed" | tr -d ' ') changed module(s): $(echo $mods)"
	return 0
}

row_tag_h1() {
	git rev-parse -q --verify "refs/tags/$v" >/dev/null || { note "no tag $v: runs after the Operator's go"; return 2; }
	served >"$tmp/mods"
	bad=0
	while read -r m; do
		a=$(sum_of "file://$out" "$m")
		b=$(sum_of direct "$m")
		if [ -n "$a" ] && [ "$a" = "$b" ]; then
			echo "  $m@$v $a"
		else
			bad=1; note "$m@$v: trial Sum '$a', direct Sum '${b:-none}'"
		fi
	done <"$tmp/mods"
	return $bad
}

fail=0
for row in $ROWS; do
	fn=row_$(printf '%s' "$row" | tr '-' '_')
	: >"$tmp/reason"
	t0=$(date +%s)
	if command -v "$fn" >/dev/null 2>&1; then
		"$fn" >"$tmp/stdout"; rc=$?
	else
		note "unknown row"; rc=1; : >"$tmp/stdout"
	fi
	secs=$(( $(date +%s) - t0 ))
	case $rc in
	0) res=PASS ;;
	2) res=CNM ;;
	*) res=FAIL; fail=1 ;;
	esac
	echo "ROW $res $row (${secs}s)"
	cat "$tmp/stdout" "$tmp/reason"
done
exit $fail
