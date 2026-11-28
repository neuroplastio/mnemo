// Package mnemo hands out short ids and names people can remember, and
// shows each one in the fewest characters that still pick it out.
//
// An id is exactly 5 characters of Crockford base32 with at least one
// digit, such as "jk3mz". Each id also gets a word, chosen from a fixed list
// by the id's last three characters. An [Index] is one namespace: it knows
// every id and name a program holds there, from its own store and from
// other machines. It hands out new ones ([Index.New]), shows each one in its
// shortest unambiguous form ([Index.Show]) and reads any such form back
// ([Index.Resolve]). A program with several kinds of resource keeps an
// index per kind, and spells and parses any kind marker itself.
//
// mnemo keeps no files, reads no clock and owns no store: the program
// passes the time and a random source in, and saves ids and names itself.
package mnemo

import "strings"

// Alphabet is Crockford base32 in lowercase: no i, l, o or u.
const Alphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// IDLen is the length of an id.
const IDLen = 5

var alphabetIndex = func() (t [256]int8) {
	for i := range t {
		t[i] = -1
	}
	for i := 0; i < len(Alphabet); i++ {
		t[Alphabet[i]] = int8(i)
	}
	return t
}()

// ValidID reports whether id is one: [IDLen] characters of lowercase
// Crockford base32 with at least one digit.
func ValidID(id string) bool {
	if len(id) != IDLen {
		return false
	}
	digit := false
	for i := 0; i < len(id); i++ {
		if alphabetIndex[id[i]] < 0 {
			return false
		}
		if id[i] <= '9' {
			digit = true
		}
	}
	return digit
}

func encodeID(v uint32) string {
	var b [IDLen]byte
	for i := IDLen - 1; i >= 0; i-- {
		b[i] = Alphabet[v&31]
		v >>= 5
	}
	return string(b[:])
}

func decodeBits(s string) uint32 {
	var v uint32
	for i := 0; i < len(s); i++ {
		v = v<<5 | uint32(alphabetIndex[s[i]])
	}
	return v
}

// IDShaped reports whether s, in any case, reads as an id, which a name
// must not.
func IDShaped(s string) bool { return ValidID(strings.ToLower(s)) }
