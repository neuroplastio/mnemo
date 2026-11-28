#!/usr/bin/env bash
# mnemo's gate: gofmt, vet and test, of the library and its tools; the
# join's concurrency test under the race detector; and vet of
# cmd/mnemo-strike, its own module.
set -euo pipefail
cd "$(dirname "$0")/.."
GO=${GO:-go}

echo "== gofmt"
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "gofmt: not formatted:"
	echo "$unformatted"
	exit 1
fi

echo "== vet"
"$GO" vet ./...

echo "== test"
"$GO" test ./...

echo "== race"
"$GO" test -race -run 'TestJoinConcurrent|TestRaceAll' -count 1 .

echo "== mnemo-strike"
"$GO" -C cmd/mnemo-strike vet ./...
