#!/bin/sh
# mx-echo.rows.sh: the rows of MX Echo (code.jonnify.com/mx-echo/v7, Go 1.27.4), for flow:row-container and for m5.
#
# In the row container it starts in /w, where the tree of the revision is unpacked, and its exit status is the result. The
# container is offline: the Go toolchain comes with the image (mx-trafikist-toolchain:go1.27.4-rust1.100.0-r2; ecd-fiberfx-worker
# images carry Go 1.26 and neither testify nor x/net, so they cannot build this module) and the module graph comes from
# the inputs folder, a file:// module proxy at go.sum's pins: /w/inputs/gomod (staged by echo-stand, see STAGED.txt).
#
# It also runs on m5 (macOS: BSD sed, tar and grep, no /w). The environment says where:
#   MX_ECHO_TREE     the tree (default /w)
#   MX_ECHO_INPUTS   the inputs folder (default /w/inputs); its gomod folder is the module proxy. When that does not exist,
#                    rows/gomod-stage.sh stages it from the host's module cache (copy only, no network) before HOME and
#                    GOPATH change; when it exists (the container, or an earlier script of the same caller) it is used as is
#   MX_ECHO_GOCACHE  the Go build cache (default: a folder of the scratch folder), so one caller shares one cache across
#                    this script and rows/ownerstore.rows.sh
#   ROWS             the row keys to run, space separated (default: all). A key is the first word of a row below.
#                    With ROWS=module-jobs the script needs no Go and stages no proxy
# Every temporary file lives in one folder made by mktemp -d and removed at exit; HOME, GOPATH and GOCACHE are inside it.
#
# Rows, each "ROW PASS|FAIL name (seconds)":
#   modules      go mod download from the proxy
#   gofmt        gofmt -l of reqid and fibervisor is empty
#   vet          go vet ./...
#   test         go test -count=1 ./...
#   race         go test -race -count=1 ./reqid/... ./fibervisor/...
#   purity       reqid's purity test passes, its dependencies hold none of os, log, log/slog, net, fmt, and its
#                non-test files read no clock, environment, process id or random source
#   conformance  the Ecd ID vectors (reqid/testdata/eid) are read both ways, every invalid row is refused with its reason
#   legacy-free  no file of the tree names the removed id scheme (its package, its text form, its radix or its encoder)
#                outside CHANGELOG.md and the vendored registry copy reqid/testdata/eid/systems.tsv (which names retired brd by its old
#                name); the pattern is built from pieces so that this file does not name it
#   cor-systems  a COR is accepted only from a detached-class system or from a registered system with a live cor row (today
#                mxe): ecd and brd are refused, mxe and detached are accepted, and the compiled set equals the one derived
#                from the vendored registry (reqid/testdata/eid/systems.tsv, kinds.tsv), and a minter on an emq lease mints no COR
#   read-correlation  ReadCorrelation gives the COR, its carrier and a reason for each carrier (ok, absent, escape, each strict-parse
#                refusal, cor-kind, cor-system) without allocating, and CorrelationOf is its Correlation; every row of the
#                vector table reqid/testdata/correlation/correlation_of.tsv holds
#   module-path  no file of the tree names the previous major's module path, outside CHANGELOG.md and ROADMAP.md's v6.1.0
#                line; a copy with one import put back to it turns the scan red (both cases are printed)
#   mutant-pad   a copy whose pad check is wrong (last&3 becomes last&2) turns TestEIDVectorsInvalid red
#   mutant-count a copy whose minter does not count (count = m.count + 1 becomes count = 0) turns TestEIDVectorsMint red
#   mutant-cor   a copy whose COR system check accepts every system (if system.Class() == Detached becomes if true) turns
#                TestEcdCorRefused red
#   mutant-reason  a copy whose ReadCorrelation names a refused system another reason (return EID{}, ReasonCorSystem becomes
#                return EID{}, ReasonCorKind) turns TestReadCorrelation red
#   mutant-mint-cor  a copy whose Minter.Correlation skips the COR system check (err != nil || !checkCorrelation(id) becomes
#                err != nil) turns TestMinterCorRefused red
#   mutant-old-draw  a copy whose detached draw is the one before v7.0.1 (the code is the draw's low 15 bits, kept only
#                when it is detached) turns TestDetachedDrawLastAccepted red
#   store-name   no file outside CHANGELOG.md spells the store contract's old name; a copy with one line put back turns
#                the scan red (both cases are printed)
#   module-jobs  every module folder other than the root has its five jobs in mx.yml, each a step of its workflow: lint,
#                vet, race and tidy of workflow check, test of workflow modules (go -C FOLDER ..., and for lint
#                cd FOLDER && golangci-lint); and no job names a folder that holds no go.mod. A module folder is a folder
#                that holds a go.mod, found by find, relative to the root; a path with a component .git, vendor, testdata,
#                or one that starts with _ or ".", is not one (Go's ./... skips it; a go.mod there is a fixture)
# Exit 0 only when every row passed.
set -u
TREE=${MX_ECHO_TREE:-/w}
I=${MX_ECHO_INPUTS:-/w/inputs}
ROWS=${ROWS:-}
export COPYFILE_DISABLE=1 # macOS tar: no ._ files in a copy
cd "$TREE" || exit 2
T=$(mktemp -d) || exit 2
trap 'chmod -R u+w "$T" 2>/dev/null; rm -rf "$T"' EXIT
trap 'exit 1' HUP INT TERM

