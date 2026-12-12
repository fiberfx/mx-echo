#!/bin/sh
# fibervisor-fv.rows.sh: the rows of MXB-296, car B of the MX Echo x MX Code lane: examples/reference under a real fv. MXB-291
# proved the reference's drain with fv's variables set by hand; here `fv run` sets them and the rows read what fv recorded.
# The fv is the Linux x86_64 build of fv 0.1.0 (mx 13fbe6da), pinned by sha256 below. It runs in the row container on
# ecd-120 (heavy), from /Users/jonny/dev/ecd, with the tree at /w (no .git) and the inputs at /w/inputs (each --in folder keeps
# its own name; the binary is the file inside fv-pin, never an --in of its own, which mxrc would unpack as a tar):
#   scripts/mxrc/mxrc run heavy --name rail-mx-echo-int --cpus 2 --deadline 15m --tree REV:/Users/jonny/dev/ecd/temp.local/echo-int/296/mx-echo \
#     --in /Users/jonny/dev/ecd/temp.local/mxb229/fv-pin --in /Users/jonny/dev/ecd/temp.local/echo-int/296/gomod -- sh rows/fibervisor-fv.rows.sh
# and on a tree that does not hold this file (the control c6f420e, MXB-287's commit, the parent of MXB-291's 13f7329, which has
# no DrainFor), with the script from the worktree as an input:
#   scripts/mxrc/mxrc run heavy --name rail-mx-echo-int --cpus 2 --deadline 15m --tree c6f420e:/Users/jonny/dev/ecd/mx-echo \
#     --in <worktree>/rows --in .../fv-pin --in .../gomod -- env MX_ECHO_TREE=/w sh /w/inputs/rows/fibervisor-fv.rows.sh
# The gomod folder is a file module proxy staged with rows/gomod-stage.sh from the tree's go.sum. The container is offline: the
# script does no network call. Go runs with GOWORK=off GOTOOLCHAIN=local from that proxy, HOME, GOPATH and GOCACHE in the
# scratch folder (mktemp -d, removed at exit). It needs Linux x86_64 and go, sha256sum, tar, awk, sed and grep; no python, no jq, no
# curl: what sh cannot do (an HTTP request, a request held open, JSON) is done by a small Go program written to the scratch
# folder, which uses the standard library only. It never writes in the tree: the plant is made in a copy.
#
# The pin. FV defaults to the pinned file in the inputs; FV_SHA256 defaults to the pinned sum (the constant PIN_SHA256, which
# FV_SHA256 may override, set but empty included). Before anything runs the script checks FV and prints the sum it verified;
# a missing, unreadable or non-executable FV, an empty sum or a sum that does not match, a host that is not Linux x86_64, and an fv
# that does not run, end with one "STOP:" line and exit 2 (could not measure), before any ROW line.
#
# Each row runs the reference (built with go build -o, as fv watches the group leader, never go run) as `fv run` leaf, in a state
# folder of its own (FV_STATE), fv's stdout and stderr in files. The observation lines are the lines of fv's stderr that start
# with "{": the reference writes one per request there, after fv's own "fv: ..." lines. fv's reads are `fv tree --json`.
#
# Rows, each "ROW PASS|FAIL|KILLED|SURVIVED|CNM <id> <name> (<s>s)"; a plant is "KILLED" when its fault turns its row red and
# "SURVIVED" (bad) otherwise:
#   R1   good       fv run --grace 4000: three requests (GET /api/healthz, PUT and GET /api/responses/k1) give three observation
#                   lines; their attempt, trace and attempt_node equal the path, trace and id of the one attempt node of fv tree --json,
#                   each non-empty and in fv's shape (q<20 hex>/run/a1, 32 hex, 16 hex)
#                                                plant R1p: one line's attempt_node changed to another value in fv's shape
#   R2   good       fv stop last exits 0, fv run exits 0, the attempt is stopped (not ok) with exit code 0 and no signal
#   R3   violating  fv run --grace 1000 (a fresh state), a request held open (PUT with Expect: 100-continue, until "HTTP/1.1 100"),
#                   fv stop last without --grace: fv stop exits 0, and the attempt is stopped with exit code 2 and no signal: the
#                   reference ended its drain (500 ms: DrainFor of 3 s at a grace of 1000) before fv's SIGKILL at 1000 ms. The row line
#                   prints the code, the signal and the milliseconds fv stop took. Without the hold the row is CNM, never PASS
#                                                plant R3p: GracefulTimeout: sup.DrainFor(grace) becomes GracefulTimeout: grace in a
#                                                copy; KILLED only when fv SIGKILLs it (code null, signal 9); CNM on a tree that has
#                                                no DrainFor (the control c6f420e is the plant itself)
# The control c6f420e reports R1 PASS, R2 PASS and R3 FAIL with "exit code null, signal 9" (the reference drains 3 s, fv kills at 1 s).
# The last line is "rows N bad B cnm C" (N row lines, B = FAIL + SURVIVED, C = CNM). Exit 1 when B > 0, else 2 when C > 0 (could not
# measure, never 0), else 0.
# Env: MX_ECHO_TREE (default /w; the folder above rows/ when /w holds no tree); MX_ECHO_INPUTS (default /w/inputs): its gomod
# folder is the module proxy; FV (default /w/inputs/fv-pin/<the pinned file>); FV_SHA256 (default the pin).
set -u
WT=${MX_ECHO_TREE:-/w}
[ -n "${MX_ECHO_TREE:-}" ] || [ -f "$WT/go.mod" ] || WT=$(dirname "$0")/..
WT=$(cd "$WT" && pwd) || { echo "STOP: no tree at $WT"; exit 2; }
[ -f "$WT/go.mod" ] && [ -f "$WT/examples/reference/main.go" ] || { echo "STOP: $WT holds no go.mod and examples/reference"; exit 2; }
I=${MX_ECHO_INPUTS:-/w/inputs}

