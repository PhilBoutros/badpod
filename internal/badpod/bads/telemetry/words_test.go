package telemetry

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"testing"
)

// frozenHash is the SHA-256 of the first frozenCount words joined with "\n".
// The list is frozen: changing or reordering any of these words changes which
// series a config produces. To add words later, append them to words.txt and
// leave this test as it is.
const (
	frozenCount = 5000
	frozenHash  = "456bb7dc8fc2053f91c98835152ad39d7689b8e7e982eccb3b6eb9c1744979cd"
)

func TestWordListIsFrozen(t *testing.T) {
	if len(words) < frozenCount {
		t.Fatalf("%d words, want at least %d", len(words), frozenCount)
	}
	sum := sha256.Sum256([]byte(strings.Join(words[:frozenCount], "\n") + "\n"))
	if got := hex.EncodeToString(sum[:]); got != frozenHash {
		t.Fatalf("the first %d words changed (hash %s). They must never change or move: append new words at the end instead",
			frozenCount, got)
	}
}

func TestWordListRules(t *testing.T) {
	if len(words) != 5000 {
		t.Errorf("%d words, want exactly 5000", len(words))
	}
	if maxCardinality != len(words) {
		t.Errorf("maxCardinality %d, want %d", maxCardinality, len(words))
	}
	valid := regexp.MustCompile(`^[a-z]{3,10}$`)
	seen := map[string]bool{}
	for i, w := range words {
		if !valid.MatchString(w) {
			t.Errorf("line %d: %q isn't 3 to 10 lowercase letters", i+1, w)
		}
		if seen[w] {
			t.Errorf("line %d: %q is a duplicate", i+1, w)
		}
		seen[w] = true
	}
	// No singular and plural of the same word.
	for _, w := range words {
		var singular string
		switch {
		case strings.HasSuffix(w, "ies") && seen[strings.TrimSuffix(w, "ies")+"y"]:
			singular = strings.TrimSuffix(w, "ies") + "y"
		case strings.HasSuffix(w, "es") && seen[strings.TrimSuffix(w, "es")]:
			singular = strings.TrimSuffix(w, "es")
		case strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && !strings.HasSuffix(w, "us") &&
			!strings.HasSuffix(w, "is") && seen[strings.TrimSuffix(w, "s")]:
			singular = strings.TrimSuffix(w, "s")
		}
		if singular != "" {
			t.Errorf("%q and %q are both in the list", singular, w)
		}
	}
}

func TestSeriesWordsAreTheFirstN(t *testing.T) {
	got := seriesWords(4)
	want := []string{"gold", "glitter", "wander", "lost"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("seriesWords(4) = %v, want %v", got, want)
	}
	if len(seriesWords(maxCardinality)) != 5000 {
		t.Fatal("seriesWords(max) isn't the whole list")
	}
}
