# mxyml.sh: read MX Echo's mx.yml without a YAML parser (the row container has no yq). Sourced (`. rows/mxyml.sh`) by the
# rows groups whose substitute runner runs a workflow's jobs where mx's engine cannot: rows/rung2.rows.sh (R2-01, R2-02,
# R2-03, R2-91) and rows/rung4.rows.sh (R4-91). POSIX sh and awk only.
#
# It reads mx.yml's flow style, as row module-jobs of rows/mx-echo.rows.sh does: a top-level section is a line "NAME:" at
# column 0; a job is "  NAME:" under jobs:, with "    argv: [a, b, c]" and "    env: {K: V, ...}" each on one line; a
# workflow is "  NAME:" under workflows:, and its steps are "      - {id: ..., job: NAME, ...}" lines, in order. A
# sequence or map item may be double quoted (with \" and \\ inside); commas inside quotes do not split.
#
#   mxyml_steps YML WF      the job of each step of workflow WF, one per line, in order
#   mxyml_argv YML JOB      the job's env as KEY=VALUE lines, then its argv, one item per line (what `env` takes)
#   mxyml_gowork YML        the jobs whose argv runs go or golangci-lint and whose env lacks GOWORK=off, one per line
#   mxyml_dropenv YML JOB   mx.yml with the env line of JOB removed, on stdout (a plant)
#   mxyml_lint YML JOB      exit 0 when the job's argv runs golangci-lint
# Each exits 2 when YML cannot be read, or the job or workflow is not in it.

# _mxyml MODE ARG YML: the one reader behind the functions above
_mxyml() {
	[ -r "$3" ] || { echo "mxyml: cannot read $3" >&2; return 2; }
	awk -v mode="$1" -v arg="$2" '
	# items S: split a flow sequence or map body at top-level commas into it[1..n], quotes removed; returns n
	function items(s,   n, i, c, cur, q, esc, started) {
		n = 0; cur = ""; q = 0; esc = 0; started = 0
		for (i = 1; i <= length(s); i++) {
			c = substr(s, i, 1)
			if (q) {
				if (esc) { cur = cur c; esc = 0 }
				else if (c == "\\") esc = 1
				else if (c == "\"") q = 0
				else cur = cur c
				continue
			}
			if (c == "\"") { q = 1; started = 1; continue }
			if (c == ",") { it[++n] = trim(cur); cur = ""; started = 0; continue }
			cur = cur c
		}
		if (trim(cur) != "" || started) it[++n] = trim(cur)
		return n
	}
	function trim(t) { gsub(/^[ \t]+|[ \t]+$/, "", t); return t }
	# body LINE KEY: the text between the brackets of "KEY: [..]" or "KEY: {..}"
	function body(l) { sub(/^[ \t]*[A-Za-z_]+:[ \t]*[\[{]/, "", l); sub(/[\]}][ \t]*$/, "", l); return l }
	/^[^ #]/ { sect = $0; sub(/:.*/, "", sect); next }
	sect == "jobs" && /^  [A-Za-z0-9_.-]+:[ \t]*$/ { job = $1; sub(/:$/, "", job); jorder[++nj] = job; seen[job] = 1; next }
	sect == "jobs" && /^    argv:/ {
		for (k in it) delete it[k]
		n = items(body($0)); argc[job] = n
		for (k = 1; k <= n; k++) argv[job, k] = it[k]
		next
	}
	sect == "jobs" && /^    env:/ {
		for (k in it) delete it[k]
		n = items(body($0)); envc[job] = n
		for (k = 1; k <= n; k++) {
			kv = it[k]; key = kv; sub(/:.*/, "", key); val = kv; sub(/^[^:]*:[ \t]*/, "", val); gsub(/^"|"$/, "", val)
			envk[job, k] = trim(key); envv[job, k] = val
		}
		next
	}
	sect == "workflows" && /^  [A-Za-z0-9_.-]+:[ \t]*$/ { wf = $1; sub(/:$/, "", wf); wfseen[wf] = 1; next }
	sect == "workflows" && /^      - \{/ {
		if (match($0, /job:[ \t]*[A-Za-z0-9_.-]+/)) { nm = substr($0, RSTART, RLENGTH); sub(/job:[ \t]*/, "", nm); steps[wf, ++ns[wf]] = nm }
		next
	}
	function joined(j,   s, k) { s = ""; for (k = 1; k <= argc[j]; k++) s = s (k > 1 ? " " : "") argv[j, k]; return s }
	function envof(j, key,   k) { for (k = 1; k <= envc[j]; k++) if (envk[j, k] == key) return envv[j, k]; return "" }
	END {
		if (mode == "steps") {
			if (!(arg in wfseen)) { print "mxyml: no workflow " arg > "/dev/stderr"; exit 2 }
			for (k = 1; k <= ns[arg]; k++) print steps[arg, k]
		} else if (mode == "argv") {
			if (!(arg in seen) || argc[arg] == 0) { print "mxyml: no job " arg " with an argv" > "/dev/stderr"; exit 2 }
			for (k = 1; k <= envc[arg]; k++) print envk[arg, k] "=" envv[arg, k]
			for (k = 1; k <= argc[arg]; k++) print argv[arg, k]
		} else if (mode == "gowork") {
			for (i = 1; i <= nj; i++) {
				j = jorder[i]
				if (argc[j] == 0) continue
				s = " " joined(j) " "
				if ((argv[j, 1] == "go" || s ~ /[ ;&|](go|golangci-lint) /) && envof(j, "GOWORK") != "off") print j
			}
		} else if (mode == "lint") {
			if (!(arg in seen)) exit 2
			exit (joined(arg) ~ /(^|[ ;&|])golangci-lint( |$)/) ? 0 : 1
		}
	}' "$3"
}
mxyml_steps() { _mxyml steps "$2" "$1"; }
mxyml_argv() { _mxyml argv "$2" "$1"; }
mxyml_gowork() { _mxyml gowork - "$1"; }
mxyml_lint() { _mxyml lint "$2" "$1"; }
mxyml_dropenv() {
	[ -r "$1" ] || return 2
	awk -v j="$2" '
		/^[^ #]/ { sect = $0; sub(/:.*/, "", sect) }
		sect == "jobs" && /^  [A-Za-z0-9_.-]+:[ \t]*$/ { job = $1; sub(/:$/, "", job) }
		sect == "jobs" && job == j && /^    env:/ { next }
		{ print }' "$1"
}
