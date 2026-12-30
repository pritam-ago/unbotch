#!/usr/bin/env bash
# Tries unbotch on one public project of any kind, in CI only, to find errors it doesn't know yet.
# An app is started with unbotch up; then, in every project, the plan's install, build and test
# steps are run through unbotch one at a time. PROJECT is "owner/repo commit", MINUTES the limit.
# It always succeeds: the log is the result. Lines starting "@@" mark its parts.
set -u
repo=${PROJECT% *}
sha=${PROJECT#* }
logs=$RUNNER_TEMP/logs
dir=$RUNNER_TEMP/project
mkdir -p "$logs" "$dir" && cd "$dir" || exit 1
git init -q && git remote add origin "https://github.com/$repo" &&
	git fetch -q --depth 1 origin "$sha" && git checkout -q FETCH_HEAD || { echo "@@ fetch failed"; exit 0; }
U=$RUNNER_TEMP/unbotch
export UNBOTCH_CONFIG_DIR=$RUNNER_TEMP/config
end=$(( $(date +%s) + ${MINUTES:-9} * 60 ))
left() { echo $(( end - $(date +%s) )); }

# clean takes the colours and carriage returns out, and the y's the terminal echoes
clean() { sed -E 's/\x1b\[[0-9;?]*[A-Za-z]//g; s/\x1b\][^\x07]*\x07//g; s/\r/\n/g' "$1" | grep -av '^y*$'; }

# tty runs a command in a real terminal, answering y once a second: tty <log> <seconds> <command>
# The y's end when the terminal does: GitHub's runner ignores SIGPIPE, so a plain loop never would.
tty() {
	( while echo y 2> /dev/null; do sleep 1; done | timeout -k 10 "$2" script -qefc "$3" "$1" > /dev/null 2>&1 )
}

has() { compgen -G "$1" > /dev/null; }
have() { command -v "$1" > /dev/null; }
apt() { sudo apt-get update -qq && sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "$@"; } > /dev/null 2>&1

# tools installs the languages the project uses and the runner lacks. GET_TOOLS=no leaves them out,
# to see what unbotch says about a missing one.
tools() {
	uses() { [ -n "$(find . -maxdepth 3 -name "$1" -not -path '*/node_modules/*' -print -quit)" ]; }
	uses mix.exs && ! have mix && apt elixir erlang-dev erlang-xmerl erlang-os-mon erlang-syntax-tools erlang-tools
	if uses pubspec.yaml; then
		git clone -q --depth 1 -b stable https://github.com/flutter/flutter.git "$RUNNER_TEMP/flutter" && export PATH=$PATH:$RUNNER_TEMP/flutter/bin && flutter --version
	fi
	if uses build.sbt && ! have sbt; then
		curl -fsSL https://github.com/sbt/sbt/releases/download/v1.11.7/sbt-1.11.7.tgz | sudo tar xz -C /opt && export PATH=$PATH:/opt/sbt/bin
	fi
	uses project.clj && ! have lein && apt leiningen
	if uses build.zig && ! have zig; then
		python3 -m pip install -q --break-system-packages ziglang
		printf '#!/bin/sh\nexec python3 -m ziglang "$@"\n' | sudo tee /usr/local/bin/zig && sudo chmod +x /usr/local/bin/zig
	fi
	{ uses cpanfile || uses Makefile.PL || uses "*.psgi"; } && ! have cpanm && apt cpanminus
	{ uses "*.lua" || uses "*.rockspec"; } && ! have lua && apt lua5.4 luarocks
	{ uses DESCRIPTION || uses app.R || uses server.R; } && ! have Rscript && apt r-base-core
	uses Gemfile && ! have bundle && apt ruby-full ruby-bundler
	uses meson.build && ! have meson && apt meson
	uses deno.json && ! have deno && curl -fsSL https://github.com/denoland/deno/releases/latest/download/deno-x86_64-unknown-linux-gnu.zip -o "$RUNNER_TEMP/deno.zip" && sudo unzip -q "$RUNNER_TEMP/deno.zip" -d /usr/local/bin
}
[ "${GET_TOOLS:-yes}" = yes ] && tools > /dev/null 2>&1
end=$(( $(date +%s) + ${MINUTES:-9} * 60 ))

"$U" plan > "$logs/plan.txt" 2>&1
echo "@@ plan"; cat "$logs/plan.txt"
ports=$(sed -nE 's/^  port +([0-9][0-9, ]*[0-9]|[0-9]) .*/\1/p' "$logs/plan.txt" | tr ',' ' ')

if grep -qE '^  run ' "$logs/plan.txt"; then
	limit=$(( $(left) * 2 / 3 ))
	tty "$logs/up.log" "$limit" "$U up" &
	up=$!
	stop=$(( $(date +%s) + limit - 15 ))
	result="time ran out"
	while [ "$(date +%s)" -lt "$stop" ]; do
		if [ -n "$ports" ]; then
			missing=""
			for p in $ports; do nc -z -w 2 127.0.0.1 "$p" 2>/dev/null || nc -z -w 2 ::1 "$p" 2>/dev/null || missing="$missing $p"; done
			[ -z "$missing" ] && { result="runs"; break; }
		fi
		grep -aq "it says so itself" "$logs/up.log" 2>/dev/null && { result="runs elsewhere"; sleep 10; break; }
		kill -0 $up 2>/dev/null || { result="ended"; break; }
		sleep 3
	done
	if [ "$result" = runs ]; then # a port that answers can still answer with an error
		for p in $ports; do echo "@@ http $p $(curl -s -o /dev/null -w '%{http_code}' --max-time 30 "http://localhost:$p/")"; done
		sleep 3
	fi
	pkill -INT -f "$U up"; sleep 5; pkill -KILL -f "$U up"; wait $up 2>/dev/null
	echo "@@ up $result (ports: ${ports:-none named})"
	clean "$logs/up.log" | tail -n 400
fi

# step runs one command through unbotch in a folder: step <kind> <folder> <command>
step() {
	[ "$(left)" -lt 45 ] && { echo "@@ step skipped, no time: $3"; return 1; }
	local run=$3 t log code
	case $3 in *"&&"* | *"|"* | *";"* | *">"*) run="bash -c $(printf %q "$3")" ;; esac
	t=$(left); [ "$t" -gt 300 ] && t=300
	log="$logs/step-$RANDOM.log"
	( cd "$dir/$2" 2>/dev/null && tty "$log" "$t" "$U $run" ); code=$?
	echo "@@ step $code [$1] ($2) $3"
	[ "$code" -ne 0 ] && clean "$log" | tail -n 90
	return "$code"
}

