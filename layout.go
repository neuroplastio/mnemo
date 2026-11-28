package mnemo

// A Layout scores how hard a string is to type on one keyboard layout.
//
// The score is in keystroke equivalents: each key costs 1, plus a strain
// from carpalx's model mod_01 (finger travel, row and finger penalties),
// plus a stroke term between consecutive keys that charges the same hand,
// and sameFinger for one finger twice in a row, the same key included.
// Lower is easier.
type Layout struct {
	name string
	keys map[rune]keyPos
}

type keyPos struct {
	hand, finger, row int
	strain            float64
}

// carpalx mod_01's weights (Krzywinski, carpalx model parameters).
const (
	kBase    = 0.3555
	kPenalty = 0.6423
	kStroke  = 0.4268
	wRow     = 1.3088
	wFinger  = 2.5948

	// sameFinger is what one finger twice in a row costs: more than the
	// hardest key's strain (a pinky on the number row, about 4.35) and
	// kStroke together, so after any key the same finger's keys cost more
	// than every other key.
	sameFinger = 5.0
)

var (
	rowPenalty    = [4]float64{1.5, 0.5, 0, 1} // number, top, home, bottom
	fingerPenalty = [4]float64{0, 0, 0.5, 1}   // index, middle, ring, pinky
	baseEffort    = [4][10]float64{
		{4, 4, 4, 4, 4, 4, 4, 4, 4, 4},
		{2, 2, 2, 2, 2.5, 3, 2, 2, 2, 2},
		{0, 0, 0, 0, 2, 2, 0, 0, 0, 0},
		{2, 2, 2, 2, 3.5, 2, 2, 2, 2, 2},
	}
	columnFinger = [10]int{3, 2, 1, 0, 0, 0, 0, 1, 2, 3}
)

func newLayout(name string, rows [4]string) *Layout {
	l := &Layout{name: name, keys: map[rune]keyPos{}}
	for row, keys := range rows {
		for col, r := range []rune(keys) {
			if col >= 10 {
				break
			}
			hand := 0
			if col >= 5 {
				hand = 1
			}
			finger := columnFinger[col]
			l.keys[r] = keyPos{
				hand:   hand,
				finger: finger,
				row:    row,
				strain: kBase*baseEffort[row][col] + kPenalty*(wRow*rowPenalty[row]+wFinger*fingerPenalty[finger]),
			}
		}
	}
	return l
}

// The layouts mnemo knows, for [Config.Layout].
var (
	QWERTY  = newLayout("qwerty", [4]string{"1234567890", "qwertyuiop", "asdfghjkl;", "zxcvbnm,./"})
	Colemak = newLayout("colemak", [4]string{"1234567890", "qwfpgjluy;", "arstdhneio", "zxcvbkm,./"})
	Dvorak  = newLayout("dvorak", [4]string{"1234567890", "',.pyfgcrl", "aoeuidhtns", ";qjkxbmwvz"})
)

// Name names the layout.
func (l *Layout) Name() string { return l.name }

// Cost is the typing score of s, case ignored. A character the layout
// doesn't place costs 3 keystroke equivalents and breaks the chain of
// pairs.
func (l *Layout) Cost(s string) float64 {
	total := 0.0
	var prev keyPos
	havePrev := false
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		k, ok := l.keys[r]
		if !ok {
			total += 3
			havePrev = false
			continue
		}
		total += 1 + k.strain
		switch {
		case havePrev && k.hand == prev.hand && k.finger == prev.finger:
			total += sameFinger
		case havePrev && k.hand == prev.hand:
			total += kStroke
		}
		prev, havePrev = k, true
	}
	return total
}
