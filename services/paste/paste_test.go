package paste_test

import (
	"bytes"
	"testing"
	"time"

	"git.cu3rd.ru/cu3rd/paste/models/db"
	paste_model "git.cu3rd.ru/cu3rd/paste/models/paste"
	"git.cu3rd.ru/cu3rd/paste/models/unittest"
	"git.cu3rd.ru/cu3rd/paste/modules/setting"
	"git.cu3rd.ru/cu3rd/paste/modules/storage"
	paste_service "git.cu3rd.ru/cu3rd/paste/services/paste"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateText(t *testing.T) {
	unittest.PrepareTestDatabase(t)

	p, err := paste_service.Create(t.Context(), paste_service.Input{
		Name: "script.py", Data: []byte("print('hi')\n"), Expiry: "1d", OwnerSecret: "s",
	})
	require.NoError(t, err)
	assert.Len(t, p.Slug, paste_service.SlugLength)
	assert.True(t, p.IsText)
	assert.Equal(t, "Python", p.Language)
	assert.Equal(t, "text/plain; charset=utf-8", p.ContentType)
	assert.InDelta(t, time.Now().Add(24*time.Hour).Unix(), p.ExpiresUnix, 5)
	assert.True(t, paste_service.IsOwner(p, "s"))
	assert.False(t, paste_service.IsOwner(p, "other"))
	assert.False(t, paste_service.IsOwner(p, ""))

	data, err := paste_service.ReadAll(t.Context(), p)
	require.NoError(t, err)
	assert.Equal(t, "print('hi')\n", string(data))
	unittest.AssertExistsAndLoadBean(t, &paste_model.Paste{Slug: p.Slug})
}

func TestCreateBinary(t *testing.T) {
	unittest.PrepareTestDatabase(t)

	png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 16)...)
	p, err := paste_service.Create(t.Context(), paste_service.Input{Data: png, OwnerSecret: "s"})
	require.NoError(t, err)
	assert.False(t, p.IsText)
	assert.Equal(t, "image/png", p.ContentType)
	assert.True(t, paste_service.IsPreviewableImage(p))
	assert.Equal(t, p.Slug+".png", paste_service.DownloadName(p))
}

func TestCreateRejects(t *testing.T) {
	unittest.PrepareTestDatabase(t)

	_, err := paste_service.Create(t.Context(), paste_service.Input{OwnerSecret: "s"})
	require.ErrorIs(t, err, db.ErrInvalidArgument)

	_, err = paste_service.Create(t.Context(), paste_service.Input{Data: []byte("x"), Expiry: "10y", OwnerSecret: "s"})
	require.ErrorIs(t, err, db.ErrInvalidArgument)

	old := setting.MaxSize
	setting.MaxSize = 1 << 20
	defer func() { setting.MaxSize = old }()
	_, err = paste_service.Create(t.Context(), paste_service.Input{Data: make([]byte, setting.MaxSize+1), OwnerSecret: "s"})
	require.ErrorAs(t, err, new(paste_service.ErrTooLarge))
}

func TestDelete(t *testing.T) {
	unittest.PrepareTestDatabase(t)

	p, err := paste_model.GetBySlug(t.Context(), "GoCode23")
	require.NoError(t, err)
	require.NoError(t, paste_service.Delete(t.Context(), p))

	unittest.AssertNotExistsBean(t, &paste_model.Paste{Slug: "GoCode23"})
	_, err = storage.Get().Get(t.Context(), "GoCode23")
	require.ErrorIs(t, err, storage.ErrNotExist)
}

func TestCleanup(t *testing.T) {
	unittest.PrepareTestDatabase(t)

	n, err := paste_service.Cleanup(t.Context(), time.Now())
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	unittest.AssertNotExistsBean(t, &paste_model.Paste{Slug: "Expired3"})
	_, err = storage.Get().Get(t.Context(), "Expired3")
	require.ErrorIs(t, err, storage.ErrNotExist)
	unittest.AssertCount(t, &paste_model.Paste{}, 3)
}

func TestIsText(t *testing.T) {
	assert.True(t, paste_service.IsText([]byte("привет, мир\n")))
	assert.False(t, paste_service.IsText([]byte("a\x00b")))
	assert.False(t, paste_service.IsText([]byte{0xff, 0xfe}))
}
