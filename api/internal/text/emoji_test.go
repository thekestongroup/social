package text

import "testing"

func TestEmoji(t *testing.T) {
	for s, want := range map[string]bool{
		"👍": true, "❤️": true, "👍🏽": true, "👨‍👩‍👧": true, "🇬🇧": true, "🎉": true,
		"": false, "a": false, "lol": false, "👍 ": false, "<b>": false, "1": false,
	} {
		if got := Emoji(s); got != want {
			t.Errorf("Emoji(%q) = %v, want %v", s, got, want)
		}
	}
}
