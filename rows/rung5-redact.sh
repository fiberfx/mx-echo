#!/bin/sh
# SPDX-License-Identifier: MIT
# SPDX-FileCopyrightText: © 2026 Jonnify
# Run from the Echo archive with MX_ECHO_INPUTS containing gomod and mx-code.
# The optional package or consumer argument isolates either proof. All faults
# run in scratch copies. Never relay raw consumer output (even on failure).
set -eu
umask 077
case ${1:-all} in package | consumer | all) lane=${1:-all} ;; *) exit 2 ;; esac
# The offline Debian image starts as root. MX Code refuses to initialize
# its fixture database under that account. Drop privileges before creating
# scratch files and leave the caller's root-owned Go cache untouched.
if [ "$lane" != package ] && [ "$(id -u)" = 0 ]; then
	unset MX_ECHO_GOCACHE
	export USER=nobody LOGNAME=nobody
	exec setpriv --reuid=nobody --regid=nogroup --clear-groups sh "$0" "$lane"
fi
tree=$(cd "${MX_ECHO_TREE:-$(dirname "$0")/..}" && pwd)
inputs=${MX_ECHO_INPUTS:-/w/inputs}
fixtures=$tree/rows/testdata/rung5/redact
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
trap 'exit 1' HUP INT TERM
unset GIT_DIR GIT_WORK_TREE PROJECT_ROOT
export GOWORK=off GOTOOLCHAIN=local GOPROXY="file://$inputs/gomod" GOSUMDB=off GONOPROXY=none
export GOFLAGS="-mod=readonly -modcacherw" GOPATH="$scratch/gopath" GOMODCACHE="$scratch/gopath/pkg/mod"
export HOME="$scratch/home" GOCACHE=${MX_ECHO_GOCACHE:-$scratch/cache}
mkdir -p "$HOME" "$GOCACHE"
cd "$tree"
echo "rung5-redact ${MX_ECHO_REV:-working-tree} $lane $(go version)"
go build -o "$scratch/events" "$fixtures/events.go"

n=0 bad=0 cnm=0
row() {
	n=$((n + 1))
	case $1 in FAIL | SURVIVED) bad=$((bad + 1)) ;; CNM) cnm=$((cnm + 1)) ;; esac
	echo "ROW $1 $2 $3 ($(($(date +%s) - start))s)"
}

# check TREE PACKAGE "TESTS" [DIAGNOSTIC]. Require the exact package and
# test events, plus a matching diagnostic and exit 1 for every fault.
check() (
	cd "$1" || exit 1
	pkg=$2 names=$3 reason=${4:-}
	case $pkg in
		ecd/redact) path=code.jonnify.com/mx-echo/v7/$pkg; set -- ;;
		*) path=code.jonnify.com/$pkg; set -- -tags sqlite,sqlite_unlock_notify ;;
	esac
	pattern=$(printf '%s' "$names" | tr ' ' '|')
	rc=0
	go test -count=1 -json "$@" -run "^($pattern)\$" "./$pkg" >"$scratch/test.json" 2>"$scratch/test.err" || rc=$?
	if [ -n "$reason" ]; then
		[ "$rc" = 1 ] && "$scratch/events" "$path" "$names" "$reason" <"$scratch/test.json"
	else
		[ "$rc" = 0 ] || exit 1
		for testname in $names; do
			"$scratch/events" "$path" "$testname" <"$scratch/test.json" || exit 1
		done
	fi
)

# A no-op replacement is a setup failure, even if an unrelated test fails.
edit() (
	sed "$2" "$1" >"$1.new" || exit 1
	if cmp -s "$1" "$1.new"; then exit 1; fi
	mv "$1.new" "$1"
)

package_case() {
	start=$(date +%s)
	if ! check "$tree" ecd/redact "$2"; then
		row FAIL "$1" "$2"
		return
	fi
	if [ "$1" = A15-01 ] && ! check "$tree" ecd/redact TestStoreVectors; then
		row FAIL "$1" "second TestStoreVectors process"
		return
	fi
	row PASS "$1" "$2"
	[ "$#" = 4 ] || return 0
	start=$(date +%s)
	copy=$scratch/$1
	mkdir -p "$copy/ecd"
	cp go.mod go.sum "$copy/"
	cp -R ecd/redact "$copy/ecd/"
	if edit "$copy/ecd/redact/redact.go" "$3" && check "$copy" ecd/redact "${2%% *}" "$4"; then
		row KILLED "$1p" "$4"
	else
		row SURVIVED "$1p" "$4"
	fi
}

