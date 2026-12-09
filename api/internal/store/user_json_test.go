package store

import (
	"encoding/json"
	"strings"
	"testing"
)

// An email address only leaves Keston Social when ShowEmailTo allows it:
// colleagues in a real organisation that lets them see addresses.
func TestUserJSONHasNoEmail(t *testing.T) {
	b, err := json.Marshal(User{ID: "1", Name: "Ann", Handle: "ann", Email: "ann@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "example.com") || strings.Contains(string(b), `"email"`) {
		t.Fatalf("email in %s", b)
	}
	ann := User{ID: "1", OrganisationID: "o", Email: "ann@example.com"}
	ben := User{ID: "2", OrganisationID: "o"}
	ben.Abilities.Emails = true
	for _, c := range []struct {
		name     string
		viewer   User
		personal bool
		want     string
	}{
		{"colleague, allowed", ben, false, "ann@example.com"},
		{"personal accounts", ben, true, ""},
		{"colleague, not allowed", User{ID: "2", OrganisationID: "o"}, false, ""},
		{"elsewhere", User{ID: "3", OrganisationID: "x", Abilities: ben.Abilities}, false, ""},
	} {
		u := ann
		u.ShowEmailTo(&c.viewer, c.personal)
		if u.ShownEmail != c.want {
			t.Errorf("%s: %q, want %q", c.name, u.ShownEmail, c.want)
		}
	}
}
