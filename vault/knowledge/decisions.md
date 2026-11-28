# Decisions

Append-only. A later decision that changes an earlier one says so, and the
earlier one stays.

## D1, 2026-11-28: an index is a space, and a join holds several

mnemo knows no machines (the maintainer: "mnemo should not be aware of any
machines"). An `Index` is one space, whose ids are unique in it, and an
`Entry` is an id and a name. A program that knows several spaces keeps an
index for each and puts them in a `Join` under labels it picks; the join
shows and resolves across them and hands out ids apart from all of them.
The label shows only for a true collision, and only while the name doesn't
tell the two apart: an entry whose name nobody else has is shown by its
name alone.

Spaces join and leave at run time, from any goroutine, and the join is
never rebuilt (the maintainer: "we should not require rebuilding shared
index when adding / removing machines"). The join keeps its own tally of
every space's ids and names: a space's sorted ids and names are merged in
when it joins and subtracted when it leaves, and each index tells its joins
of every change as it makes it. Locks go index first, then join, on every
path, and reads take only the join's lock. `TestJoinConcurrent` runs under
the race detector in the gate.

## D2, 2026-11-28: answers come in order

`Resolve` and `Entries` answer in id order and then label order, and
`Freed` answers names and then prefixes, each in order. A program lists
ambiguous matches as they come, so a map's order would reorder them on
every call.

## D3, 2026-11-28: a name is printable

`ValidName` takes 1 to 64 bytes of UTF-8 with no space, control character
or `:` (Unicode's), and nothing shaped like an id. Before, only ASCII space,
tab and newlines were refused, so a name could hold a NUL or a no-break
space and print as something else.

## D4, 2026-11-28: no panic on any input

Every exported function answers for any input. `Words.ForID` answers `""`
for a string that isn't an id, where it had indexed past a short one.
`FuzzInput` holds the rule.

## D5, 2026-11-28: a freed record past Remember is never freed

A freed record older than `Config.Remember` ranks as a word or prefix never
freed, whether or not it has been pruned yet. Before, one past Remember but
not yet pruned ranked as freed longest ago, above a word never used.
