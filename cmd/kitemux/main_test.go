package main

import (
	"context"
	"testing"
)

func TestInvalidArguments(t *testing.T) {
	for _, args := range [][]string{
		nil, {"start"}, {"serve", "extra"}, {"serve", "--port", "0"}, {"serve", "--port", "65536"},
		{"session"}, {"session", "unknown"}, {"session", "probe"}, {"session", "probe", "host", "extra"},
		{"session", "probe", "--dir", "relative", "lab"}, {"session", "probe", "--", "-F"},
		{"serve", "--session", "../other"},
	} {
		if err := run(context.Background(), args); err == nil {
			t.Errorf("run(%q) should reject invalid arguments", args)
		}
	}
}
