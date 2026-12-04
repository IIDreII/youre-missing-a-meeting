package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const schema = `{"schemas":[{"service_name":"Telegram","enabled":true,"secure_protocols":["tgram"],
 "details":{"templates":["{schema}://{t}"],"tokens":{"t":{"name":"T","type":"string"}}}}]}`

func TestRun_WritesOneServicePerLine(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "schema.json"), filepath.Join(dir, "services.json")
	if err := os.WriteFile(in, []byte(schema), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(in, out); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	lines := strings.Split(strings.TrimSpace(string(got)), "\n")
	if len(lines) != 3 || lines[0] != "[" || lines[2] != "]" || !strings.Contains(lines[1], `"id":"tgram"`) {
		t.Errorf("output = %q", got)
	}
}

func TestRun_Errors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(filepath.Join(dir, "missing.json"), filepath.Join(dir, "o")); err == nil {
		t.Error("missing schema file accepted")
	}
	if err := run(bad, filepath.Join(dir, "o")); err == nil {
		t.Error("bad schema accepted")
	}
	good := filepath.Join(dir, "good.json")
	if err := os.WriteFile(good, []byte(schema), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(good, filepath.Join(dir, "no", "such", "dir", "o")); err == nil {
		t.Error("unwritable output accepted")
	}
}
