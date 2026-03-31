package phone

import (
	"regexp"
	"strings"
)

var nonDigit = regexp.MustCompile(`\D`)

// ToE164 normalizes a phone string toward E.164. US numbers without a country code
// become +1XXXXXXXXXX. Values that already start with "+" are returned trimmed.
func ToE164(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "+") {
		return s
	}
	d := nonDigit.ReplaceAllString(s, "")
	switch len(d) {
	case 11:
		if d[0] == '1' {
			return "+" + d
		}
	case 10:
		return "+1" + d
	}
	if len(d) > 0 {
		return "+" + d
	}
	return s
}
