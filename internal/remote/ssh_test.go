package remote

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestValidateTarget(t *testing.T) {
	for _, bad := range []string{"", "-F", "user@host", "foo:22", "h;exit", "two words", "alias\n", "a/b"} {
		if validateTarget(bad, "") == nil {
			t.Errorf("accepted host %q", bad)
		}
	}
	for _, bad := range []string{"relative", "~/src", "/a\x00b", "/a\nb"} {
		if validateTarget("studio", bad) == nil {
			t.Errorf("accepted path %q", bad)
		}
	}
	if err := validateTarget("studio-1.local", "/a b/今天's work"); err != nil {
		t.Fatal(err)
	}
}

func TestShellCommandPreservesData(t *testing.T) {
	path := "/my work/it's $(printf injected) ; * \"$HOME\""
	command := shellCommand(`printf '%s' "$1"`, path)
	out, err := exec.Command("/bin/sh", "-c", command).CombinedOutput()
	if err != nil || string(out) != path {
		t.Fatalf("output %q, error %v", out, err)
	}
}

func TestSSHOptions(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		args := sshArgs("lab", interactive, "one command")
		for _, option := range []string{"BatchMode=yes", "StrictHostKeyChecking=yes", "ForwardAgent=no", "ClearAllForwardings=yes", "ControlPath=none"} {
			if !slices.Contains(args, option) {
				t.Errorf("missing %s", option)
			}
		}
		if (args[0] == "-t") != interactive || !strings.HasSuffix(strings.Join(args, " "), "-- lab one command") {
			t.Errorf("unexpected ssh args %q", args)
		}
	}
}
