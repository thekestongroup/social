package azjob

import "testing"

func TestNewChecksID(t *testing.T) {
	if _, err := New("keston-social-worker"); err == nil {
		t.Error("a bare name was taken")
	}
}
