package golive

import (
	"strings"
	"testing"

	"github.com/thekestongroup/social/api/internal/store"
)

func TestNotification(t *testing.T) {
	v := Notification(store.LivePost{ID: "p1", Kind: "video", Title: " My trip "})
	if v.Kind != "live" || v.Attachment != "video" || v.Title != "Your video is live" || v.Text != "My trip" || v.URL != "/posts/p1" || v.Tag != "post-p1" {
		t.Fatalf("video: %+v", v)
	}
	s := Notification(store.LivePost{ID: "p2", Kind: "short", Body: strings.Repeat("a ", 100)})
	if s.Title != "Your Short is live" || len([]rune(s.Text)) != 140 || !strings.HasSuffix(s.Text, "…") {
		t.Fatalf("short: %+v", s)
	}
	e := Notification(store.LivePost{ID: "p3", Kind: "short"})
	if e.Text != "" || e.Body != "Tap to watch it." {
		t.Fatalf("empty: %+v", e)
	}
}
