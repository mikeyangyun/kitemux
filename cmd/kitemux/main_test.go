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
		{"serve", "--lan"}, {"serve", "--manage", "--lan-ip", "192.168.1.2"},
		{"serve", "--manage", "--lan", "--lan-cert", "cert.pem"},
		{"serve", "--manage", "--lan", "--lan-key", "key.pem"},
	} {
		if err := run(context.Background(), args); err == nil {
			t.Errorf("run(%q) should reject invalid arguments", args)
		}
	}
}

func TestBrowserHost(t *testing.T) {
	const ip = "192.168.1.15"
	if webHost(ip, 80, false) != ip || webHost(ip, 443, true) != ip || webHost(ip, 8787, true) != ip+":8787" {
		t.Fatal("host does not match browser origin")
	}
}
