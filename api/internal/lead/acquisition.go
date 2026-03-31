package lead

import (
	"strings"
)

// ExtractAcquisitionSource returns a tag from a leading bracket form, e.g.
// "[NFC-Retail] Hello" → "NFC-Retail". Used for NFC/QR campaign copy in the first customer text.
func ExtractAcquisitionSource(text string) string {
	text = strings.TrimSpace(text)
	if len(text) < 3 || text[0] != '[' {
		return ""
	}
	end := strings.Index(text[1:], "]")
	if end < 0 {
		return ""
	}
	tag := strings.TrimSpace(text[1 : end+1])
	if tag == "" || len(tag) > 120 {
		return ""
	}
	return tag
}