# ---- the pin: before anything runs ------------------------------------------------------------------------------------
PIN_NAME=fv-0.1.0-x86_64-unknown-linux-gnu-2d8c1cd6d92da95b70c98c4111801797c61a2f3c17702f9be6ec0fdaf1ea4130
PIN_SHA256=2d8c1cd6d92da95b70c98c4111801797c61a2f3c17702f9be6ec0fdaf1ea4130
FV=${FV:-$I/fv-pin/$PIN_NAME}
SUM=${FV_SHA256-$PIN_SHA256}
[ "$(uname -s)" = Linux ] && [ "$(uname -m)" = x86_64 ] || { echo "STOP: the pinned fv is a Linux x86_64 build; this host is $(uname -sm)"; exit 2; }
command -v sha256sum >/dev/null 2>&1 || { echo "STOP: no sha256sum on PATH, the pin cannot be checked"; exit 2; }
[ -n "$SUM" ] || { echo "STOP: FV_SHA256 is empty, there is no sum to check $FV against"; exit 2; }
[ -f "$FV" ] && [ -r "$FV" ] || { echo "STOP: no readable file at FV=$FV"; exit 2; }
[ -x "$FV" ] || { echo "STOP: FV=$FV is not executable"; exit 2; }
HAVE=$(sha256sum "$FV" | awk '{print $1}')
[ "$HAVE" = "$SUM" ] || { echo "STOP: the sha256 of $FV is $HAVE, not the pinned $SUM"; exit 2; }
echo "pin: $FV sha256 $HAVE equals the pin, $(wc -c <"$FV") bytes"

for t in go tar awk sed grep mktemp sleep date kill; do command -v $t >/dev/null 2>&1 || { echo "STOP: no $t on PATH"; exit 2; }; done
[ -d "$I/gomod" ] || { echo "STOP: no module proxy at $I/gomod (stage it with rows/gomod-stage.sh)"; exit 2; }
FVVER=$("$FV" version 2>&1) || { echo "STOP: the pinned fv does not run here: $FVVER"; exit 2; }
S=$(mktemp -d) || exit 2
PIDS=
trap 'for p in $PIDS; do kill "$p" 2>/dev/null; done; chmod -R u+w "$S" 2>/dev/null; rm -rf "$S"' EXIT
trap 'exit 1' HUP INT TERM
mkdir -p "$S/home" "$S/gopath" "$S/gocache" "$S/probe"
export HOME=$S/home GOPATH=$S/gopath GOCACHE=$S/gocache
export GOWORK=off GOTOOLCHAIN=local GOSUMDB=off GOPRIVATE= GONOSUMDB= GONOPROXY= GOPROXY="file://$I/gomod" GOFLAGS=-modcacherw CGO_ENABLED=0
# nothing of an enclosing fv, a COR or a lease reaches the rows: fv names every call from what it finds
unset TRACEPARENT FV_PATH FV_TRACE FV_GRACE_MS X_CORRELATION_ID EID_LEASE

# the helper: standard library only, one binary, four commands
cat >"$S/probe/go.mod" <<'EOF'
module probe

