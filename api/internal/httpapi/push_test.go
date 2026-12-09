package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/thekestongroup/social/api/internal/store"
)

func TestPreview(t *testing.T) {
	cases := []struct {
		body, att, text, kind string
	}{
		{"hello\n  there", `[]`, "hello there", ""},
		{"", `[{"kind":"image"}]`, "", "picture"},
		{"", `[{"kind":"voice"}]`, "", "voice"},
		{"", `[{"kind":"gif"}]`, "", "gif"},
		{"", `null`, "", "picture"},
		{"look", `[{"kind":"video"}]`, "look", ""},
	}
	for _, c := range cases {
		text, kind := preview(&store.Message{Body: c.body, Attachments: json.RawMessage(c.att)})
		if text != c.text || kind != c.kind {
			t.Errorf("preview(%q, %s) = %q, %q; want %q, %q", c.body, c.att, text, kind, c.text, c.kind)
		}
	}
	long, _ := preview(&store.Message{Body: strings.Repeat("a", 500)})
	if n := len([]rune(long)); n != 140 || !strings.HasSuffix(long, "…") {
		t.Errorf("long preview: %d runes", n)
	}
}

func TestEnglishText(t *testing.T) {
	if englishText("hi", "") != "hi" || englishText("", "voice") != "Sent a voice message" || englishText("", "x") != "Sent a picture" {
		t.Fatal("englishText")
	}
}

func TestIntersect(t *testing.T) {
	got := intersect([]string{"a", "b", "c"}, []string{"c", "a"})
	if strings.Join(got, ",") != "a,c" {
		t.Fatalf("intersect = %v", got)
	}
}
