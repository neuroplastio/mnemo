// mnemo-words builds mnemo's word list from openly licensed dictionaries.
//
//	scripts/fetch-words.sh DIR
//	mnemo-words -src DIR > words/v1.txt
//
// It reads three sources, pinned in words/sources: SCOWLv2 for which words
// are nouns and how common each is, Open English WordNet for which are
// concrete, and the CMU Pronouncing Dictionary for how each sounds.
//
// A word is a candidate if it is:
//   - a noun lemma of SCOWLv2 in American spelling, -min to -max letters
//     of a–z, in SCOWL size -size-max or smaller;
//   - not an inflected form of another lemma ("glasses", "rose");
//   - concrete: one of its first two noun senses in WordNet is a physical
//     entity among things (artifacts, animals, food, plants, natural
//     objects, substances, the body, places), not a person or a
//     phenomenon;
//   - mainly a noun: it has no more verb senses, and no more adjective
//     senses, than noun senses;
//   - pronounceable: the CMU dictionary has it;
//   - not blocked (-block: the blocklist, the obscene list and the tech
//     words) and not reserved (-reserved).
//
// Candidates are ranked commonest first: by SCOWL size, then those in the
// 3esl learners' list, then those in a frequency list, and then by a hash
// of the word, so that no letter of the alphabet is favoured. They are taken
// in that order, each that is at least 2 edits (Damerau, OSA) from every
// word taken, sounds like none of them, and, with -prefix, shares its first
// -prefix letters with none of them, until the list has -n words. The list
// is written in alphabetical order. With -why, every candidate left out is
// written to that file with the reason.
package main

import (
	"bufio"
	"cmp"
	"flag"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"neuroplast.io/mnemo"
)

type opts struct {
	src, block, reserved, why  string
	n, minLen, maxLen, sizeMax int
	prefix                     int
}

func main() {
	var o opts
	flag.StringVar(&o.src, "src", "", "the directory scripts/fetch-words.sh filled")
	flag.StringVar(&o.block, "block", "words/blocklist.txt,words/ldnoobw-en.txt,words/tech.txt", "blocked words, comma-separated files; a line starting with ~ blocks every word containing it")
	flag.StringVar(&o.reserved, "reserved", "words/reserved.txt", "reserved words")
	flag.StringVar(&o.why, "why", "", "write each candidate left out, and why, to this file")
	flag.IntVar(&o.n, "n", 2048, "words in the list, a power of two")
	flag.IntVar(&o.minLen, "min", 4, "shortest word")
	flag.IntVar(&o.maxLen, "max", 8, "longest word")
	flag.IntVar(&o.sizeMax, "size-max", 50, "the largest SCOWL size taken: 35 small, 50 medium, 60 medium-large")
	flag.IntVar(&o.prefix, "prefix", 4, "letters no two words start alike; 0 for none")
	flag.Parse()
	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "mnemo-words:", err)
		os.Exit(1)
	}
}

type cand struct {
	word  string
	n     noun
	hash  uint32
	prons []string
}

