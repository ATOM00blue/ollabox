package api

import (
	"testing"
	"time"
)

func TestHumanBytes(t *testing.T) {
	cases := map[int64]string{
		0:          "0 B",
		512:        "512 B",
		1024:       "1.0 KiB",
		1536:       "1.5 KiB",
		1048576:    "1.0 MiB",
		2019393189: "1.9 GiB",
		5137025024: "4.8 GiB",
	}
	for in, want := range cases {
		if got := HumanBytes(in); got != want {
			t.Errorf("HumanBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestHumanDuration(t *testing.T) {
	cases := map[time.Duration]string{
		0:                "expired",
		-time.Second:     "expired",
		30 * time.Second: "30s",
		5 * time.Minute:  "5m",
		2 * time.Hour:    "2h",
		48 * time.Hour:   "2d",
	}
	for in, want := range cases {
		if got := HumanDuration(in); got != want {
			t.Errorf("HumanDuration(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestRelativeTime(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		t    time.Time
		want string
	}{
		{now.Add(-30 * time.Second), "just now"},
		{now.Add(-1 * time.Minute), "1 minute ago"},
		{now.Add(-5 * time.Minute), "5 minutes ago"},
		{now.Add(-1 * time.Hour), "1 hour ago"},
		{now.Add(-3 * time.Hour), "3 hours ago"},
		{now.Add(-2 * 24 * time.Hour), "2 days ago"},
		{time.Time{}, "unknown"},
	}
	for _, c := range cases {
		if got := relativeTimeFrom(c.t, now); got != c.want {
			t.Errorf("relativeTimeFrom(%v) = %q, want %q", c.t, got, c.want)
		}
	}
}

func TestRunningModelMemory(t *testing.T) {
	r := RunningModel{Size: 1000, SizeVRAM: 600}
	if r.SizeRAM() != 400 {
		t.Errorf("SizeRAM = %d, want 400", r.SizeRAM())
	}
	if r.VRAMPercent() != 60 {
		t.Errorf("VRAMPercent = %f, want 60", r.VRAMPercent())
	}

	// Fully GPU resident.
	full := RunningModel{Size: 1000, SizeVRAM: 1000}
	if full.SizeRAM() != 0 {
		t.Errorf("full SizeRAM = %d, want 0", full.SizeRAM())
	}
	if full.VRAMPercent() != 100 {
		t.Errorf("full VRAMPercent = %f, want 100", full.VRAMPercent())
	}

	// CPU only.
	cpu := RunningModel{Size: 1000, SizeVRAM: 0}
	if cpu.VRAMPercent() != 0 {
		t.Errorf("cpu VRAMPercent = %f, want 0", cpu.VRAMPercent())
	}

	// Unknown size.
	zero := RunningModel{}
	if zero.VRAMPercent() != 0 {
		t.Errorf("zero VRAMPercent = %f, want 0", zero.VRAMPercent())
	}
	if zero.SizeRAM() != 0 {
		t.Errorf("zero SizeRAM = %d, want 0", zero.SizeRAM())
	}
}

func TestPullPercent(t *testing.T) {
	cases := []struct {
		p    PullProgress
		want float64
	}{
		{PullProgress{Total: 0, Completed: 0}, 0},
		{PullProgress{Total: 100, Completed: 50}, 0.5},
		{PullProgress{Total: 100, Completed: 100}, 1.0},
		{PullProgress{Total: 100, Completed: 200}, 1.0},
	}
	for _, c := range cases {
		if got := c.p.Percent(); got != c.want {
			t.Errorf("Percent(%+v) = %f, want %f", c.p, got, c.want)
		}
	}
}

func TestTokensPerSecond(t *testing.T) {
	if got := (ChatResponse{}).TokensPerSecond(); got != 0 {
		t.Errorf("empty TokensPerSecond = %f, want 0", got)
	}
	r := ChatResponse{EvalCount: 100, EvalDuration: 2_000_000_000}
	if got := r.TokensPerSecond(); got != 50 {
		t.Errorf("TokensPerSecond = %f, want 50", got)
	}
}
