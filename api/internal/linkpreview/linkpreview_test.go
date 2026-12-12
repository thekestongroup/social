package linkpreview

import (
	"net/url"
	"strings"
	"testing"
)

func TestValidateURL(t *testing.T) {
	bad := []string{
		"",
		"ftp://example.com/file",
		"javascript:alert(1)",
		"http://localhost:8080/admin",
		"http://127.0.0.1/metrics",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/",
		"http://100.64.0.1/",
		"http://[::1]/",
		"https://user:pass@example.com/",
		"https://metadata.internal/secret",
	}
	for _, u := range bad {
		if _, err := ValidateURL(u); err == nil {
			t.Errorf("ValidateURL(%q) succeeded, want error", u)
		}
	}

	got, err := ValidateURL("https://example.com/posts/1#section")
	if err != nil {
		t.Fatalf("ValidateURL valid url error: %v", err)
	}
	if got.String() != "https://example.com/posts/1" {
		t.Errorf("got %q, want fragment stripped", got.String())
	}
}

func TestParseHTML(t *testing.T) {
	base, _ := url.Parse("https://www.example.com/article")
	doc := `<!doctype html>
<html>
<head>
  <title>Fallback Title</title>
  <meta property="og:title" content="Hello &amp; World" />
  <meta name="description" content="Fallback desc" />
  <meta property="og:description" content="  OpenGraph   summary  " />
  <meta property="og:image" content="/images/cover.png" />
  <meta property="og:site_name" content="Example News" />
</head>
<body><p>Body</p></body>
</html>`

	p, err := ParseHTML(base, strings.NewReader(doc))
	if err != nil {
		t.Fatalf("ParseHTML error: %v", err)
	}
	if p.Title != "Hello & World" {
		t.Errorf("Title = %q", p.Title)
	}
	if p.Description != "OpenGraph summary" {
		t.Errorf("Description = %q", p.Description)
	}
	if p.ImageURL != "https://www.example.com/images/cover.png" {
		t.Errorf("ImageURL = %q", p.ImageURL)
	}
	if p.SiteName != "Example News" {
		t.Errorf("SiteName = %q", p.SiteName)
	}
}