# want KEY: this row is to run
want() { [ -z "$ROWS" ] || case " $ROWS " in *" $1 "*) return 0 ;; *) return 1 ;; esac; }
# needgo: some wanted row runs Go (the three scans and module-jobs do not)
needgo=
for k in modules gofmt vet test race purity conformance cor-systems read-correlation mutant-pad mutant-count mutant-cor mutant-reason mutant-mint-cor mutant-old-draw; do
	want $k && needgo=1
done
# portable helpers: CPU count, sha256, and the first occurrence of a literal string in a file (no sed -i, no GNU 0,/re/)
ncpu() { nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo '?'; }
sha256() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1"; else shasum -a 256 "$1"; fi; }
# replace_first FILE FROM TO: FROM and TO are literal strings
replace_first() {
	RF_FROM=$2 RF_TO=$3 awk 'BEGIN { from = ENVIRON["RF_FROM"]; to = ENVIRON["RF_TO"] }
		!done && (i = index($0, from)) { $0 = substr($0, 1, i - 1) to substr($0, i + length(from)); done = 1 }
		{ print }' "$1" >"$1.new" && mv "$1.new" "$1"
}
# sed_file EXPR FILE: sed EXPR over FILE, in place
sed_file() { sed "$1" "$2" >"$2.new" && mv "$2.new" "$2"; }

fails=0
t0=$(date +%s)

if [ -n "$needgo" ]; then
	command -v go >/dev/null || { echo "RESULT could-not-measure: no go in the image"; exit 4; }
	[ -f go.mod ] || { echo "STOP: no go.mod in the tree"; exit 2; }
	# the module proxy: stage it from the host's module cache when the inputs hold none, before HOME and GOPATH change
	if [ -d "$I/gomod" ]; then
		echo "proxy: $I/gomod exists, used as is"
	else
		echo "proxy: $I/gomod does not exist, staging it from the host's module cache"
		sh "$TREE/rows/gomod-stage.sh" "$TREE" "$I/gomod" || { rm -rf "$I/gomod"; echo "STOP: staging the proxy failed"; exit 2; }
	fi
fi
mkdir -p "$T/home" "$T/gopath" "${MX_ECHO_GOCACHE:-$T/gocache}"
export HOME=$T/home GOPATH=$T/gopath GOCACHE=${MX_ECHO_GOCACHE:-$T/gocache}
export GOTOOLCHAIN=local GOSUMDB=off GOWORK=off GOPRIVATE= GONOSUMDB=
export GOPROXY="file://$I/gomod" GOFLAGS='-modcacherw -mod=readonly' CGO_ENABLED=1
export LANG=C.UTF-8 LC_ALL=C.UTF-8

if [ -n "$needgo" ]; then
	echo "env: $(uname -sm); $(go version); $(ncpu) CPUs seen; GOPROXY=$GOPROXY; GOPATH=$GOPATH; HOME=$HOME"
else
	echo "env: $(uname -sm); no Go needed for ROWS=$ROWS; $(ncpu) CPUs seen"
fi
echo "module: $(sed -n 's/^module //p' go.mod); go.mod sha256 $(sha256 go.mod | cut -c1-16), go.sum $(sha256 go.sum | cut -c1-16)"

