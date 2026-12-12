#!/bin/sh
# SPDX-License-Identifier: MIT
# SPDX-FileCopyrightText: © 2026 Jonnify
#
# MX_ECHO_INPUTS=/path/holding/gomod sh rows/ratemem.rows.sh
# Rehearse middleware/ratemem/v7.1.0 from HEAD, without tagging or publishing.
# The file proxy uses the staged inputs or, by default, the local Go module cache.
set -eu
WT=$(cd "$(dirname "$0")/.." && pwd)
S=$(mktemp -d)
trap 'chmod -R u+w "$S" 2>/dev/null; rm -rf "$S"' EXIT
trap 'exit 1' HUP INT TERM
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_COMMON_DIR
export GOENV=off GOWORK=off GOTOOLCHAIN=local GOFLAGS= GOPROXY=off GOSUMDB=off
export GOPRIVATE= GONOPROXY= GONOSUMDB= GOVCS='*:off' GO111MODULE=on
N=7.1.0
v=v$N
root=code.jonnify.com/mx-echo/v7
child=code.jonnify.com/mx-echo/middleware/ratemem/v7
folder=middleware/ratemem
proxy=$S/proxy
fail() { echo "ROW FAIL ratemem: $*" >&2; exit 1; }

# Direct, unique, and exact. A replace, an indirect requirement or a comment cannot supply the edge.
edge() {
	awk -v m="$root" -v v="$2" '
		$1 == "require" && $2 == "(" { block=1; next }
		$1 == ")" { block=0 }
		block && $1 == m { n++; if (NF == 2 && $2 == v) exact++ }
		$1 == "require" && $2 == m { n++; if (NF == 3 && $3 == v) exact++ }
		END { exit !(n == 1 && exact == 1) }
	' "$1"
}

head=$(git -C "$WT" rev-parse --verify HEAD)
echo "ratemem: source $head, trial $folder/$v"
git -C "$WT" archive -o "$S/source.tar" "$head"
mkdir "$S/tree"
cd "$S/tree"
tar -xf "$S/source.tar"
sh rows/lockstep.sh >"$S/lock" || { cat "$S/lock"; fail "source lockstep"; }
pin=$(awk '$1 == "ownerstore/go.mod:" { print $2 }' "$S/lock")
for gm in ownerstore/go.mod "$folder/go.mod"; do
	edge "$gm" "$pin" || fail "$gm must require $root $pin directly"
	sed -e "s|^\([[:space:]]*\)$root v[^[:space:]]*|\1$root $v|" \
		-e "s|^require $root v[^[:space:]]*|require $root $v|" "$gm" >"$S/new"
	mv "$S/new" "$gm"
	edge "$gm" "$v" || fail "$gm must require $root $v directly"
done
sed "s|^\([[:space:]]*Version[[:space:]]*=[[:space:]]*\)\"[^\"]*\"|\1\"$N\"|" version.go >"$S/new"
mv "$S/new" version.go
sh rows/lockstep.sh >"$S/lock" || { cat "$S/lock"; fail "trial lockstep"; }
cat "$S/lock"
grep -Fxq "lockstep: ok $N" "$S/lock"
git init -q
git add -A -- .
git -c user.name=trial -c user.email=trial@example.invalid -c commit.gpgsign=false commit -qm "Trial $v" -- .
sha=$(git rev-parse --verify HEAD)
if [ -n "${MX_ECHO_INPUTS:-}" ]; then export MX_ECHO_MODCACHE=$MX_ECHO_INPUTS/gomod; fi
sh rows/trial-proxy.sh "$sha" "$N" "$proxy" >"$S/stage" || { cat "$S/stage"; fail "proxy"; }
cat "$S/stage"
grep -Eq '^staged: [1-9][0-9]* modules, 0 missing$' "$S/stage" || fail "incomplete proxy"
r=$proxy/$root/@v/$v
c=$proxy/$child/@v/$v
unzip -Z1 "$r.zip" >"$S/entries"
awk -v p="$root@$v/" 'index($0,p "ownerstore/")==1 || index($0,p "middleware/ratemem/")==1 { print; exit 1 }' "$S/entries"
unzip -p "$c.zip" "$child@$v/go.mod" >"$S/zipped.mod"
for gm in "$c.mod" "$S/zipped.mod"; do
	edge "$gm" "$v" || fail "$gm must require $root $v directly"
	cmp "$folder/go.mod" "$gm"
done
for file in LICENSE NOTICE.txt; do
	unzip -p "$c.zip" "$child@$v/$file" >"$S/$file"
	cmp "$file" "$S/$file"
done
echo "ROW PASS archive: exact direct requirement in source, .mod and zip, LICENSE and NOTICE.txt match, nested modules absent from root"

