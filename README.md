# mnemo

Short ids and names people can remember.

mnemo hands out ids like `jk3mz` (5 Crockford base32 characters with a
digit) together with a word like `amber`. It shows each one in the fewest
characters that still pick it out: `amber` when the word is unique,
`amber jk` when it is shared, `fw:amber` when two machines handed out the
same id. Every shown form, and any unique prefix of a name or an id, reads
back.

```go
ix := mnemo.NewIndex(mnemo.Config{Machine: "fw"})
e, _ := ix.New(now, rng)                      // {fw jk3mz amber}
s, _ := ix.Show(mnemo.Ref{ID: e.ID})          // mnemo.Format(s) == "amber"
ix.Resolve("amb")                             // [{fw jk3mz amber}]
ix.Remove(mnemo.Ref{ID: e.ID}, now)
```

- **An index is one namespace.** A program with several kinds of resource
  keeps an index per kind, and adds and strips any kind marker itself.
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
  3. a word no live word could be taken for (same first three letters, or
     within 2 edits);
  4. the oldest freed;
  5. no shown form made longer;
  6. a short prefix;
  7. a prefix with cheap keys on QWERTY, Colemak or Dvorak, scored as
     typed after `Config.Lead` (a kind letter, say) when the program
     sets one.

  Ties are picked at random, so machines out of touch still draw apart.
- **No files, no clock, no store.** The program passes time and randomness
  in and keeps its ids and names itself.

`cmd/mnemo-sim` measures it (shown length, stability, stale handles,
refusals, clashes, typing cost, kept entropy) against random ids and
counters.
`cmd/mnemo-strike` is a typing game on the handles, for a hotty terminal
(its own module, on hotty-surf): aliens fall, each a resource of an index,
labelled with its name or its id, and you shoot one by typing the
highlighted part: the shortest input that picks it out.
`cmd/mnemo-words` builds the word list from published word norms:
2,048 concrete, well-known, common English lemmas of 4 to 8 letters, each at
least 2 edits from every other and none sounding alike.

Apache-2.0; the sources of the word list are credited in NOTICE.
