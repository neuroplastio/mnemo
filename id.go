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
	encodeIDTo(&b, v)
	return string(b[:])
}

func encodeIDTo(b *[IDLen]byte, v uint32) {
	for i := IDLen - 1; i >= 0; i-- {
		b[i] = Alphabet[v&31]
		v >>= 5
	}
}

func decodeBits(s string) uint32 {
	var v uint32
	for i := 0; i < len(s); i++ {
		v = v<<5 | uint32(alphabetIndex[s[i]])
	}
	return v
}

// IDShaped reports whether s, in any case, reads as an id, which a name
// must not: [Index.Resolve] reads input without case.
func IDShaped(s string) bool { return ValidID(strings.ToLower(s)) }
