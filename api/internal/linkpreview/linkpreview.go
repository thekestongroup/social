// Package linkpreview fetches OpenGraph / HTML metadata for user-shared URLs
// using an SSRF-safe HTTP client that blocks private and loopback addresses.
package linkpreview

import (
	"context"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"

	"github.com/thekestongroup/social/api/internal/netutil"
)

const maxHTMLBytes = 1 << 20 // 1 MiB

var ErrInvalidURL = errors.New("invalid url")

type Preview struct {
	URL         string    `json:"url"`
	Title       string    `json:"title,omitempty"`
	Description string    `json:"description,omitempty"`
	ImageURL    string    `json:"imageUrl,omitempty"`
	SiteName    string    `json:"siteName,omitempty"`
	FetchedAt   time.Time `json:"-"`
}

// Empty reports whether no displayable metadata was found.
func (p Preview) Empty() bool {
	return p.Title == "" && p.Description == "" && p.ImageURL == ""
}

type Fetcher struct {
	client *http.Client
}

// New returns a Fetcher whose HTTP transport refuses non-public IPs on connect
// and validates redirect targets.
func New() *Fetcher {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: netutil.PublicOnly}
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy:       nil,
			DialContext: dialer.DialContext,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if _, err := ValidateURL(req.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}
	return &Fetcher{client: client}
}

// ValidateURL parses rawURL and verifies it is a safe public http(s) URL.
func ValidateURL(rawURL string) (*url.URL, error) {
	if rawURL == "" || len(rawURL) > 2000 {
		return nil, ErrInvalidURL
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, ErrInvalidURL
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".local") ||
		strings.HasSuffix(strings.ToLower(host), ".internal") {
		return nil, ErrInvalidURL
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if netutil.PublicOnly("", net.JoinHostPort(addr.String(), "443"), nil) != nil {
			return nil, ErrInvalidURL
		}
	}
	u.Fragment = ""
	return u, nil
}

// Fetch retrieves and parses OpenGraph metadata for rawURL.
func (f *Fetcher) Fetch(ctx context.Context, rawURL string) (Preview, error) {
	u, err := ValidateURL(rawURL)
	if err != nil {
		return Preview{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Preview{}, err
	}
	req.Header.Set("User-Agent", "KestonSocialBot/1.0 (+https://social.keston.co)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.1")

	resp, err := f.client.Do(req)
	if err != nil {
		return Preview{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Preview{URL: u.String()}, nil
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if ct != "" && ct != "text/html" && ct != "application/xhtml+xml" {
		return Preview{URL: u.String()}, nil
	}
	return ParseHTML(resp.Request.URL, io.LimitReader(resp.Body, maxHTMLBytes))
}

// ParseHTML extracts OpenGraph, Twitter Card, and HTML fallback metadata from
// an HTML document resolved against base.
func ParseHTML(base *url.URL, r io.Reader) (Preview, error) {
	p := Preview{URL: base.String(), FetchedAt: time.Now().UTC()}
	var ogTitle, twTitle, docTitle string
	var ogDesc, twDesc, metaDesc string
	var ogImage, twImage, ogSite string
	var inTitle bool
	var titleBuf strings.Builder

	z := xhtml.NewTokenizer(r)
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			if err := z.Err(); err != nil && err != io.EOF {
				return p, err
			}
			break
		}
		switch tt {
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			tok := z.Token()
			name := strings.ToLower(tok.Data)
			if name == "body" {
				goto done
			}
			if name == "title" && tt == xhtml.StartTagToken {
				inTitle = true
				titleBuf.Reset()
				continue
			}
			if name == "meta" {
				key, content := metaAttrs(tok.Attr)
				if content == "" {
					continue
				}
				switch key {
				case "og:title":
					if ogTitle == "" {
						ogTitle = content
					}
				case "twitter:title":
					if twTitle == "" {
						twTitle = content
					}
				case "og:description":
					if ogDesc == "" {
						ogDesc = content
					}
				case "twitter:description":
					if twDesc == "" {
						twDesc = content
					}
				case "description":
					if metaDesc == "" {
						metaDesc = content
					}
				case "og:image", "og:image:url":
					if ogImage == "" {
						ogImage = content
					}
				case "twitter:image", "twitter:image:src":
					if twImage == "" {
						twImage = content
					}
				case "og:site_name":
					if ogSite == "" {
						ogSite = content
					}
				}
			}
		case xhtml.TextToken:
			if inTitle {
				titleBuf.WriteString(z.Token().Data)
			}
		case xhtml.EndTagToken:
			tok := z.Token()
			name := strings.ToLower(tok.Data)
			if name == "title" && inTitle {
				inTitle = false
				if docTitle == "" {
					docTitle = titleBuf.String()
				}
			} else if name == "head" {
				goto done
			}
		}
	}
done:
	p.Title = truncate(cleanText(firstNonEmpty(ogTitle, twTitle, docTitle)), 200)
	p.Description = truncate(cleanText(firstNonEmpty(ogDesc, twDesc, metaDesc)), 400)
	p.SiteName = truncate(cleanText(ogSite), 100)
	if p.SiteName == "" {
		p.SiteName = strings.TrimPrefix(strings.ToLower(base.Hostname()), "www.")
	}
	if img := firstNonEmpty(ogImage, twImage); img != "" {
		if resolved, err := base.Parse(img); err == nil {
			if _, err := ValidateURL(resolved.String()); err == nil {
				p.ImageURL = resolved.String()
			}
		}
	}
	return p, nil
}

func metaAttrs(attrs []xhtml.Attribute) (key, content string) {
	for _, a := range attrs {
		switch strings.ToLower(a.Key) {
		case "property", "name":
			if key == "" {
				key = strings.ToLower(strings.TrimSpace(a.Val))
			}
		case "content":
			content = a.Val
		}
	}
	return key, content
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func cleanText(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
}

func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}
