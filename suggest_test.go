package youdao

import (
	"net/http"
	"testing"
)

func TestSuggest(t *testing.T) {
	fixture(t, "/suggest", "output/suggest/a.json", func(r *http.Request) {
		q := r.URL.Query()
		if q.Get("q") != "a" || q.Get("num") != "10" || q.Get("le") != "eng" || q.Get("doctype") != "json" {
			t.Fatalf("unexpected arguments: %v", q)
		}
	})
	got, err := Suggest("a", 10)
	if err != nil || len(got) != 10 || got[0] != "a" {
		t.Fatalf("got %v, err %v", got, err)
	}
}
