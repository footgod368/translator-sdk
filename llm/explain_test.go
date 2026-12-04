package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExplainWord(t *testing.T) {
	const markdown = "# insist 单词详解"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req deepseekChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/chat/completions" ||
			r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("unexpected DeepSeek request")
		}
		if req.Model != "test-model" || req.Thinking == nil || req.Thinking.Type != "disabled" ||
			len(req.Messages) != 2 || !strings.Contains(req.Messages[1].Content, markdown) {
			t.Errorf("unexpected request body: %+v", req)
		}
		if req.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: [DONE]\n\n", markdown)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, "{\"choices\":[{\"message\":{\"content\":%q}}]}", markdown)
	}))
	defer server.Close()

	t.Setenv("DEEPSEEK_API_KEY", "test-key")
	t.Setenv("DEEPSEEK_BASE_URL", server.URL)
	t.Setenv("DEEPSEEK_MODEL", "test-model")
	client, err := NewDeepSeekFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	got, err := client.ExplainWord(ctx, "insist")
	if err != nil || got != markdown {
		t.Fatalf("ExplainWord = %q, %v", got, err)
	}

	stream, err := client.ExplainWordStream(ctx, "insist")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	delta, err := stream.Recv()
	if err != nil || delta.Content != markdown {
		t.Fatalf("first delta = %+v, %v", delta, err)
	}
	if _, err := stream.Recv(); err != io.EOF {
		t.Fatalf("end of stream error = %v, want EOF", err)
	}
}