go 1.21
EOF
cat >"$S/probe/main.go" <<'EOF'
// Command probe is the helper of rows/fibervisor-fv.rows.sh.
//
//	probe req METHOD ADDR PATH [BODY]  one request; prints status=N
//	probe hold ADDR                    opens a save whose body never arrives; prints held once the service asked for it,
//	                                   then waits until the service closes the connection
//	probe attempt TREEFILE             the one attempt node of `fv tree --json`: path, trace, id, state, code, signal
//	probe lines ERRFILE                the observation lines (those that start with "{"): their count and values
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: probe req|hold|attempt|lines ARGS")
		os.Exit(2)
	}
	var err error
	switch args := os.Args[2:]; os.Args[1] {
	case "req":
		err = req(args)
	case "hold":
		err = hold(args)
	case "attempt":
		err = attempt(args)
	case "lines":
		err = lines(args)
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "probe:", err)
		os.Exit(1)
	}
}

func req(a []string) error {
	if len(a) < 3 {
		return errors.New("usage: req METHOD ADDR PATH [BODY]")
	}
	var body io.Reader
	if len(a) > 3 {
		body = strings.NewReader(a[3])
	}
	r, err := http.NewRequest(a[0], "http://"+a[1]+a[2], body)
	if err != nil {
		return err
	}
	c := http.Client{Timeout: 10 * time.Second}
	resp, err := c.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	fmt.Println("status=" + strconv.Itoa(resp.StatusCode))
	return nil
}

func hold(a []string) error {
	if len(a) != 1 {
		return errors.New("usage: hold ADDR")
	}
	conn, err := net.DialTimeout("tcp", a[0], 10*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(90 * time.Second)); err != nil {
		return err
	}
	const head = "PUT /api/responses/slow HTTP/1.1\r\nHost: 127.0.0.1\r\nContent-Length: 5\r\nExpect: 100-continue\r\n\r\n"
	if _, err := io.WriteString(conn, head); err != nil {
		return err
	}
	rd := bufio.NewReader(conn)
	interim, err := rd.ReadString('\n')
	if err != nil || !strings.HasPrefix(interim, "HTTP/1.1 100") {
		return fmt.Errorf("the service did not ask for the body: %q, %v", interim, err)
	}
	fmt.Println("held")
	_, _ = io.Copy(io.Discard, rd)
	return nil
}

