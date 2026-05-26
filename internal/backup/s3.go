package backup

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/go-logr/logr"
)

type S3BackupManager struct {
	client *s3.S3
	log    logr.Logger
}

type S3Config struct {
	Bucket string
	Region string
	AccessKeyID string
	SecretAccessKey string
}

func NewS3BackupManager(cfg S3Config, log logr.Logger) (*S3BackupManager, error) {
	awsCfg := &aws.Config{
		Region:      aws.String(cfg.Region),
		Credentials: credentials.NewStaticCredentials(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
	}
	sess, err := session.NewSession(awsCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create AWS session: %w", err)
	}
	return &S3BackupManager{
		client: s3.New(sess),
		log:    log.WithName("s3-backup"),
	}, nil
}

func (m *S3BackupManager) UploadBackup(ctx context.Context, bucket, key string, data []byte) error {
	input := &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   aws.ReadSeekCloser(stringToReadSeeker(string(data))),
	}
	_, err := m.client.PutObjectWithContext(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to upload backup to s3://%s/%s: %w", bucket, key, err)
	}
	m.log.Info("backup uploaded", "bucket", bucket, "key", key)
	return nil
}

func (m *S3BackupManager) ListBackups(ctx context.Context, bucket, prefix string) ([]string, error) {
	input := &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String(prefix),
	}
	result, err := m.client.ListObjectsV2WithContext(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("failed to list backups: %w", err)
	}

	var keys []string
	for _, obj := range result.Contents {
		keys = append(keys, *obj.Key)
	}
	return keys, nil
}

func (m *S3BackupManager) DeleteOldBackups(ctx context.Context, bucket, prefix string, retentionDays int) error {
	cutoff := time.Now().AddDate(0, 0, -retentionDays)

	backups, err := m.ListBackups(ctx, bucket, prefix)
	if err != nil {
		return err
	}

	for _, key := range backups {
		input := &s3.HeadObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
		}
		head, err := m.client.HeadObjectWithContext(ctx, input)
		if err != nil {
			m.log.Error(err, "failed to head object", "key", key)
			continue
		}
		if head.LastModified.Before(cutoff) {
			_, err := m.client.DeleteObjectWithContext(ctx, &s3.DeleteObjectInput{
				Bucket: aws.String(bucket),
				Key:    aws.String(key),
			})
			if err != nil {
				m.log.Error(err, "failed to delete old backup", "key", key)
			} else {
				m.log.Info("deleted old backup", "key", key)
			}
		}
	}
	return nil
}

func stringToReadSeeker(s string) *stringReader {
	return &stringReader{data: s}
}

type stringReader struct {
	data string
	pos  int
}

func (r *stringReader) Read(p []byte) (n int, err error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n = copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}

func (r *stringReader) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case 0:
		r.pos = int(offset)
	case 1:
		r.pos += int(offset)
	case 2:
		r.pos = len(r.data) + int(offset)
	}
	if r.pos < 0 {
		r.pos = 0
	}
	return int64(r.pos), nil
}
