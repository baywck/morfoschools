package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	domainsubjects "morfoschools/backend/internal/domain/subjects"
)

type R2Config struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	PublicURL string
}

// UploadToR2 puts an object and returns its public URL. cacheControl is
// caller-chosen: mutable assets (tenant logo, fixed key) must not cache;
// course assets use unique UUID keys so they cache forever.
func UploadToR2(ctx context.Context, cfg R2Config, key, contentType, cacheControl string, body io.Reader) (string, error) {
	if cfg.Endpoint == "" || cfg.AccessKey == "" || cfg.SecretKey == "" || cfg.Bucket == "" {
		return "", fmt.Errorf("R2 storage is not configured")
	}
	client := s3.New(s3.Options{
		Region:       "auto",
		BaseEndpoint: aws.String(cfg.Endpoint),
		Credentials:  credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		UsePathStyle: true,
	})
	_, err := client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:       aws.String(cfg.Bucket),
		Key:          aws.String(key),
		Body:         body,
		ContentType:  aws.String(contentType),
		CacheControl: aws.String(cacheControl),
	})
	if err != nil {
		return "", err
	}
	publicBase := strings.TrimRight(cfg.PublicURL, "/")
	if publicBase == "" {
		publicBase = strings.TrimRight(cfg.Endpoint, "/") + "/" + cfg.Bucket
	}
	return publicBase + "/" + key, nil
}

func UploadTenantLogoToR2(ctx context.Context, cfg R2Config, key, contentType string, body io.Reader) (string, error) {
	return UploadToR2(ctx, cfg, key, contentType, "no-store, max-age=0, must-revalidate", body)
}

func TenantLogoObjectKey(tenantName, filename, contentType string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		if exts, _ := mime.ExtensionsByType(contentType); len(exts) > 0 {
			ext = exts[0]
		}
	}
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".svg":
	default:
		ext = ".bin"
	}
	slug := domainsubjects.SlugifyName(tenantName)
	if slug == "" {
		slug = "tenant"
	}
	return "morfoschools/tenants/logo/" + slug + ext
}

func AllowedLogoContentType(contentType string) bool {
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "image/svg+xml":
		return true
	default:
		return false
	}
}

// randomToken returns a 32-char hex string; object keys built with it are
// unguessable, which is what makes the public-read bucket acceptable.
func randomToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on a healthy OS
	}
	return hex.EncodeToString(b)
}

func safeExt(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" || len(ext) > 10 || strings.ContainsAny(ext, "/\\") {
		return ".bin"
	}
	return ext
}

// CourseObjectKey builds the R2 key for a course material upload.
func CourseObjectKey(courseID, filename string) string {
	return "morfoschools/courses/" + courseID + "/" + randomToken() + safeExt(filename)
}

// SubmissionObjectKey builds the R2 key for a student assignment upload.
func SubmissionObjectKey(lessonID, studentID, filename string) string {
	return "morfoschools/submissions/" + lessonID + "/" + studentID + "-" + randomToken() + safeExt(filename)
}

func ExamImageObjectKey(examID, filename string) string {
	return "morfoschools/exams/" + examID + "/images/" + randomToken() + safeExt(filename)
}

func AllowedImageContentType(contentType string) bool {
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
		return true
	default:
		return false
	}
}

func AllowedDocumentContentType(contentType string) bool {
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "application/pdf",
		"application/vnd.ms-powerpoint",
		"application/vnd.openxmlformats-officedocument.presentationml.presentation",
		"application/msword",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"application/vnd.ms-excel",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":
		return true
	default:
		return false
	}
}

func AllowedVideoContentType(contentType string) bool {
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "video/mp4", "video/webm":
		return true
	default:
		return false
	}
}

func AllowedSubmissionContentType(contentType string) bool {
	if AllowedDocumentContentType(contentType) {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "image/png", "image/jpeg", "application/zip":
		return true
	default:
		return false
	}
}
