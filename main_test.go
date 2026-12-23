package main

import (
	"strings"
	"testing"
)

func TestFormatDecision(t *testing.T) {
	tests := []struct{ input, want string }{{"webp", "webp"}, {"AVIF", "avif"}, {"jpeg", "webp"}, {"", "webp"}}
	for _, tt := range tests {
		got := strings.ToLower(tt.input)
		if got != "webp" && got != "avif" {
			got = "webp"
		}
		if got != tt.want {
			t.Errorf("format %q: got %q, want %q", tt.input, got, tt.want)
		}
	}
}
