package telemetry

import (
	_ "embed"
	"strings"
)

// wordsFile is the fixed list of words used as badpod.series values, one per
// line. Its order must never change: a cardinality of N always uses the first
// N words, so the same config gives the same series in every version. Words
// may only be added at the end. words_test.go checks this.
//
//go:embed words.txt
var wordsFile string

// words is wordsFile split into lines. Carriage returns are dropped, so a
// checkout with Windows line endings gives the same words.
var words = func() []string {
	var out []string
	for _, line := range strings.Split(wordsFile, "\n") {
		if w := strings.TrimSpace(line); w != "" {
			out = append(out, w)
		}
	}
	return out
}()

// maxCardinality is the most distinct words one gauge can use.
var maxCardinality = len(words)

// seriesWords returns the first n words: the badpod.series values for a
// cardinality of n. n must be between 1 and maxCardinality.
func seriesWords(n int) []string { return words[:n] }
