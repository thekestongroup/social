package store

import (
	"encoding/json"
	"strings"
	"testing"
)

// Nobody's email address leaves Keston Social: people are shown by name
// and username only.
func TestUserJSONHasNoEmail(t *testing.T) {
	b, err := json.Marshal(User{ID: "1", Name: "Ann", Handle: "ann", Email: "ann@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "example.com") || strings.Contains(string(b), `"email"`) {
		t.Fatalf("email in %s", b)
	}
}
