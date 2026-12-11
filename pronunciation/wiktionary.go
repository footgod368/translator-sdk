package pronunciation

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

type candidate struct {
	variant      Variant
	file         string
	audio        string
	mime         string
	ambiguousIPA bool
}

type pronunciationLabel struct {
	accent string
	locale string
	ipa    []string
}

func parsePronunciations(markup string) ([]candidate, error) {
	root, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return nil, err
	}
	var result, section []candidate
	labels := make(map[*html.Node]pronunciationLabel)
	inEnglish, pronunciationLevel := false, ""
	walk(root, func(node *html.Node) bool {
		if node.Type != html.ElementNode {
			return true
		}
		switch node.Data {
		case "h2", "h3", "h4", "h5", "h6":
			if pronunciationLevel != "" && node.Data <= pronunciationLevel {
				result = append(result, associateAudio(section)...)
				section, pronunciationLevel = nil, ""
			}
			if node.Data == "h2" {
				inEnglish = attr(node, "id") == "English"
			}
			if inEnglish && strings.HasPrefix(attr(node, "id"), "Pronunciation") {
				pronunciationLevel = node.Data
			}
		case "li":
			if pronunciationLevel != "" {
				var inherited pronunciationLabel
				for parent := node.Parent; parent != nil; parent = parent.Parent {
					if label, ok := labels[parent]; ok {
						inherited = label
						break
					}
				}
				items, label := parseItem(node, inherited)
				labels[node] = label
				section = append(section, items...)
			}
		}
		return true
	})
	return append(result, associateAudio(section)...), nil
}

func parseItem(item *html.Node, inherited pronunciationLabel) ([]candidate, pronunciationLabel) {
	var ipa, labels []string
	var audio []candidate
	walk(item, func(node *html.Node) bool {
		if node != item && node.Type == html.ElementNode && node.Data == "li" {
			return false
		}
		if hasClass(node, "IPA") {
			value := plainText(node)
			if (strings.HasPrefix(value, "/") && strings.HasSuffix(value, "/")) ||
				(strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]")) {
				ipa = append(ipa, value)
			}
			return false
		}
		if hasClass(node, "usage-label-accent") {
			labels = append(labels, strings.Trim(plainText(node), "() "))
			return false
		}
		if node.Type == html.ElementNode && node.Data == "audio" {
			if attr(node, "data-mwprovider") == "wikimediacommons" && attr(node, "data-mwtitle") != "" {
				src, mime := audioSource(node)
				audio = append(audio, candidate{
					file:  "File:" + strings.ReplaceAll(attr(node, "data-mwtitle"), "_", " "),
					audio: src, mime: mime,
				})
			}
			return false
		}
		return true
	})
	label := strings.Join(labels, ", ")
	locale := englishLocale(label)
	if label == "" {
		label, locale = inherited.accent, inherited.locale
	} else if locale == "" && inherited.locale != "" {
		label, locale = inherited.accent+", "+label, inherited.locale
	}
	effectiveIPA := ipa
	if len(effectiveIPA) == 0 {
		effectiveIPA = inherited.ipa
	}
	if len(audio) != 0 {
		for i := range audio {
			audio[i].variant = Variant{Accent: label, Locale: locale}
			audio[i].ambiguousIPA = len(effectiveIPA) > 1
			if len(effectiveIPA) == 1 {
				audio[i].variant.IPA = effectiveIPA[0]
			}
		}
	}
	for _, value := range ipa {
		if value != "" && (len(audio) == 0 || len(ipa) > 1) {
			audio = append(audio, candidate{variant: Variant{IPA: value, Accent: label, Locale: locale}})
		}
	}
	return audio, pronunciationLabel{accent: label, locale: locale, ipa: effectiveIPA}
}

func associateAudio(section []candidate) []candidate {
	for i, entry := range section {
		if entry.file == "" || entry.variant.IPA != "" || entry.ambiguousIPA {
			continue
		}
		var exact, general string
		exactDiffers, generalDiffers := false, false
		for _, transcription := range section {
			if transcription.file != "" || transcription.variant.IPA == "" {
				continue
			}
			switch {
			case entry.variant.Locale != "" && entry.variant.Locale == transcription.variant.Locale,
				entry.variant.Accent != "" && entry.variant.Accent == transcription.variant.Accent:
				exactDiffers = exactDiffers || (exact != "" && exact != transcription.variant.IPA)
				exact = transcription.variant.IPA
			case transcription.variant.Accent == "":
				generalDiffers = generalDiffers || (general != "" && general != transcription.variant.IPA)
				general = transcription.variant.IPA
			}
		}
		if exact != "" && !exactDiffers {
			section[i].variant.IPA = exact
		} else if exact == "" && !generalDiffers {
			section[i].variant.IPA = general
		}
	}
	return section
}

func englishLocale(label string) string {
	var locale string
	for _, part := range strings.Split(strings.ToLower(label), ",") {
		var recognized string
		switch strings.TrimSpace(part) {
		case "uk", "british", "british english", "england", "southern england", "received pronunciation", "rp",
			"standard southern british", "ssb":
			recognized = "en-GB"
		case "us", "usa", "u.s.", "united states", "american", "american english", "general american", "ga":
			recognized = "en-US"
		default:
			continue
		}
		if locale != "" && locale != recognized {
			return ""
		}
		locale = recognized
	}
	return locale
}

func audioSource(audio *html.Node) (string, string) {
	var src, mime string
	walk(audio, func(node *html.Node) bool {
		if node.Type == html.ElementNode && node.Data == "source" {
			kind := strings.TrimSpace(strings.SplitN(attr(node, "type"), ";", 2)[0])
			if strings.HasPrefix(kind, "audio/") && (src == "" || kind == "audio/mpeg") {
				if address := wikimediaAudioURL(attr(node, "src")); address != "" {
					src, mime = address, kind
				}
			}
		}
		return true
	})
	return src, mime
}

func wikimediaAudioURL(address string) string {
	if strings.HasPrefix(address, "//") {
		address = "https:" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host != "upload.wikimedia.org" ||
		u.User != nil || !strings.HasPrefix(u.Path, "/wikipedia/commons/") {
		return ""
	}
	return u.String()
}

func walk(node *html.Node, visit func(*html.Node) bool) {
	if visit(node) {
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child, visit)
		}
	}
}

func attr(node *html.Node, key string) string {
	for _, a := range node.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasClass(node *html.Node, class string) bool {
	for _, token := range strings.Fields(attr(node, "class")) {
		if token == class {
			return true
		}
	}
	return false
}

func plainText(node *html.Node) string {
	var out strings.Builder
	walk(node, func(child *html.Node) bool {
		if child.Type == html.TextNode {
			out.WriteString(child.Data)
		}
		return true
	})
	return strings.TrimSpace(out.String())
}
