package paste_test

import (
	"strings"
	"testing"
	"time"

	"git.cu3rd.ru/cu3rd/paste/models/db"
	paste_model "git.cu3rd.ru/cu3rd/paste/models/paste"
	"git.cu3rd.ru/cu3rd/paste/models/unittest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const owner1 = "8b50c3bd6aa123e62fb8a3582a8a2cb11cf63a0d6aa3d0acbd91bc1f6bf60077"

func TestGetBySlug(t *testing.T) {
	unittest.PrepareTestDatabase(t)

	p, err := paste_model.GetBySlug(t.Context(), "GoCode23")
	require.NoError(t, err)
	assert.Equal(t, "main.go", p.Name)

	_, err = paste_model.GetBySlug(t.Context(), "Expired3")
	require.ErrorIs(t, err, db.ErrNotExist, "an expired paste is gone before cleanup runs")

	_, err = paste_model.GetBySlug(t.Context(), "Missing1")
	require.ErrorIs(t, err, db.ErrNotExist)
}

func TestListByOwner(t *testing.T) {
	unittest.PrepareTestDatabase(t)

	pastes, err := paste_model.ListByOwner(t.Context(), owner1, 50)
	require.NoError(t, err)
	require.Len(t, pastes, 1, "Expired3 is the same owner's but expired")
	assert.Equal(t, "GoCode23", pastes[0].Slug)
}

func TestListExpired(t *testing.T) {
	unittest.PrepareTestDatabase(t)

	pastes, err := paste_model.ListExpired(t.Context(), time.Now(), 100)
	require.NoError(t, err)
	require.Len(t, pastes, 1)
	assert.Equal(t, "Expired3", pastes[0].Slug)
}

func TestParseExpiry(t *testing.T) {
	ttl, err := paste_model.ParseExpiry("")
	require.NoError(t, err)
	assert.Equal(t, 7*24*time.Hour, ttl)

	ttl, err = paste_model.ParseExpiry("1h")
	require.NoError(t, err)
	assert.Equal(t, time.Hour, ttl)

	_, err = paste_model.ParseExpiry("forever")
	require.ErrorIs(t, err, db.ErrInvalidArgument)
}

func TestNormalizeName(t *testing.T) {
	for in, want := range map[string]string{
		"\tmain.go\n":       "main.go",
		"../../etc/passwd":  "passwd",
		`C:\Users\me\a.txt`: "a.txt",
		"-":                 "",
		"":                  "",
		"отчёт.md":          "отчёт.md",
	} {
		got, err := paste_model.NormalizeName(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}

	_, err := paste_model.NormalizeName("a\nb")
	require.ErrorIs(t, err, db.ErrInvalidArgument)
	_, err = paste_model.NormalizeName(strings.Repeat("я", paste_model.MaxNameLength+1))
	require.ErrorIs(t, err, db.ErrInvalidArgument)
}