func attempt(a []string) error {
	if len(a) != 1 {
		return errors.New("usage: attempt TREEFILE")
	}
	f, err := os.Open(a[0])
	if err != nil {
		return err
	}
	defer f.Close()
	type node struct {
		Kind, Path, ID, Trace, State string
		Facts                        map[string]json.RawMessage
	}
	var found []node
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var n node
		if err := json.Unmarshal([]byte(line), &n); err != nil {
			return fmt.Errorf("a line of the tree is not JSON: %v", err)
		}
		if n.Kind == "attempt" {
			found = append(found, n)
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if len(found) != 1 {
		return fmt.Errorf("the tree has %d attempt nodes, not 1", len(found))
	}
	n := found[0]
	fact := func(k string) string {
		if v, ok := n.Facts[k]; ok {
			return string(v)
		}
		return "absent"
	}
	fmt.Printf("path=%s\ntrace=%s\nid=%s\nstate=%s\ncode=%s\nsignal=%s\n", n.Path, n.Trace, n.ID, n.State, fact("code"), fact("signal"))
	return nil
}

func lines(a []string) error {
	if len(a) != 1 {
		return errors.New("usage: lines ERRFILE")
	}
	f, err := os.Open(a[0])
	if err != nil {
		return err
	}
	defer f.Close()
	seen := map[string]map[string]bool{"attempt": {}, "trace": {}, "attempt_node": {}}
	count := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if !strings.HasPrefix(sc.Text(), "{") {
			continue
		}
		var o map[string]any
		if err := json.Unmarshal(sc.Bytes(), &o); err != nil {
			return fmt.Errorf("an observation line is not JSON: %v", err)
		}
		count++
		for k, set := range seen {
			s, _ := o[k].(string)
			set[s] = true
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	fmt.Printf("lines=%d\n", count)
	for _, k := range []string{"attempt", "trace", "attempt_node"} {
		var vs []string
		for v := range seen[k] {
			vs = append(vs, v)
		}
		sort.Strings(vs)
		fmt.Printf("%s=%s\n", k, strings.Join(vs, ","))
	}
	return nil
}
EOF
(cd "$S/probe" && go build -o "$S/probe.bin" .) >"$S/probe.log" 2>&1 || { sed 's/^/    /' "$S/probe.log" | head -n 10; echo "STOP: could not build the helper"; exit 2; }
PROBE=$S/probe.bin
REF=$S/reference
(cd "$WT" && go build -o "$REF" ./examples/reference) >"$S/build.log" 2>&1 || { sed 's/^/    /' "$S/build.log" | head -n 10; echo "STOP: could not build examples/reference in $WT"; exit 2; }
n=0 bad=0 cnm=0
echo "fvrows: tree $WT; $(uname -sm); $(go version); $FVVER; GOPROXY=$GOPROXY; $(date -u +%Y-%m-%dT%H:%M:%SZ)"

# row VERDICT ID NAME START: one line, counted
row() {
	n=$((n + 1))
	case $1 in FAIL | SURVIVED) bad=$((bad + 1)) ;; CNM) cnm=$((cnm + 1)) ;; esac
	echo "ROW $1 $2 $3 ($(($(date +%s) - $4))s)"
}
# ms: the clock in milliseconds
ms() { echo $(($(date +%s%N) / 1000000)); }
# waitfor SECONDS CMD...: run CMD every 0.1 s until it succeeds; fails when SECONDS pass first
waitfor() {
	wt_end=$(($(ms) + $1 * 1000))
	shift
	while ! "$@"; do
		[ "$(ms)" -lt "$wt_end" ] || return 1
		sleep 0.1
	done
}
# gone PID: the process has ended (a zombie of this shell has)
gone() { [ ! -d "/proc/$1" ] || grep -q '^State:[[:space:]]*Z' "/proc/$1/status" 2>/dev/null; }
# addr_of FILE: the service's first line when it is an address; have_addr FILE: it is there
addr_of() { sed -n '1{/^127\.0\.0\.1:[0-9][0-9]*$/p;}' "$1"; }
have_addr() { [ -n "$(addr_of "$1")" ]; }
held() { grep -q '^held$' "$1" 2>/dev/null; }
# nlines FILE N: the file holds N observation lines
nlines() { [ "$(grep -c '^{' "$1" 2>/dev/null)" -ge "$2" ]; }
# kv FILE KEY: the value of KEY in a file of key=value lines
kv() { sed -n "s/^$2=//p" "$1"; }
# shape REGEX VALUE: VALUE matches REGEX
shape() { printf '%s\n' "$2" | grep -Eq "$1"; }
# verdict OK: PASS when OK is 0, else FAIL
verdict() { if [ "$1" = 0 ]; then echo PASS; else echo FAIL; fi; }
# launch DIR GRACE BIN: fv run --grace GRACE BIN in the state folder DIR/state, its output in DIR/out and DIR/err; RUNPID is the pid
launch() {
	mkdir -p "$1/state"
	FV_STATE=$1/state "$FV" run --grace "$2" -- "$3" -addr 127.0.0.1:0 >"$1/out" 2>"$1/err" &
	RUNPID=$!
	PIDS="$PIDS $RUNPID"
}
# fvdo DIR ARGS...: fv in the state folder DIR/state
fvdo() { d=$1; shift; FV_STATE=$d/state "$FV" "$@"; }
# readtree DIR: fv tree --json into DIR/tree.json, its attempt into DIR/attempt.kv; fails when the tree has not one attempt
readtree() {
	fvdo "$1" tree --json >"$1/tree.json" 2>"$1/tree.err" && "$PROBE" attempt "$1/tree.json" >"$1/attempt.kv" 2>"$1/attempt.err"
}
# ended DIR: wait for fv run to end (25 s), then RUNRC is its exit status; else it is killed and RUNRC is 137
ended() {
	if waitfor 25 gone "$RUNPID"; then
		wait "$RUNPID"
		RUNRC=$?
	else
		kill -9 "$RUNPID" 2>/dev/null
		wait "$RUNPID" 2>/dev/null
		RUNRC=137
		echo "    fv run did not end within 25 s of the stop: killed"
	fi
}
# abandon: end the run and the held request of a row that could not be measured
abandon() {
	for p in $RUNPID ${HPID:-}; do kill "$p" 2>/dev/null; done
	waitfor 10 gone "$RUNPID" || kill -9 "$RUNPID" 2>/dev/null
	wait "$RUNPID" 2>/dev/null
}
# agree TREEKV LINESKV: 0 when the observation lines name the attempt fv recorded, in fv's shapes (R1's check, and R1p's)
agree() {
	ag_p=$(kv "$1" path) ag_t=$(kv "$1" trace) ag_i=$(kv "$1" id)
	[ "$(kv "$2" lines)" = 3 ] &&
		shape '^q[0-9a-f]{20}/run/a1$' "$ag_p" && shape '^[0-9a-f]{32}$' "$ag_t" && shape '^[0-9a-f]{16}$' "$ag_i" &&
		[ "$(kv "$2" attempt)" = "$ag_p" ] && [ "$(kv "$2" trace)" = "$ag_t" ] && [ "$(kv "$2" attempt_node)" = "$ag_i" ]
}

