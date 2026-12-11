package pronunciation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	wiktionaryAPI = "https://en.wiktionary.org/w/api.php"
	commonsAPI    = "https://commons.wikimedia.org/w/api.php"
)

var (
	// ErrNotFound indicates that Wiktionary has no English pronunciation for the word.
	ErrNotFound = errors.New("English pronunciation not found")
	httpClient  = &http.Client{Timeout: 10 * time.Second}
)

// Entry contains the pronunciations for a word and its dictionary source.
type Entry struct {
	Word      string    `json:"word"`
	SourceURL string    `json:"source_url"`
	Variants  []Variant `json:"variants"`
}

// Variant describes one pronunciation. Locale can be empty if the source
// does not identify a supported accent. Audio is optional.
type Variant struct {
	Locale string     `json:"locale,omitempty"`
	Accent string     `json:"accent,omitempty"`
	IPA    string     `json:"ipa,omitempty"`
	Audio  *Recording `json:"audio,omitempty"`
}

// Recording is a directly playable asset with its Commons attribution.
type Recording struct {
	URL        string `json:"url"`
	MIMEType   string `json:"mime_type"`
	SourceURL  string `json:"source_url"`
	Artist     string `json:"artist,omitempty"`
	License    string `json:"license"`
	LicenseURL string `json:"license_url,omitempty"`
}

// LookupEnglish looks up pronunciations in English Wiktionary and verifies the
// recording licenses with Wikimedia Commons.
func LookupEnglish(ctx context.Context, word string) (*Entry, error) {
	return lookupEnglish(ctx, httpClient, wiktionaryAPI, commonsAPI, word)
}

func lookupEnglish(ctx context.Context, client *http.Client, dictionary, commons, word string) (*Entry, error) {
	word = strings.TrimSpace(word)
	if word == "" {
		return nil, errors.New("word is required")
	}
	params := url.Values{
		"action": {"parse"}, "page": {word}, "redirects": {"1"},
		"prop": {"text"}, "disableeditsection": {"1"},
	}
	var reply struct {
		Parse struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		} `json:"parse"`
	}
	if err := getJSON(ctx, client, dictionary, params, &reply); err != nil {
		return nil, err
	}

	candidates, err := parsePronunciations(reply.Parse.Text)
	if err != nil {
		return nil, fmt.Errorf("parse Wiktionary pronunciations: %w", err)
	}
	if len(candidates) == 0 {
		return nil, ErrNotFound
	}
	recordings, err := lookupRecordings(ctx, client, commons, candidates)
	if err != nil {
		return nil, err
	}
	entry := &Entry{
		Word:      reply.Parse.Title,
		SourceURL: "https://en.wiktionary.org/wiki/" + url.PathEscape(strings.ReplaceAll(reply.Parse.Title, " ", "_")) + "#English",
	}
	for _, item := range candidates {
		variant := item.variant
		if recording, ok := recordings[item.file]; ok {
			variant.Audio = &recording
		}
		if variant.IPA != "" || variant.Audio != nil {
			entry.Variants = append(entry.Variants, variant)
		}
	}
	if len(entry.Variants) == 0 {
		return nil, ErrNotFound
	}
	return entry, nil
}

func getJSON(ctx context.Context, client *http.Client, endpoint string, params url.Values, result any) error {
	params.Set("format", "json")
	params.Set("formatversion", "2")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "translator-sdk/1.0 (https://github.com/footgod368/translator-sdk)")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned HTTP %d", req.URL.Host, resp.StatusCode)
	}
	var body struct {
		Error *struct {
			Code string `json:"code"`
			Info string `json:"info"`
		} `json:"error"`
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 12<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return fmt.Errorf("decode %s response: %w", req.URL.Host, err)
	}
	if body.Error != nil {
		if body.Error.Code == "missingtitle" {
			return ErrNotFound
		}
		return fmt.Errorf("%s: %s", req.URL.Host, body.Error.Info)
	}
	return json.Unmarshal(data, result)
}
