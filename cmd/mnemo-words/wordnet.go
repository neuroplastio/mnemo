package main

import (
	"archive/zip"
	"encoding/json"
	"strings"
)

// physicalEntity is WordNet's physical_entity.n.01 in Open English
// WordNet: "an entity that has physical existence".
const physicalEntity = "00001930-n"

// wordnet is what the build reads from Open English WordNet's JSON: each
// lowercase word's noun senses, commonest first, and how many verb and
// adjective senses it has; and each noun synset's hypernyms and
// lexicographer file (noun.person, noun.artifact, ...).
type wordnet struct {
	senses    map[string][]string // word → its noun synsets
	others    map[string][2]int   // word → its verb and adjective senses
	hypernyms map[string][]string // synset → its hypernyms
	lexfile   map[string]string   // synset → its lexicographer file
	physical  map[string]bool     // synset → whether it is a physical entity, as found
}

func readWordNet(path string) (*wordnet, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	wn := &wordnet{
		senses:    map[string][]string{},
		others:    map[string][2]int{},
		hypernyms: map[string][]string{},
		lexfile:   map[string]string{},
		physical:  map[string]bool{},
	}
	for _, f := range z.File {
		switch {
		case strings.HasPrefix(f.Name, "entries-"):
			var entries map[string]map[string]struct {
				Sense []struct{ Synset string } `json:"sense"`
			}
			if err := readJSON(f, &entries); err != nil {
				return nil, err
			}
			for w, byPOS := range entries {
				for _, s := range byPOS["n"].Sense {
					wn.senses[w] = append(wn.senses[w], s.Synset)
				}
				wn.others[w] = [2]int{len(byPOS["v"].Sense), len(byPOS["a"].Sense) + len(byPOS["s"].Sense)}
			}
		case strings.HasPrefix(f.Name, "noun."):
			var synsets map[string]struct {
				Hypernym []string `json:"hypernym"`
			}
			if err := readJSON(f, &synsets); err != nil {
				return nil, err
			}
			lex := strings.TrimSuffix(f.Name, ".json")
			for id, s := range synsets {
				wn.hypernyms[id] = s.Hypernym
				wn.lexfile[id] = lex
			}
		}
	}
	return wn, nil
}

func readJSON(f *zip.File, v any) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	return json.NewDecoder(r).Decode(v)
}

// concreteFiles are WordNet's lexicographer files of things: a concrete
// sense is a physical entity in one of them. Physical senses elsewhere are
// mostly abstract words' (noun.phenomenon holds "outcome", noun.state
// "jeopardy"), and noun.person is left out: a resource called "beggar" or
// "sister" reads as a remark about someone.
var concreteFiles = map[string]bool{
	"noun.artifact": true, "noun.animal": true, "noun.food": true, "noun.plant": true,
	"noun.object": true, "noun.substance": true, "noun.body": true, "noun.location": true,
}

// concrete reports whether one of the word's first two noun senses is
// concrete. Not only the first: amber's commonest sense in WordNet is the
// colour, and its second the resin.
func (wn *wordnet) concrete(word string) bool {
	s := wn.senses[word]
	for i := 0; i < len(s) && i < 2; i++ {
		if concreteFiles[wn.lexfile[s[i]]] && wn.isPhysical(s[i], 0) {
			return true
		}
	}
	return false
}

// mainlyNoun reports whether the word has at least as many noun senses as
// verb senses, and as adjective senses: "candle" and "anchor" are, "chase"
// and "crude" aren't.
func (wn *wordnet) mainlyNoun(word string) bool {
	n, o := len(wn.senses[word]), wn.others[word]
	return n >= o[0] && n >= o[1]
}

func (wn *wordnet) isPhysical(id string, depth int) bool {
	if p, ok := wn.physical[id]; ok {
		return p
	}
	if id == physicalEntity {
		return true
	}
	if depth > 64 {
		return false
	}
	wn.physical[id] = false // a cycle, should there be one, isn't physical
	p := false
	for _, h := range wn.hypernyms[id] {
		if wn.isPhysical(h, depth+1) {
			p = true
			break
		}
	}
	wn.physical[id] = p
	return p
}
