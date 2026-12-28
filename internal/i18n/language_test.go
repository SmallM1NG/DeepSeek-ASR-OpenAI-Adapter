package i18n

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCatalog(t *testing.T) {
	// Every locale must accept exactly the arguments supplied by the caller.
	verb := regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z%]`)
	for index, row := range catalog[1:] {
		id := Message(index + 1)
		want := verb.FindAllString(row[0], -1)
		for col, lang := range []Language{English, Chinese, Japanese, Korean, Russian} {
			s := lang.Text(id)
			if s != row[col] || strings.TrimSpace(s) == "" || !utf8.ValidString(s) {
				t.Errorf("%s: missing or invalid translation of %q", lang, row[0])
			}
			if !slices.Equal(verb.FindAllString(s, -1), want) {
				t.Errorf("%s: incompatible placeholders: %q vs %q", lang, s, row[0])
			}
		}
		if Language("").Text(id) != row[0] {
			t.Errorf("zero-value language didn't default to English for %q", row[0])
		}
	}
}
