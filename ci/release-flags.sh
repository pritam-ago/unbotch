#!/usr/bin/env bash
# The gh release create flags for a version tag. A tag with a pre-release part (v0.6.0-beta.1)
# is a pre-release and never "latest"; a plain version (v0.4.0) is the latest. go install
# @latest follows the same rule by itself: it skips pre-release versions.
set -eu
tag=${1:-}
if [[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+-[0-9A-Za-z.-]+$ ]]; then
	echo "--prerelease --latest=false"
elif [[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
	echo "--latest"
else
	echo "not a version tag: '$tag'" >&2
	exit 1
fi
