#!/bin/bash
# Runs the unit tests of the four repos and saves the go test -json output
# (gt_*.json) that gen_coverage.py and gen_qa.py read for pass/fail.
cd "$(dirname "$0")"
RT=$(cd ../../.. && pwd)
# $3: packages to test (rtdatacore/tests needs a live DB, so only ./pkg/... there)
# A go.work laid out for another checkout (rtutil's names ../rtdatacore) makes
# every go command fail here: then the repo is tested with GOWORK=off, as
# make up builds it.
run() {
	echo "== $2"
	local dir="$RT/$2" pkgs="${3:-./...}" envs=()
	if ! (cd "$dir" && go list $pkgs >/dev/null 2>&1) && (cd "$dir" && GOWORK=off go list $pkgs >/dev/null 2>&1); then
		envs=(GOWORK=off)
		echo "   go.work names a folder this machine does not have: testing with GOWORK=off"
	fi
	(cd "$dir" && env "${envs[@]}" go test -json -count=1 $pkgs > "$OLDPWD/gt_$1.json")
}
run noc    NocAutomationCodeMerge/noc_automation
run rtutil NocAutomationCodeMerge/remote-resolved-queue-transfer
run core   rtdatacore ./pkg/...
run report pipeline_report
python3 - <<'PY'
import json, sys
empty = []
for n in ('noc', 'rtutil', 'core', 'report'):
    r = {'pass': 0, 'fail': 0, 'skip': 0}
    for l in open(f'gt_{n}.json'):
        try: e = json.loads(l)
        except ValueError: continue
        if e.get('Test') and '/' not in e['Test'] and e.get('Action') in r: r[e['Action']] += 1
    print(n, r)
    if not r['pass'] and not r['fail']:
        empty.append(n)
if empty:
    sys.exit(f'no test ran in {empty}: the build failed, see the go test output above')
PY