# ---- R1 and R2: the reference under fv, then fv stop --------------------------------------------------------------------
s=$(date +%s)
d=$S/r12
launch "$d" 4000 "$REF"
if ! waitfor 20 have_addr "$d/out"; then
	echo "    the service announced no address within 20 s: $(head -c 300 "$d/err" | tr '\n' ' ')"
	abandon
	row CNM R1 "the service did not start under fv" "$s"
	row CNM R1p "no observation lines to change" "$s"
	row CNM R2 "the service did not start under fv" "$s"
else
	A=$(addr_of "$d/out")
	ok=0
	{
		"$PROBE" req GET "$A" /api/healthz &&
			"$PROBE" req PUT "$A" /api/responses/k1 v1 &&
			"$PROBE" req GET "$A" /api/responses/k1
	} >"$d/req.out" 2>"$d/req.err" || ok=1
	if [ $ok = 0 ] && waitfor 5 nlines "$d/err" 3 && readtree "$d" && "$PROBE" lines "$d/err" >"$d/lines.kv" 2>"$d/lines.err"; then
		echo "    requests: $(tr '\n' ' ' <"$d/req.out")at $A"
		echo "    tree:     path=$(kv "$d/attempt.kv" path) trace=$(kv "$d/attempt.kv" trace) id=$(kv "$d/attempt.kv" id)"
		echo "    observed: lines=$(kv "$d/lines.kv" lines) attempt=$(kv "$d/lines.kv" attempt) trace=$(kv "$d/lines.kv" trace) attempt_node=$(kv "$d/lines.kv" attempt_node)"
		agree "$d/attempt.kv" "$d/lines.kv"
		row "$(verdict $?)" R1 "the observation lines name the attempt, trace and node of the one attempt node of fv tree --json" "$s"
		# the plant: one line's attempt_node changed to another value in fv's shape must be refused by the same comparison
		sed '2s/"attempt_node":"[0-9a-f]\{16\}"/"attempt_node":"0123456789abcdef"/' "$d/err" >"$d/err.plant"
		if [ "$(cmp -s "$d/err" "$d/err.plant"; echo $?)" != 0 ] && "$PROBE" lines "$d/err.plant" >"$d/lines.plant.kv" 2>/dev/null; then
			if agree "$d/attempt.kv" "$d/lines.plant.kv"; then v=SURVIVED; else v=KILLED; fi
			row $v R1p "one observation line's attempt_node changed to another value in fv's shape" "$s"
		else
			row CNM R1p "the second observation line could not be changed" "$s"
		fi
	else
		echo "    could not read the three requests, the tree or the observation lines: $(cat "$d/req.err" "$d/lines.err" "$d/attempt.err" "$d/tree.err" 2>/dev/null | head -c 300 | tr '\n' ' ')"
		row CNM R1 "the attribution could not be read" "$s"
		row CNM R1p "no observation lines to change" "$s"
	fi
	# R2: the stop of the same run, no hold, no grace of its own
	s=$(date +%s)
	fvdo "$d" stop last >"$d/stop.out" 2>&1
	STOPRC=$?
	ended "$d"
	if readtree "$d"; then
		st=$(kv "$d/attempt.kv" state) code=$(kv "$d/attempt.kv" code) sg=$(kv "$d/attempt.kv" signal)
		echo "    $(tail -n 1 "$d/stop.out")"
		[ "$STOPRC" = 0 ] && [ "$RUNRC" = 0 ] && [ "$st" = stopped ] && [ "$code" = 0 ] && [ "$sg" = null ]
		row "$(verdict $?)" R2 "fv stop last exits 0, fv run exits 0, the attempt is stopped with exit code 0 and no signal (stop $STOPRC, run $RUNRC, state $st, code $code, signal $sg)" "$s"
	else
		row CNM R2 "the attempt could not be read after the stop: $(cat "$d/attempt.err" "$d/tree.err" 2>/dev/null | head -c 200 | tr '\n' ' ')" "$s"
	fi
