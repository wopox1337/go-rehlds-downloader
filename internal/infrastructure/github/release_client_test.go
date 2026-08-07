package github

import (
	"net/http"
	"strings"
	"testing"
)

func TestRateLimitError(t *testing.T) {
	t.Run("hit rate limit", func(t *testing.T) {
		resp := &http.Response{Header: http.Header{}}
		resp.Header.Set("X-RateLimit-Remaining", "0")
		resp.Header.Set("X-RateLimit-Reset", "1000000000")

		err := rateLimitError(resp)
		if err == nil {
			t.Fatal("rateLimitError = nil, want error")
		}
		if !strings.Contains(err.Error(), "rate limit exceeded") {
			t.Errorf("error missing hint: %q", err)
		}
		if !strings.Contains(err.Error(), "GITHUB_TOKEN") {
			t.Errorf("error missing GITHUB_TOKEN hint: %q", err)
		}
	})

	t.Run("quota left", func(t *testing.T) {
		resp := &http.Response{Header: http.Header{}}
		resp.Header.Set("X-RateLimit-Remaining", "42")
		if err := rateLimitError(resp); err != nil {
			t.Errorf("rateLimitError = %v, want nil", err)
		}
	})

	t.Run("no rate limit headers", func(t *testing.T) {
		if err := rateLimitError(&http.Response{Header: http.Header{}}); err != nil {
			t.Errorf("rateLimitError = %v, want nil", err)
		}
	})
}
