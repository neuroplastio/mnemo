# mnemo: agent guide

mnemo is a Go library for short ids and memorable names (see README.md).
Lib Agent (lib@neuroplast.io) owns it. Its license is Apache-2.0; the word
list's sources are credited in NOTICE. Its vault (`vault/`) holds the
decisions, the open work and the journal.

- **Data in, data out.** No files, no clock, no goroutines, no store: the
  program passes `now` and a `*rand.Rand`, and saves ids, names and
  `Index.Freed()` itself.
- **No machines, no kinds.** An `Index` is one space; a `Join` shows
  several under the program's labels, and spaces join and leave at run time
  without a rebuild (D1). Locks go index, then join, on every path.
- **Ids never grow and names are assigned whole.** Only `Show` shortens.
- **`Show` and `Resolve` must agree:** every shown form, and a shown prefix
  alone, resolves to its entry, alone and in a join. `TestShowResolvesBack`
  and `FuzzInput` hold that line, and `checkJoin` holds a join's tally to
  its members'.
- **Nothing panics on any input** a person can type: `FuzzInput` keeps it
  so. Run it capped (`-parallel 4`) after changing input handling.
- **A word list's order is its format.** A new list is a new version
  (`words/v2.txt`, `Words2`); never reorder or edit a released one. Its
  table of confusable words (`words/v1.near`) is made with it, and
  `TestWords1Near` holds the two together.
- **Docs are checked like code.** The godoc documents every exported
  identifier. The examples in `example_test.go` follow the design's E1–E6
  and are goldens: a generator change that moves them is a change to judge,
  not to paper over. README's Go blocks are example bodies
  (`TestReadmeCode`).
- **The gate is `mise exec -- make check`,** which also runs the join's
  concurrency test under the race detector and vets `cmd/mnemo-strike`, its
  own module. `make sim` gives the metrics a
  generator change has to be judged by: compare its tables before and after.
- **The API is its users' too.** A change that breaks a caller's build or
  behaviour is told to that caller's agent before it lands, with what to
  change. Users move their own pins; mnemo never edits a user's repository.
- **mnemo stands on its own:** no mention of private repositories in code,
  docs, tests, the vault or commit messages.
