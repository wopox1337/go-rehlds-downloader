package main

import (
	"testing"
	"time"
)

func TestParseRateLimit(t *testing.T) {
	for _, tc := range []struct {
		raw string
		bps int64
		ok  bool
	}{
		{"0", 0, true},
		{" 20K ", 20 * 1024, true},
		{"2m", 2 * 1024 * 1024, true},
		{"500", 500, true},
		{"", 0, false},
		{"-1", 0, false},
		{"10x", 0, false},
		{"9223372036854775807m", 0, false},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			got, err := parseRateLimit(tc.raw)
			if got != tc.bps || (err == nil) != tc.ok {
				t.Fatalf("parseRateLimit(%q) = %d, %v", tc.raw, got, err)
			}
		})
	}
}

func TestStartupFlagsOverrideEnvironment(t *testing.T) {
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("CACHE_TTL", "3m")
	t.Setenv("RATE_LIMIT", "16k")
	if resolveLogLevel("") != "debug" || resolveLogLevel("warn") != "warn" {
		t.Fatal("explicit log level must override the environment")
	}
	if resolveCacheTTL(0) != 3*time.Minute || resolveCacheTTL(time.Second) != time.Second {
		t.Fatal("explicit cache TTL must override the environment")
	}
	if resolveRateLimit("") != 16*1024 || resolveRateLimit("20") != 20 {
		t.Fatal("explicit transfer limit must override the environment")
	}
}
