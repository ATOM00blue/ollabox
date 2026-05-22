package ui

import "testing"

func TestTruncate(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"hello", 10, "hello"},
		{"hello", 5, "hello"},
		{"hello world", 5, "hell…"},
		{"hello", 0, ""},
		{"hello", 1, "…"},
		{"", 5, ""},
	}
	for _, c := range cases {
		if got := truncate(c.in, c.max); got != c.want {
			t.Errorf("truncate(%q,%d) = %q, want %q", c.in, c.max, got, c.want)
		}
	}
}

func TestPadRight(t *testing.T) {
	if got := padRight("ab", 5); got != "ab   " {
		t.Errorf("padRight = %q, want 'ab   '", got)
	}
	if got := padRight("abcdef", 3); got != "ab…" {
		t.Errorf("padRight overflow = %q, want 'ab…'", got)
	}
	if got := padRight("abc", 3); got != "abc" {
		t.Errorf("padRight exact = %q", got)
	}
}

func TestProgressBar(t *testing.T) {
	if got := progressBar(0, 10); got != "░░░░░░░░░░" {
		t.Errorf("empty bar = %q", got)
	}
	if got := progressBar(1, 10); got != "██████████" {
		t.Errorf("full bar = %q", got)
	}
	if got := progressBar(0.5, 10); got != "█████░░░░░" {
		t.Errorf("half bar = %q", got)
	}
	// Clamping.
	if got := progressBar(2, 4); got != "████" {
		t.Errorf("over bar = %q", got)
	}
	if got := progressBar(-1, 4); got != "░░░░" {
		t.Errorf("under bar = %q", got)
	}
	if got := progressBar(0.5, 0); got != "" {
		t.Errorf("zero width = %q", got)
	}
}
