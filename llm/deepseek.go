package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type DeepSeek struct {
	apiKey       string
	baseURL      string
	defaultModel string
	httpClient   *http.Client
}

type deepseekChatRequest struct {
	Model           string            `json:"model"`
	Messages        []deepseekMessage `json:"messages"`
	Thinking        *deepseekThinking `json:"thinking,omitempty"`
	ReasoningEffort string            `json:"reasoning_effort,omitempty"`
	Stream          bool              `json:"stream"`
}

type deepseekThinking struct {
	Type string `json:"type"`
}

type deepseekMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type deepseekChatResponse struct {
	Choices []struct {
		Message struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content,omitempty"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type deepseekStreamResponse struct {
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content,omitempty"`
		} `json:"delta"`
	} `json:"choices"`
}

// NewDeepSeekFromEnv configures the client from DEEPSEEK_API_KEY,
// DEEPSEEK_BASE_URL, and DEEPSEEK_MODEL.
func NewDeepSeekFromEnv() (*DeepSeek, error) {
	apiKey := strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY"))
	if apiKey == "" {
		return nil, fmt.Errorf("DEEPSEEK_API_KEY is required for AI explanations")
	}
	baseURL := os.Getenv("DEEPSEEK_BASE_URL")
	if baseURL == "" {
		baseURL = "https://api.deepseek.com"
	}
	model := os.Getenv("DEEPSEEK_MODEL")
	if model == "" {
		model = "deepseek-v4-pro"
	}
	return newDeepSeek(apiKey, baseURL, model), nil
}

func newDeepSeek(apiKey, baseURL, defaultModel string) *DeepSeek {
	return &DeepSeek{
		apiKey:       apiKey,
		baseURL:      strings.TrimRight(baseURL, "/"),
		defaultModel: defaultModel,
		httpClient: &http.Client{
			Timeout: 90 * time.Second,
		},
	}
}

func (p *DeepSeek) DefaultModel() string {
	return p.defaultModel
}

func (p *DeepSeek) Chat(ctx context.Context, req Request) (string, error) {
	httpReq, err := p.newRequest(ctx, req, false)
	if err != nil {
		return "", err
	}

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return "", p.readError(resp)
	}

	var body deepseekChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	if body.Error != nil {
		return "", fmt.Errorf("deepseek api error: %s", body.Error.Message)
	}
	if len(body.Choices) == 0 {
		return "", nil
	}
	return body.Choices[0].Message.Content, nil
}

func (p *DeepSeek) ChatStream(ctx context.Context, req Request) (Stream, error) {
	httpReq, err := p.newRequest(ctx, req, true)
	if err != nil {
		return nil, err
	}

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return nil, p.readError(resp)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 16*1024), 1024*1024)

	return &stringStream{
		recv: func() (Delta, error) {
			for scanner.Scan() {
				line := strings.TrimSpace(scanner.Text())
				if line == "" || strings.HasPrefix(line, ":") {
					continue
				}
				if !strings.HasPrefix(line, "data:") {
					continue
				}
				payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				if payload == "[DONE]" {
					return Delta{}, io.EOF
				}
				var chunk deepseekStreamResponse
				if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
					return Delta{}, err
				}
				if len(chunk.Choices) == 0 {
					continue
				}
				return Delta{
					Content:          chunk.Choices[0].Delta.Content,
					ReasoningContent: chunk.Choices[0].Delta.ReasoningContent,
				}, nil
			}
			if err := scanner.Err(); err != nil {
				return Delta{}, err
			}
			return Delta{}, io.EOF
		},
		close: resp.Body.Close,
	}, nil
}

func (p *DeepSeek) newRequest(ctx context.Context, req Request, stream bool) (*http.Request, error) {
	if req.Model == "" {
		req.Model = p.defaultModel
	}
	body := deepseekChatRequest{
		Model: req.Model,
		Messages: []deepseekMessage{
			{Role: "system", Content: req.SystemPrompt},
			{Role: "user", Content: req.UserPrompt},
		},
		ReasoningEffort: req.ReasoningEffort,
		Stream:          stream,
	}
	if req.EnableThinking {
		body.Thinking = &deepseekThinking{Type: "enabled"}
	} else {
		body.Thinking = &deepseekThinking{Type: "disabled"}
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if stream {
		httpReq.Header.Set("Accept", "text/event-stream")
	}
	return httpReq, nil
}

func (p *DeepSeek) readError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8*1024))
	if len(body) == 0 {
		return fmt.Errorf("deepseek api returned status %d", resp.StatusCode)
	}
	return fmt.Errorf("deepseek api returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
}
