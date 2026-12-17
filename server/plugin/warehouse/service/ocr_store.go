package service

import (
	"context"
	"errors"
	"io"

	"github.com/flipped-aurora/gin-vue-admin/server/utils/upload"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type photoStore interface {
	put(context.Context, []byte, string) (string, error)
	read(context.Context, string) ([]byte, error)
	remove(string)
}

type frameworkStore struct{}

func (frameworkStore) put(ctx context.Context, b []byte, ext string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	oss, ok := upload.NewOss().(upload.ReadableOSS)
	if !ok {
		return "", errors.New("存储驱动不支持回读")
	}
	_, key, err := upload.UploadBytes(oss, uuid.NewString()+ext, b)
	return key, err
}
func (frameworkStore) read(ctx context.Context, key string) ([]byte, error) {
	oss, ok := upload.NewOss().(upload.ReadableOSS)
	if !ok {
		return nil, errors.New("存储驱动不支持回读")
	}
	f, err := oss.Open(ctx, key)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if len(b) > 8<<20 {
		return nil, errors.New("存储文件超过读取限制")
	}
	return b, err
}
func (frameworkStore) remove(key string) {
	if key == "" {
		return
	}
	if err := upload.NewOss().DeleteFile(key); err != nil {
		zap.L().Warn("OCR清理失败", zap.String("key", key), zap.Error(err))
	}
}
