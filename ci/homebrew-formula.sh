#!/usr/bin/env bash
# Prints the Homebrew formula for a release: ci/homebrew-formula.sh v0.6.0 dist/
# dist/ holds the release archives and SHA256SUMS. The release workflow pushes the result to
# Formula/unbotch.rb in pritam-ago/homebrew-tap, so `brew install pritam-ago/tap/unbotch` works.
set -eu
tag=${1:?usage: homebrew-formula.sh TAG DIST}
dist=${2:?usage: homebrew-formula.sh TAG DIST}
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "not a stable version tag: '$tag'" >&2; exit 1; }
base="https://github.com/pritam-ago/unbotch/releases/download/$tag"
sum() {
	local f="unbotch-$tag-$1.tar.gz" s
	s=$(awk -v f="$f" '$2 == f { print $1 }' "$dist/SHA256SUMS")
	[[ $s =~ ^[0-9a-f]{64}$ ]] || { echo "$f has no sha256 in $dist/SHA256SUMS" >&2; exit 1; }
	echo "$s"
}
da=$(sum darwin-arm64)
di=$(sum darwin-amd64)
la=$(sum linux-arm64)
li=$(sum linux-amd64)
cat <<RUBY
# Written by unbotch's release workflow (ci/homebrew-formula.sh). Edits here are overwritten.
class Unbotch < Formula
  desc "Runs your project; when it fails, finds why, checks your machine, fixes the setup"
  homepage "https://unbotch.dev/"
  version "${tag#v}"
  license "MIT"

  on_macos do
    on_arm do
      url "$base/unbotch-$tag-darwin-arm64.tar.gz"
      sha256 "$da"
    end
    on_intel do
      url "$base/unbotch-$tag-darwin-amd64.tar.gz"
      sha256 "$di"
    end
  end

  on_linux do
    on_arm do
      url "$base/unbotch-$tag-linux-arm64.tar.gz"
      sha256 "$la"
    end
    on_intel do
      url "$base/unbotch-$tag-linux-amd64.tar.gz"
      sha256 "$li"
    end
  end

  def install
    bin.install "unbotch"
  end

  test do
    assert_match "unbotch #{version}", shell_output("#{bin}/unbotch -v")
  end
end
RUBY
