package text

import (
	"reflect"
	"testing"
)

func TestMentions(t *testing.T) {
	for in, want := range map[string][]string{
		"hi @Ben and @dana_2!":             {"ben", "dana_2"},
		"@ben @ben":                        {"ben"},
		"email ben@keston.co":              nil,
		"@be is too short":                 nil,
		"(@ben), @ben.":                    {"ben"},
		"@abcdefghijklmnopqrstuvwxyz12345": nil,
		"@benç":                            nil,
		"@@ben":                            nil,
	} {
		if got := Mentions(in); !reflect.DeepEqual(got, want) {
			t.Errorf("Mentions(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestTags(t *testing.T) {
	for in, want := range map[string][]string{
		"#Keston rocks #keston #café": {"keston", "café"},
		"number #1":                   nil,
		"a#b, url.com/#x":             nil,
		"#2026goals":                  {"2026goals"},
	} {
		if got := Tags(in); !reflect.DeepEqual(got, want) {
			t.Errorf("Tags(%q) = %v, want %v", in, got, want)
		}
	}
}
