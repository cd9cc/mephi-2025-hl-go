package services

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"go-microservice/models"
)

const MaxAvatarSize = 5 << 20

var (
	ErrAvatarStorageUnavailable = errors.New("avatar storage is unavailable")
	ErrAvatarTooLarge           = errors.New("avatar exceeds 5 MiB")
	ErrInvalidAvatar            = errors.New("avatar must be a JPEG, PNG, or GIF image")
)

type IntegrationService struct {
	users   *UserService
	storage *S3Storage
}

func NewIntegrationService(users *UserService, storage *S3Storage) *IntegrationService {
	return &IntegrationService{users: users, storage: storage}
}

func (s *IntegrationService) UploadAvatar(ctx context.Context, id int, file io.ReadSeeker, size int64) (models.User, error) {
	if s.storage == nil {
		return models.User{}, ErrAvatarStorageUnavailable
	}
	if _, err := s.users.Get(id); err != nil {
		return models.User{}, err
	}
	if size > MaxAvatarSize {
		return models.User{}, ErrAvatarTooLarge
	}
	if size <= 0 {
		return models.User{}, ErrInvalidAvatar
	}
	_, format, err := image.DecodeConfig(io.LimitReader(file, size))
	if err != nil {
		return models.User{}, ErrInvalidAvatar
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return models.User{}, fmt.Errorf("rewind avatar: %w", err)
	}

	// Give each upload a distinct key so readers can use the previous avatar during the upload.
	var version [16]byte
	if _, err := rand.Read(version[:]); err != nil {
		return models.User{}, fmt.Errorf("generate avatar key: %w", err)
	}
	key := fmt.Sprintf("avatars/%d/%x", id, version)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, err = s.storage.client.PutObject(ctx, s.storage.bucket, key, file, size, minio.PutObjectOptions{
		ContentType: "image/" + format,
	})
	if err != nil {
		return models.User{}, fmt.Errorf("store avatar: %w", err)
	}
	return s.users.update(ctx, id, func(user *models.User) {
		user.AvatarKey = key
	})
}

type S3Storage struct {
	client *minio.Client
	bucket string
}

func NewS3Storage(ctx context.Context, endpoint, accessKey, secretKey, bucket string, secure bool) (*S3Storage, error) {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: secure,
	})
	if err != nil {
		return nil, fmt.Errorf("configure S3 client: %w", err)
	}
	exists, err := client.BucketExists(ctx, bucket)
	if err != nil {
		return nil, fmt.Errorf("check S3 bucket: %w", err)
	}
	if !exists {
		if err := client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
			return nil, fmt.Errorf("create S3 bucket: %w", err)
		}
	}
	return &S3Storage{client: client, bucket: bucket}, nil
}
