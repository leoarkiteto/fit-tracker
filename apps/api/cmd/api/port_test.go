package main

import (
	"strings"
	"testing"
)

func TestParsePortValid(t *testing.T) {
	tests := map[string]struct {
		value string
		want  int
	}{
		"empty uses the default": {"", 5000},
		"blank uses the default": {"  ", 5000},
		"custom port":            {"5050", 5050},
		"surrounding spaces":     {" 5050 ", 5050},
		"lowest port":            {"1", 1},
		"highest port":           {"65535", 65535},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := parsePort(tt.value)
			if err != nil {
				t.Fatalf("parsePort(%q) error = %v", tt.value, err)
			}
			if got != tt.want {
				t.Fatalf("parsePort(%q) = %d, want %d", tt.value, got, tt.want)
			}
		})
	}
}

func TestParsePortInvalid(t *testing.T) {
	for _, value := range []string{"abc", "50a", "50.5", "0", "-1", "65536"} {
		t.Run(value, func(t *testing.T) {
			_, err := parsePort(value)
			if err == nil {
				t.Fatalf("parsePort(%q) succeeded, want an error", value)
			}
			for _, want := range []string{"API_PORT", value} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
		})
	}
}
