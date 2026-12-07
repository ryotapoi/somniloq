package core

import (
	"testing"
	"time"
)

func TestParseTimeRef(t *testing.T) {
	now := time.Date(2026, 3, 29, 12, 0, 0, 0, time.UTC)
	jst := time.FixedZone("JST", 9*60*60)

	tests := []struct {
		name     string
		input    string
		loc      *time.Location
		wantTime time.Time
		wantDate bool
		wantErr  bool
	}{
		{"relative 24h", "24h", time.UTC, time.Date(2026, 3, 28, 12, 0, 0, 0, time.UTC), false, false},
		{"relative 7d", "7d", time.UTC, time.Date(2026, 3, 22, 12, 0, 0, 0, time.UTC), false, false},
		{"absolute date", "2026-03-28", time.UTC, time.Date(2026, 3, 28, 0, 0, 0, 0, time.UTC), true, false},
		{"absolute datetime", "2026-03-28T15:00", time.UTC, time.Date(2026, 3, 28, 15, 0, 0, 0, time.UTC), false, false},
		{"RFC3339 UTC datetime", "2026-03-28T15:00:37Z", jst, time.Date(2026, 3, 28, 15, 0, 37, 0, time.UTC), false, false},
		{"RFC3339 offset datetime", "2026-03-29T00:00:37+09:00", time.UTC, time.Date(2026, 3, 28, 15, 0, 37, 0, time.UTC), false, false},
		{"RFC3339 negative offset datetime", "2026-03-28T10:00:37-05:00", jst, time.Date(2026, 3, 28, 15, 0, 37, 0, time.UTC), false, false},
		{"RFC3339 maximum positive offset", "2026-03-29T00:00:37+23:59", time.UTC, time.Date(2026, 3, 28, 0, 1, 37, 0, time.UTC), false, false},
		{"RFC3339 maximum negative offset", "2026-03-28T00:00:37-23:59", time.UTC, time.Date(2026, 3, 28, 23, 59, 37, 0, time.UTC), false, false},
		{"RFC3339 fractional offset datetime", "2026-03-29T00:00:37.123+09:00", time.UTC, time.Date(2026, 3, 28, 15, 0, 37, 123000000, time.UTC), false, false},
		{"RFC3339 single-digit hour", "2026-10-01T1:23:45Z", time.UTC, time.Time{}, false, true},
		{"RFC3339 fractional comma", "2026-10-01T01:23:45,1Z", time.UTC, time.Time{}, false, true},
		{"RFC3339 invalid positive offset minute", "2026-03-28T15:00:37+09:60", time.UTC, time.Time{}, false, true},
		{"RFC3339 invalid positive offset hour", "2026-03-28T15:00:37+24:00", time.UTC, time.Time{}, false, true},
		{"RFC3339 invalid negative offset minute", "2026-03-28T15:00:37-09:60", time.UTC, time.Time{}, false, true},
		{"RFC3339 invalid negative offset hour", "2026-03-28T15:00:37-24:00", time.UTC, time.Time{}, false, true},
		{"RFC3339 fractional invalid offset", "2026-03-28T15:00:37.123+09:60", time.UTC, time.Time{}, false, true},
		{"absolute date JST", "2026-03-28", jst, time.Date(2026, 3, 28, 0, 0, 0, 0, jst), true, false},
		{"absolute datetime JST", "2026-03-28T15:00", jst, time.Date(2026, 3, 28, 15, 0, 0, 0, jst), false, false},
		{"empty", "", time.UTC, time.Time{}, false, true},
		{"invalid", "abc", time.UTC, time.Time{}, false, true},
		{"invalid date", "2026-13-01", time.UTC, time.Time{}, false, true},
		{"seconds datetime requires RFC3339 offset", "2026-03-28T15:00:00", time.UTC, time.Time{}, false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, dateOnly, err := ParseTimeRef(tt.input, now, tt.loc)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseTimeRef(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if !got.Equal(tt.wantTime) {
				t.Errorf("ParseTimeRef(%q) time = %v, want %v", tt.input, got, tt.wantTime)
			}
			if dateOnly != tt.wantDate {
				t.Errorf("ParseTimeRef(%q) dateOnly = %v, want %v", tt.input, dateOnly, tt.wantDate)
			}
		})
	}
}

func TestParseDuration(t *testing.T) {
	tests := []struct {
		input   string
		want    time.Duration
		wantErr bool
	}{
		{"24h", 24 * time.Hour, false},
		{"7d", 7 * 24 * time.Hour, false},
		{"30m", 30 * time.Minute, false},
		{"0h", 0, false},
		{"", 0, true},
		{"abc", 0, true},
		{"d", 0, true},
		{"-1h", 0, true},
		{"106751d", 106751 * 24 * time.Hour, false},
		{"106752d", 0, true},
		{"2562047h", 2562047 * time.Hour, false},
		{"2562048h", 0, true},
		{"153722867m", 153722867 * time.Minute, false},
		{"153722868m", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := ParseDuration(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseDuration(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseDuration(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