# Go with -mod=mod could discover the root at latest. Reject both bad manifests before any consumer runs.
for fault in missing wrong; do
	case $fault in
		missing) sed "\|$root $v|d" "$c.mod" >"$S/bad.mod" ;;
		wrong) sed "s|$root $v|$root v7.1.1|" "$c.mod" >"$S/bad.mod" ;;
	esac
	test -s "$r.zip"
	test -s "$r.mod"
	test -s "$S/bad.mod"
	if edge "$S/bad.mod" "$v"; then fail "$fault edge survived"; fi
	echo "ROW KILLED $fault direct requirement with root available"
done

export GOPROXY="file://$proxy" GOPATH=$S/gopath HOME=$S/home
mkdir "$GOPATH" "$HOME"
fresh() {
	export GOMODCACHE=$S/modules.$1 GOCACHE=$S/build.$1
	mkdir "$GOMODCACHE" "$GOCACHE"
}

# Read the result of the build before any explicit download can fill a hole.
selected() {
	cache=$GOMODCACHE/cache/download/$1/@v/$v
	cmp "$proxy/$1/@v/$v.zip" "$cache.zip"
	cmp "$proxy/$1/@v/$v.mod" "$cache.mod"
	sum=$(awk -v m="$1" '$1=="module" { matchmod=($2==m) } matchmod && $1=="h1" { print $3 }' "$S/stage")
	modsum=$(awk -v m="$1" -v v="$v/go.mod" '$1==m && $2==v { print $3 }' go.sum)
	case $modsum in h1:?*) ;; *) fail "missing go.mod sum for $1" ;; esac
	grep -Fxq "$1 $v $sum" go.sum || fail "zip sum for $1"
	got=$(go list -mod=readonly -m -f '{{.Path}} {{.Version}} {{.Sum}} {{.GoModSum}}{{if .Replace}} replaced{{end}}' "$1")
	echo "selected $got"
	[ "$got" = "$1 $v $sum $modsum" ] || fail "selection of $1"
}

# Each consumer starts with only its own module. Root dependencies in the second build must come through ratemem.
consumer() (
	fresh "$1"
	mkdir "$S/$1"
	cd "$S/$1"
	printf 'module example.invalid/consumer\n\ngo 1.27.4\n\nrequire %s %s\n' "$2" "$v" >go.mod
	printf 'package main\nimport "%s"\nfunc main() { _ = %s }\n' "$3" "$4" >main.go
	echo "$1 input: require $2 $v"
	awk -v m="$2" -v v="$v" 'NF && $1!="module" && $1!="go" {
		if ($1!="require" || $2!=m || $3!=v || NF!=3) exit 1
		n++
	} END { if (n!=1) exit 1 }' go.mod
	if [ "$1" = nozip ]; then
		if go build -mod=mod . >"$S/denied" 2>&1; then fail "missing root zip survived"; fi
		grep -F "$r.zip" "$S/denied" || { cat "$S/denied"; fail "unexpected build failure"; }
		echo "ROW KILLED missing root zip"
		exit 0
	fi
	go build -mod=mod .
	awk '$1 == "replace" { exit 1 }' go.mod
	selected "$root"
	go list -mod=readonly -deps . >deps
	grep -Fxq "$root/middleware" deps
	if [ "$2" = "$child" ]; then
		selected "$child"
		grep -Fxq 'golang.org/x/time/rate' deps
	else
		clean deps go.sum
	fi
	echo "ROW PASS $1 consumer"
)
clean() {
	awk '/golang[.]org\/x\/time|mx-echo\/middleware\/ratemem|modernc[.]org\// { print; bad=1 }
		END { exit bad || !NR }' "$@"
}
consumer root "$root" "$root/middleware" 'middleware.Recover()'
consumer store "$child" "$child" 'ratemem.NewRateLimiterMemoryStore(1)'

fresh source
go mod graph >"$S/graph"
test -s "$S/graph"
go list -mod=readonly -deps ./... >"$S/prod"
go list -mod=readonly -deps -test ./... >"$S/tests"
grep -Fxq "$root/middleware" "$S/prod"
grep -Fxq "$root/middleware.test" "$S/tests"
clean "$S/graph" "$S/prod" "$S/tests" || fail "unexpected root dependency"
echo "ROW PASS root graph, production packages and tests including middleware"

# Resolve the planted test successfully before testing the boundary, so a failed listing cannot count as a kill.
fresh reverse
printf 'package middleware_test\nimport _ "%s"\n' "$child" >middleware/planted_reverse_test.go
go mod edit -require="$child@$v"
go list -mod=mod -deps -test ./... >"$S/planted"
# Go may append a bracketed test binary name to this package's import path.
awk -v m="$child" '$1 == m { found=1 } END { exit !found }' "$S/planted" || fail "planted import missing"
grep -Fxq 'golang.org/x/time/rate' "$S/planted"
if clean "$S/planted"; then fail "reverse test import survived"; fi
echo "ROW KILLED reverse middleware test import"

rm "$r.zip"
consumer nozip "$child" "$child" 'ratemem.NewRateLimiterMemoryStore(1)'
echo "RESULT PASS ratemem $head"
