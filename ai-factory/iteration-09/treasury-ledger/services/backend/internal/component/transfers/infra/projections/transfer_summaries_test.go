package projections

import (
	"testing"
	"unicode/utf8"
)

func TestLast4HandlesMultibyteRunes(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{input: "12345", want: "2345"},
		{input: "1234", want: "1234"},
		{input: "账号甲乙丙丁", want: "甲乙丙丁"},
		{input: "账户甲", want: "账户甲"},
	}
	for _, tc := range cases {
		got := last4(tc.input)
		if got != tc.want {
			t.Fatalf("last4(%q) = %q, want %q", tc.input, got, tc.want)
		}
		if !utf8.ValidString(got) {
			t.Fatalf("last4(%q) produced invalid UTF-8: %q", tc.input, got)
		}
	}
}
