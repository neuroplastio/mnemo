#!/usr/bin/env bash
# mnemo's gate: gofmt, vet and test.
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
