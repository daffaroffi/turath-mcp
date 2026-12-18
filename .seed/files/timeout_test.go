package main

import (
	"testing"
	"time"
)

func TestHTTPTimeoutEnvSeconds(t *testing.T) {
	t.Setenv("TURATH_HTTP_TIMEOUT", "20")
	if got := envDur("TURATH_HTTP_TIMEOUT", 15*time.Second); got != 20*time.Second {
		t.Fatalf("envDur = %v, want 20s", got)
	}
}

func TestHTTPTimeoutEnvDuration(t *testing.T) {
	t.Setenv("TURATH_HTTP_TIMEOUT", "1500ms")
	if got := envDur("TURATH_HTTP_TIMEOUT", 15*time.Second); got != 1500*time.Millisecond {
		t.Fatalf("envDur = %v, want 1.5s", got)
	}
}

func TestHTTPTimeoutEnvFallback(t *testing.T) {
	t.Setenv("TURATH_HTTP_TIMEOUT", "")
	if got := envDur("TURATH_HTTP_TIMEOUT", 15*time.Second); got != 15*time.Second {
		t.Fatalf("envDur = %v, want 15s", got)
	}
}

func TestHTTPClientUsesTimeoutVar(t *testing.T) {
	if httpClient.Timeout != HTTPTimeout {
		t.Fatalf("httpClient.Timeout = %v, want HTTPTimeout %v", httpClient.Timeout, HTTPTimeout)
	}
}
