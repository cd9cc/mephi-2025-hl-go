package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"

	"github.com/minio/minio-go/v7"

	"go-microservice/models"
)

func (s *S3Storage) WriteUserOperation(ctx context.Context, operation models.UserOperation) error {
	body, err := json.Marshal(operation)
	if err != nil {
		return fmt.Errorf("encode user operation: %w", err)
	}
	key := fmt.Sprintf("audit/%s-%s.json", operation.Timestamp.Format("20060102T150405.000000000Z"), rand.Text())
	_, err = s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(body), int64(len(body)), minio.PutObjectOptions{
		ContentType: "application/json",
	})
	if err != nil {
		return fmt.Errorf("store audit object %q: %w", key, err)
	}
	return nil
}
