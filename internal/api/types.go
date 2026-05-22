// Package api provides a small, dependency-free client for the Ollama HTTP API.
//
// It covers the endpoints ollabox needs: listing models, showing details,
// pulling (with streaming progress), deleting, listing running models, chatting
// (with streaming), and checking the server version. The client is safe to use
// without a running Ollama server: every call returns a typed error that the UI
// can render as a friendly message.
package api

import "time"

// ModelDetails describes the low-level details of a model returned by several
// endpoints.
type ModelDetails struct {
	ParentModel       string   `json:"parent_model"`
	Format            string   `json:"format"`
	Family            string   `json:"family"`
	Families          []string `json:"families"`
	ParameterSize     string   `json:"parameter_size"`
	QuantizationLevel string   `json:"quantization_level"`
}

// Model represents an installed model as returned by /api/tags.
type Model struct {
	Name       string       `json:"name"`
	Model      string       `json:"model"`
	ModifiedAt time.Time    `json:"modified_at"`
	Size       int64        `json:"size"`
	Digest     string       `json:"digest"`
	Details    ModelDetails `json:"details"`
}

// ListResponse is the payload returned by /api/tags.
type ListResponse struct {
	Models []Model `json:"models"`
}

// RunningModel represents a model currently loaded into memory as returned by
// /api/ps.
type RunningModel struct {
	Name      string       `json:"name"`
	Model     string       `json:"model"`
	Size      int64        `json:"size"`
	Digest    string       `json:"digest"`
	Details   ModelDetails `json:"details"`
	ExpiresAt time.Time    `json:"expires_at"`
	SizeVRAM  int64        `json:"size_vram"`
}

// SizeRAM returns the portion of the model resident in system RAM (total size
// minus the part offloaded to VRAM).
func (r RunningModel) SizeRAM() int64 {
	ram := r.Size - r.SizeVRAM
	if ram < 0 {
		return 0
	}
	return ram
}

// VRAMPercent returns the percentage of the model that is offloaded to VRAM
// (0-100). Returns 0 when the model size is unknown.
func (r RunningModel) VRAMPercent() float64 {
	if r.Size <= 0 {
		return 0
	}
	p := float64(r.SizeVRAM) / float64(r.Size) * 100
	if p > 100 {
		return 100
	}
	if p < 0 {
		return 0
	}
	return p
}

// PSResponse is the payload returned by /api/ps.
type PSResponse struct {
	Models []RunningModel `json:"models"`
}

// VersionResponse is the payload returned by /api/version.
type VersionResponse struct {
	Version string `json:"version"`
}

// ChatMessage is a single message in a chat conversation.
type ChatMessage struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Images  []string `json:"images,omitempty"`
}

// Roles understood by the Ollama chat API.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// ChatRequest is the request body for /api/chat.
type ChatRequest struct {
	Model    string                 `json:"model"`
	Messages []ChatMessage          `json:"messages"`
	Stream   bool                   `json:"stream"`
	Options  map[string]interface{} `json:"options,omitempty"`
}

// ChatResponse is a single streamed chunk from /api/chat.
type ChatResponse struct {
	Model           string      `json:"model"`
	CreatedAt       time.Time   `json:"created_at"`
	Message         ChatMessage `json:"message"`
	Done            bool        `json:"done"`
	TotalDuration   int64       `json:"total_duration"`
	LoadDuration    int64       `json:"load_duration"`
	PromptEvalCount int         `json:"prompt_eval_count"`
	EvalCount       int         `json:"eval_count"`
	EvalDuration    int64       `json:"eval_duration"`
}

// TokensPerSecond computes the generation rate from a final chat chunk. Returns
// 0 when timing information is unavailable.
func (c ChatResponse) TokensPerSecond() float64 {
	if c.EvalDuration <= 0 || c.EvalCount <= 0 {
		return 0
	}
	return float64(c.EvalCount) / (float64(c.EvalDuration) / 1e9)
}

// PullRequest is the request body for /api/pull.
type PullRequest struct {
	Model  string `json:"model"`
	Stream bool   `json:"stream"`
}

// PullProgress is a single streamed chunk from /api/pull.
type PullProgress struct {
	Status    string `json:"status"`
	Digest    string `json:"digest"`
	Total     int64  `json:"total"`
	Completed int64  `json:"completed"`
}

// Percent returns the download completion as a value in [0, 1]. It returns 0
// when total bytes are unknown (e.g. during the "pulling manifest" phase).
func (p PullProgress) Percent() float64 {
	if p.Total <= 0 {
		return 0
	}
	r := float64(p.Completed) / float64(p.Total)
	if r > 1 {
		return 1
	}
	if r < 0 {
		return 0
	}
	return r
}

// DeleteRequest is the request body for /api/delete.
type DeleteRequest struct {
	Model string `json:"model"`
}

// ShowRequest is the request body for /api/show.
type ShowRequest struct {
	Model string `json:"model"`
}

// ShowResponse is the payload returned by /api/show.
type ShowResponse struct {
	Modelfile    string       `json:"modelfile"`
	Parameters   string       `json:"parameters"`
	Template     string       `json:"template"`
	Details      ModelDetails `json:"details"`
	Capabilities []string     `json:"capabilities"`
}