fi

# ---- R3: a grace shorter than the drain, a request held open --------------------------------------------------------------
# r3 DIR BIN: sets R3 (PASS, FAIL or CNM), R3_CODE, R3_SIGNAL and R3_WHY, the observation in one line
r3() {
	d=$S/$1
	R3=CNM R3_CODE= R3_SIGNAL= R3_WHY=
	HPID=
	launch "$d" 1000 "$2"
	if ! waitfor 20 have_addr "$d/out"; then
		R3_WHY="the service announced no address within 20 s: $(head -c 200 "$d/err" | tr '\n' ' ')"
		abandon
		return
	fi
	"$PROBE" hold "$(addr_of "$d/out")" >"$d/hold.out" 2>"$d/hold.err" &
	HPID=$!
	PIDS="$PIDS $HPID"
	if ! waitfor 15 held "$d/hold.out"; then
		R3_WHY="the request was not held open ($(head -c 200 "$d/hold.err" | tr '\n' ' ')): no stop was sent"
		abandon
		return
	fi
	t0=$(ms)
	fvdo "$d" stop last >"$d/stop.out" 2>&1
	STOPRC=$?
	t1=$(ms)
	ended "$d"
	kill "$HPID" 2>/dev/null
	if ! readtree "$d"; then
		R3_WHY="the attempt could not be read after the stop: $(cat "$d/attempt.err" "$d/tree.err" 2>/dev/null | head -c 200 | tr '\n' ' ')"
		return
	fi
	st=$(kv "$d/attempt.kv" state) R3_CODE=$(kv "$d/attempt.kv" code) R3_SIGNAL=$(kv "$d/attempt.kv" signal)
	R3_WHY="fv stop exit $STOPRC after $((t1 - t0)) ms, fv run exit $RUNRC, attempt $st: exit code $R3_CODE, signal $R3_SIGNAL"
	if [ "$STOPRC" = 0 ] && [ "$st" = stopped ] && [ "$R3_CODE" = 2 ] && [ "$R3_SIGNAL" = null ]; then R3=PASS; else R3=FAIL; fi
}

s=$(date +%s)
r3 r3 "$REF"
echo "    $(tail -n 1 "$S/r3/stop.out" 2>/dev/null)"
row $R3 R3 "a stop under --grace 1000 with a request held open ends the reference by itself, before fv's kill: $R3_WHY" "$s"

# ---- R3p: the plant, DrainFor removed from GracefulTimeout in a copy --------------------------------------------------------
s=$(date +%s)
PL=$S/plant
F=$PL/examples/reference/main.go
mkdir -p "$PL" && (cd "$WT" && tar -cf - --exclude=./inputs --exclude=./.git .) | tar -xf - -C "$PL" || { echo "STOP: could not copy $WT"; exit 2; }
if [ "$(grep -c 'GracefulTimeout: sup\.DrainFor(grace),' "$F")" = 1 ]; then
	sed 's/GracefulTimeout: sup\.DrainFor(grace),/GracefulTimeout: grace,/' "$F" >"$F.new" && mv "$F.new" "$F"
	if [ "$(grep -c 'GracefulTimeout: grace,' "$F")" != 1 ]; then
		row CNM R3p "the plant did not change GracefulTimeout" "$s"
	elif ! (cd "$PL" && go build -o "$S/reference-plant" ./examples/reference) >"$S/plant.log" 2>&1; then
		sed 's/^/    /' "$S/plant.log" | head -n 10
		row CNM R3p "the planted reference did not build" "$s"
	else
		r3 r3p "$S/reference-plant"
		if [ "$R3" = FAIL ] && [ "$R3_CODE" = null ] && [ "$R3_SIGNAL" = 9 ]; then v=KILLED
		elif [ "$R3" = PASS ]; then v=SURVIVED
		else v=CNM; fi
		row $v R3p "the reference without DrainFor in its GracefulTimeout is killed by fv under R3's stop (a SIGKILL, code null, signal 9): $R3_WHY" "$s"
	fi
elif [ "$(grep -c 'GracefulTimeout: grace,' "$F")" = 1 ]; then
	row CNM R3p "this tree has no DrainFor in GracefulTimeout: the tree is the plant" "$s"
else
	row CNM R3p "GracefulTimeout is not in examples/reference/main.go exactly once" "$s"
fi

echo "rows $n bad $bad cnm $cnm"
[ $bad = 0 ] || exit 1
[ $cnm = 0 ] || exit 2
exit 0
