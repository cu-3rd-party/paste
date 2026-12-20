package storage_test

import (
	"io"
	"os"
	"strings"
	"testing"

	"git.cu3rd.ru/cu3rd/paste/modules/storage"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testStorage(t *testing.T, s storage.Storage) {
	ctx := t.Context()
	require.NoError(t, s.Put(ctx, "Key12345", strings.NewReader("hello"), 5))

	r, err := s.Get(ctx, "Key12345")
	require.NoError(t, err)
	data, err := io.ReadAll(r)
	require.NoError(t, err)
	require.NoError(t, r.Close())
	assert.Equal(t, "hello", string(data))

	require.NoError(t, s.Delete(ctx, "Key12345"))
	_, err = s.Get(ctx, "Key12345")
	require.ErrorIs(t, err, storage.ErrNotExist)
	require.NoError(t, s.Delete(ctx, "Key12345"), "deleting a missing key is not an error")
}

func TestLocal(t *testing.T) {
	s, err := storage.NewLocal(t.TempDir())
	require.NoError(t, err)
	testStorage(t, s)
}

// TestS3 needs an S3 server: make test-s3 (PASTE_TEST_S3_URL, keys of RustFS or MinIO).
func TestS3(t *testing.T) {
	url := os.Getenv("PASTE_TEST_S3_URL")
	if url == "" {
		t.Skip("PASTE_TEST_S3_URL is not set")
	}
	user, password := os.Getenv("PASTE_TEST_S3_ACCESS_KEY"), os.Getenv("PASTE_TEST_S3_SECRET_KEY")

	s, err := storage.NewS3(t.Context(), url, user, password, "paste-test", "us-east-1")
	require.NoError(t, err)
	testStorage(t, s)
}
