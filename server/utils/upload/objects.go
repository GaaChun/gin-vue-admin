package upload

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/minio/minio-go/v7"
)

// UploadBytes sends generated files through the same adapter as multipart uploads.
func UploadBytes(oss OSS, name string, contents []byte) (string, string, error) {
	var encoded bytes.Buffer
	writer := multipart.NewWriter(&encoded)
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		return "", "", err
	}
	if _, err = part.Write(contents); err != nil {
		return "", "", err
	}
	if err = writer.Close(); err != nil {
		return "", "", err
	}
	form, err := multipart.NewReader(&encoded, writer.Boundary()).ReadForm(int64(encoded.Len()))
	if err != nil {
		return "", "", err
	}
	defer form.RemoveAll()
	headers := form.File["file"]
	if len(headers) != 1 {
		return "", "", errors.New("invalid file form")
	}
	return oss.UploadFile(headers[0])
}

// ReadableOSS extends the framework's upload contract for private file downloads.
type ReadableOSS interface {
	OSS
	Open(context.Context, string) (io.ReadCloser, error)
}

func (*Local) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !filepath.IsLocal(key) || filepath.Base(key) != key {
		return nil, errors.New("非法的文件名")
	}
	return os.OpenInRoot(global.GVA_CONFIG.Local.StorePath, key)
}
func (m *Minio) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	return m.Client.GetObject(ctx, m.bucket, key, minio.GetObjectOptions{})
}