if [ "$lane" != consumer ]; then
	deps=$(go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./ecd/redact)
	[ "$deps" = code.jonnify.com/mx-echo/v7/ecd/redact ] || { echo "unexpected dependency"; exit 1; }
	package_case A15-01 'TestStoreVectors ExampleStoreProjector_Matches' \
		's/context, tenant, classes/context, classes/' 'framed vector mismatch'
	package_case A15-02 TestMaskFallback 's/case Raw:/case Raw, Mask:/' 'fallback retained text or key'
	package_case A15-03 TestPolicySnapshot \
		's/modes := make(map\[Class\]Mode, len(classes)-1)/modes := policy.Modes/' 'caller map changed projection'
	package_case A15-04 TestKeyringBounds
	package_case A15-05 'TestInputBounds TestMalformedRecords'
	package_case A15-06 TestRotation \
		's/p.keys = ring.keys$/p.keys = ring.keys[:min(1, len(ring.keys))]/' 'retained key did not verify'
	if check "$tree" ecd/redact 'TestStoreVectors TestMaskFallback TestPolicySnapshot TestKeyringBounds TestInputBounds TestMalformedRecords TestRotation ExampleStoreProjector_Matches'; then
		echo "package clean rerun=true"
	else
		echo "package clean rerun=false"
		bad=$((bad + 1))
	fi
	echo "package rows $n bad $bad cnm $cnm"
fi

# Each stand starts with an untouched copy of the archived MX Code pin.
# Reusing the scratch pathname permits Go's build cache to reuse object files.
app=$scratch/mx-code
hook=services/webhook
route=modules/web/routing
prepare() (
	rm -rf "$app" || exit 1
	cp -R "$inputs/mx-code" "$app" || exit 1
	chmod -R u+w "$app" || exit 1
	cd "$app" || exit 1
	cp "$fixtures/history_test.go" "$hook/zz_rung5_history_test.go" || exit 1
	cp "$fixtures/uri_test.go" "$route/zz_rung5_uri_test.go" || exit 1
	echoMod=code.jonnify.com/mx-echo/v7
	replace=
	if [ "$1" = local ]; then
		replace=$tree
		go mod edit -replace="$echoMod=$tree" || exit 1
	fi
	grep -Fxq 'replace github.com/hashicorp/go-version => github.com/6543/go-version v1.3.1' go.mod || exit 1
	selection=$(go list -m -f '{{.Version}}|{{if .Replace}}{{.Replace.Path}}{{end}}' "$echoMod") || exit 1
	[ "$selection" = "v7.0.3-0.20261207023544-e40174fbc549|$replace" ]
)

controls() {
	hook_ok=false route_ok=false
	start=$(date +%s)
	if ! prepare "$1" >"$scratch/setup.log" 2>&1; then
		row FAIL "MX-$1-$2" "stand setup"
		return
	fi
	for pkg in "$hook" "$route"; do
		start=$(date +%s)
		case $pkg in
			"$hook") names='TestWebhookDeliverAuthorizationHeader TestRung5DeliveryHistory' ;;
			"$route") names='TestRedactRequestURI TestRung5Query TestRung5Manifest' ;;
		esac
		if check "$app" "$pkg" "$names"; then
			if [ "$pkg" = "$hook" ]; then hook_ok=true; else route_ok=true; fi
			row PASS "MX-$1-$2-${pkg##*/}" "$names"
		else
			row FAIL "MX-$1-$2-${pkg##*/}" "$names"
		fi
	done
}

# fault ID PACKAGE FILE SED TEST DIAGNOSTIC. Only the affected test runs.
fault() {
	start=$(date +%s)
	if prepare local >"$scratch/setup.log" 2>&1 && edit "$app/$2/$3" "$4" && check "$app" "$2" "$5" "$6"; then
		row KILLED "MX-local-$1" "$5 $6"
	else
		row SURVIVED "MX-local-$1" "$5 $6"
	fi
}

if [ "$lane" != package ]; then
	export CGO_ENABLED=1
	before=$bad count=$n
	if [ ! -f "$inputs/mx-code/go.mod" ] || [ ! -d "$inputs/gomod" ] || ! command -v git >/dev/null; then
		start=$(date +%s)
		row CNM MX-controls "offline inputs or Git missing"
	else
		controls published control
		controls local control
		if "$hook_ok"; then
			fault update "$hook" deliver.go 's/webhook_model.UpdateHookTask(ctx, t)/error(nil)/' \
				TestRung5DeliveryHistory 'history update missing'
			fault gitlab "$hook" deliver.go 's/Headers\[k\] = "\*\*\*\*\*\*"/Headers[k] = strings.Join(vals, ",")/' \
				TestRung5DeliveryHistory 'history GitLab mask mismatch'
			fault authorization "$hook" deliver.go 's/Headers\["Authorization"\] = redacted/Headers["Authorization"] = authorization/' \
				TestRung5DeliveryHistory 'history authorization mask mismatch'
		fi
		if "$route_ok"; then
			fault query "$route" logger.go 's/if secretQueryParams\[/if false \&\& secretQueryParams[/' \
				TestRung5Query 'query mask mismatch'
			fault manifest "$route" logger.go '/path = secretPathSegment.ReplaceAllString/d' \
				TestRung5Manifest 'manifest mask mismatch'
		fi
		controls local rerun
	fi
	echo "consumer rows $((n - count)) bad $((bad - before)) cnm $cnm"
fi
echo "rows $n bad $bad cnm $cnm"
[ "$bad" = 0 ] && [ "$cnm" = 0 ]