# row NAME RC START: one line with the verdict and the seconds since START
row() {
	s=$(($(date +%s) - $3))
	if [ "$2" = 0 ]; then echo "ROW PASS $1 (${s} s)"; else echo "ROW FAIL $1 (rc $2, ${s} s)"; fails=$((fails + 1)); fi
}
# show FILE [N]: the first N lines of a log without the download noise
show() { cut -c1-300 "$1" | grep -v -e '^go: downloading' -e '^ok ' -e '^?  ' | head -"${2:-40}"; }
# copytree DIR: a copy of the tree in DIR, without the inputs and the repository (on m5 the worktree's .git is a file)
copytree() { mkdir -p "$1" && tar -cf - --exclude=./inputs --exclude=./.git . | tar -xf - -C "$1"; }

if want modules; then
	s=$(date +%s)
	go mod download >"$T/dl.log" 2>&1
	r=$?
	show "$T/dl.log" 10
	row "modules: go mod download from the offline proxy" $r "$s"
fi

if want gofmt; then
	s=$(date +%s)
	gofmt -l reqid fibervisor >"$T/fmt.log" 2>&1
	r=$?
	[ -s "$T/fmt.log" ] && { cat "$T/fmt.log"; r=1; }
	row "gofmt -l reqid fibervisor is empty" $r "$s"
fi

if want vet; then
	s=$(date +%s)
	go vet ./... >"$T/vet.log" 2>&1
	r=$?
	show "$T/vet.log"
	row "vet: go vet ./..." $r "$s"
fi

if want test; then
	s=$(date +%s)
	go test -count=1 ./... >"$T/test.log" 2>&1
	r=$?
	grep -E '^(ok|FAIL|---|panic)|_test.go:[0-9]+:' "$T/test.log" | cut -c1-300 | head -80
	[ $r = 0 ] || { echo "BEGIN-LOG test"; cat "$T/test.log"; echo "END-LOG test"; }
	row "test: go test -count=1 ./..." $r "$s"
fi

if want race; then
	s=$(date +%s)
	go test -race -count=1 ./reqid/... ./fibervisor/... >"$T/race.log" 2>&1
	r=$?
	grep -E '^(ok|FAIL|---|panic)|_test.go:[0-9]+:|WARNING: DATA RACE' "$T/race.log" | cut -c1-300 | head -60
	[ $r = 0 ] || { echo "BEGIN-LOG race"; cat "$T/race.log"; echo "END-LOG race"; }
	row "race: go test -race -count=1 ./reqid/... ./fibervisor/..." $r "$s"
fi

if want purity; then
	s=$(date +%s)
	go test -count=1 -v -run '^TestImportsStayPure' ./reqid/ >"$T/purity.log" 2>&1
	r=$?
	grep -E '^(--- |ok|FAIL)' "$T/purity.log"
	[ "$(grep -c '^--- PASS: TestImportsStayPure' "$T/purity.log")" -ge 2 ] || r=1
	go list -deps ./reqid >"$T/deps.log" 2>&1 || r=1
	if grep -x -E 'os|log|log/slog|net|fmt' "$T/deps.log"; then echo "reqid depends on a package it must not"; r=1; fi
	if grep -n -E 'time\.Now|os\.Getenv|os\.Getpid|os\.Environ|rand\.Read|"crypto/rand"|"os"|"time"' reqid/*.go | grep -v -E '_test\.go:|^[^:]+:[0-9]+:[[:space:]]*//'; then
		echo "a non-test file of reqid reads a clock, the environment, a pid or a random source"
		r=1
	fi
	row "purity: reqid's imports and reads" $r "$s"
fi

if want conformance; then
	s=$(date +%s)
	go test -count=1 -v -run '^(TestEIDVectorsValid|TestEIDVectorsInvalid|TestEIDInvalidViolation|TestEIDBinaryIngress|TestEIDVectorsLease|TestEIDVectorsMint|TestEIDTextOrderIsByteOrder)$' ./reqid/ >"$T/conf.log" 2>&1
	r=$?
	grep -E '^(--- |ok|FAIL)' "$T/conf.log"
	n=$(grep -c '^--- PASS' "$T/conf.log")
	[ "$n" = 7 ] || { echo "conformance: $n of 7 tests passed"; r=1; }
	row "conformance: the Ecd ID vectors, both ways, refusals with reasons" $r "$s"
fi

