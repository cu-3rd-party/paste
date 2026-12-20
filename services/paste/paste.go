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

// Input is a paste being created. Data is used for in-memory contents;
// Stored is an already uploaded stream, consumed by the multipart handler
// before all form fields are known.
type Input struct {
	Name        string
	Data        []byte
	Stored      *Stored
	Expiry      string
	OwnerSecret string
}

// Stored is content already written to storage under a newly generated slug.
type Stored struct {
	Slug   string
	Size   int64
	IsText bool
	Prefix []byte
}

// prefixLimit is enough for MIME sniffing and language detection.
const prefixLimit = 64 << 10

// ErrEmpty is returned when the uploaded part has no bytes. A browser sends
// an empty file part when no file was chosen, so the handler can fall back
// to the content field.
var ErrEmpty = errors.New("вставка пустая")

// ErrTooLarge is returned for contents over setting.MaxSize.
type ErrTooLarge struct{ Max int64 }

func (err ErrTooLarge) Error() string {
	return fmt.Sprintf("вставка больше %s", humanSize(err.Max))
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f ГБ", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f МБ", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f КБ", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d Б", n)
	}
}

// Store streams content into storage under a new slug. It never buffers the
// whole object: only a 64 KiB prefix is kept for MIME and language detection.
func Store(ctx context.Context, r io.Reader, size int64) (*Stored, error) {
	if size == 0 {
		return nil, ErrEmpty
	}
	if size > setting.MaxSize {
		return nil, ErrTooLarge{Max: setting.MaxSize}
	}
	slug := NewSlug()
	in := &streamInspector{max: setting.MaxSize, prefix: make([]byte, 0, prefixLimit), textOK: true}
	err := storage.Get().Put(ctx, slug, io.TeeReader(r, in), size)
	if in.tooLarge {
		_ = storage.Get().Delete(ctx, slug)
		return nil, ErrTooLarge{Max: setting.MaxSize}
	}
	if err != nil {
		_ = storage.Get().Delete(ctx, slug)
		return nil, err
	}
	if in.size == 0 {
		_ = storage.Get().Delete(ctx, slug)
		return nil, ErrEmpty
	}
	in.textOK = in.textOK && len(in.carry) == 0
	return &Stored{Slug: slug, Size: in.size, IsText: in.textOK, Prefix: in.prefix}, nil
}

// Discard removes content uploaded by Store when its metadata is rejected.
func Discard(ctx context.Context, st *Stored) {
	if st == nil {
		return
	}
	if err := storage.Get().Delete(ctx, st.Slug); err != nil {
		slog.Error("remove orphaned contents", "slug", st.Slug, "err", err)
	}
}

// streamInspector counts bytes, keeps a small prefix and validates UTF-8
// without accumulating the stream.
type streamInspector struct {
	max      int64
	size     int64
	prefix   []byte
	textOK   bool
	carry    []byte
	tooLarge bool
}

func (s *streamInspector) Write(p []byte) (int, error) {
	if s.size+int64(len(p)) > s.max {
		s.tooLarge = true
		return 0, ErrTooLarge{Max: s.max}
	}
	s.size += int64(len(p))
	if len(s.prefix) < prefixLimit {
		n := min(prefixLimit-len(s.prefix), len(p))
		s.prefix = append(s.prefix, p[:n]...)
	}
	s.inspectText(p)
	return len(p), nil
}

func (s *streamInspector) inspectText(p []byte) {
	if !s.textOK {
		return
	}
	if bytes.IndexByte(p, 0) >= 0 {
		s.textOK = false
		return
	}
	if len(s.carry) > 0 {
		buf := make([]byte, 0, len(s.carry)+len(p))
		buf = append(buf, s.carry...)
		buf = append(buf, p...)
		p = buf
		s.carry = nil
	}
	for len(p) > 0 {
		if !utf8.FullRune(p) {
			s.carry = append(s.carry[:0], p...)
			return
		}
		r, n := utf8.DecodeRune(p)
		if r == utf8.RuneError && n == 1 {
			s.textOK = false
			return
		}
		p = p[n:]
	}
}

// Create stores the contents and inserts the row.
func Create(ctx context.Context, in Input) (*paste_model.Paste, error) {
	name, err := paste_model.NormalizeName(in.Name)
	if err != nil {
		Discard(ctx, in.Stored)
		return nil, err
	}
	ttl, err := paste_model.ParseExpiry(in.Expiry)
	if err != nil {
		Discard(ctx, in.Stored)
		return nil, err
	}
	if in.OwnerSecret == "" {
		Discard(ctx, in.Stored)
		return nil, errors.New("owner secret is required")
	}

	if in.Stored == nil {
		if len(in.Data) == 0 {
			return nil, paste_model.ErrInvalidPaste{Reason: "вставка пустая"}
		}
		if int64(len(in.Data)) > setting.MaxSize {
			return nil, ErrTooLarge{Max: setting.MaxSize}
		}
		in.Stored, err = Store(ctx, bytes.NewReader(in.Data), int64(len(in.Data)))
		if err != nil {
			return nil, err
		}
	}

	p, err := insertStored(ctx, in.Stored, name, ttl, HashOwner(in.OwnerSecret))
	if err != nil {
		Discard(ctx, in.Stored)
		return nil, err
	}
	return p, nil
}

func insertStored(ctx context.Context, st *Stored, name string, ttl time.Duration, ownerHash string) (*paste_model.Paste, error) {
	if st.Size == 0 {
		return nil, paste_model.ErrInvalidPaste{Reason: "вставка пустая"}
	}
	if st.Size > setting.MaxSize {
		return nil, ErrTooLarge{Max: setting.MaxSize}
	}
	p := &paste_model.Paste{
		Slug:        st.Slug,
		Name:        name,
		Size:        st.Size,
		IsText:      st.IsText,
		OwnerHash:   ownerHash,
		ExpiresUnix: time.Now().Add(ttl).Unix(),
	}
	p.ContentType = contentType(name, st.Prefix, p.IsText)
	if p.IsText {
		p.Language = detectLanguage(name, st.Prefix)
	}
	if err := paste_model.Create(ctx, p); err != nil {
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
