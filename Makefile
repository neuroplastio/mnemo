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

# Rebuild words/v1.txt from the word norms named in NOTICE, downloaded to
# NORMS: conc.xlsx (concreteness), known.xlsx (prevalence), vars.xlsx
# (word variables) and cmudict.dict.
words:
	$(GO) run ./cmd/mnemo-words -conc "$(NORMS)/conc.xlsx" -known "$(NORMS)/known.xlsx" \
		-vars "$(NORMS)/vars.xlsx" -cmudict "$(NORMS)/cmudict.dict" > words/v1.txt.new
	mv words/v1.txt.new words/v1.txt
