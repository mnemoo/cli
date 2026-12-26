package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestUploadToS3StreamsReaderAndReportsBytes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		if string(body) != "streamed" {
			t.Errorf("body = %q", body)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient("")
	var read int64
	err := client.UploadToS3(context.Background(), server.URL, strings.NewReader("streamed"), 8, "text/plain", func(delta int64) {
		read += delta
	}, nil)
	if err != nil {
		t.Fatalf("UploadToS3: %v", err)
	}
	if read != 8 {
		t.Fatalf("reported bytes = %d, want 8", read)
	}
}

func TestUploadToS3ReportsBodyWrittenBeforeResponse(t *testing.T) {
	allowResponse := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-allowResponse
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient("")
	bodySent := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		done <- client.UploadToS3(
			context.Background(), server.URL, strings.NewReader("payload"), 7, "",
			nil, func() { bodySent <- struct{}{} },
		)
	}()

	select {
	case <-bodySent:
	case <-time.After(time.Second):
		t.Fatal("body-written callback did not fire before the response")
	}
	select {
	case err := <-done:
		t.Fatalf("upload returned before response was allowed: %v", err)
	default:
	}
	close(allowResponse)
	if err := <-done; err != nil {
		t.Fatalf("UploadToS3: %v", err)
	}
}

func TestS3TransportPipelineSettings(t *testing.T) {
	client := NewClient("")
	transport, ok := client.s3http.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport type = %T", client.s3http.Transport)
	}
	if transport.MaxConnsPerHost != s3MaxConnections {
		t.Fatalf("MaxConnsPerHost = %d, want %d", transport.MaxConnsPerHost, s3MaxConnections)
	}
	if transport.ResponseHeaderTimeout != s3ResponseHeaderTimeout {
		t.Fatalf("ResponseHeaderTimeout = %s, want %s", transport.ResponseHeaderTimeout, s3ResponseHeaderTimeout)
	}
}

func TestSanitizeS3TransportErrorRemovesPresignedURL(t *testing.T) {
	raw := &url.Error{
		Op:  "Put",
		URL: "https://bucket.s3.amazonaws.com/key?X-Amz-Signature=secret",
		Err: errors.New("net/http: timeout awaiting response headers"),
	}
	message := sanitizeS3TransportError(raw).Error()
	if strings.Contains(message, "X-Amz-") || strings.Contains(message, "secret") {
		t.Fatalf("sanitized error leaked presigned URL: %s", message)
	}
	if !strings.Contains(message, "timeout awaiting response headers") {
		t.Fatalf("sanitized error lost root cause: %s", message)
	}
}

func TestUploadToS3ReturnsTypedHTTPError(t *testing.T) {
	message := strings.Repeat("detailed-error-", 100)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, message)
	}))
	defer server.Close()

	client := NewClient("")
	err := client.UploadToS3(context.Background(), server.URL, strings.NewReader("x"), 1, "", nil, nil)
	var uploadErr *S3UploadError
	if !errors.As(err, &uploadErr) || uploadErr.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("error = %#v, want typed 503", err)
	}
	if uploadErr.Body != message {
		t.Fatalf("error body was truncated: got %d bytes, want %d", len(uploadErr.Body), len(message))
	}
}

func TestStudioFileResponses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie("sid"); err != nil || cookie.Value != "test" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("missing Studio headers on %s", r.URL.Path)
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/file/game/team/game/scratch/math":
			_, _ = io.WriteString(w, `[{"key":"math/index.json","etag":"abc","size":12}]`)
		case "GET /api/file/game/team/game/scratch/front":
			http.Error(w, "private response", http.StatusServiceUnavailable)
		case "POST /api/file/upload":
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"key":"front/index.html","url":"https://storage.invalid/test"}`)
		case "POST /api/file/multiupload":
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"key":"math/book","uploadID":"id","parts":[{"number":0,"size":104857600,"complete":true,"url":""},{"number":1,"size":17,"complete":false,"url":"https://storage.invalid/part"}]}`)
		case "POST /api/file/copy":
			w.WriteHeader(http.StatusOK)
		case "POST /api/file/complete":
			w.WriteHeader(http.StatusNoContent)
		case "POST /api/file/publish/math":
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = io.WriteString(w, `{"code":"MISSING","message":"Missing weights","file":"lut.csv","mode":"base"}`)
		default:
			t.Errorf("unexpected Studio request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv("STAKE_API_URL", server.URL+"/api")
	c := NewClient("test")
	ctx := t.Context()
	files, err := c.ListScratch(ctx, "team", "game", "math")
	if err != nil || len(files) != 1 || files[0].Key != "math/index.json" {
		t.Fatalf("unexpected scratch listing (%d files): %v", len(files), err)
	}
	single, err := c.InitUpload(ctx, FileUploadBody{Path: "/front/index.html"})
	if err != nil || single.URL == "" {
		t.Fatalf("missing upload URL: %v", err)
	}
	multi, err := c.InitMultiUpload(ctx, FileMultiUploadBody{Parts: []FilePart{{Number: 1, Size: 104857600}, {Number: 2, Size: 17}}})
	if err != nil || len(multi.Parts) != 2 || !multi.Parts[0].Complete || multi.Parts[1].Number != 2 {
		t.Fatalf("unexpected multipart response: %v", err)
	}
	if _, err := c.CompleteMultiUpload(ctx, FileCompleteBody{UploadID: multi.UploadID}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CopyFile(ctx, "team", "game", "/front/old", "/front/new"); err != nil {
		t.Fatal(err)
	}
	result, err := c.Publish(ctx, "team", "game", "math")
	if err != nil || !result.IsError() || result.Code != "MISSING" || !strings.Contains(result.Error(), "lut.csv") {
		t.Fatal("expected a structured missing weights error")
	}
	if _, err := c.ListScratch(ctx, "team", "game", "front"); err == nil || !strings.Contains(err.Error(), "503") || strings.Contains(err.Error(), "private") {
		t.Fatal("scratch error should include the status and omit the response body")
	}
}
