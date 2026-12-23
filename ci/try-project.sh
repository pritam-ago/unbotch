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
( yes y | timeout 1500 script -qefc "$U up" "$logs/up.log" > /dev/null 2>&1 ) &
up=$!
result=""
if [ -z "$ports" ]; then
	result="FAIL: the plan names no port"
else
	for i in $(seq 1 180); do
		missing=""
		for p in $ports; do
			curl -s -o /dev/null --max-time 3 "http://127.0.0.1:$p/" || nc -z 127.0.0.1 "$p" 2>/dev/null || missing="$missing $p"
		done
		[ -z "$missing" ] && { result="RUNS: every port answers ($ports)"; break; }
		kill -0 $up 2>/dev/null || { result="FAIL: unbotch up ended; ports not answering:$missing"; break; }
		sleep 5
	done
	[ -z "$result" ] && result="FAIL: after 15 minutes, ports not answering:$missing"
fi
echo "$repo: $result" | tee -a "$GITHUB_STEP_SUMMARY"
tail -60 "$logs/up.log"
pkill -INT -f "$U up" ; sleep 10; pkill -KILL -f "$U" 2>/dev/null
case $result in RUNS*) exit 0 ;; *) exit 1 ;; esac
