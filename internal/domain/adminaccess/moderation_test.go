package adminaccess

import (
	"strings"
	"testing"
)

func TestModerationReasonAcceptance(t *testing.T) {
	cases := []struct {
		name   string
		reason string
		valid  bool
	}{
		{"empty", "", false},
		{"whitespace", "   ", false},
		{"valid", "Reported policy violation", true},
		{"trimmed", "  Spam listing  ", true},
		{"maximum", strings.Repeat("a", 2000), true},
		{"excessive", strings.Repeat("a", 2001), false},
		{"unicode", strings.Repeat("é", 2000), true},
		{"unicode_excessive", strings.Repeat("é", 2001), false},
		{"newline_only", "\n\t", false},
		{"single_character", "x", true},
		{"leading_space", " reason", true},
		{"trailing_space", "reason ", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if validModerationReason(tc.reason) != tc.valid {
				t.Fatal("unexpected moderation reason result")
			}
		})
	}
}
