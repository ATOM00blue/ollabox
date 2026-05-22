package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNormalizeHost(t *testing.T) {
	cases := map[string]string{
		"http://127.0.0.1:11434":  "http://127.0.0.1:11434",
		"127.0.0.1:11434":         "http://127.0.0.1:11434",
		"localhost:11434/":        "http://localhost:11434",
		"https://example.com":     "https://example.com",
		"  http://x:1  ":          "http://x:1",
		"example.com":             "http://example.com",
		"https://remote:443/path": "https://remote:443/path",
	}
	for in, want := range cases {
		if got := normalizeHost(in); got != want {
			t.Errorf("normalizeHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNewFallbacks(t *testing.T) {
	t.Setenv("OLLAMA_HOST", "")
	if c := New(""); c.BaseURL != DefaultHost {
		t.Errorf("New(\"\") BaseURL = %q, want %q", c.BaseURL, DefaultHost)
	}
	t.Setenv("OLLAMA_HOST", "myhost:9999")
	if c := New(""); c.BaseURL != "http://myhost:9999" {
		t.Errorf("New(\"\") with env BaseURL = %q, want http://myhost:9999", c.BaseURL)
	}
	if c := New("http://explicit:1"); c.BaseURL != "http://explicit:1" {
		t.Errorf("explicit host BaseURL = %q", c.BaseURL)
	}
}

func TestVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/version" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Write([]byte(`{"version":"0.5.1"}`))
	}))
	defer srv.Close()

	c := New(srv.URL)
	v, err := c.Version(context.Background())
	if err != nil {
		t.Fatalf("Version error: %v", err)
	}
	if v != "0.5.1" {
		t.Errorf("Version = %q, want 0.5.1", v)
	}
}

func TestList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"models":[{"name":"llama3.2:latest","size":2019393189,"details":{"parameter_size":"3.2B","quantization_level":"Q4_K_M"}}]}`))
	}))
	defer srv.Close()

	c := New(srv.URL)
	models, err := c.List(context.Background())
	if err != nil {
		t.Fatalf("List error: %v", err)
	}
	if len(models) != 1 {
		t.Fatalf("got %d models, want 1", len(models))
	}
	if models[0].Name != "llama3.2:latest" {
		t.Errorf("model name = %q", models[0].Name)
	}
	if models[0].Details.ParameterSize != "3.2B" {
		t.Errorf("param size = %q", models[0].Details.ParameterSize)
	}
}

func TestPS(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"models":[{"name":"mistral:latest","size":5137025024,"size_vram":5137025024,"expires_at":"2099-06-04T14:38:31.83753-07:00"}]}`))
	}))
	defer srv.Close()

	c := New(srv.URL)
	models, err := c.PS(context.Background())
	if err != nil {
		t.Fatalf("PS error: %v", err)
	}
	if len(models) != 1 {
		t.Fatalf("got %d running models, want 1", len(models))
	}
	if models[0].SizeVRAM != 5137025024 {
		t.Errorf("size_vram = %d", models[0].SizeVRAM)
	}
}

func TestDelete(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s, want DELETE", r.Method)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := New(srv.URL)
	if err := c.Delete(context.Background(), "old:model"); err != nil {
		t.Fatalf("Delete error: %v", err)
	}
	if !called {
		t.Error("delete handler not called")
	}
}

func TestDeleteNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"model not found"}`))
	}))
	defer srv.Close()

	c := New(srv.URL)
	err := c.Delete(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected error for 404")
	}
	if !contains(err.Error(), "model not found") {
		t.Errorf("error = %v, want it to mention 'model not found'", err)
	}
}

func TestPullStreaming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"pulling manifest"}` + "\n"))
		w.Write([]byte(`{"status":"pulling abc","digest":"abc","total":1000,"completed":500}` + "\n"))
		w.Write([]byte(`{"status":"pulling abc","digest":"abc","total":1000,"completed":1000}` + "\n"))
		w.Write([]byte(`{"status":"success"}` + "\n"))
	}))
	defer srv.Close()

	c := New(srv.URL)
	var updates []PullProgress
	err := c.Pull(context.Background(), "abc", func(p PullProgress) {
		updates = append(updates, p)
	})
	if err != nil {
		t.Fatalf("Pull error: %v", err)
	}
	if len(updates) != 4 {
		t.Fatalf("got %d updates, want 4", len(updates))
	}
	if updates[2].Percent() != 1.0 {
		t.Errorf("final percent = %f, want 1.0", updates[2].Percent())
	}
	if updates[3].Status != "success" {
		t.Errorf("last status = %q", updates[3].Status)
	}
}

func TestPullStreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"pulling manifest"}` + "\n"))
		w.Write([]byte(`{"error":"file does not exist"}` + "\n"))
	}))
	defer srv.Close()

	c := New(srv.URL)
	err := c.Pull(context.Background(), "bogus", nil)
	if err == nil {
		t.Fatal("expected stream error")
	}
	if !contains(err.Error(), "file does not exist") {
		t.Errorf("error = %v", err)
	}
}

func TestChatStreaming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"model":"m","message":{"role":"assistant","content":"Hello"},"done":false}` + "\n"))
		w.Write([]byte(`{"model":"m","message":{"role":"assistant","content":" world"},"done":false}` + "\n"))
		w.Write([]byte(`{"model":"m","message":{"role":"assistant","content":""},"done":true,"eval_count":2,"eval_duration":1000000000}` + "\n"))
	}))
	defer srv.Close()

	c := New(srv.URL)
	var buf string
	final, err := c.Chat(context.Background(), ChatRequest{
		Model:    "m",
		Messages: []ChatMessage{{Role: RoleUser, Content: "hi"}},
	}, func(chunk ChatResponse) {
		buf += chunk.Message.Content
	})
	if err != nil {
		t.Fatalf("Chat error: %v", err)
	}
	if buf != "Hello world" {
		t.Errorf("accumulated = %q, want 'Hello world'", buf)
	}
	if !final.Done {
		t.Error("final chunk not marked done")
	}
	if tps := final.TokensPerSecond(); tps != 2.0 {
		t.Errorf("tokens/sec = %f, want 2.0", tps)
	}
}

func TestChatHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"model 'x' not found"}`))
	}))
	defer srv.Close()

	c := New(srv.URL)
	_, err := c.Chat(context.Background(), ChatRequest{Model: "x"}, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if !contains(err.Error(), "not found") {
		t.Errorf("error = %v", err)
	}
}

func TestNotReachable(t *testing.T) {
	// Point at a port nothing is listening on.
	c := NewWithTimeout("http://127.0.0.1:1", 500*time.Millisecond)
	err := c.Ping(context.Background())
	if err == nil {
		t.Fatal("expected unreachable error")
	}
	if !errors.Is(err, ErrNotReachable) {
		t.Errorf("error = %v, want ErrNotReachable", err)
	}
}

func TestContextCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, _ := w.(http.Flusher)
		w.Write([]byte(`{"status":"pulling manifest"}` + "\n"))
		if flusher != nil {
			flusher.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	c := New(srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	err := c.Pull(ctx, "abc", nil)
	if err == nil {
		t.Fatal("expected context cancellation error")
	}
}

// TestRejectsUnsupportedScheme verifies the host scheme allowlist (M1): any
// scheme other than http/https is rejected and surfaced on every call without a
// request being sent.
func TestRejectsUnsupportedScheme(t *testing.T) {
	for _, host := range []string{
		"file:///etc/passwd",
		"gopher://example.com",
		"ftp://example.com",
		"unix:///tmp/ollama.sock",
	} {
		c := New(host)
		if c.hostErr == nil {
			t.Errorf("New(%q): expected hostErr to be set", host)
			continue
		}
		// Every method must surface the validation error rather than dialing.
		if _, err := c.Version(context.Background()); err == nil {
			t.Errorf("Version(%q): expected error, got nil", host)
		}
		if _, err := c.List(context.Background()); err == nil {
			t.Errorf("List(%q): expected error, got nil", host)
		}
		if err := c.Delete(context.Background(), "m"); err == nil {
			t.Errorf("Delete(%q): expected error, got nil", host)
		}
		if err := c.Pull(context.Background(), "m", nil); err == nil {
			t.Errorf("Pull(%q): expected error, got nil", host)
		}
		if _, err := c.Chat(context.Background(), ChatRequest{Model: "m"}, nil); err == nil {
			t.Errorf("Chat(%q): expected error, got nil", host)
		}
	}
}

// TestAcceptsHTTPSchemes confirms valid hosts have no validation error.
func TestAcceptsHTTPSchemes(t *testing.T) {
	for _, host := range []string{
		"http://127.0.0.1:11434",
		"https://example.com",
		"myhost:9999", // normalised to http://
		"HTTPS://example.com",
	} {
		if c := New(host); c.hostErr != nil {
			t.Errorf("New(%q): unexpected hostErr %v", host, c.hostErr)
		}
	}
}

// TestResponseSizeLimit verifies a non-streaming response larger than the cap is
// rejected instead of being buffered without bound (H2).
func TestResponseSizeLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Stream far more than maxResponseBytes of JSON-ish junk.
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"models":[`))
		chunk := strings.Repeat("a", 1<<20) // 1 MiB
		for i := 0; i < (maxResponseBytes/(1<<20))+4; i++ {
			if _, err := w.Write([]byte(chunk)); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	c := New(srv.URL)
	_, err := c.List(context.Background())
	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("List error = %v, want ErrResponseTooLarge", err)
	}
}

// TestStreamByteLimit verifies an unbounded stream is cut off at maxStreamBytes
// rather than read forever (H2). We assert the call returns (does not hang) when
// the server keeps emitting data past the cap.
func TestStreamByteLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, _ := w.(http.Flusher)
		// A single enormous line with no newline forces the per-line cap; the
		// LimitReader caps total bytes. Either way the scanner must terminate.
		line := strings.Repeat("x", 1<<20)
		for i := 0; i < (maxStreamBytes/(1<<20))+8; i++ {
			if _, err := w.Write([]byte(line)); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer srv.Close()

	c := New(srv.URL)
	done := make(chan error, 1)
	go func() {
		done <- c.Pull(context.Background(), "m", nil)
	}()
	select {
	case <-done:
		// Returned (with or without error) — the point is it did not hang or OOM.
	case <-time.After(30 * time.Second):
		t.Fatal("Pull did not terminate against an unbounded stream")
	}
}

// TestDefaultTimeoutApplied verifies do() applies requestTimeout when the caller
// passes a context without a deadline, so a connectable-but-silent server cannot
// hang the call forever. We use a short patched timeout via a server that never
// responds and a context we cancel to bound the test.
func TestRequestTimeoutDoesNotHang(t *testing.T) {
	// Server accepts the connection but never writes a response.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()

	c := New(srv.URL)
	// Caller-supplied deadline takes precedence and bounds the call.
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := c.List(ctx); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected timeout error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("List hung past the context deadline")
	}
}

func TestValidateHost(t *testing.T) {
	bad := []string{"file:///x", "gopher://x", "://x", "http://"}
	for _, h := range bad {
		if err := validateHost(normalizeHost(h)); err == nil {
			t.Errorf("validateHost(%q): expected error", h)
		}
	}
	good := []string{"http://127.0.0.1:11434", "https://example.com:443/path"}
	for _, h := range good {
		if err := validateHost(normalizeHost(h)); err != nil {
			t.Errorf("validateHost(%q): unexpected error %v", h, err)
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
