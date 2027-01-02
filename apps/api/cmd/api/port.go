package main

import (
	"fmt"
	"strconv"
	"strings"
)

const defaultPort = 5000

// parsePort reads the value of API_PORT. An empty value means defaultPort;
// anything other than an integer from 1 to 65535 is an error.
func parsePort(value string) (int, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return defaultPort, nil
	}
	port, err := strconv.ParseUint(trimmed, 10, 16)
	if err != nil || port == 0 {
		return 0, fmt.Errorf("invalid API_PORT %q: must be an integer from 1 to 65535", value)
	}
	return int(port), nil
}
