// Package storage keeps paste contents outside the database: a directory for
// local runs and tests, cold S3 storage backed by Telegram in production.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"

	"git.cu3rd.ru/cu3rd/paste/modules/setting"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// ErrNotExist is returned by Get for a missing object.
var ErrNotExist = errors.New("object does not exist")

const partSize = 16 << 20

// Storage stores blobs by key.
type Storage interface {
	// Put streams the contents. A negative size means the size is unknown;
	// S3 then uses multipart upload without buffering the whole object.
	Put(ctx context.Context, key string, r io.Reader, size int64) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

var current Storage

// Init configures storage from setting: S3 when PASTE_S3_URL is set, a directory otherwise.
func Init(ctx context.Context) error {
	if setting.S3URL == "" {
		s, err := NewLocal(setting.StoragePath)
		if err != nil {
			return err
		}
		current = s
		return nil
	}
	s, err := NewS3(ctx, setting.S3URL, setting.S3AccessKey, setting.S3SecretKey, setting.S3Bucket, setting.S3Region)
	if err != nil {
		return err
	}
	current = s
	return nil
}

// Set replaces the storage (tests).
func Set(s Storage) { current = s }

// Get returns the configured storage.
func Get() Storage { return current }

// Local stores blobs as files in a directory.
type Local struct{ dir string }

// NewLocal creates dir if needed.
func NewLocal(dir string) (*Local, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Local{dir: dir}, nil
}

// keys are generated slugs, never user input, but keep them inside dir anyway
func (l *Local) path(key string) string { return filepath.Join(l.dir, filepath.Base(key)) }

// Put writes the blob.
func (l *Local) Put(_ context.Context, key string, r io.Reader, _ int64) error {
	f, err := os.Create(l.path(key))
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, r)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(l.path(key))
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(l.path(key))
		return closeErr
	}
	return nil
}

// Get opens the blob.
func (l *Local) Get(_ context.Context, key string) (io.ReadCloser, error) {
	f, err := os.Open(l.path(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotExist
	}
	return f, err
}

// Delete removes the blob; a missing one is not an error.
func (l *Local) Delete(_ context.Context, key string) error {
	if err := os.Remove(l.path(key)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// S3 stores blobs in a bucket.
type S3 struct {
	client *minio.Client
	bucket string
}

// NewS3 connects to an S3 endpoint given as a URL. Cold storage accepts only
// path-style requests and creates the bucket on first use.
func NewS3(ctx context.Context, rawURL, accessKey, secretKey, bucket, region string) (*S3, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("s3 url: %w", err)
	}
	if region == "" {
		region = "us-east-1"
	}
	client, err := minio.New(u.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure:       u.Scheme == "https",
		Region:       region,
		BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		return nil, err
	}
	exists, err := client.BucketExists(ctx, bucket)
	if err != nil {
		return nil, fmt.Errorf("s3 bucket %s: %w", bucket, err)
	}
	// cold storage creates the bucket lazily; local runs and tests start with an empty server
	if !exists {
		if err := client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
			return nil, fmt.Errorf("create s3 bucket %s: %w", bucket, err)
		}
	}
	return &S3{client: client, bucket: bucket}, nil
}

// Put uploads the blob. A 16 MiB part keeps memory bounded: minio-go would
// otherwise choose ~537 MiB parts for an unknown-size stream.
func (s *S3) Put(ctx context.Context, key string, r io.Reader, size int64) error {
	if size >= 0 {
		_, err := s.client.PutObject(ctx, s.bucket, key, r, size, minio.PutObjectOptions{
			ContentType: "application/octet-stream",
			PartSize:    partSize,
		})
		return err
	}
	return s.putStream(ctx, key, r)
}

// putStream uploads an unknown-size stream with exact part lengths. minio-go's
// own unknown-size path sets Content-Length to the full part size even for a
// short final part, which the server rejects.
func (s *S3) putStream(ctx context.Context, key string, r io.Reader) (err error) {
	core := minio.Core{Client: s.client}
	opts := minio.PutObjectOptions{ContentType: "application/octet-stream"}
	uploadID, err := core.NewMultipartUpload(ctx, s.bucket, key, opts)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = core.AbortMultipartUpload(ctx, s.bucket, key, uploadID)
		}
	}()

	buf := make([]byte, partSize)
	parts := make([]minio.CompletePart, 0, 1024)
	partNumber := 1
	for {
		n, readErr := io.ReadFull(r, buf)
		if n == 0 && readErr == nil {
			return io.ErrNoProgress
		}
		if n > 0 {
			if partNumber > 10000 {
				return errors.New("s3 upload has more than 10000 parts")
			}
			part, putErr := core.PutObjectPart(ctx, s.bucket, key, uploadID, partNumber,
				bytes.NewReader(buf[:n]), int64(n), minio.PutObjectPartOptions{})
			if putErr != nil {
				return putErr
			}
			parts = append(parts, minio.CompletePart{PartNumber: partNumber, ETag: part.ETag})
			partNumber++
		}
		switch {
		case readErr == nil:
		case errors.Is(readErr, io.ErrUnexpectedEOF), errors.Is(readErr, io.EOF):
			if len(parts) == 0 {
				// An empty multipart upload has no parts to complete; abort it
				// and let the caller report the empty paste.
				if abortErr := core.AbortMultipartUpload(ctx, s.bucket, key, uploadID); abortErr != nil {
					return abortErr
				}
				return nil
			}
			_, err = core.CompleteMultipartUpload(ctx, s.bucket, key, uploadID, parts, opts)
			return err
		default:
			return readErr
		}
	}
}

// Get downloads the blob.
func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	// GetObject is lazy: Stat surfaces a missing key before the caller writes headers
	if _, err := obj.Stat(); err != nil {
		_ = obj.Close()
		if minio.ToErrorResponse(err).Code == minio.NoSuchKey {
			return nil, ErrNotExist
		}
		return nil, err
	}
	return obj, nil
}

// Delete removes the blob; S3 does not report missing keys.
func (s *S3) Delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}
