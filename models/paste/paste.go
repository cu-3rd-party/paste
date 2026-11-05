// Package paste is the paste metadata model. Contents live in modules/storage
// under the paste slug; services/paste keeps the two in step.
package paste

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"git.cu3rd.ru/cu3rd/paste/models/db"
)

// MaxNameLength is the maximum number of characters in a file name.
const MaxNameLength = 255

// Paste is one shared snippet or file.
type Paste struct {
	ID          int64  `xorm:"pk autoincr"`
	Slug        string `xorm:"VARCHAR(16) UNIQUE NOT NULL"`
	Name        string `xorm:"VARCHAR(255) NOT NULL DEFAULT ''"`
	ContentType string `xorm:"VARCHAR(255) NOT NULL"`
	Size        int64  `xorm:"NOT NULL"`
	IsText      bool   `xorm:"NOT NULL DEFAULT false"`
	Language    string `xorm:"VARCHAR(64) NOT NULL DEFAULT ''"`
	// sha256 of the owner secret kept in the creator's cookie (or printed to curl)
	OwnerHash   string `xorm:"VARCHAR(64) NOT NULL INDEX"`
	CreatedUnix int64  `xorm:"INDEX created"`
	ExpiresUnix int64  `xorm:"NOT NULL INDEX"`
}

func init() {
	db.RegisterModel(new(Paste))
}

// ErrPasteNotExist is returned when a paste is missing or expired.
type ErrPasteNotExist struct{ Slug string }

func (err ErrPasteNotExist) Error() string {
	return "вставка не найдена или срок её хранения истёк"
}
func (err ErrPasteNotExist) Unwrap() error { return db.ErrNotExist }

// ErrInvalidPaste is returned for bad input.
type ErrInvalidPaste struct{ Reason string }

func (err ErrInvalidPaste) Error() string { return err.Reason }
func (err ErrInvalidPaste) Unwrap() error { return db.ErrInvalidArgument }

// Expiry is a lifetime offered in the form.
type Expiry struct {
	Value string
	Label string
	TTL   time.Duration
}

// Expiries lists the allowed lifetimes; there is no "forever", storage is finite.
var Expiries = []Expiry{
	{"1h", "1 час", time.Hour},
	{"1d", "1 день", 24 * time.Hour},
	{"1w", "1 неделя", 7 * 24 * time.Hour},
	{"30d", "30 дней", 30 * 24 * time.Hour},
}

// DefaultExpiry is used when the form leaves the lifetime empty.
const DefaultExpiry = "1w"

// ParseExpiry maps a form value to a lifetime.
func ParseExpiry(s string) (time.Duration, error) {
	if s == "" {
		s = DefaultExpiry
	}
	for _, e := range Expiries {
		if e.Value == s {
			return e.TTL, nil
		}
	}
	return 0, ErrInvalidPaste{Reason: "неизвестный срок хранения " + s + ": допустимы 1h, 1d, 1w и 30d"}
}

// NormalizeName trims a file name to its base and validates it.
func NormalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	if name == "-" || name == "." || name == ".." {
		name = "" // curl -F file=@- names stdin "-"
	}
	switch {
	case !utf8.ValidString(name) || strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f }):
		return "", ErrInvalidPaste{Reason: "в имени файла недопустимые символы"}
	case utf8.RuneCountInString(name) > MaxNameLength:
		return "", ErrInvalidPaste{Reason: fmt.Sprintf("имя файла длиннее %d символов", MaxNameLength)}
	}
	return name, nil
}

// Expired reports whether the paste is past its lifetime.
func (p *Paste) Expired(now time.Time) bool { return p.ExpiresUnix <= now.Unix() }

// Create inserts the metadata row.
func Create(ctx context.Context, p *Paste) error {
	_, err := db.GetEngine(ctx).Insert(p)
	return err
}

// GetBySlug returns a live paste.
func GetBySlug(ctx context.Context, slug string) (*Paste, error) {
	p := new(Paste)
	has, err := db.GetEngine(ctx).Where("slug = ?", slug).Get(p)
	if err != nil {
		return nil, err
	}
	if !has || p.Expired(time.Now()) {
		return nil, ErrPasteNotExist{Slug: slug}
	}
	return p, nil
}

// ListByOwner returns the owner's live pastes, newest first.
func ListByOwner(ctx context.Context, ownerHash string, limit int) ([]*Paste, error) {
	pastes := make([]*Paste, 0, limit)
	return pastes, db.GetEngine(ctx).
		Where("owner_hash = ? AND expires_unix > ?", ownerHash, time.Now().Unix()).
		Desc("id").Limit(limit).Find(&pastes)
}

// ListExpired returns up to limit pastes whose lifetime ended before now.
func ListExpired(ctx context.Context, now time.Time, limit int) ([]*Paste, error) {
	pastes := make([]*Paste, 0, limit)
	return pastes, db.GetEngine(ctx).Where("expires_unix <= ?", now.Unix()).Asc("id").Limit(limit).Find(&pastes)
}

// Delete removes the metadata row.
func Delete(ctx context.Context, id int64) error {
	_, err := db.GetEngine(ctx).ID(id).Delete(new(Paste))
	return err
}
