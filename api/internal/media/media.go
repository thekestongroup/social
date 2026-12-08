// Package media keeps the files people upload: in Azure Blob Storage in
// production (signing in with the app's managed identity), or a folder for
// local development. Files are never public: the API hands out signed,
// expiring links (Signer) to people who may see them, and streams them.
package media

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blockblob"
)

var ErrNotFound = errors.New("media: not found")

// Range is the part of a file asked for (Length -1: to the end).
type Range struct{ Offset, Length int64 }

type Storage interface {
	Put(ctx context.Context, key, contentType string, r io.Reader) error
	// Get returns the bytes in rng (nil: all of it).
	Get(ctx context.Context, key string, rng *Range) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

// Open: "azure://<account>/<container>" or a folder ("file:///path" or a path).
func Open(spec string) (Storage, error) {
	if rest, ok := strings.CutPrefix(spec, "azure://"); ok {
		account, container, _ := strings.Cut(rest, "/")
		if account == "" || container == "" {
			return nil, fmt.Errorf("media: want azure://<account>/<container>, got %q", spec)
		}
		cred, err := azidentity.NewDefaultAzureCredential(nil)
		if err != nil {
			return nil, err
		}
		c, err := azblob.NewClient("https://"+account+".blob.core.windows.net/", cred, nil)
		if err != nil {
			return nil, err
		}
		return &azureStore{c: c, container: container}, nil
	}
	dir := strings.TrimPrefix(spec, "file://")
	if dir == "" {
		dir = "media"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return dirStore(dir), nil
}

// ── Azure Blob Storage ──────────────────────────────────────────────────

type azureStore struct {
	c         *azblob.Client
	container string
}

func (a *azureStore) Put(ctx context.Context, key, contentType string, r io.Reader) error {
	_, err := a.c.UploadStream(ctx, a.container, key, r, &blockblob.UploadStreamOptions{
		HTTPHeaders: &blob.HTTPHeaders{BlobContentType: to.Ptr(contentType)},
	})
	return err
}

func (a *azureStore) Get(ctx context.Context, key string, rng *Range) (io.ReadCloser, error) {
	opts := &blob.DownloadStreamOptions{}
	if rng != nil {
		opts.Range = blob.HTTPRange{Offset: rng.Offset}
		if rng.Length > 0 {
			opts.Range.Count = rng.Length
		}
	}
	res, err := a.c.DownloadStream(ctx, a.container, key, opts)
	if err != nil {
		if strings.Contains(err.Error(), "BlobNotFound") {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return res.Body, nil
}

func (a *azureStore) Delete(ctx context.Context, key string) error {
	_, err := a.c.DeleteBlob(ctx, a.container, key, nil)
	return err
}

// ── A folder (local development) ────────────────────────────────────────

type dirStore string

func (d dirStore) path(key string) string { return filepath.Join(string(d), filepath.Base(key)) }

func (d dirStore) Put(_ context.Context, key, _ string, r io.Reader) error {
	f, err := os.CreateTemp(string(d), "upload-*")
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(f.Name())
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), d.path(key))
}

type sectionCloser struct {
	io.Reader
	f *os.File
}

func (s sectionCloser) Close() error { return s.f.Close() }

func (d dirStore) Get(_ context.Context, key string, rng *Range) (io.ReadCloser, error) {
	f, err := os.Open(d.path(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil || rng == nil {
		return f, err
	}
	n := rng.Length
	if n < 0 {
		n = 1 << 62
	}
	return sectionCloser{io.NewSectionReader(f, rng.Offset, n), f}, nil
}

func (d dirStore) Delete(_ context.Context, key string) error { return os.Remove(d.path(key)) }

// ── Signed links ────────────────────────────────────────────────────────

// Signer makes and checks the links files are served from:
// /media/<id>?e=<expiry>&s=<signature>. Links last a day or two: expiry is
// rounded up to a day boundary, so the same file has the same link all day
// (and browsers cache it).
type Signer struct{ Key []byte }

func (s Signer) sign(id string, exp int64) string {
	m := hmac.New(sha256.New, s.Key)
	fmt.Fprintf(m, "%s.%d", id, exp)
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:18])
}

func (s Signer) URL(id string) string {
	day := int64(24 * time.Hour / time.Second)
	exp := (time.Now().Unix()/day + 2) * day
	return "/media/" + id + "?e=" + strconv.FormatInt(exp, 10) + "&s=" + s.sign(id, exp)
}

// Valid: the link's signature is right and it hasn't expired.
func (s Signer) Valid(id string, q url.Values) bool {
	exp, err := strconv.ParseInt(q.Get("e"), 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(q.Get("s")), []byte(s.sign(id, exp)))
}
