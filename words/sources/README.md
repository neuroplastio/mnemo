# The word list's sources

`cmd/mnemo-words` builds `words/v1.txt` from these three files, each
pinned to a named version and checked by its sha256 (`sources.sha256`).
`scripts/fetch-words.sh DIR` downloads them into DIR; `make words SRC=DIR`
fetches and builds. None of their data is kept here, only the selected
words; their licences are kept beside this file, as each asks.

| file | what it gives | version | licence |
|---|---|---|---|
| `scowl-pre.txt` | words, their part of speech and inflections, and how common each is (the SCOWL size) | SCOWLv2, [en-wl/wordlist](https://github.com/en-wl/wordlist) tag `rel-2026.02.25`, commit `7e99edab8e32f9f9ea2b15f249ca8d4d67237410`, `data/scowl-pre.txt` | MIT-like, `scowl.LICENSE` |
| `english-wordnet-2025-json.zip` | the senses of each noun and their hypernyms, for concreteness | Open English WordNet [2025 edition](https://github.com/globalwordnet/english-wordnet/releases/tag/2025-edition), tag commit `dc343f2683279ecbb13fab4e2fd778d7b162d287` | CC BY 4.0 and the WordNet licence, `oewn.LICENSE` and `wordnet.LICENSE` |
| `cmudict.dict` | pronunciations, for the sound-alike check | [cmusphinx/cmudict](https://github.com/cmusphinx/cmudict) commit `74790861f652b15e4ac49015a90074ad62a27690` | BSD-style, `cmudict.LICENSE` |

A newer version of a source is a new pin, and a list built from it is a new
list (`words/v2.txt`), since a released list never changes.