# Each step of each part, in its folder
folder=. steps=0
while IFS= read -r line; do
	case $line in
	"  folder "*) folder=$(sed -E 's/^  folder +//; s/  +.*//' <<< "$line") ;;
	"  install "* | "  build "* | "  test "*)
		steps=1
		step "$(awk '{print $1}' <<< "$line")" "$folder" "$(sed -E 's/^  [a-z]+ +//; s/ +from .*//' <<< "$line")" ;;
	esac
done < "$logs/plan.txt"

# A library, or a kind the plan doesn't read: the usual commands of its language. The first try is
# without the language's tool, where the runner has none, to see what unbotch says then.
cd "$dir" || exit 0
if [ "$steps" = 0 ]; then
	if has package.json; then
		pm=npm
		has pnpm-lock.yaml && pm=pnpm; has yarn.lock && pm=yarn; has "bun.lock*" && pm=bun
		step install . "$pm install"; grep -q '"build"' package.json && step build . "$pm run build"; grep -q '"test"' package.json && step test . "$pm run test"
	fi
	has go.mod && { step build . "go build ./..."; step test . "go test ./..."; }
	has Cargo.toml && { step build . "cargo build"; step test . "cargo test"; }
	if has pyproject.toml || has setup.py; then step install . "python -m pip install -e ."; step test . "python -m pytest -x"; fi
	has Gemfile && { step install . "bundle install"; if has spec; then step test . "bundle exec rspec"; else step test . "bundle exec rake test"; fi; }
	has composer.json && { step install . "composer install"; has "phpunit*xml*" && step test . "php vendor/bin/phpunit"; }
	if has pom.xml; then if has mvnw; then step test . "./mvnw -B test"; else step test . "mvn -B test"; fi; fi
	if has "build.gradle*" || has "settings.gradle*"; then if has gradlew; then step test . "./gradlew test"; else step test . "gradle test"; fi; fi
	if has "*.sln*" || has "*.csproj"; then step build . "dotnet build"; step test . "dotnet test"; fi
	if has CMakeLists.txt; then step build . "cmake -B build" && step build . "cmake --build build -j4"
	elif has meson.build; then step build . "meson setup build" && step build . "ninja -C build"
	elif has autogen.sh; then step build . "./autogen.sh" && step build . "./configure" && step build . "make -j4"
	elif has configure; then step build . "./configure" && step build . "make -j4"
	elif has Makefile; then step build . "make -j4"; fi
	if has mix.exs; then command -v mix > /dev/null || { step install . "mix deps.get"; apt elixir erlang-dev erlang-xmerl erlang-os-mon; }; step install . "mix deps.get"; step test . "mix test"; fi
	if has build.sbt; then command -v sbt > /dev/null || { step build . "sbt compile"; curl -fsSL https://github.com/sbt/sbt/releases/download/v1.11.7/sbt-1.11.7.tgz | sudo tar xz -C /opt && export PATH=$PATH:/opt/sbt/bin; }; step build . "sbt compile"; fi
	has Package.swift && { step build . "swift build"; step test . "swift test"; }
	if has pubspec.yaml; then
		command -v dart > /dev/null || { step install . "dart pub get"; curl -fsSLo "$RUNNER_TEMP/dart.zip" https://storage.googleapis.com/dart-archive/channels/stable/release/latest/sdk/dartsdk-linux-x64-release.zip && unzip -q "$RUNNER_TEMP/dart.zip" -d "$RUNNER_TEMP" && export PATH=$PATH:$RUNNER_TEMP/dart-sdk/bin; }
		step install . "dart pub get" && step test . "dart test"
	fi
	if has project.clj; then command -v lein > /dev/null || { step test . "lein test"; apt leiningen; }; step test . "lein test"; fi
	has deps.edn && step build . "clojure -P"
	if has stack.yaml; then step build . "stack build"; elif has "*.cabal" || has cabal.project; then step build . "cabal build all"; fi
	has build.zig && step build . "zig build"
	has dune-project && { step build . "dune build"; apt ocaml-dune opam; step build . "dune build"; }
	has "*.nimble" && { step build . "nimble build"; apt nim; step build . "nimble build"; }
	has gleam.toml && step test . "gleam test"
	has shard.yml && step install . "shards install"
	has Makefile.PL && { step build . "perl Makefile.PL" && step test . "make test"; }
	has cpanfile && step install . "cpanm --installdeps ."
	has DESCRIPTION && step build . "R CMD build ."
	if has deno.json || has deno.jsonc; then step test . "deno test"; fi
fi
echo "@@ done"
exit 0
