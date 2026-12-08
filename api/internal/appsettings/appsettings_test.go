package appsettings

import (
	"testing"
	"time"
)

func TestDefaultsAndApply(t *testing.T) {
	d := Defaults()
	if d.Edit || d.Outside || d.Public || d.EditWindow != "1h" {
		t.Fatalf("defaults: %+v", d)
	}
	a := Resolved{Policies: map[string]bool{EditMessages: true, PublicPosts: true}, Choices: map[string]string{EditWindow: "15m"}}.Apply()
	if !a.Edit || a.Outside || !a.Public || a.EditWindow != "15m" {
		t.Fatalf("applied: %+v", a)
	}
	// An option Social doesn't know: the default.
	if a := (Resolved{Choices: map[string]string{EditWindow: "3d"}}).Apply(); a.EditWindow != "1h" {
		t.Fatalf("unknown window: %+v", a)
	}
}

func TestCanEditNow(t *testing.T) {
	now := time.Now()
	a := Abilities{Edit: true, EditWindow: "15m"}
	if !a.CanEditNow(now.Add(-10*time.Minute), now) || a.CanEditNow(now.Add(-20*time.Minute), now) {
		t.Fatal("15 minutes")
	}
	a.EditWindow = "always"
	if !a.CanEditNow(now.Add(-1000*time.Hour), now) {
		t.Fatal("always")
	}
	if (Abilities{EditWindow: "always"}).CanEditNow(now, now) {
		t.Fatal("not allowed")
	}
}
