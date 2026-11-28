// Package mnemo hands out short ids and names people can remember, and
// shows each one in the fewest characters that still pick it out.
//
// An id is a kind followed by exactly 5 characters of Crockford base32
// with at least one digit, such as "pjk3mz" (kind "p"). Each id also gets
// a word, chosen from a fixed list by the id's last three characters.
// An [Index] knows every id and name a program holds, from its own store
// and from other machines. It hands out new ones ([Index.New]), shows each
// one in its shortest unambiguous form ([Index.Show]) and reads any such
// form back ([Index.Resolve]).
//
// mnemo keeps no files, reads no clock and owns no store: the program
// passes the time and a random source in, and saves ids and names itself.
package mnemo

import "strings"

// Alphabet is Crockford base32 in lowercase: no i, l, o or u.
const Alphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// PartLen is the length of an id's random part.
const PartLen = 5

// MaxKindLen is the longest kind.
const MaxKindLen = 32

var alphabetIndex = func() (t [256]int8) {
	for i := range t {
		t[i] = -1
	}
	for i := 0; i < len(Alphabet); i++ {
		t[Alphabet[i]] = int8(i)
	}
	return t
}()

// ParseID splits an id into its kind and its random part. The part is the
// last [PartLen] characters, lowercase Crockford base32 with at least one
// digit; the kind is everything before it.
func ParseID(id string) (kind, part string, ok bool) {
	if len(id) <= PartLen {
		return "", "", false
	}
	kind, part = id[:len(id)-PartLen], id[len(id)-PartLen:]
	if !ValidKind(kind) || !validPart(part) {
		return "", "", false
	}
	return kind, part, true
}

// ValidKind reports whether kind can start an id: 1 to [MaxKindLen]
// bytes, a lowercase letter first, then lowercase letters, digits, '.',
// '_' or '-'.
func ValidKind(kind string) bool {
	if kind == "" || len(kind) > MaxKindLen || kind[0] < 'a' || kind[0] > 'z' {
		return false
	}
	for i := 1; i < len(kind); i++ {
		c := kind[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func validPart(part string) bool {
	if len(part) != PartLen {
		return false
	}
	digit := false
	for i := 0; i < len(part); i++ {
		if alphabetIndex[part[i]] < 0 {
			return false
		}
		if part[i] <= '9' {
			digit = true
		}
	}
	return digit
}

func encodePart(v uint32) string {
	var b [PartLen]byte
	for i := PartLen - 1; i >= 0; i-- {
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
func IDShaped(s string) bool {
	_, _, ok := ParseID(strings.ToLower(s))
	return ok
}
