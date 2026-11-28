package main

import (
	"bufio"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// A noun is a lemma SCOWL lists as a noun in American spelling.
type noun struct {
	size  int  // the smallest SCOWL size it is in: smaller is commoner
	esl   bool // in 3esl, the core list for learners of English
	often bool // tagged ukfreq at its smallest size: in a frequency list too
}

// scowl is what the build reads from SCOWLv2's scowl-pre.txt.
type scowl struct {
	nouns map[string]noun
	// forms are the inflected forms of every lemma, such as "glasses" of
	// "glass" and "rose" of "rise", which a lemma of the same spelling
	// may be mistaken for.
	forms map[string]bool
}

var (
	spellingInfo = regexp.MustCompile(`^(?:[ABZCD_][.=?v~V\-@x]?|\+)$`)
	lemmaInfo    = regexp.MustCompile(`^[-@!]?(.+?)[*\-@~!†]? <([^/>]+)(?:/[^>]*)?>`)
	letters      = regexp.MustCompile(`^[a-z]+$`)
)

// readSCOWL reads scowl-pre.txt. A line is
//
//	SIZE [REGION] [TAG]... [SIZE [TAG]...]...: [SPELLING: ]LEMMA <POS>[: FORM, ...]
//
// and a LEMMA of "-" is the previous line's.
func readSCOWL(path string) (*scowl, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := &scowl{nouns: map[string]noun{}, forms: map[string]bool{}}
	last := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		parts := strings.Split(line, ": ")
		if len(parts) < 2 {
			continue
		}
		info, rest := strings.Fields(parts[0]), parts[1:]
		if spellingInfo.MatchString(rest[0]) {
			rest = rest[1:]
		}
		if len(info) == 0 || len(rest) == 0 {
			continue
		}
		m := lemmaInfo.FindStringSubmatch(rest[0])
		if m == nil {
			continue
		}
		word, pos := m[1], m[2]
		if word == "-" {
			word = last
		} else {
			last = word
		}
		for _, e := range rest[1:] {
			for _, form := range strings.FieldsFunc(e, func(r rune) bool { return r == ',' || r == '|' || r == '(' || r == ')' }) {
				form = strings.Trim(form, " *-@~!†")
				if form != word && letters.MatchString(form) {
					s.forms[form] = true
				}
			}
		}
		if pos != "n" || !letters.MatchString(word) || !american(info) {
			continue
		}
		size, err := strconv.Atoi(info[0])
		if err != nil {
			continue
		}
		n, seen := s.nouns[word]
		if !seen || size < n.size {
			n.size = size
			n.often = false
			for _, t := range info[1:] {
				if _, err := strconv.Atoi(t); err == nil {
					break
				}
				n.often = n.often || t == "[ukfreq]"
			}
		}
		n.esl = n.esl || strings.Contains(parts[0], "[3esl]")
		s.nouns[word] = n
	}
	return s, sc.Err()
}

// american reports whether a line's SCOWL info holds for American
// English: it names no region, or names US.
func american(info []string) bool {
	other := false
	for _, t := range info {
		switch t {
		case "US":
			return true
		case "GB", "CA", "AU":
			other = true
		}
	}
	return !other
}
