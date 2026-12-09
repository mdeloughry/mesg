package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

const (
	golden = "../../protocol/testdata/history-v1.jsonl"
	node   = "../../protocol/testdata/node-v1.pub"
)

func TestVerifiesGoldenHistory(t *testing.T) {
	var out, errs bytes.Buffer
	if code := run([]string{"-node", node, golden}, nil, &out, &errs); code != 0 {
		t.Fatalf("exit %d\n%s%s", code, out.String(), errs.String())
	}
	if !strings.Contains(out.String(), "messages 4 (seq 41 to 44)") {
		t.Errorf("unexpected report:\n%s", out.String())
	}
}

func TestFailsOnTamperedHistoryFromStdin(t *testing.T) {
	raw, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(raw), "hello, world", "hello, w0rld", 1)

	var out bytes.Buffer
	if code := run([]string{"-node", node, "-"}, strings.NewReader(tampered), &out, &out); code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out.String())
	}
	if !strings.Contains(out.String(), "FAIL line 1 (seq 41): sig:") {
		t.Errorf("unexpected report:\n%s", out.String())
	}
}

func TestUsage(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{golden}, nil, &out, &out); code != 2 {
		t.Errorf("exit %d without -node, want 2", code)
	}
}
