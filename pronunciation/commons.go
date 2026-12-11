package pronunciation

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"golang.org/x/net/html"
)

func lookupRecordings(ctx context.Context, client *http.Client, endpoint string, candidates []candidate) (map[string]Recording, error) {
	files := make(map[string]candidate)
	for _, item := range candidates {
		if item.file != "" {
			files[item.file] = item
		}
	}
	if len(files) == 0 {
		return nil, nil
	}
	titles := make([]string, 0, len(files))
	for file := range files {
		titles = append(titles, file)
	}
	sort.Strings(titles)

	recordings := make(map[string]Recording, len(files))
	for len(titles) > 0 {
		// Keep each query below the MediaWiki title limit.
		count := len(titles)
		if count > 25 {
			count = 25
		}
		params := url.Values{
			"action": {"query"}, "titles": {strings.Join(titles[:count], "|")}, "redirects": {"1"},
			"prop": {"imageinfo"}, "iiprop": {"url|mime|extmetadata"},
			"iiextmetadatafilter": {"Artist|LicenseShortName|LicenseUrl"},
		}
		titles = titles[count:]
		var reply struct {
			Query struct {
				Normalized []titleMapping `json:"normalized"`
				Redirects  []titleMapping `json:"redirects"`
				Pages      []struct {
					Title string `json:"title"`
					Info  []struct {
						URL         string `json:"url"`
						Description string `json:"descriptionurl"`
						MIME        string `json:"mime"`
						Metadata    map[string]struct {
							Value string `json:"value"`
						} `json:"extmetadata"`
					} `json:"imageinfo"`
				} `json:"pages"`
			} `json:"query"`
		}
		if err := getJSON(ctx, client, endpoint, params, &reply); err != nil {
			return nil, err
		}

		byTitle := make(map[string]Recording)
		for _, page := range reply.Query.Pages {
			if len(page.Info) == 0 {
				continue
			}
			info := page.Info[0]
			license := info.Metadata["LicenseShortName"].Value
			if license == "" || info.Description == "" {
				continue
			}
			byTitle[page.Title] = Recording{
				URL: wikimediaAudioURL(info.URL), MIMEType: info.MIME, SourceURL: info.Description,
				Artist: artistText(info.Metadata["Artist"].Value), License: license,
				LicenseURL: info.Metadata["LicenseUrl"].Value,
			}
		}
		for file, item := range files {
			title := resolvedTitle(file, reply.Query.Normalized, reply.Query.Redirects)
			recording, ok := byTitle[title]
			if !ok {
				continue
			}
			if item.audio != "" {
				recording.URL, recording.MIMEType = item.audio, item.mime
			}
			if recording.URL != "" && strings.HasPrefix(recording.MIMEType, "audio/") {
				recordings[file] = recording
			}
		}
	}
	return recordings, nil
}

type titleMapping struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func resolvedTitle(title string, normalized, redirects []titleMapping) string {
	for _, aliases := range [][]titleMapping{normalized, redirects} {
		for _, alias := range aliases {
			if alias.From == title {
				title = alias.To
				break
			}
		}
	}
	return title
}

func artistText(markup string) string {
	root, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return ""
	}
	return strings.Join(strings.Fields(plainText(root)), " ")
}
