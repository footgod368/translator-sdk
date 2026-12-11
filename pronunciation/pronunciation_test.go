package pronunciation

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestLookupEnglishPronunciation(t *testing.T) {
	const markup = `<h2 id="English">English</h2><h3 id="Pronunciation">Pronunciation</h3>
<ul><li><span class="IPA">/vaɪb/</span><ul>
<li><span class="usage-label-accent">Southern England</span><audio data-mwprovider="wikimediacommons" data-mwtitle="UK_vibe.wav">
<source src="//upload.wikimedia.org/wikipedia/commons/uk_vibe.ogg" type="audio/ogg">
<source src="//upload.wikimedia.org/wikipedia/commons/uk_vibe.mp3" type="audio/mpeg"></audio></li>
<li><span class="usage-label-accent">US</span><audio data-mwprovider="wikimediacommons" data-mwtitle="US_vibe.wav">
<source src="//upload.wikimedia.org/wikipedia/commons/us_vibe.mp3" type="audio/mpeg"></audio></li></ul></li>
<li><span class="IPA">-aɪb</span></li></ul>
<h2 id="Spanish">Spanish</h2><h3 id="Pronunciation_2">Pronunciation</h3><ul><li><span class="IPA">/bibe/</span></li></ul>`
	const files = `{"query":{"pages":[
{"title":"File:UK vibe.wav","imageinfo":[{"descriptionurl":"https://commons.wikimedia.org/wiki/File:UK_vibe.wav","extmetadata":{"Artist":{"value":"<a>UK speaker</a>"},"LicenseShortName":{"value":"CC BY-SA 4.0"}}}]},
{"title":"File:US vibe.wav","imageinfo":[{"descriptionurl":"https://commons.wikimedia.org/wiki/File:US_vibe.wav","extmetadata":{"Artist":{"value":"US speaker"},"LicenseShortName":{"value":"CC BY 4.0"}}}]}
]}}`
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		query := req.URL.Query()
		var body string
		switch query.Get("action") {
		case "parse":
			if query.Get("page") != "vibe" {
				t.Fatalf("page = %q", query.Get("page"))
			}
			body = fmt.Sprintf(`{"parse":{"title":"vibe","text":%q}}`, markup)
		case "query":
			if query.Get("titles") != "File:UK vibe.wav|File:US vibe.wav" {
				t.Fatalf("titles = %q", query.Get("titles"))
			}
			body = files
		default:
			t.Fatalf("unexpected request %s", req.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	entry, err := lookupEnglish(context.Background(), client, "https://dictionary.test/api", "https://media.test/api", "vibe")
	if err != nil {
		t.Fatal(err)
	}
	if len(entry.Variants) != 3 {
		t.Fatalf("unexpected variants: %+v", entry.Variants)
	}
	for i, accent := range []string{"en-GB", "en-US"} {
		got := entry.Variants[i+1]
		if got.Locale != accent || got.IPA != "/vaɪb/" || got.Audio == nil ||
			!strings.HasSuffix(got.Audio.URL, ".mp3") || got.Audio.MIMEType != "audio/mpeg" ||
			got.Audio.Artist == "" || got.Audio.License == "" || got.Audio.SourceURL == "" {
			t.Errorf("variant for %s: %+v", accent, got)
		}
	}
}

func TestIPAInheritsAccent(t *testing.T) {
	const markup = `<h2 id="English">English</h2><h3 id="Pronunciation">Pronunciation</h3>
<ul><li><span class="usage-label-accent">(Received Pronunciation)</span><ul>
<li><span class="usage-label-accent">yod-coalescence</span> <span class="IPA">/ˈʃɛd͡ʒuːl/</span></li>
</ul></li></ul>`
	variants, err := parsePronunciations(markup)
	if err != nil || len(variants) != 1 || variants[0].variant.Locale != "en-GB" {
		t.Fatalf("unexpected variants: %+v, %v", variants, err)
	}
}

func TestRegionalRecordingInheritsUSLocale(t *testing.T) {
	const markup = `<h2 id="English">English</h2><h3 id="Pronunciation">Pronunciation</h3>
<ul><li><span class="usage-label-accent">General American, dialects of Canada</span>
<span class="IPA">/ˌɑb.fəˈskeɪ.ʃən/</span><ul>
<li><span class="usage-label-accent">Milwaukee, Wisconsin</span>
<audio data-mwprovider="wikimediacommons" data-mwtitle="obfuscation.wav"></audio></li></ul></li></ul>`
	variants, err := parsePronunciations(markup)
	if err != nil || len(variants) != 2 {
		t.Fatalf("unexpected variants: %+v, %v", variants, err)
	}
	recording := variants[1]
	if recording.file == "" || recording.variant.Locale != "en-US" || recording.variant.IPA != "/ˌɑb.fəˈskeɪ.ʃən/" {
		t.Fatalf("unexpected regional recording: %+v", recording)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