if want cor-systems; then
	s=$(date +%s)
	go test -count=1 -v -run '^(TestEcdCorRefused|TestBrdCorRefused|TestMxeCorAccepted|TestDetachedCorAccepted|TestCorSystemsMatchRegistry|TestMinterCorRefused)$' ./reqid/ >"$T/cor.log" 2>&1
	r=$?
	grep -E '^(--- |ok|FAIL)|_test.go:[0-9]+:' "$T/cor.log" | cut -c1-300 | head -30
	n=$(grep -c '^--- PASS' "$T/cor.log")
	[ "$n" = 6 ] || { echo "cor-systems: $n of 6 tests passed"; r=1; }
	row "cor-systems: a COR only from a detached-class or live-cor registered system" $r "$s"
fi

if want read-correlation; then
	s=$(date +%s)
	go test -count=1 -v -run '^(TestReadCorrelation|TestReadCorrelationAbsent|TestReadCorrelationEscapeAndLength|TestReadCorrelationCarriers|TestReadCorrelationSourceNames|TestReadCorrelationAllocs|TestCorrelationVectors)$' ./reqid/ >"$T/read.log" 2>&1
	r=$?
	grep -E '^(--- |ok|FAIL)|_test.go:[0-9]+:' "$T/read.log" | cut -c1-300 | head -30
	n=$(grep -c '^--- PASS' "$T/read.log")
	[ "$n" = 7 ] || { echo "read-correlation: $n of 7 tests passed"; r=1; }
	row "read-correlation: a COR with its carrier and a reason per carrier, no allocation" $r "$s"
fi

if want legacy-free; then
	s=$(date +%s)
	old='brd''14|brand''ed|Encode''Bran''ded|Base''62'
	hits=$(grep -r -n -i -E "$old" --exclude=CHANGELOG.md --exclude=systems.tsv --exclude-dir=inputs --exclude-dir=rows --exclude-dir=.git . | cut -c1-200 | head)
	[ -n "$hits" ] && echo "$hits"
	[ -z "$hits" ]
	row "legacy-free: the removed id scheme is named nowhere outside CHANGELOG.md and the vendored systems.tsv" $? "$s"
fi

# module-path: no file of the tree names the module path of the previous major, except CHANGELOG.md and the one history line
# of ROADMAP.md (the section of v6.1.0). The violating case runs the same scan on a copy with one import put back.
if want module-path; then
	s=$(date +%s)
	prev='fiberfx/mx-echo/''v6'
	modscan() { # modscan DIR: the lines of DIR that name the previous module path, outside the two allowed places
		(cd "$1" && grep -r -n -F "$prev" --exclude=CHANGELOG.md --exclude-dir=inputs --exclude-dir=.git . \
			| grep -v -E '^(\./)?ROADMAP\.md:[0-9]+:MX Echo uses .* Applications migrating from the original v6\.0\.0 release') | cut -c1-200
	}
	tree_hits=$(modscan "$TREE")
	echo "module-path: the tree: $(printf '%s' "$tree_hits" | grep -c .) lines name the previous module path"
	[ -z "$tree_hits" ] || printf '%s\n' "$tree_hits" | head
	rm -rf "$T/mp"
	copytree "$T/mp"
	replace_first "$T/mp/ownerstore/store.go" 'code.jonnify.com/mx-echo/v7/reqid' "github.com/${prev}/reqid"
	bad_hits=$(modscan "$T/mp")
	echo "module-path: a copy with one import put back to the previous path: $(printf '%s' "$bad_hits" | grep -c .) lines (red)"
	[ -z "$bad_hits" ] || printf '%s\n' "$bad_hits" | head -3
	rm -rf "$T/mp"
	[ -z "$tree_hits" ] && [ "$(printf '%s' "$bad_hits" | grep -c .)" = 1 ]
	row "module-path: no file names the previous module path, and a planted import turns the scan red" $? "$s"
fi

# store-name: no file outside CHANGELOG.md (released entries keep their wording) spells the store contract's old name. The
# violating case runs the same scan on a copy with one line put back.
if want store-name; then
	s=$(date +%s)
	name='EC''D store contract'
	sn_hits=$(grep -r -n -F "$name" --exclude=CHANGELOG.md --exclude-dir=inputs --exclude-dir=.git . | cut -c1-200)
	echo "store-name: the tree: $(printf '%s' "$sn_hits" | grep -c .) lines spell the old name"
	[ -z "$sn_hits" ] || printf '%s\n' "$sn_hits" | head
	rm -rf "$T/sn"
	copytree "$T/sn"
	replace_first "$T/sn/ownerstore/testdata/contract/SOURCE.txt" 'Ecd store contract' "$name"
	sn_bad=$(cd "$T/sn" && grep -r -n -F "$name" --exclude=CHANGELOG.md --exclude-dir=inputs --exclude-dir=.git . | cut -c1-200)
	echo "store-name: a copy with one line put back: $(printf '%s' "$sn_bad" | grep -c .) lines (red)"
	[ -z "$sn_bad" ] || printf '%s\n' "$sn_bad" | head -3
	rm -rf "$T/sn"
	[ -z "$sn_hits" ] && [ "$(printf '%s' "$sn_bad" | grep -c .)" = 1 ]
	row "store-name: the Ecd store contract is named so outside CHANGELOG.md, and a planted line turns the scan red" $? "$s"
