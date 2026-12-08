package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestStyleCoverageHelpAndInvalidInvocation(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"--help"}, "", &out); err != nil || !strings.Contains(out.String(), "catalog-style-coverage") {
		t.Fatalf("help: %s %v", out.String(), err)
	}
	for _, args := range [][]string{nil, {"unknown"}} {
		out.Reset()
		if err := run(args, "", &out); err == nil || out.Len() != 0 {
			t.Fatalf("invalid invocation: %s %v", out.String(), err)
		}
	}
}
