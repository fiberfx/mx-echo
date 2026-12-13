#!/bin/sh
# lockstep.sh: the version gate of MX Echo. Every place that carries the version must carry the same one, or the
# command (and the mx job `lockstep`) fails before any tag.
#
# Usage: sh rows/lockstep.sh [--shell DIR] [ROOT]
#   ROOT   the module's folder; defaults to the folder above rows/, so the gate can be pointed at a copy
#   --shell DIR   the shell app (relative to the current folder), e.g. ../mercury/apps/mx-echo-shell
#
# Sources, one line each (a leading v is ignored when comparing, the value is printed as found):
#   version.go   the Version constant of ROOT
#   go.mod       every go.mod below ROOT (not ROOT/go.mod) of a released module (path under code.jonnify.com/mx-echo/)
#                that requires the root module: the version it requires; an example or other unreleased module is
#                listed and skipped, so it moves to a release only after that release is published; a
#                pseudo-version built above the release (vX.Y.(Z+1)-0.<14 digits>-<12 hex> above X.Y.Z), the commit after
#                the release that the registry publishes, agrees too; any other version differs
#   shell        DIR/tools/mx-echo.pin, and every `<!-- mx-echo-label: vX.Y.Z -->` line in DIR/public/content/**/*.md
#                (the label form is this rung's decision; rung 4 adopts or corrects it). Without the pin file the
#                shell is "not checked", never "agrees".
# Exit: 0 all equal (last line `lockstep: ok VERSION`), 1 a difference (`lockstep: FAIL`), 2 usage or read error.
# The gate only reads; it writes nothing in ROOT or DIR.

rootmod=code.jonnify.com/mx-echo/v7
shell=
root=
while [ $# -gt 0 ]; do
	case $1 in
	--shell)
		[ $# -ge 2 ] || { echo "lockstep: --shell needs a folder" >&2; exit 2; }
		shell=$2
		shift 2 ;;
	-*)
		echo "usage: sh rows/lockstep.sh [--shell DIR] [ROOT]" >&2
		exit 2 ;;
	*)
		[ -z "$root" ] || { echo "lockstep: one ROOT only" >&2; exit 2; }
		root=$1
		shift ;;
	esac
done
if [ -z "$root" ]; then
	root=$(cd "$(dirname "$0")/.." && pwd) || exit 2
else
	arg=$root; root=$(cd "$arg" 2>/dev/null && pwd) || { echo "lockstep: ROOT is not a folder: $arg" >&2; exit 2; }
fi

fails=0
shell_gates=0

# pseudo_base V: the release X.Y.Z that the pseudo-version V (no leading v) builds on, X.Y.(Z+1)-0.<time>-<hash>;
# nothing (exit 1) when V has another form.
pseudo_base() {
	printf '%s\n' "$1" | grep -Eq '^[0-9]+\.[0-9]+\.[1-9][0-9]*-0\.[0-9]{14}-[0-9a-f]{12}$' || return 1
	printf '%s\n' "$1" | awk -F'[.-]' '{ printf "%d.%d.%d\n", $1, $2, $3 - 1 }'
}

# mismatch FILE VALUE: one difference against version.go.
mismatch() {
	printf 'lockstep: MISMATCH %s: %s != version.go: %s\n' "$1" "$2" "$ver"
	fails=$((fails + 1))
}

# shell_mismatch FILE VALUE: a difference in the shell; it fails the gate only while shell_gates is 1.
shell_mismatch() {
	if [ "$shell_gates" = 1 ]; then
		mismatch "$1" "$2"
	else
		printf 'lockstep: note %s: %s (shell does not gate)\n' "$1" "$2"
	fi
}

# 1. version.go
ver=
[ -f "$root/version.go" ] && ver=$(sed -n 's/^[[:space:]]*Version[[:space:]]*=[[:space:]]*"\([^"]*\)".*/\1/p' "$root/version.go" | head -n 1)
if [ -z "$ver" ]; then
	echo "lockstep: no Version constant in $root/version.go" >&2
	exit 2
fi
printf 'version.go: %s\n' "$ver"
want=${ver#v}

# 2. nested go.mod files
nested=
nested=$(find "$root" -name go.mod -type f ! -path "$root/go.mod" ! -path '*/.git/*' | sort) # plant:R1-01p
while IFS= read -r f; do
	[ -n "$f" ] || continue
	name=${f#"$root"/}
	got=$(awk -v mod="$rootmod" '
		{ sub(/\/\/.*/, "") }
		$1 == "require" && $2 == "(" { inblock = 1; next }
		inblock && $1 == ")" { inblock = 0; next }
		$1 == "require" && $2 == mod { print $3; exit }
		inblock && $1 == mod { print $2; exit }
	' "$f")
	if [ -z "$got" ]; then
		printf '%s: does not require the root (not a source)\n' "$name"
		continue
	fi
	path=$(awk '$1 == "module" { print $2; exit }' "$f" | tr -d '"')
	case $path in
	"${rootmod%/v*}"/*) ;;
	*)
		printf '%s: %s is not released here (not a source, requires %s)\n' "$name" "$path" "$got"
		continue ;;
	esac
	printf '%s: %s\n' "$name" "$got"
	if [ "${got#v}" != "$want" ] && [ "$(pseudo_base "${got#v}")" != "$want" ]; then
		mismatch "$name" "$got"
	fi
done <<EOT
$nested
EOT

# 3. the shell: the pin and the labels of its content
pinfile=
[ -n "$shell" ] && pinfile=$shell/tools/mx-echo.pin
if [ -z "$shell" ]; then
	echo "shell: not checked (no --shell)"
elif [ ! -f "$pinfile" ]; then
	echo "shell: not checked (no $pinfile)"
else
	shell_gates=1 # plant:R1-03p
	pin=$(sed -e 's/[[:space:]]//g' -e '/^$/d' "$pinfile" | head -n 1)
	printf 'shell pin %s: %s\n' "$pinfile" "${pin:-(empty)}"
	[ "${pin#v}" = "$want" ] || shell_mismatch "$pinfile" "${pin:-(empty)}"
	content=$shell/public/content
	files=
	[ -d "$content" ] && files=$(find "$content" -name '*.md' -type f | sort)
	labels=0
	agree=0
	while IFS= read -r f; do
		[ -n "$f" ] || continue
		found=$(sed -n 's/.*<!-- mx-echo-label: *\([^ ]*\) *-->.*/\1/p' "$f")
		while IFS= read -r lab; do
			[ -n "$lab" ] || continue
			labels=$((labels + 1))
			if [ "${lab#v}" = "$want" ]; then
				agree=$((agree + 1))
			else
				printf 'shell label %s: %s\n' "$f" "$lab"
				shell_mismatch "$f" "$lab"
			fi
		done <<EOT
$found
EOT
	done <<EOT
$files
EOT
	if [ "$labels" -eq 0 ]; then
		printf 'shell label: none found in %s\n' "$content"
		shell_mismatch "$content" "label absent"
	else
		printf 'shell label: %s of %s agree with version.go\n' "$agree" "$labels"
	fi
fi

if [ "$fails" -gt 0 ]; then
	echo "lockstep: FAIL"
	exit 1
fi
echo "lockstep: ok $ver"
