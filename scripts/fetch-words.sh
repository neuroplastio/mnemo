#!/bin/sh
# Download the word list's sources, at their pins, into $1, and check them
# against words/sources/sources.sha256.
set -eu
dir=${1:?usage: fetch-words.sh DIR}
sums=$(cd "$(dirname "$0")/.." && pwd)/words/sources/sources.sha256
mkdir -p "$dir"
cd "$dir"
get() { [ -f "$1" ] || { curl -fsSL -o "$1.part" "$2" && mv "$1.part" "$1"; }; }
get scowl-pre.txt https://raw.githubusercontent.com/en-wl/wordlist/7e99edab8e32f9f9ea2b15f249ca8d4d67237410/data/scowl-pre.txt
get english-wordnet-2025-json.zip https://github.com/globalwordnet/english-wordnet/releases/download/2025-edition/english-wordnet-2025-json.zip
get cmudict.dict https://raw.githubusercontent.com/cmusphinx/cmudict/74790861f652b15e4ac49015a90074ad62a27690/cmudict.dict
sha256sum -c "$sums"
