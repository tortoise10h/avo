package cmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestExecuteHelp(t *testing.T) {
	for _, arg := range []string{"-h", "--help", "help"} {
		var out, errOut bytes.Buffer
		code := Execute([]string{arg}, &out, &errOut)
		if code != 0 {
			t.Fatalf("Execute(%q) exit code = %d, want 0", arg, code)
		}
		if !strings.Contains(out.String(), "Usage:") {
			t.Fatalf("Execute(%q) stdout = %q, want usage text", arg, out.String())
		}
		if errOut.Len() != 0 {
			t.Fatalf("Execute(%q) stderr = %q, want empty", arg, errOut.String())
		}
	}
}

func TestExecuteVersion(t *testing.T) {
	for _, arg := range []string{"-v", "--version", "version"} {
		var out, errOut bytes.Buffer
		code := Execute([]string{arg}, &out, &errOut)
		if code != 0 {
			t.Fatalf("Execute(%q) exit code = %d, want 0", arg, code)
		}
		want := "avo " + Version + "\n"
		if out.String() != want {
			t.Fatalf("Execute(%q) stdout = %q, want %q", arg, out.String(), want)
		}
		if errOut.Len() != 0 {
			t.Fatalf("Execute(%q) stderr = %q, want empty", arg, errOut.String())
		}
	}
}

func TestExecuteUnknownCommandAndFlag(t *testing.T) {
	for _, arg := range []string{"--does-not-exist", "unknown"} {
		var out, errOut bytes.Buffer
		code := Execute([]string{arg}, &out, &errOut)
		if code == 0 {
			t.Fatalf("Execute(%q) exit code = 0, want non-zero", arg)
		}
		if errOut.Len() == 0 {
			t.Fatalf("Execute(%q) stderr is empty, want error message", arg)
		}
	}
}

func TestExecuteNoArgs(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Execute([]string{}, &out, &errOut)
	if code != 0 {
		t.Fatalf("Execute() exit code = %d, want 0", code)
	}
	if out.Len() == 0 {
		t.Fatalf("Execute() stdout is empty, want status message")
	}
}
