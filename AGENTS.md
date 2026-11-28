# mnemo: agent guide

mnemo is a Go library for short ids and memorable names (see README.md).
Its license is Apache-2.0; the word list's source is credited in NOTICE.

- **Data in, data out.** No files, no clock, no goroutines, no store: the
  program passes `now` and a `*rand.Rand`, and saves ids, names and
  `Index.Freed()` itself.
- **Ids never grow and names are assigned whole.** Only `Show` shortens.
- **`Show` and `Resolve` must agree:** every shown form, and a shown prefix
  alone, resolves to its entry. `TestShowResolvesBack` holds that line.
- **A word list's order is its format.** A new list is a new version
  (`words/v2.txt`, `Words2`); never reorder or edit a released one.
- **The gate is `mise exec -- make check`.** `make sim` gives the metrics a
  generator change has to be judged by.
- **mnemo stands on its own:** no mention of private repositories in code,
  docs or tests.
