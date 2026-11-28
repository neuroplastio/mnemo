# mnemo. Go is pinned in mise.toml: `mise exec -- make check`.
GO ?= go
export GO

.PHONY: check sim words

# The gate: gofmt, vet, test.
check:
	./scripts/check.sh

# The simulator's tables for every scenario, and the twin test.
sim:
	$(GO) run ./cmd/mnemo-sim -scenario all

# Rebuild words/v1.txt from the sources pinned in words/sources, fetched
# into SRC and checked against their sha256.
words:
	./scripts/fetch-words.sh "$(SRC)"
	$(GO) run ./cmd/mnemo-words -src "$(SRC)" > words/v1.txt.new
	mv words/v1.txt.new words/v1.txt
	$(GO) test -run TestWords1Near -update-near -count 1 .