fi

# mutant FILE FROM TO NAME TESTRE: a copy of the tree with one line of FILE changed must turn the named test red,
# and the change must be exactly one line. FROM and TO are sed patterns (\& is a literal &).
mutant() {
	want "$4" || return 0
	s=$(date +%s)
	rm -rf "$T/mut"
	copytree "$T/mut"
	sed_file "s/$2/$3/" "$T/mut/$1"
	d=$(diff "$1" "$T/mut/$1" | grep -c '^>')
	(cd "$T/mut" && go test -count=1 -v -run "^$5\$" ./reqid/) >"$T/mutant.log" 2>&1
	rc=$?
	grep -E '^(--- |ok|FAIL)|_test.go:[0-9]+:' "$T/mutant.log" | cut -c1-260 | head -8
	if [ "$d" = 1 ] && [ $rc != 0 ] && grep -q "^--- FAIL: $5" "$T/mutant.log"; then
		row "$4: the planted fault turns $5 red" 0 "$s"
	else
		echo "mutant: lines changed $d, go test rc $rc"
		row "$4: the planted fault turns $5 red" 1 "$s"
	fi
	rm -rf "$T/mut"
}
mutant reqid/eid.go 'if last\&3 != 0 {' 'if last\&2 != 0 {' mutant-pad TestEIDVectorsInvalid
mutant reqid/eid_mint.go 'count = m.count + 1' 'count = 0' mutant-count TestEIDVectorsMint
mutant reqid/correlation.go 'if system.Class() == Detached {' 'if true {' mutant-cor TestEcdCorRefused
mutant reqid/correlation.go 'return EID{}, ReasonCorSystem' 'return EID{}, ReasonCorKind' mutant-reason TestReadCorrelation
mutant reqid/eid_mint.go 'if err != nil || !checkCorrelation(id) {' 'if err != nil {' mutant-mint-cor TestMinterCorRefused
mutant reqid/eid_mint.go 'system = Code(1024 + v%5120)' 'system = Code(v) \& 0x7fff; if system.Class() != Detached { continue }' mutant-old-draw TestDetachedDrawLastAccepted

