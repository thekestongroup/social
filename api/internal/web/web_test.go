package web

import (
	"strings"
	"testing"
)

func TestStyleHashes(t *testing.T) {
	// echo -n 'a{}' | openssl dgst -sha256 -binary | base64
	got := styleHashes([]byte("<head><style>a{}</style></head><body><style>\nb{}\n</style>"))
	if len(got) != 2 || got[0] != "sha256-X1RutGBrXCt9KkSaXMK7tHftWiRscFHOhxsS8tv8hBk=" {
		t.Fatalf("styleHashes = %v", got)
	}
	if p := csp("https://id.example", got); !strings.Contains(p, "style-src 'self' '"+got[0]+"' '"+got[1]+"';") {
		t.Fatalf("csp = %s", p)
	}
	if p := csp("", nil); !strings.Contains(p, "style-src 'self';") {
		t.Fatalf("csp without styles = %s", p)
	}
}
