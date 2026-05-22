package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// DefaultHost is the address Ollama listens on out of the box.
const DefaultHost = "http://127.0.0.1:11434"

// ErrNotReachable is returned (wrapped) when the Ollama server cannot be
// contacted. Callers can test for it with errors.Is to show a friendly
// "is Ollama running?" message.
var ErrNotReachable = errors.New("ollama server is not reachable")

// Client talks to an Ollama HTTP API server.
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// New creates a Client targeting host. If host is empty it falls back to the
// OLLAMA_HOST environment variable and then to DefaultHost. A bare host:port or
// host without a scheme is normalised to an http URL.
func New(host string) *Client {
	if host == "" {
		host = os.Getenv("OLLAMA_HOST")
	}
	if host == "" {
		host = DefaultHost
	}
	return &Client{
		BaseURL: normalizeHost(host),
		HTTP:    &http.Client{Timeout: 0}, // no global timeout; streaming uses ctx
	}
}

// normalizeHost ensures the host string is a usable base URL.
func normalizeHost(host string) string {
	host = strings.TrimSpace(host)
	host = strings.TrimSuffix(host, "/")
	if !strings.Contains(host, "://") {
		// Bare "host:port" or "host". Ollama's convention treats a bare value
		// as an HTTP host.
		host = "http://" + host
	}
	return host
}

// wrapNetErr converts low-level connection failures into ErrNotReachable so the
// UI can detect them, while preserving the original error for diagnostics.
func wrapNetErr(err error) error {
	if err == nil {
		return nil
	}
	var netErr net.Error
	var opErr *net.OpError
	if errors.As(err, &opErr) || errors.As(err, &netErr) ||
		strings.Contains(err.Error(), "connection refused") ||
		strings.Contains(err.Error(), "no such host") ||
		strings.Contains(err.Error(), "actively refused") {
		return fmt.Errorf("%w: %v", ErrNotReachable, err)
	}
	return err
}

func (c *Client) endpoint(path string) string {
	u, err := url.JoinPath(c.BaseURL, path)
	if err != nil {
		return c.BaseURL + path
	}
	return u
}

// do performs an HTTP request, decoding a single JSON response into out (which
// may be nil). It returns a friendly error for non-2xx responses.
func (c *Client) do(ctx context.Context, method, path string, body, out interface{}) error {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encoding request: %w", err)
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.endpoint(path), reqBody)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return wrapNetErr(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return statusError(resp)
	}

	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// statusError builds a descriptive error from a non-2xx response, reading the
// body for an Ollama-style {"error": "..."} message when present.
func statusError(resp *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	var apiErr struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &apiErr) == nil && apiErr.Error != "" {
		return fmt.Errorf("ollama: %s (HTTP %d)", apiErr.Error, resp.StatusCode)
	}
	msg := strings.TrimSpace(string(data))
	if msg == "" {
		msg = http.StatusText(resp.StatusCode)
	}
	return fmt.Errorf("ollama: %s (HTTP %d)", msg, resp.StatusCode)
}

// Version returns the running Ollama server version. It doubles as a health
// check: a wrapped ErrNotReachable means the server is down.
func (c *Client) Version(ctx context.Context) (string, error) {
	var v VersionResponse
	if err := c.do(ctx, http.MethodGet, "/api/version", nil, &v); err != nil {
		return "", err
	}
	return v.Version, nil
}

// Ping reports whether the server is reachable.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.Version(ctx)
	return err
}

// List returns all installed models (/api/tags).
func (c *Client) List(ctx context.Context) ([]Model, error) {
	var r ListResponse
	if err := c.do(ctx, http.MethodGet, "/api/tags", nil, &r); err != nil {
		return nil, err
	}
	return r.Models, nil
}

// PS returns the models currently loaded into memory (/api/ps).
func (c *Client) PS(ctx context.Context) ([]RunningModel, error) {
	var r PSResponse
	if err := c.do(ctx, http.MethodGet, "/api/ps", nil, &r); err != nil {
		return nil, err
	}
	return r.Models, nil
}

// Show returns details for a single model (/api/show).
func (c *Client) Show(ctx context.Context, model string) (*ShowResponse, error) {
	var r ShowResponse
	if err := c.do(ctx, http.MethodPost, "/api/show", ShowRequest{Model: model}, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// Delete removes an installed model (/api/delete).
func (c *Client) Delete(ctx context.Context, model string) error {
	return c.do(ctx, http.MethodDelete, "/api/delete", DeleteRequest{Model: model}, nil)
}

// Pull downloads a model, invoking onProgress for each streamed status update.
// It blocks until the pull completes or the context is cancelled.
func (c *Client) Pull(ctx context.Context, model string, onProgress func(PullProgress)) error {
	body, err := json.Marshal(PullRequest{Model: model, Stream: true})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint("/api/pull"), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return wrapNetErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return statusError(resp)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var p PullProgress
		if err := json.Unmarshal(line, &p); err != nil {
			continue
		}
		// Surface server-side errors embedded in the stream.
		var streamErr struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(line, &streamErr) == nil && streamErr.Error != "" {
			return fmt.Errorf("ollama: %s", streamErr.Error)
		}
		if onProgress != nil {
			onProgress(p)
		}
	}
	if err := scanner.Err(); err != nil {
		return wrapNetErr(err)
	}
	return nil
}

// Chat sends a chat request and invokes onChunk for each streamed message
// fragment. It returns the final response chunk (with timing stats) when the
// stream completes.
func (c *Client) Chat(ctx context.Context, req ChatRequest, onChunk func(ChatResponse)) (ChatResponse, error) {
	req.Stream = true
	body, err := json.Marshal(req)
	if err != nil {
		return ChatResponse{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint("/api/chat"), bytes.NewReader(body))
	if err != nil {
		return ChatResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return ChatResponse{}, wrapNetErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ChatResponse{}, statusError(resp)
	}

	var final ChatResponse
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var streamErr struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(line, &streamErr) == nil && streamErr.Error != "" {
			return final, fmt.Errorf("ollama: %s", streamErr.Error)
		}
		var chunk ChatResponse
		if err := json.Unmarshal(line, &chunk); err != nil {
			continue
		}
		if onChunk != nil {
			onChunk(chunk)
		}
		if chunk.Done {
			final = chunk
		}
	}
	if err := scanner.Err(); err != nil {
		return final, wrapNetErr(err)
	}
	return final, nil
}

// defaultDialTimeout bounds quick health checks so the UI does not hang when
// the server is absent.
const defaultDialTimeout = 2 * time.Second

// NewWithTimeout is like New but applies a dial timeout suitable for health
// checks. Streaming methods are unaffected because they rely on context.
func NewWithTimeout(host string, timeout time.Duration) *Client {
	c := New(host)
	c.HTTP = &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext: (&net.Dialer{Timeout: timeout}).DialContext,
		},
	}
	return c
}
