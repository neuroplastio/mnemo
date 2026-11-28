// Package mnemo hands out short ids and names people can remember, and
// shows each one in the fewest characters that still pick it out.
//
// An id is exactly 5 characters of lowercase Crockford base32 with at
// least one digit, such as "jk3mz": 28,400,800 of them. Each id also has a
// word, chosen from a fixed list ([Words1]) by its last three characters,
// so even an id with no record attached has a name. The two are handed
// out together, at full length, and never grow.
//
// An [Index] is one space: ids are unique in it. It hands out new ones
// ([Index.New]), shows each in its shortest form that reads back
// ([Index.Show]) and reads any such form back ([Index.Resolve]):
//
//   - "amber", the name alone, when no other entry has it;
//   - "amber k", with the id's shortest unique prefix, when the name is
//     shared; the prefix alone, "k", reads back too.
//
// # Spaces
//
// A program that knows several spaces, its own and those of other
// machines, say, keeps an Index for each and puts them in a [Join] under
// labels it picks. The join shows and resolves across them all, and hands
// out ids that every space keeps apart from ([Join.New]). Only an id two
// spaces both hold brings the label in front: "east:amber". Spaces join
// and leave at run time, and nothing is rebuilt when they do.
//
// What a space is, and what kinds of resource it holds, is the program's
// to know: an id carries neither.
//
// # The generator
//
// New doesn't build an id: it draws [Config.Candidates] random ones and
// ranks them, so that the word is unused and unlike every live word,
// nothing a stale handle could reach was freed recently, and no shown form
// grows. Ties are picked at random, so two programs out of touch, with the
// same entries, still draw different ids. [Join.New] lists the ranks.
//
// # Data in, data out
//
// mnemo keeps no files, reads no clock, starts no goroutine and owns no
// store. The program passes the time and a random source in, saves its
// entries itself, and gives them back with [Index.Add] when it starts.
// [Index.Remove] leaves [Freed] records behind, which the program saves
// too ([Index.Freed]) and gives back with [Index.AddFreed]. Indexes and
// joins are safe for concurrent use, and their reads run together; the
// random source is the program's to guard, or to give each goroutine its
// own.
package mnemo
