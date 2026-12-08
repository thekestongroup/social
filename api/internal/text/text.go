// Package text finds the @mentions and #hashtags in what people write. The
// app (src/lib/richtext.ts) finds them the same way, to show them as links.
package text

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Mentions: the usernames mentioned (@ben), lowercase, each once, in order.
// A username is 3 to 30 letters (a-z), numbers or underscores, after the
// start or a character that isn't one of those (so not an email address).
func Mentions(s string) []string {
	return find(s, '@', isASCIIWord, 3, 30, nil)
}

// Tags: the hashtags (#keston), lowercase without the #, each once, in order.
// Letters (any language), numbers and underscores, up to 50, with at least
// one letter (#1 isn't a hashtag).
func Tags(s string) []string {
	return find(s, '#', isWord, 1, 50, func(t string) bool { return strings.IndexFunc(t, unicode.IsLetter) >= 0 })
}

func isASCIIWord(r rune) bool {
	return r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

func isWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) }

func find(s string, sigil rune, in func(rune) bool, min, max int, ok func(string) bool) []string {
	var out []string
	seen := map[string]bool{}
	prev := rune(-1)
	for i, r := range s {
		// After the start, a space or punctuation: not inside a word, an
		// email address or a link (a/#b).
		if r == sigil && (prev == -1 || !isWord(prev) && !strings.ContainsRune("@#./&=", prev)) {
			rest := s[i+utf8.RuneLen(r):]
			end := strings.IndexFunc(rest, func(r rune) bool { return !in(r) })
			if end < 0 {
				end = len(rest)
			}
			word := strings.ToLower(rest[:end])
			// Too long, or running on into characters a username can't have
			// (é): not a mention.
			n := utf8.RuneCountInString(word)
			next, _ := utf8.DecodeRuneInString(rest[end:])
			if n >= min && n <= max && (end == len(rest) || !isWord(next)) && (ok == nil || ok(word)) && !seen[word] {
				seen[word] = true
				out = append(out, word)
			}
		}
		prev = r
	}
	return out
}
