/**
 * Presign Lambda
 *
 * Generates presigned S3 PUT URLs for uploads.
 *
 * @file /src/main.go
 * @modified 2025-05-14 18:30:00 UTC
 * @package presign-lambda
 */

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var (
	// AWS clients & bucket
	s3Client      *s3.Client
	presignClient *s3.PresignClient
	bucket        string

	// Pool for JSON buffers to avoid repeated allocations
	bufPool = sync.Pool{
		New: func() interface{} {
			return new(bytes.Buffer)
		},
	}

	// Default internal concurrency, computed from memory/vCPU ratio
	defaultMaxConcurrency int

	// Allowed extensions → MIME types
	allowedExtensions = map[string]string{
		"jpg":  "image/jpeg",
		"jpeg": "image/jpeg",
		"png":  "image/png",
		"webp": "image/webp",
		"mp3":  "audio/mpeg",
	}
)

// requestBody represents the incoming JSON request
type requestBody struct {
	Filenames []string `json:"filenames"`
}

// presignedResponse holds data for a single presigned URL
type presignedResponse struct {
	Filename  string `json:"filename"`
	UploadURL string `json:"upload_url"`
	PublicURL string `json:"public_url"`
	ObjectKey string `json:"key"`
}

// successResponseBody wraps presignedResponse for marshaling
type successResponseBody struct {
	Data []presignedResponse `json:"data"`
}

// genericErrorResponse wraps an error message
type genericErrorResponse struct {
	Error string `json:"error"`
}

// init runs once on cold start: AWS setup + concurrency computation
func init() {
	initStart := time.Now()

	// 1) Load AWS config (IMDS disabled via AWS_EC2_METADATA_DISABLED=true env)
	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Panicf("unable to load AWS config: %v", err)
	}

	bucket = os.Getenv("S3_BUCKET")
	if bucket == "" {
		log.Panic("S3_BUCKET environment variable is required")
	}

	s3Client = s3.NewFromConfig(cfg)
	presignClient = s3.NewPresignClient(s3Client)

	// 2) Compute defaultMaxConcurrency from AWS_LAMBDA_FUNCTION_MEMORY_SIZE and VCPU_MEMORY_RATIO
	memStr := os.Getenv("AWS_LAMBDA_FUNCTION_MEMORY_SIZE")
	memMB, err := strconv.Atoi(memStr)
	if err != nil || memMB < 128 {
		// fallback to logical CPU count
		defaultMaxConcurrency = runtime.NumCPU() * 2
	} else {
		// read ratio (MB per vCPU), defaulting to AWS’s published 1769
		ratioStr := os.Getenv("VCPU_MEMORY_RATIO")
		if ratioStr == "" {
			ratioStr = "1769"
		}
		ratio, err := strconv.ParseFloat(ratioStr, 64)
		if err != nil || ratio <= 0 {
			ratio = 1769.0
		}

		vcpu := float64(memMB) / ratio
		defaultMaxConcurrency = int(math.Ceil(vcpu * 2.0))
		if defaultMaxConcurrency < 1 {
			defaultMaxConcurrency = 1
		}
	}

	log.Printf("init completed in %s, defaultMaxConcurrency=%d", time.Since(initStart), defaultMaxConcurrency)
}

// respondJSON marshals body via a buffer pool and returns a Lambda response
func respondJSON(code int, body interface{}) (events.APIGatewayProxyResponse, error) {
	buf := bufPool.Get().(*bytes.Buffer)
	buf.Reset()

	enc := json.NewEncoder(buf)
	if err := enc.Encode(body); err != nil {
		return events.APIGatewayProxyResponse{StatusCode: 500, Body: `{"error":"marshal failure"}`}, err
	}

	resp := events.APIGatewayProxyResponse{
		StatusCode: code,
		Headers:    map[string]string{"Content-Type": "application/json"},
		Body:       strings.TrimSuffix(buf.String(), "\n"),
	}

	bufPool.Put(buf)
	return resp, nil
}

// handler processes each API invocation
func handler(ctx context.Context, req events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	handlerStart := time.Now()

	// --- 1) Parse + validate JSON ---
	var body requestBody
	if err := json.Unmarshal([]byte(req.Body), &body); err != nil || len(body.Filenames) == 0 {
		return respondJSON(422, genericErrorResponse{"Invalid JSON or missing filenames"})
	}
	if len(body.Filenames) > 200 {
		return respondJSON(422, genericErrorResponse{"Too many files — limit is 200"})
	}

	// --- 2) Auth header ---
	userID := req.Headers["x-user-id"]
	if userID == "" {
		userID = req.Headers["X-User-Id"]
	}
	if userID == "" {
		return respondJSON(401, genericErrorResponse{"Missing X-User-Id header"})
	}

	// --- 3) Clean + validate filenames ---
	validated := make([]struct{ Name, Mime string }, 0, len(body.Filenames))
	for _, fname := range body.Filenames {
		n := strings.TrimSpace(fname)
		if n == "" || strings.ContainsAny(n, "/\\") {
			continue
		}
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(n), "."))
		mime, ok := allowedExtensions[ext]
		if !ok {
			return respondJSON(422, struct {
				Message string            `json:"message"`
				Errors  map[string]string `json:"errors"`
			}{
				Message: "Validation failed.",
				Errors:  map[string]string{"filename": "Unsupported type. Allowed: jpg,jpeg,png,webp,mp3"},
			})
		}
		validated = append(validated, struct{ Name, Mime string }{n, mime})
	}
	if len(validated) == 0 {
		return respondJSON(200, successResponseBody{Data: []presignedResponse{}})
	}

	// --- 4) Concurrency tuning (override or default) ---
	maxConc := defaultMaxConcurrency
	if m := os.Getenv("MAX_CONCURRENCY"); m != "" {
		if v, err := strconv.Atoi(m); err == nil && v > 0 {
			maxConc = v
		}
	}
	sem := make(chan struct{}, maxConc)

	// --- 5) Precompute static prefix ---
	now := time.Now().UnixNano()
	prefix := "uploads/user/" + userID + "/item_image/" + strconv.FormatInt(now, 10) + "_"

	// --- 6) Spawn goroutines to presign ---
	var wg sync.WaitGroup
	results := make([]presignedResponse, len(validated))
	for i, vf := range validated {
		i, vf := i, vf
		sem <- struct{}{}
		wg.Add(1)

		go func() {
			defer wg.Done()
			defer func() { <-sem }()

			key := prefix + strconv.Itoa(i+1) + "_" + vf.Name
			out, err := presignClient.PresignPutObject(ctx, &s3.PutObjectInput{
				Bucket:      aws.String(bucket),
				Key:         aws.String(key),
				ContentType: aws.String(vf.Mime),
			})
			if err != nil {
				log.Printf("presign error for %s: %v", vf.Name, err)
				return
			}
			results[i] = presignedResponse{
				Filename:  vf.Name,
				UploadURL: out.URL,
				PublicURL: "https://" + bucket + ".s3.amazonaws.com/" + key,
				ObjectKey: key,
			}
		}()
	}
	wg.Wait()

	// --- 7) Filter + respond ---
	final := make([]presignedResponse, 0, len(results))
	for _, r := range results {
		if r.Filename != "" {
			final = append(final, r)
		}
	}
	resp, err := respondJSON(200, successResponseBody{Data: final})
	log.Printf("handler completed in %s", time.Since(handlerStart))
	return resp, err
}

func main() {
	lambda.Start(handler)
}