func run(o opts) error {
	if o.src == "" {
		return fmt.Errorf("-src is needed: run scripts/fetch-words.sh DIR first")
	}
	sc, err := readSCOWL(filepath.Join(o.src, "scowl-pre.txt"))
	if err != nil {
		return err
	}
	wn, err := readWordNet(filepath.Join(o.src, "english-wordnet-2025-json.zip"))
	if err != nil {
		return err
	}
	prons, err := readCMU(filepath.Join(o.src, "cmudict.dict"))
	if err != nil {
		return err
	}
	block := map[string]string{}
	var roots []string
	for _, path := range strings.Split(o.block, ",") {
		b, err := readWords(path)
		if err != nil {
			return err
		}
		for _, w := range b {
			if r, ok := strings.CutPrefix(w, "~"); ok {
				roots = append(roots, r)
			} else if block[w] == "" {
				block[w] = filepath.Base(path)
			}
		}
	}
	res, err := readWords(o.reserved)
	if err != nil {
		return err
	}
	reserved := map[string]bool{}
	for _, w := range res {
		reserved[w] = true
	}

	var why []string
	type step struct {
		name string
		left int
	}
	var steps []step
	drop := func(w, reason string) { why = append(why, w+"\t"+reason) }

	words := make([]string, 0, len(sc.nouns))
	for w := range sc.nouns {
		words = append(words, w)
	}
	slices.Sort(words)
	steps = append(steps, step{"SCOWL noun lemmas, American, a–z", len(words)})
	filter := func(name string, reason func(w string) string) {
		words = slices.DeleteFunc(words, func(w string) bool {
			if r := reason(w); r != "" {
				drop(w, r)
				return true
			}
			return false
		})
		steps = append(steps, step{name, len(words)})
	}
	filter(fmt.Sprintf("%d to %d letters", o.minLen, o.maxLen), func(w string) string {
		if len(w) < o.minLen || len(w) > o.maxLen {
			return "length"
		}
		return ""
	})
	filter(fmt.Sprintf("SCOWL size %d or smaller", o.sizeMax), func(w string) string {
		if s := sc.nouns[w].size; s > o.sizeMax {
			return fmt.Sprintf("SCOWL size %d", s)
		}
		return ""
	})
	filter("not an inflected form of another lemma", func(w string) string {
		if sc.forms[w] {
			return "an inflected form of another lemma"
		}
		return ""
	})
	filter("concrete in WordNet", func(w string) string {
		if !wn.concrete(w) {
			return "not concrete in WordNet"
		}
		return ""
	})
	filter("mainly a noun in WordNet", func(w string) string {
		if !wn.mainlyNoun(w) {
			return "more verb or adjective senses than noun"
		}
		return ""
	})
	filter("in the CMU dictionary", func(w string) string {
		if len(prons[w]) == 0 {
			return "no pronunciation"
		}
		return ""
	})
	filter("not reserved", func(w string) string {
		if reserved[w] {
			return "reserved"
		}
		return ""
	})
	for _, file := range []string{"blocklist.txt", "ldnoobw-en.txt", "tech.txt"} {
		filter("not in "+file, func(w string) string {
			if block[w] == file {
				return "in " + file
			}
			if file == "blocklist.txt" {
				for _, r := range roots {
					if strings.Contains(w, r) {
						return "contains the blocked " + r
					}
				}
			}
			return ""
		})
	}

	cands := make([]cand, len(words))
	for i, w := range words {
		h := fnv.New32a()
		h.Write([]byte(w))
		cands[i] = cand{word: w, n: sc.nouns[w], hash: h.Sum32(), prons: prons[w]}
	}
	slices.SortFunc(cands, func(a, b cand) int {
		return cmp.Or(
			cmp.Compare(a.n.size, b.n.size),
			cmp.Compare(b2i(b.n.esl), b2i(a.n.esl)),
			cmp.Compare(b2i(b.n.often), b2i(a.n.often)),
			cmp.Compare(a.hash, b.hash),
			strings.Compare(a.word, b.word),
		)
	})

	var list []string
	sounds := map[string]string{}
	starts := map[string]string{}
	sound, edit, start, unused := 0, 0, 0, 0
	for _, c := range cands {
		if len(list) == o.n {
			unused++
			continue
		}
		if t := soundsLike(c.prons, sounds); t != "" {
			drop(c.word, "sounds like "+t)
			sound++
			continue
		}
		if t := near(c.word, list); t != "" {
			drop(c.word, "one edit from "+t)
			edit++
			continue
		}
		if o.prefix > 0 {
			if t := starts[head(c.word, o.prefix)]; t != "" {
				drop(c.word, "starts like "+t)
				start++
				continue
			}
		}
		list = append(list, c.word)
		for _, p := range c.prons {
			sounds[p] = c.word
		}
		if o.prefix > 0 {
			starts[head(c.word, o.prefix)] = c.word
		}
	}
	if o.why != "" {
		slices.Sort(why)
		if err := os.WriteFile(o.why, []byte(strings.Join(why, "\n")+"\n"), 0o644); err != nil {
			return err
		}
	}
	for _, s := range steps {
		fmt.Fprintf(os.Stderr, "mnemo-words: %5d  %s\n", s.left, s.name)
	}
	fmt.Fprintf(os.Stderr, "mnemo-words: taken commonest first: %d sound like a word taken, %d are one edit from one, %d start like one; %d taken, %d left over\n",
		sound, edit, start, len(list), unused)
	if len(list) < o.n {
		return fmt.Errorf("only %d words, of %d asked", len(list), o.n)
	}
	slices.Sort(list)
	if _, err := mnemo.NewWords("check", list); err != nil {
		return err
	}
	out := bufio.NewWriter(os.Stdout)
	for _, w := range list {
		fmt.Fprintln(out, w)
	}
	return out.Flush()
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func head(w string, n int) string {
	if len(w) < n {
		return w
	}
	return w[:n]
}

func near(w string, list []string) string {
	for _, t := range list {
		if mnemo.Distance(w, t) < 2 {
			return t
		}
	}
	return ""
}

func soundsLike(prons []string, sounds map[string]string) string {
	for _, p := range prons {
		if t := sounds[p]; t != "" {
			return t
		}
	}
	return ""
}

// readCMU reads each word's pronunciations, stress marks dropped.
func readCMU(path string) (map[string][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string][]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		w := fields[0]
		if i := strings.IndexByte(w, '('); i > 0 {
			w = w[:i]
		}
		ph := make([]string, len(fields)-1)
		for i, p := range fields[1:] {
			ph[i] = strings.TrimRight(p, "012")
		}
		out[w] = append(out[w], strings.Join(ph, " "))
	}
	return out, sc.Err()
}

// readWords reads one word a line, skipping blank lines and # comments.
func readWords(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		out = append(out, strings.ToLower(fields[len(fields)-1]))
	}
	return out, sc.Err()
}
