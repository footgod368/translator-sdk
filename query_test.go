package youdao

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// These tests replace the package client and must run serially.
func fixture(t *testing.T, path, file string, check func(*http.Request)) {
	t.Helper()
	old := client
	t.Cleanup(func() { client = old })
	c := *old
	c.Transport = fixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "dict.youdao.com" || r.URL.Path != path {
			t.Fatalf("unexpected request: %s", r.URL)
		}
		check(r)
		body, err := os.Open(file)
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Body: body, Request: r}, nil
	})
	client = &c
}

func TestQuery(t *testing.T) {
	for _, text := range []string{"insist", "ready to go", "简单的"} {
		t.Run(text, func(t *testing.T) {
			fixture(t, "/jsonapi", "output/insist.json", func(r *http.Request) {
				if r.URL.Query().Get("q") != text {
					t.Fatal("query changed")
				}
			})
			got, err := Query(context.Background(), text)
			if err != nil || got == nil || got.Usphone == "" {
				t.Fatalf("invalid result: %v", err)
			}
		})
	}
}

func TestCanceledQuery(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Query(ctx, "test"); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestClientPolicy(t *testing.T) {
	if client.Timeout != 15*time.Second || client.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("unexpected HTTP policy")
	}
}

func TestLiveYoudao(t *testing.T) {
	if os.Getenv("YOUDAO_LIVE_TEST") != "1" {
		t.Skip("set YOUDAO_LIVE_TEST=1 for live requests")
	}
	got, err := Query(context.Background(), "hell")
	if err != nil || got == nil || len(got.Translations) == 0 {
		t.Fatalf("query: %v", err)
	}
	suggestions, err := Suggest("sim", 10)
	if err != nil || len(suggestions) == 0 {
		t.Fatalf("suggest: %v", err)
	}
	t.Logf("translations=%d suggestions=%d", len(got.Translations), len(suggestions))
}
