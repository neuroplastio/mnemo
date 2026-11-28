# mnemo

Short ids and names people can remember, for Go programs.

mnemo hands out an id like `kjk5q` together with a word like `museum`.
It shows each one in the fewest characters that still pick it out, and reads
any of those shorter forms back:

| when | shown |
|---|---|
| the word is unique | `amber` |
| two resources share the word | `amber a4` and `amber a9` |
| two spaces handed out the same id | `east:lion` |

```
go get neuroplast.io/mnemo
```

```go
ix := mnemo.NewIndex(mnemo.Config{})
rng := rand.New(rand.NewPCG(1, 1))

e, err := ix.New(now, rng)
if err != nil {
	panic(err)
}
fmt.Println(e.ID, e.Name)
fmt.Println(show(ix, e.ID))
fmt.Println(ix.Resolve(e.Name[:2]))
// Output:
// kjk5q museum
// museum
// [{kjk5q museum}]
```

`show` is `mnemo.Format` of `Index.Show`. This and the other examples are
in [`example_test.go`](example_test.go) and on
[pkg.go.dev](https://pkg.go.dev/neuroplast.io/mnemo).

## The model

- **An id is 5 characters** of lowercase Crockford base32 (no `i l o u`)
  with at least one digit, so it never reads as a word: 28,400,800 ids. It is
  assigned whole, never grows, and is free again once the program removes
  it.
- **A name is one word, assigned with the id.** The default word comes from
  the id's last three characters, so every id has one, even an id from
  another space with no record attached. The program stores the name, and
  a person may rename it. Names needn't be unique.
- **An index is one space:** ids are unique in it. Kinds of resource are the
  program's: an id carries none, and the program picks which entries a
  command reads against.
- **Only the display shortens,** and only as far as the entries allow: the
  name alone, then the shortest id prefix that no other id shares, then the
  space's label for a true collision. The prefix alone also reads back.
- **Input is read without case:** a name, a unique prefix of a name, an id, a
  unique prefix of an id, or any shown form, after `label:` if needed. An
  exact match wins over a prefix. More than one match is ambiguous: the
  program refuses it and shows each match's form, and never guesses.

## Spaces

A program that also knows other spaces, other machines' ids say, keeps an
`Index` for each and puts them in a `Join` under labels it picks. Here
`east` and `west` each hold an `amber`:

```go
east, west := mnemo.NewIndex(mnemo.Config{}), mnemo.NewIndex(mnemo.Config{})
if err := east.Add(mnemo.Entry{ID: "a4m17"}); err != nil { // amber
	panic(err)
}
if err := west.Add(mnemo.Entry{ID: "a9t17"}); err != nil { // amber too
	panic(err)
}
all := mnemo.NewJoin()
if err := all.Add("east", east); err != nil {
	panic(err)
}
s, _ := all.Show("east", "a4m17")
fmt.Println(mnemo.Format(s))

if err := all.Add("west", west); err != nil {
	panic(err)
}
for _, m := range all.Resolve("amber") {
	s, _ := all.Show(m.Space, m.Entry.ID)
	fmt.Println(m.Space, mnemo.Format(s))
}

// west leaves: east's amber is alone again.
if err := all.Remove("west"); err != nil {
	panic(err)
}
s, _ = all.Show("east", "a4m17")
fmt.Println(mnemo.Format(s))
// Output:
// amber
// east amber a4
// west amber a9
// amber
```

`all.New("east", now, rng)` hands out an id in east whose word no space
uses. The join keeps its own tally of every space's ids and names. A space is
merged in when it joins and taken out when it leaves, and each index tells
its joins of every change as it happens, so nothing is rebuilt. Indexes and
joins are safe for concurrent use, and their reads run together. The
`*rand.Rand` is not: give each goroutine its own, or guard a shared one.

## The generator

`New` doesn't build ids. It draws 64 random candidates and ranks them,
preferring in order:

1. a word not freed within the hazard window (7 days), so that a stale
   handle reaches nothing rather than a new resource;
2. an unused word;
3. a word no live word could be taken for: none shares its first three
   letters or is within 2 edits;
4. the word freed longest ago;
5. no existing shown form made longer;
6. no id prefix freed within the window, then the one freed longest ago;
7. the shortest shown prefix;
8. a prefix cheap to type on the configured layout (QWERTY, Colemak or
   Dvorak), within 15% of the cheapest, scored as typed after `Config.Lead`
   when the program sets one.

Through a join, every space counts. It picks at random among what is left,
so two programs out of touch, with the same entries, still draw different
ids.

## What the program keeps

mnemo keeps no files, reads no clock, starts no goroutine and owns no store.
The program passes `now` and a `*rand.Rand` in, and saves three things:

- each resource's `Entry`, its id and name, and which space it is in;
- the `Freed` records from `Index.Freed()`, so a restart doesn't hand a
  recently freed word out again;
- its own configuration, the same on every start.

On start it gives them back with `Index.Add` and `Index.AddFreed`.

## The word list

`Words1` is 2,048 concrete, common English nouns of 4 to 8 letters. Each is
at least 2 edits from every other, none sounds like another, no two start
with the same four letters, and none is offensive, a tech term or a word
programs reserve. A list's order is its format, so a released list never
changes: a new one is a new version.

`cmd/mnemo-words` builds it, by rule, from three openly licensed sources
pinned in [`words/sources`](words/sources): SCOWL for which words are common
nouns, Open English WordNet for which are concrete, and the CMU Pronouncing
Dictionary for how they sound. It takes the commonest first. NOTICE credits
them.

## Tools

- `cmd/mnemo-sim` replays workloads through the generator and reports shown
  length, stability, stale handles, refusals, clashes, typing cost and kept
  entropy, against random ids and counters: `make sim`.
- `cmd/mnemo-words` builds the word list: `make words SRC=<dir>` fetches
  its sources into a directory and builds it, and then its table of words
  a person could take for each other (`words/v1.near`), which ships with
  the list so no program builds it at run time.
- `cmd/mnemo-strike`, in its own module, is a typing game on the handles for
  a [hotty](https://github.com/neuroplastio/hotty) terminal, built on
  [hotty-surf](https://github.com/neuroplastio/hotty-surf). Aliens fall,
  each a resource of an index, and you shoot one by typing the highlighted
  part, the shortest input that picks it out. Run it with `go run .` in its
  directory.

## Status

v0: the API may still change, with the minor version raised for a break.
The gate is `mise exec -- make check`.

## Licence

Apache-2.0. The sources of the word list are credited in NOTICE.
