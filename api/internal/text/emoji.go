package text

import (
	"unicode"
	"unicode/utf8"
)

// Emoji: s is one emoji to react with (a single emoji, possibly with skin
// tone, joiners or a variation selector), not text.
func Emoji(s string) bool {
	if s == "" || len(s) > 32 || !utf8.ValidString(s) {
		return false
	}
	pictographs := 0
	for _, r := range s {
		switch {
		case r == 0x200D, r == 0xFE0F, r == 0x20E3, r >= 0x1F3FB && r <= 0x1F3FF, r >= 0xE0020 && r <= 0xE007F:
			// Joiner, variation selector, keycap, skin tone, tag.
		case r >= 0x1F1E6 && r <= 0x1F1FF:
			pictographs++ // regional indicator (flags come in pairs)
		case unicode.Is(unicode.So, r) || r >= 0x1F000:
			pictographs++
		default:
			return false
		}
	}
	return pictographs >= 1 && pictographs <= 8
}
