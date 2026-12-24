#!/usr/bin/env bash
# Checks ci/release-flags.sh: a version with a pre-release part is published as a pre-release
# and never marked latest, so "latest" (and go install @latest, which skips pre-releases) stays
# on the last plain version. Runs in CI, before any tag.
set -u
fail=0
check() {
	got=$(bash ci/release-flags.sh "$1" 2>/dev/null) && code=0 || code=$?
	if [ "$2" = error ]; then
		[ "$code" != 0 ] || { echo "$1: want an error, got '$got'"; fail=1; }
	elif [ "$got" != "$2" ]; then
		echo "$1: got '$got', want '$2'"; fail=1
	fi
}
check v0.4.0 "--latest"
check v1.2.3 "--latest"
check v0.6.0-beta.1 "--prerelease --latest=false"
check v0.6.0-rc.2 "--prerelease --latest=false"
check v0.6.0-alpha "--prerelease --latest=false"
check v0.6 error
check 0.6.0 error
check v0.6.0beta error
check "" error
[ $fail = 0 ] && echo "release flags: ok"
exit $fail
