// Package media keeps the files people upload: in Azure Blob Storage in
// production (signing in with the app's managed identity), or a folder for
// local development. Files are never public: the API hands out signed,
// expiring links (Signer) to people who may see them, and streams them.
package media

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/streaming"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blockblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/sas"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/service"
)

var ErrNotFound = errors.New("media: not found")

// Range is the part of a file asked for (Length -1: to the end).
type Range struct{ Offset, Length int64 }

// Storage keeps files by key: a media ID for an upload, and "<id>/…" for
// what's made from it (resized pictures, a video's stream and poster).
type Storage interface {
	Put(ctx context.Context, key, contentType string, r io.Reader) error
	// Get returns the bytes in rng (nil: all of it).
	Get(ctx context.Context, key string, rng *Range) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	// PutPart keeps part n (from 0) of an upload in parts; Assemble then
	// joins parts 0 to count-1 into the file at key.
	PutPart(ctx context.Context, key string, n int, r io.Reader) error
	Assemble(ctx context.Context, key, contentType string, count int) error
	// DropParts: an upload that won't be finished (count parts).
	DropParts(ctx context.Context, key string, count int) error
	// Source: where ffmpeg can read the file from for the next few hours
	// (a path, or a signed https link).
	Source(ctx context.Context, key string) (string, error)
}

// MaxPart: the biggest part PutPart takes.
const MaxPart = 16 << 20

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
	if err != nil && strings.Contains(err.Error(), "BlobNotFound") {
		return nil
	}
	return err
}

func (a *azureStore) block(key string) *blockblob.Client {
	return a.c.ServiceClient().NewContainerClient(a.container).NewBlockBlobClient(key)
}

// blockID: the same length for every part, as Azure wants.
func blockID(n int) string { return base64.StdEncoding.EncodeToString(fmt.Appendf(nil, "part%08d", n)) }

func (a *azureStore) PutPart(ctx context.Context, key string, n int, r io.Reader) error {
	b, err := io.ReadAll(io.LimitReader(r, MaxPart+1))
	if err != nil {
		return err
	}
	if len(b) > MaxPart {
		return errors.New("media: part too big")
	}
	_, err = a.block(key).StageBlock(ctx, blockID(n), streaming.NopCloser(bytes.NewReader(b)), nil)
	return err
}

func (a *azureStore) Assemble(ctx context.Context, key, contentType string, count int) error {
	ids := make([]string, count)
	for i := range ids {
		ids[i] = blockID(i)
	}
	_, err := a.block(key).CommitBlockList(ctx, ids, &blockblob.CommitBlockListOptions{
		HTTPHeaders: &blob.HTTPHeaders{BlobContentType: to.Ptr(contentType)},
	})
	return err
}

// DropParts: nothing to do (Azure drops parts not used within a week).
func (a *azureStore) DropParts(context.Context, string, int) error { return nil }

// Source: a read-only link signed with a user delegation key (the app's
// managed identity can make one), good for nine hours (longer than the
// worker's 8-hour job timeout).
func (a *azureStore) Source(ctx context.Context, key string) (string, error) {
	now := time.Now().UTC().Add(-5 * time.Minute)
	exp := now.Add(9 * time.Hour)
	cred, err := a.c.ServiceClient().GetUserDelegationCredential(ctx, service.KeyInfo{
		Start: to.Ptr(now.Format(sas.TimeFormat)), Expiry: to.Ptr(exp.Format(sas.TimeFormat)),
	}, nil)
	if err != nil {
		return "", err
	}
	qp, err := sas.BlobSignatureValues{
		Protocol: sas.ProtocolHTTPS, StartTime: now, ExpiryTime: exp,
		Permissions:   to.Ptr(sas.BlobPermissions{Read: true}).String(),
		ContainerName: a.container, BlobName: key,
	}.SignWithUserDelegation(cred)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(a.c.URL(), "/") + "/" + a.container + "/" + key + "?" + qp.Encode(), nil
}

// ── A folder (local development) ────────────────────────────────────────

type dirStore string

// path: where key is kept, always inside the folder. The original is a file
// (<id>), so what's made from it goes in a folder beside it (<id>.files/…).
func (d dirStore) path(key string) string {
	key = strings.TrimPrefix(path.Clean("/"+key), "/")
	if first, rest, ok := strings.Cut(key, "/"); ok {
		key = first + ".files/" + rest
	}
	return filepath.Join(string(d), filepath.FromSlash(key))
}

func (d dirStore) Put(_ context.Context, key, _ string, r io.Reader) error {
	return d.write(d.path(key), r)
}

// write: the file at name, whole or not at all.
func (d dirStore) write(name string, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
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
		os.Remove(f.Name())
		return err
	}
	return os.Rename(f.Name(), name)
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

func (d dirStore) Delete(_ context.Context, key string) error {
	if err := os.Remove(d.path(key)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (d dirStore) part(key string, n int) string { return d.path(key) + ".part" + strconv.Itoa(n) }

func (d dirStore) PutPart(_ context.Context, key string, n int, r io.Reader) error {
	return d.write(d.part(key, n), io.LimitReader(r, MaxPart))
}

func (d dirStore) Assemble(_ context.Context, key, _ string, count int) error {
	f, err := os.CreateTemp(string(d), "upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	for i := range count {
		p, err := os.Open(d.part(key, i))
		if err != nil {
			f.Close()
			return err
		}
		_, err = io.Copy(f, p)
		p.Close()
		if err != nil {
			f.Close()
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), d.path(key)); err != nil {
		return err
	}
	for i := range count {
		os.Remove(d.part(key, i))
	}
	return nil
}

func (d dirStore) DropParts(_ context.Context, key string, count int) error {
	for i := range count {
		os.Remove(d.part(key, i))
	}
	return nil
}

func (d dirStore) Source(_ context.Context, key string) (string, error) {
	return filepath.Abs(d.path(key))
}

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
	exp := expiry()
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

// expiry: links last until the end of the day after tomorrow (UTC).
func expiry() int64 {
	day := int64(24 * time.Hour / time.Second)
	return (time.Now().Unix()/day + 2) * day
}

// Folder: a link to the files made from id (a video's stream and poster),
// signed in the path rather than the query, so the stream's own relative
// links (its parts) are signed too: /media/<id>/<expiry>.<signature>/.
func (s Signer) Folder(id string) string {
	exp := expiry()
	return "/media/" + id + "/" + strconv.FormatInt(exp, 10) + "." + s.sign(id, exp) + "/"
}

// ValidToken: token (<expiry>.<signature>, from Folder) is right for id and
// hasn't expired.
func (s Signer) ValidToken(id, token string) bool {
	e, sig, ok := strings.Cut(token, ".")
	if !ok {
		return false
	}
	return s.Valid(id, url.Values{"e": {e}, "s": {sig}})
}
