// Package paste creates, reads and removes pastes: the metadata row in the
// database and the contents in modules/storage, keyed by the slug.
package paste

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	paste_model "git.cu3rd.ru/cu3rd/paste/models/paste"
	"git.cu3rd.ru/cu3rd/paste/modules/setting"
	"git.cu3rd.ru/cu3rd/paste/modules/storage"

	"github.com/alecthomas/chroma/v2/lexers"
)

const slugAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// SlugLength is the length of generated slugs; routes match exactly this many characters.
const SlugLength = 8

// NewSlug returns an unguessable id: 57^8 ≈ 1.1e14 values.
func NewSlug() string { return randomString(SlugLength) }

func randomString(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = slugAlphabet[randIndex(len(slugAlphabet))]
	}
	return string(b)
}

// randIndex draws uniformly from [0, n) with rejection sampling.
func randIndex(n int) int {
	limit := 256 - 256%n
	var buf [1]byte
	for {
		_, _ = rand.Read(buf[:])
		if int(buf[0]) < limit {
			return int(buf[0]) % n
		}
	}
}

// NewOwnerSecret returns a secret that proves ownership of pastes created with it.
func NewOwnerSecret() string { return rand.Text() }

// HashOwner is what the database stores instead of the secret.
func HashOwner(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// IsOwner reports whether secret owns p.
func IsOwner(p *paste_model.Paste, secret string) bool {
	return secret != "" && subtle.ConstantTimeCompare([]byte(HashOwner(secret)), []byte(p.OwnerHash)) == 1
}

// Input is a paste being created.
type Input struct {
	Name        string
	Data        []byte
	Expiry      string
	OwnerSecret string
}

// ErrTooLarge is returned for contents over setting.MaxSize.
type ErrTooLarge struct{ Max int64 }

func (err ErrTooLarge) Error() string {
	return fmt.Sprintf("вставка больше %d МБ", err.Max>>20)
}

// Create stores the contents and inserts the row.
func Create(ctx context.Context, in Input) (*paste_model.Paste, error) {
	name, err := paste_model.NormalizeName(in.Name)
	if err != nil {
		return nil, err
	}
	ttl, err := paste_model.ParseExpiry(in.Expiry)
	if err != nil {
		return nil, err
	}
	if len(in.Data) == 0 {
		return nil, paste_model.ErrInvalidPaste{Reason: "вставка пустая"}
	}
	if int64(len(in.Data)) > setting.MaxSize {
		return nil, ErrTooLarge{Max: setting.MaxSize}
	}
	if in.OwnerSecret == "" {
		return nil, errors.New("owner secret is required")
	}

	p := &paste_model.Paste{
		Slug:        NewSlug(),
		Name:        name,
		Size:        int64(len(in.Data)),
		IsText:      IsText(in.Data),
		OwnerHash:   HashOwner(in.OwnerSecret),
		ExpiresUnix: time.Now().Add(ttl).Unix(),
	}
	p.ContentType = contentType(name, in.Data, p.IsText)
	if p.IsText {
		p.Language = detectLanguage(name, in.Data)
	}

	if err := storage.Get().Put(ctx, p.Slug, in.Data); err != nil {
		return nil, fmt.Errorf("store contents: %w", err)
	}
	if err := paste_model.Create(ctx, p); err != nil {
		if derr := storage.Get().Delete(ctx, p.Slug); derr != nil {
			slog.Error("remove orphaned contents", "slug", p.Slug, "err", derr)
		}
		return nil, err
	}
	return p, nil
}

// IsText reports whether data reads as text: valid UTF-8 without NUL bytes.
func IsText(data []byte) bool {
	return utf8.Valid(data) && !bytes.Contains(data, []byte{0})
}

func contentType(name string, data []byte, isText bool) string {
	if isText {
		return "text/plain; charset=utf-8"
	}
	if t := mime.TypeByExtension(path.Ext(name)); t != "" {
		return t
	}
	return http.DetectContentType(data)
}

// analysing the whole of a large file is slow and adds nothing
const analyseLimit = 64 << 10

func detectLanguage(name string, data []byte) string {
	if name != "" {
		if l := lexers.Match(name); l != nil {
			return l.Config().Name
		}
	}
	src := data
	if len(src) > analyseLimit {
		src = src[:analyseLimit]
	}
	if l := lexers.Analyse(string(src)); l != nil {
		return l.Config().Name
	}
	return ""
}

// Open returns the contents of p.
func Open(ctx context.Context, p *paste_model.Paste) (io.ReadCloser, error) {
	return storage.Get().Get(ctx, p.Slug)
}

// ReadAll returns the contents of p.
func ReadAll(ctx context.Context, p *paste_model.Paste) ([]byte, error) {
	r, err := Open(ctx, p)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}

// Delete removes the row first: once it is gone the paste is unreachable even
// if removing the contents fails, and cleanup will not see it again.
func Delete(ctx context.Context, p *paste_model.Paste) error {
	if err := paste_model.Delete(ctx, p.ID); err != nil {
		return err
	}
	if err := storage.Get().Delete(ctx, p.Slug); err != nil {
		slog.Error("remove contents", "slug", p.Slug, "err", err)
	}
	return nil
}

// Cleanup removes expired pastes and returns how many were removed.
func Cleanup(ctx context.Context, now time.Time) (int, error) {
	removed := 0
	for {
		expired, err := paste_model.ListExpired(ctx, now, 100)
		if err != nil {
			return removed, err
		}
		for _, p := range expired {
			if err := storage.Get().Delete(ctx, p.Slug); err != nil {
				return removed, fmt.Errorf("remove contents of %s: %w", p.Slug, err)
			}
			if err := paste_model.Delete(ctx, p.ID); err != nil {
				return removed, err
			}
			removed++
		}
		if len(expired) < 100 {
			return removed, nil
		}
	}
}

// DownloadName is the file name offered when saving p.
func DownloadName(p *paste_model.Paste) string {
	switch {
	case p.Name != "":
		return p.Name
	case p.IsText:
		return p.Slug + ".txt"
	}
	if exts, _ := mime.ExtensionsByType(p.ContentType); len(exts) > 0 {
		return p.Slug + exts[0]
	}
	return p.Slug
}

// IsPreviewableImage lists raster formats a browser shows safely in <img>;
// SVG is excluded because it can carry scripts.
func IsPreviewableImage(p *paste_model.Paste) bool {
	switch strings.ToLower(p.ContentType) {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/avif":
		return true
	}
	return false
}
