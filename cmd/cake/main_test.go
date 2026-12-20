package main

import (
	"slices"
	"testing"
)

func TestWithPortFromEnv(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		port string
		want []string
	}{
		"server takes PORT":     {[]string{"cake", "server"}, "9000", []string{"cake", "server", "--port", "9000"}},
		"with a host":           {[]string{"cake", "server", "-H", "0.0.0.0"}, " 9000 ", []string{"cake", "server", "-H", "0.0.0.0", "--port", "9000"}},
		"-p wins":               {[]string{"cake", "server", "-p", "8765"}, "9000", []string{"cake", "server", "-p", "8765"}},
		"-p attached wins":      {[]string{"cake", "server", "-p8765"}, "9000", []string{"cake", "server", "-p8765"}},
		"--port wins":           {[]string{"cake", "server", "--port", "8765"}, "9000", []string{"cake", "server", "--port", "8765"}},
		"--port= wins":          {[]string{"cake", "server", "--port=8765"}, "9000", []string{"cake", "server", "--port=8765"}},
		"no PORT keeps default": {[]string{"cake", "server"}, "", []string{"cake", "server"}},
		"other commands":        {[]string{"cake", "migrations", "migrate"}, "9000", []string{"cake", "migrations", "migrate"}},
		"no command":            {[]string{"cake"}, "9000", []string{"cake"}},
	} {
		if got := withPortFromEnv(tc.args, tc.port); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}
