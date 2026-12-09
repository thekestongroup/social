package push

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/thekestongroup/social/api/internal/store"
)

func TestTopic(t *testing.T) {
	cases := map[string]string{
		"chat-82c9da85-026a-4f82-a897-96f64e505319": "82c9da85026a4f82a89796f64e505319",
		"post-1":    "post1",
		"":          "",
		"a b/c?d=e": "abcde",
	}
	for in, want := range cases {
		if got := topic(in); got != want {
			t.Errorf("topic(%q) = %q, want %q", in, got, want)
		}
		if len(topic(in)) > 32 {
			t.Errorf("topic(%q) too long", in)
		}
	}
}

func TestNewWithoutKeys(t *testing.T) {
	var s *Sender = New(nil, "", "", "")
	if s != nil || s.PublicKey() != "" {
		t.Fatal("no keys: no sender")
	}
	s.Send([]string{"x"}, Notification{}) // a nil sender sends nothing, without panicking
}

// A whole send, to a stand-in push service: encrypted for a real device
// key, signed with real VAPID keys.
func TestDeliver(t *testing.T) {
	priv, pub, err := webpush.GenerateVAPIDKeys() // (private first)
	if err != nil {
		t.Fatal(err)
	}
	device, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	rand.Read(auth)

	var got *http.Request
	var body []byte
	status := http.StatusCreated
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
	}))
	defer srv.Close()

	s := New(nil, pub, priv, "https://social.keston.co")
	s.client = srv.Client()
	sub := store.PushSubscription{Endpoint: srv.URL + "/push/abc",
		P256dh: base64.RawURLEncoding.EncodeToString(device.PublicKey().Bytes()), Auth: base64.RawURLEncoding.EncodeToString(auth)}
	payload := []byte(`{"kind":"message","tag":"chat-82c9da85-026a-4f82-a897-96f64e505319"}`)

	if gone := s.deliver(context.Background(), sub, payload); gone {
		t.Fatal("gone on 201")
	}
	if got == nil {
		t.Fatal("nothing sent")
	}
	if a := got.Header.Get("Authorization"); !strings.HasPrefix(a, "vapid t=") || !strings.Contains(a, "k="+pub) {
		t.Errorf("Authorization = %q", a)
	}
	if got.Header.Get("Content-Encoding") != "aes128gcm" || got.Header.Get("Topic") != "82c9da85026a4f82a89796f64e505319" ||
		got.Header.Get("Urgency") != "high" || got.Header.Get("TTL") != "86400" {
		t.Errorf("headers = %v", got.Header)
	}
	if len(body) <= len(payload) || strings.Contains(string(body), "message") {
		t.Error("body isn't encrypted")
	}

	status = http.StatusGone
	if !s.deliver(context.Background(), sub, payload) {
		t.Error("410: the subscription's gone")
	}
}
