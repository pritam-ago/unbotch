#!/usr/bin/env bash
# Tries unbotch up on one public project, in CI only. "Runs" means every port the plan names
# answers within 15 minutes. PROJECT is "owner/repo commit".
set -u
repo=${PROJECT% *}
sha=${PROJECT#* }
logs=$RUNNER_TEMP/logs
mkdir -p "$logs"
dir=$RUNNER_TEMP/project
mkdir -p "$dir" && cd "$dir" || exit 1
git init -q && git remote add origin "https://github.com/$repo" &&
	git fetch -q --depth 1 origin "$sha" && git checkout -q FETCH_HEAD || { echo "$repo: couldn't fetch $sha"; exit 1; }
U=$RUNNER_TEMP/unbotch
export UNBOTCH_CONFIG_DIR=$RUNNER_TEMP/config
"$U" plan > "$logs/plan.txt" 2>&1
ports=$(sed -nE 's/^  port +([0-9][0-9, ]*[0-9]|[0-9]) .*/\1/p' "$logs/plan.txt" | tr ',' ' ')
echo "plan:"; cat "$logs/plan.txt"

# unbotch up in a real terminal, answering y to every question (an empty line would be no).
# One y a second: unbotch asks a few questions, and an endless stream (yes y) is echoed by the
# terminal into the log as fast as it's read, which can fill the runner's disk.
# What it shows goes into the job's log as it happens, so it's kept even if the runner dies.
: > "$logs/up.log"
( while true; do echo y; sleep 1; done | timeout 1080 script -qefc "$U up" "$logs/up.log" > /dev/null 2>&1 ) &
up=$!
tail -n +1 -f "$logs/up.log" | grep --line-buffered -av '^y*.$' | sed -u 's/^/up | /' &
follow=$!
( while sleep 15; do echo "disk: $(df -h --output=avail "$RUNNER_TEMP" | tail -1) free; up.log $(du -h "$logs/up.log" | cut -f1)"; done ) &
watch=$!
result=""
deadline=$(( $(date +%s) + 900 )) # 15 minutes by the clock, well inside the job's 30
if [ -z "$ports" ]; then
	result="FAIL: the plan names no port"
else
	while [ "$(date +%s)" -lt "$deadline" ]; do
		missing=""
		for p in $ports; do
			curl -s -o /dev/null --max-time 2 "http://127.0.0.1:$p/" || nc -z -w 2 127.0.0.1 "$p" 2>/dev/null || missing="$missing $p"
		done
		[ -z "$missing" ] && { result="RUNS: every port answers ($ports)"; break; }
		kill -0 $up 2>/dev/null || { result="FAIL: unbotch up ended; ports not answering:$missing"; break; }
		sleep 5
	done
	[ -z "$result" ] && result="FAIL: after 15 minutes, ports not answering:$missing"
fi
echo "$repo: $result" | tee -a "$GITHUB_STEP_SUMMARY"
pkill -INT -f "$U up" ; sleep 10; pkill -KILL -f "$U" 2>/dev/null
sleep 1; kill $follow $watch 2>/dev/null
case $result in RUNS*) exit 0 ;; *) exit 1 ;; esac
