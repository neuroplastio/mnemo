# mnemo

Short ids and names people can remember.

mnemo hands out ids like `pjk3mz` (a kind, then 5 Crockford base32
characters with a digit) together with a word like `amber`. It shows each
resource in the fewest characters that still pick it out: `amber` when the
word is unique, `amber pj` when it is shared, `fw:amber` when two machines
handed out the same id. Every shown form, and any unique prefix of a name or
an id, reads back.

```go
ix := mnemo.NewIndex(mnemo.Config{Machine: "fw"})
e, _ := ix.New("p", now, rng)                 // {fw pjk3mz amber}
s, _ := ix.Show(mnemo.Ref{ID: e.ID})          // mnemo.Format(s) == "amber"
ix.Resolve("amb", "p")                        // [{fw pjk3mz amber}]
ix.Remove(mnemo.Ref{ID: e.ID}, now)
```

- **Ids are assigned whole and never grow.** They're recycled once nothing
  holds them.
- **Names are words, assigned whole.** The default word comes from the id's
  last three characters, so every id has one; a program stores the name and
  may rename it.
- **Only the display shortens,** and only as far as the index allows.
- **The generator steers among random candidates.** In order of rank, it
  prefers:
  1. nothing freed recently;
  2. an unused word;
  3. the oldest freed;
  4. no shown form made longer;
  5. a short prefix;
  6. cheap keys on QWERTY, Colemak or Dvorak.

  Ties are picked at random, so machines out of touch still draw apart.
- **No files, no clock, no store.** The program passes time and randomness
  in and keeps its ids and names itself.

`cmd/mnemo-sim` measures it (shown length, stability, stale handles,
refusals, clashes, typing cost, kept entropy) against random ids and
counters.
`cmd/mnemo-words` builds the word list.

Apache-2.0; the word list is from the EFF (see NOTICE).