# module-jobs: mx.yml has the five jobs of each nested module folder, each a step of its workflow, and no job names a folder
# that holds no go.mod. The jobs of a nested module F (the suffix is F with / written as -), as the header of mx.yml says:
#   lint-F  [sh, -c, "cd F && exec golangci-lint run ./..."]   a step of workflow check
#   vet-F   [go, -C, F, vet, ./...]                            check
#   race-F  [go, -C, F, test, -race, ./...]                    check
#   tidy-F  [go, -C, F, mod, tidy, -diff]                      check
#   mod-F   [go, -C, F, test, ./...]                           workflow modules
# The jobs are matched by argv (the folder, the verb), not by name. The row reads mx.yml's flow style: a job is "  NAME:"
# under jobs: with "    argv: [a, b, c]" on one line; a step is "      - {id: ..., job: NAME, ...}" under "  WORKFLOW:"
# and "    steps:" of workflows:. It has no YAML parser (the row container has no yq). The argv is split at commas.
if want module-jobs; then
	s=$(date +%s)
	# the module folders (the rule of the header), relative to the root, sorted
	(cd "$TREE" && find . \( -name .git -o -name vendor -o -name testdata -o -name '_*' -o -name '.?*' \) -prune -o -name go.mod -type f -print) |
		sed -e 's|/go\.mod$||' -e 's|^\./||' | LC_ALL=C sort >"$T/folders"
	echo "module-jobs: module folders: $(tr '\n' ' ' <"$T/folders")"
	awk -v foldersfile="$T/folders" '
	function norm(f) { sub(/^\.\//, "", f); sub(/\/+$/, "", f); return f == "" ? "." : f }
	# classify JOB NTOKENS: the folder and the verb the job runs, from tok[1..nt]
	function classify(j, nt,   i, race, diff, fold, kind) {
		fold = ""; kind = ""
		if (tok[1] == "go" && tok[2] == "-C") {
			fold = norm(tok[3])
			race = 0; diff = 0
			for (i = 5; i <= nt; i++) { if (tok[i] == "-race") race = 1; if (tok[i] == "-diff") diff = 1 }
			if (tok[4] == "vet") kind = "vet"
			else if (tok[4] == "test") kind = race ? "race" : "test"
			else if (tok[4] == "mod" && tok[5] == "tidy" && diff) kind = "tidy"
			else kind = "other"
		} else if (tok[1] == "sh" && tok[2] == "-c" && tok[3] ~ /^cd [^ ]+ && (exec )?golangci-lint run/) {
			fold = tok[3]; sub(/^cd /, "", fold); sub(/ .*/, "", fold); fold = norm(fold)
			kind = "lint"
		}
		if (fold != "") { jfold[j] = fold; jkind[j] = kind }
	}
	BEGIN {
		while ((getline f < foldersfile) > 0) { isfolder[f] = 1; if (f != ".") nested[++nn] = f }
		close(foldersfile)
		wfof["lint"] = "check"; wfof["vet"] = "check"; wfof["race"] = "check"; wfof["tidy"] = "check"; wfof["test"] = "modules"
		kinds[1] = "lint"; kinds[2] = "vet"; kinds[3] = "race"; kinds[4] = "tidy"; kinds[5] = "test"
	}
	/^[^ #]/ { sect = $0; sub(/:.*/, "", sect); next }
	sect == "jobs" && /^  [A-Za-z0-9_.-]+:[ \t]*$/ { job = $1; sub(/:$/, "", job); jorder[++nj] = job; next }
	sect == "jobs" && /^    argv:/ {
		a = $0; sub(/^    argv:[ \t]*\[/, "", a); sub(/\][ \t]*$/, "", a)
		for (i in tok) delete tok[i]
		nt = split(a, raw, ",")
		for (i = 1; i <= nt; i++) { t = raw[i]; gsub(/^[ \t]+|[ \t]+$/, "", t); gsub(/^"|"$/, "", t); tok[i] = t }
		classify(job, nt)
		next
	}
	sect == "workflows" && /^  [A-Za-z0-9_.-]+:[ \t]*$/ { wf = $1; sub(/:$/, "", wf); next }
	sect == "workflows" && /^      - \{/ {
		if (match($0, /job:[ \t]*[A-Za-z0-9_.-]+/)) { nm = substr($0, RSTART, RLENGTH); sub(/job:[ \t]*/, "", nm); step[wf SUBSEP nm] = 1 }
	}
	END {
		if (nj == 0) { print "module-jobs: no job found in mx.yml"; bad++ }
		for (n = 1; n <= nn; n++) {
			f = nested[n]
			for (k = 1; k <= 5; k++) {
				kind = kinds[k]; wfn = wfof[kind]
				desc = (kind == "lint") ? "cd " f " && golangci-lint run" : "go -C " f " " ((kind == "vet") ? "vet" : (kind == "race") ? "test -race" : (kind == "tidy") ? "mod tidy -diff" : "test")
				found = ""; ok = 0
				for (i = 1; i <= nj; i++) {
					j = jorder[i]
					if ((j in jfold) && jfold[j] == f && jkind[j] == kind) { found = j; if ((wfn SUBSEP j) in step) ok = 1 }
				}
				if (!ok) {
					print "module-jobs: " f ": no job of workflow " wfn " runs " desc (found != "" ? " (job " found " is no step of it)" : "")
					bad++
				}
			}
		}
		for (i = 1; i <= nj; i++) {
			j = jorder[i]
			if ((j in jfold) && !(jfold[j] in isfolder)) {
				print "module-jobs: " jfold[j] ": job " j " names a folder that holds no go.mod (a stale job)"
				bad++
			}
		}
		print "module-jobs: " nj " jobs, " (nn + 0) " nested module folders, " (bad + 0) " problems"
		exit (bad > 0)
	}' "$TREE/mx.yml" >"$T/mj.log" 2>&1
	r=$?
	cat "$T/mj.log"
	row "module-jobs: every nested module folder has its jobs in mx.yml, and no job names a folder that holds no go.mod" $r "$s"
fi

echo "total $(($(date +%s) - t0)) s"
if [ $fails = 0 ]; then echo "RESULT PASS"; exit 0; fi
echo "RESULT FAIL ($fails rows)"
exit 1
