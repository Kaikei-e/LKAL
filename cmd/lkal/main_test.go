package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	lkal "github.com/Kaikei-e/LKAL"
)

const specExampleDoc = `@lkal "0.1"

### フロントエンドのWebサーバー
service "web" {
  replicas = 3
  traffic-share = 0.25
  labels { "app.kubernetes.io/name" = "web", tier = "frontend" }

  container "app" {
    image = "ghcr.io/acme/web:1.4.2"
    args = ["--port", "8080"]
    memory = 512Mi
    cpu = 250m
    timeout = 30s
    port "http" { number = 8080, protocol = .tcp }
    port "metrics" { number = 9090, protocol = .tcp }
    env { LOG_LEVEL = "info" }
    secret = &secret/db-creds
  }

  ### 起動スクリプト。各行を \\ で始める
  startup =
    \\#!/bin/sh
    \\exec /app/web --port 8080
}
`

func execRun(t *testing.T, args []string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func writeTemp(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatalf("writeTemp: %v", err)
	}
	return p
}

func writeTempMode(t *testing.T, dir, name, content string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatalf("writeTempMode: %v", err)
	}
	return p
}

func hasUsageLine(stderr string) bool {
	for _, line := range strings.Split(stderr, "\n") {
		if strings.HasPrefix(line, "usage: lkal") {
			return true
		}
	}
	return false
}

func TestVersion(t *testing.T) {
	var got string
	for _, args := range [][]string{{"version"}, {"--version"}, {"-version"}} {
		code, stdout, stderr := execRun(t, args)
		if code != 0 || stderr != "" || stdout == "" {
			t.Fatalf("run(%v) code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
		if got == "" {
			got = stdout
		} else if stdout != got {
			t.Errorf("run(%v) stdout=%q, want %q", args, stdout, got)
		}
	}
	if got != "devel\n" {
		t.Errorf("version stdout=%q, want devel (test binary has no ldflags or module version)", got)
	}
}

func TestUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"no arguments", []string{}},
		{"unknown command", []string{"nope"}},
		{"unknown flag", []string{"check", "--nope", "f"}},
		{"fmt no file", []string{"fmt"}},
		{"fmt -l no file", []string{"fmt", "-l"}},
		{"fmt unknown flag", []string{"fmt", "--nope", "f"}},
		{"check no file", []string{"check"}},
		{"check unknown flag", []string{"check", "--nope", "f"}},
		{"json no file", []string{"json"}},
		{"json two files", []string{"json", "f1", "f2"}},
		{"json -plain two files", []string{"json", "-plain", "a", "b"}},
		{"json unknown flag", []string{"json", "--nope", "f"}},
		{"from-json no file", []string{"from-json"}},
		{"from-json two files", []string{"from-json", "f1", "f2"}},
		{"from-json unknown flag", []string{"from-json", "--nope", "f"}},
		{"get no args", []string{"get"}},
		{"get one arg", []string{"get", "f"}},
		{"get three args", []string{"get", "f", "p", "extra"}},
		{"get unknown flag", []string{"get", "--nope", "f", "p"}},
		{"set no args", []string{"set"}},
		{"set one arg", []string{"set", "f"}},
		{"set two args", []string{"set", "f", "p"}},
		{"set four args", []string{"set", "f", "p", "v", "extra"}},
		{"set unknown flag", []string{"set", "--nope", "f", "p", "v"}},
		{"del no args", []string{"del"}},
		{"del one arg", []string{"del", "f"}},
		{"del three args", []string{"del", "f", "p", "extra"}},
		{"del unknown flag", []string{"del", "--nope", "f", "p"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := execRun(t, tc.args)
			if code != 2 || stdout != "" || !hasUsageLine(stderr) {
				t.Errorf("run(%v):\nexit code: got %d, want 2\nstdout: got %q, want \"\"\nstderr: got %q, want a line starting with \"usage: lkal\"",
					tc.args, code, stdout, stderr)
			}
		})
	}
}

func TestIOErrors(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.lkal")

	tests := []struct {
		name string
		args []string
	}{
		{"check missing file", []string{"check", missing}},
		{"check missing file with json flag", []string{"check", "--json", missing}},
		{"get missing file", []string{"get", missing, "some/path"}},
		{"json missing file", []string{"json", missing}},
		{"from-json missing file", []string{"from-json", filepath.Join(dir, "missing.json")}},
		{"set missing file", []string{"set", missing, "some/path", "1"}},
		{"del missing file", []string{"del", missing, "some/path"}},
		{"fmt missing file", []string{"fmt", missing}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := execRun(t, tc.args)
			if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "lkal: ") {
				t.Errorf("run(%v):\nexit code: got %d, want 2\nstdout: got %q, want \"\"\nstderr: got %q, want prefix \"lkal: \"",
					tc.args, code, stdout, stderr)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	validFile := writeTemp(t, dir, "valid.lkal", "@lkal \"0.1\"\na = 1\n")
	invalidFile1 := writeTemp(t, dir, "invalid1.lkal", "@lkal \"0.1\"\na = b\n")
	invalidFile2 := writeTemp(t, dir, "invalid2.lkal", "@lkal \"0.1\"\nx = y\n")

	err1 := invalidFile1 + ":2:5: L102 bare word in value position\n  hint: write \"b\" for a string or .b for an enum\n"
	err2 := invalidFile2 + ":2:5: L102 bare word in value position\n  hint: write \"y\" for a string or .y for an enum\n"

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "valid file",
			args:       []string{"check", validFile},
			wantCode:   0,
			wantStdout: "",
			wantStderr: "",
		},
		{
			name:       "file with bare word",
			args:       []string{"check", invalidFile1},
			wantCode:   1,
			wantStdout: "",
			wantStderr: err1,
		},
		{
			name:       "two invalid files",
			args:       []string{"check", invalidFile1, invalidFile2},
			wantCode:   1,
			wantStdout: "",
			wantStderr: err1 + err2,
		},
		{
			name:       "one valid and one invalid",
			args:       []string{"check", validFile, invalidFile2},
			wantCode:   1,
			wantStdout: "",
			wantStderr: err2,
		},
		{
			name:       "one invalid and one valid",
			args:       []string{"check", invalidFile1, validFile},
			wantCode:   1,
			wantStdout: "",
			wantStderr: err1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := execRun(t, tc.args)
			if code != tc.wantCode || stdout != tc.wantStdout || stderr != tc.wantStderr {
				t.Errorf("run(%v):\nexit code: got %d, want %d\nstdout: got %q, want %q\nstderr: got %q, want %q",
					tc.args, code, tc.wantCode, stdout, tc.wantStdout, stderr, tc.wantStderr)
			}
		})
	}
}

func TestCheckJSON(t *testing.T) {
	dir := t.TempDir()
	validFile := writeTemp(t, dir, "valid.lkal", "@lkal \"0.1\"\na = 1\n")
	invalidFile1 := writeTemp(t, dir, "invalid1.lkal", "@lkal \"0.1\"\na = b\n")
	invalidFile2 := writeTemp(t, dir, "invalid2.lkal", "@lkal \"0.1\"\nx = y\n")

	jsonErr1 := fmt.Sprintf(`[{"file":%q,"line":2,"col":5,"code":"L102","message":"bare word in value position","hint":"write \"b\" for a string or .b for an enum"}]`+"\n", invalidFile1)
	jsonErrBoth := fmt.Sprintf(`[{"file":%q,"line":2,"col":5,"code":"L102","message":"bare word in value position","hint":"write \"b\" for a string or .b for an enum"},{"file":%q,"line":2,"col":5,"code":"L102","message":"bare word in value position","hint":"write \"y\" for a string or .y for an enum"}]`+"\n", invalidFile1, invalidFile2)

	type errEntry struct {
		File    string `json:"file"`
		Line    int    `json:"line"`
		Col     int    `json:"col"`
		Code    string `json:"code"`
		Message string `json:"message"`
		Hint    string `json:"hint"`
	}

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
		parseJSON  bool
	}{
		{
			name:       "invalid file double dash",
			args:       []string{"check", "--json", invalidFile1},
			wantCode:   1,
			wantStdout: "",
			wantStderr: jsonErr1,
			parseJSON:  true,
		},
		{
			name:       "invalid file single dash",
			args:       []string{"check", "-json", invalidFile1},
			wantCode:   1,
			wantStdout: "",
			wantStderr: jsonErr1,
			parseJSON:  true,
		},
		{
			name:       "valid file",
			args:       []string{"check", "--json", validFile},
			wantCode:   0,
			wantStdout: "",
			wantStderr: "",
			parseJSON:  false,
		},
		{
			name:       "two invalid files",
			args:       []string{"check", "--json", invalidFile1, invalidFile2},
			wantCode:   1,
			wantStdout: "",
			wantStderr: jsonErrBoth,
			parseJSON:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := execRun(t, tc.args)
			if code != tc.wantCode || stdout != tc.wantStdout || stderr != tc.wantStderr {
				t.Errorf("run(%v):\nexit code: got %d, want %d\nstdout: got %q, want %q\nstderr: got %q, want %q",
					tc.args, code, tc.wantCode, stdout, tc.wantStdout, stderr, tc.wantStderr)
			}
			if tc.parseJSON && stderr != "" {
				var parsed []errEntry
				if err := json.Unmarshal([]byte(stderr), &parsed); err != nil {
					t.Errorf("stderr is not valid JSON: %v\ncontent: %q", err, stderr)
				}
			}
		})
	}
}

func TestCheckJSONInvalidUTF8FileName(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "b\xffd.lkal")
	content := "@lkal \"0.1\"\na = b\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Skip("OS refused invalid UTF-8 filename:", err)
	}

	args := []string{"check", "--json", path}
	code, stdout, stderr := execRun(t, args)
	if code != 1 {
		t.Errorf("run(%v) exit code mismatch:\ngot %d, want 1\nstdout: got %q\nstderr: got %q", args, code, stdout, stderr)
	}

	lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	if len(lines) != 1 || lines[0] == "" {
		t.Errorf("run(%v) stderr is not exactly one non-empty line:\nexit code: got %d\nstdout: got %q\nstderr: got %q", args, code, stdout, stderr)
		return
	}

	type errEntry struct {
		File string `json:"file"`
		Line int    `json:"line"`
		Col  int    `json:"col"`
		Code string `json:"code"`
	}

	var entries []errEntry
	if err := json.Unmarshal([]byte(lines[0]), &entries); err != nil {
		t.Errorf("run(%v) stderr JSON decode error: %v\nexit code: got %d\nstdout: got %q\nstderr: got %q", args, err, code, stdout, stderr)
		return
	}
	if len(entries) != 1 {
		t.Errorf("run(%v) entries count mismatch:\ngot %d, want 1\nexit code: got %d\nstdout: got %q\nstderr: got %q", args, len(entries), code, stdout, stderr)
		return
	}

	wantFile := strings.ToValidUTF8(path, "\uFFFD")
	e := entries[0]
	if e.File != wantFile {
		t.Errorf("run(%v) entry file mismatch:\ngot %q, want %q\nexit code: got %d\nstdout: got %q\nstderr: got %q", args, e.File, wantFile, code, stdout, stderr)
	}
	if e.Line != 2 {
		t.Errorf("run(%v) entry line mismatch:\ngot %d, want 2\nexit code: got %d\nstdout: got %q\nstderr: got %q", args, e.Line, code, stdout, stderr)
	}
	if e.Col != 5 {
		t.Errorf("run(%v) entry col mismatch:\ngot %d, want 5\nexit code: got %d\nstdout: got %q\nstderr: got %q", args, e.Col, code, stdout, stderr)
	}
	if e.Code != "L102" {
		t.Errorf("run(%v) entry code mismatch:\ngot %q, want %q\nexit code: got %d\nstdout: got %q\nstderr: got %q", args, e.Code, "L102", code, stdout, stderr)
	}
}

func TestFmt(t *testing.T) {
	t.Run("single non-canonical to stdout", func(t *testing.T) {
		dir := t.TempDir()
		orig := "@lkal \"0.1\"\na = 1, b = [1,2]\n"
		p := writeTemp(t, dir, "doc.lkal", orig)

		code, stdout, stderr := execRun(t, []string{"fmt", p})
		wantStdout := "@lkal \"0.1\"\n\na = 1\nb = [1, 2]\n"
		if code != 0 || stdout != wantStdout || stderr != "" {
			t.Errorf("fmt:\nexit code: got %d, want 0\nstdout: got %q, want %q\nstderr: got %q, want \"\"",
				code, stdout, wantStdout, stderr)
		}
		data, err := os.ReadFile(p)
		if err != nil || string(data) != orig {
			t.Errorf("file modified: got %q, want %q", string(data), orig)
		}
	})

	t.Run("fmt with json flag on success", func(t *testing.T) {
		dir := t.TempDir()
		orig := "@lkal \"0.1\"\na = 1, b = [1,2]\n"
		p := writeTemp(t, dir, "doc.lkal", orig)

		code, stdout, stderr := execRun(t, []string{"fmt", "--json", p})
		wantStdout := "@lkal \"0.1\"\n\na = 1\nb = [1, 2]\n"
		if code != 0 || stdout != wantStdout || stderr != "" {
			t.Errorf("fmt --json:\nexit code: got %d, want 0\nstdout: got %q, want %q\nstderr: got %q, want \"\"",
				code, stdout, wantStdout, stderr)
		}
	})

	t.Run("multiple files in argument order", func(t *testing.T) {
		dir := t.TempDir()
		p1 := writeTemp(t, dir, "doc1.lkal", "@lkal \"0.1\"\na = 1\n")
		p2 := writeTemp(t, dir, "doc2.lkal", "@lkal \"0.1\"\nb = 2\n")

		code, stdout, stderr := execRun(t, []string{"fmt", p1, p2})
		wantStdout := "@lkal \"0.1\"\n\na = 1\n@lkal \"0.1\"\n\nb = 2\n"
		if code != 0 || stdout != wantStdout || stderr != "" {
			t.Errorf("fmt multiple:\nexit code: got %d, want 0\nstdout: got %q, want %q\nstderr: got %q, want \"\"",
				code, stdout, wantStdout, stderr)
		}
	})

	t.Run("l flag lists only non-canonical", func(t *testing.T) {
		dir := t.TempDir()
		p1 := writeTemp(t, dir, "dirty.lkal", "@lkal \"0.1\"\na = 1, b = 2\n")
		p2 := writeTemp(t, dir, "clean.lkal", "@lkal \"0.1\"\n\nc = 3\n")

		code, stdout, stderr := execRun(t, []string{"fmt", "-l", p1, p2})
		wantStdout := p1 + "\n"
		if code != 0 || stdout != wantStdout || stderr != "" {
			t.Errorf("fmt -l:\nexit code: got %d, want 0\nstdout: got %q, want %q\nstderr: got %q, want \"\"",
				code, stdout, wantStdout, stderr)
		}
	})

	t.Run("l flag all canonical", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "clean.lkal", "@lkal \"0.1\"\n\na = 1\n")

		code, stdout, stderr := execRun(t, []string{"fmt", "-l", p})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("fmt -l clean:\nexit code: got %d, want 0\nstdout: got %q, want \"\"\nstderr: got %q, want \"\"",
				code, stdout, stderr)
		}
	})

	t.Run("w flag rewrites non-canonical and preserves mode", func(t *testing.T) {
		dir := t.TempDir()
		orig := "@lkal \"0.1\"\na = 1, b = [1,2]\n"
		p := writeTempMode(t, dir, "doc.lkal", orig, 0640)

		code, stdout, stderr := execRun(t, []string{"fmt", "-w", p})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("fmt -w:\nexit code: got %d, want 0\nstdout: got %q, want \"\"\nstderr: got %q, want \"\"",
				code, stdout, stderr)
		}
		data, err := os.ReadFile(p)
		wantData := "@lkal \"0.1\"\n\na = 1\nb = [1, 2]\n"
		if err != nil || string(data) != wantData {
			t.Errorf("file data: got %q, want %q", string(data), wantData)
		}
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatalf("stat: %v", err)
		}
		if fi.Mode().Perm() != 0640 {
			t.Errorf("mode: got %o, want 0640", fi.Mode().Perm())
		}
	})

	t.Run("w flag leaves canonical untouched", func(t *testing.T) {
		dir := t.TempDir()
		orig := "@lkal \"0.1\"\n\na = 1\n"
		p := writeTempMode(t, dir, "doc.lkal", orig, 0644)

		code, stdout, stderr := execRun(t, []string{"fmt", "-w", p})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("fmt -w canonical:\nexit code: got %d, want 0\nstdout: got %q, want \"\"\nstderr: got %q, want \"\"",
				code, stdout, stderr)
		}
		data, err := os.ReadFile(p)
		if err != nil || string(data) != orig {
			t.Errorf("file data: got %q, want %q", string(data), orig)
		}
	})

	t.Run("l and w flags together", func(t *testing.T) {
		dir := t.TempDir()
		p1 := writeTemp(t, dir, "dirty.lkal", "@lkal \"0.1\"\na = 1, b = 2\n")
		p2 := writeTemp(t, dir, "clean.lkal", "@lkal \"0.1\"\n\nc = 3\n")

		code, stdout, stderr := execRun(t, []string{"fmt", "-l", "-w", p1, p2})
		wantStdout := p1 + "\n"
		if code != 0 || stdout != wantStdout || stderr != "" {
			t.Errorf("fmt -l -w:\nexit code: got %d, want 0\nstdout: got %q, want %q\nstderr: got %q, want \"\"",
				code, stdout, wantStdout, stderr)
		}
		data1, err := os.ReadFile(p1)
		wantData1 := "@lkal \"0.1\"\n\na = 1\nb = 2\n"
		if err != nil || string(data1) != wantData1 {
			t.Errorf("dirty file rewritten: got %q, want %q", string(data1), wantData1)
		}
	})

	t.Run("plain fmt with mix of valid and invalid files", func(t *testing.T) {
		dir := t.TempDir()
		pGood := writeTemp(t, dir, "good.lkal", "@lkal \"0.1\"\na = 1, b = [1,2]\n")
		pBad := writeTemp(t, dir, "bad.lkal", "@lkal \"0.1\"\na = b\n")

		code, stdout, stderr := execRun(t, []string{"fmt", pGood, pBad})
		wantStdout := "@lkal \"0.1\"\n\na = 1\nb = [1, 2]\n"
		wantStderr := pBad + ":2:5: L102 bare word in value position\n  hint: write \"b\" for a string or .b for an enum\n"
		if code != 1 || stdout != wantStdout || stderr != wantStderr {
			t.Errorf("fmt good bad:\nexit code: got %d, want 1\nstdout: got %q, want %q\nstderr: got %q, want %q",
				code, stdout, wantStdout, stderr, wantStderr)
		}
	})

	t.Run("l flag with mix of valid and invalid files", func(t *testing.T) {
		dir := t.TempDir()
		pGood := writeTemp(t, dir, "good.lkal", "@lkal \"0.1\"\na = 1, b = [1,2]\n")
		pBad := writeTemp(t, dir, "bad.lkal", "@lkal \"0.1\"\na = b\n")

		code, stdout, stderr := execRun(t, []string{"fmt", "-l", pGood, pBad})
		wantStdout := pGood + "\n"
		wantStderr := pBad + ":2:5: L102 bare word in value position\n  hint: write \"b\" for a string or .b for an enum\n"
		if code != 1 || stdout != wantStdout || stderr != wantStderr {
			t.Errorf("fmt -l good bad:\nexit code: got %d, want 1\nstdout: got %q, want %q\nstderr: got %q, want %q",
				code, stdout, wantStdout, stderr, wantStderr)
		}
	})

	t.Run("w flag isolation with error", func(t *testing.T) {
		dir := t.TempDir()
		badOrig := "@lkal \"0.1\"\na = b\n"
		goodOrig := "@lkal \"0.1\"\nx = 1, y = 2\n"
		pBad := writeTemp(t, dir, "bad.lkal", badOrig)
		pGood := writeTemp(t, dir, "good.lkal", goodOrig)

		code, stdout, stderr := execRun(t, []string{"fmt", "-w", pBad, pGood})
		wantStderr := pBad + ":2:5: L102 bare word in value position\n  hint: write \"b\" for a string or .b for an enum\n"
		if code != 1 || stdout != "" || stderr != wantStderr {
			t.Errorf("fmt -w with error:\nexit code: got %d, want 1\nstdout: got %q, want \"\"\nstderr: got %q, want %q",
				code, stdout, stderr, wantStderr)
		}
		badData, err := os.ReadFile(pBad)
		if err != nil || string(badData) != badOrig {
			t.Errorf("bad file was modified: got %q, want %q", string(badData), badOrig)
		}
		goodData, err := os.ReadFile(pGood)
		wantGood := "@lkal \"0.1\"\n\nx = 1\ny = 2\n"
		if err != nil || string(goodData) != wantGood {
			t.Errorf("good file was not rewritten: got %q, want %q", string(goodData), wantGood)
		}
	})

	t.Run("w flag with json flag and error", func(t *testing.T) {
		dir := t.TempDir()
		badOrig := "@lkal \"0.1\"\na = b\n"
		goodOrig := "@lkal \"0.1\"\nx = 1, y = 2\n"
		pBad := writeTemp(t, dir, "bad.lkal", badOrig)
		pGood := writeTemp(t, dir, "good.lkal", goodOrig)

		code, stdout, stderr := execRun(t, []string{"fmt", "-w", "--json", pBad, pGood})
		wantStderr := fmt.Sprintf(`[{"file":%q,"line":2,"col":5,"code":"L102","message":"bare word in value position","hint":"write \"b\" for a string or .b for an enum"}]`+"\n", pBad)
		if code != 1 || stdout != "" || stderr != wantStderr {
			t.Errorf("fmt -w --json with error:\nexit code: got %d, want 1\nstdout: got %q, want \"\"\nstderr: got %q, want %q",
				code, stdout, stderr, wantStderr)
		}
		goodData, err := os.ReadFile(pGood)
		wantGood := "@lkal \"0.1\"\n\nx = 1\ny = 2\n"
		if err != nil || string(goodData) != wantGood {
			t.Errorf("good file was not rewritten: got %q, want %q", string(goodData), wantGood)
		}
	})
}

func TestJSON(t *testing.T) {
	dir := t.TempDir()
	simpleDoc := writeTemp(t, dir, "simple.lkal", "@lkal \"0.1\"\na = 1\n")
	tagDoc := writeTemp(t, dir, "tags.lkal", "@lkal \"0.1\"\ne = .active\nq = 512Mi\n")
	badDoc := writeTemp(t, dir, "bad.lkal", "@lkal \"0.1\"\na = b\n")

	wantSimpleLKAL := "{\n  \"$lkal\": \"0.1\",\n  \"a\": 1\n}\n"
	wantSimplePlain := "{\n  \"a\": 1\n}\n"
	wantTagLKAL := "{\n  \"$lkal\": \"0.1\",\n  \"e\": {\n    \"$enum\": \"active\"\n  },\n  \"q\": {\n    \"$qty\": \"512Mi\"\n  }\n}\n"
	wantTagPlain := "{\n  \"e\": \"active\",\n  \"q\": \"512Mi\"\n}\n"
	wantBadErr := badDoc + ":2:5: L102 bare word in value position\n  hint: write \"b\" for a string or .b for an enum\n"
	wantBadJSONErr := fmt.Sprintf(`[{"file":%q,"line":2,"col":5,"code":"L102","message":"bare word in value position","hint":"write \"b\" for a string or .b for an enum"}]`+"\n", badDoc)

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "LKAL-JSON simple",
			args:       []string{"json", simpleDoc},
			wantCode:   0,
			wantStdout: wantSimpleLKAL,
			wantStderr: "",
		},
		{
			name:       "LKAL-JSON tags",
			args:       []string{"json", tagDoc},
			wantCode:   0,
			wantStdout: wantTagLKAL,
			wantStderr: "",
		},
		{
			name:       "plain JSON double dash",
			args:       []string{"json", "--plain", simpleDoc},
			wantCode:   0,
			wantStdout: wantSimplePlain,
			wantStderr: "",
		},
		{
			name:       "plain JSON single dash tags",
			args:       []string{"json", "-plain", tagDoc},
			wantCode:   0,
			wantStdout: wantTagPlain,
			wantStderr: "",
		},
		{
			name:       "file with parse error",
			args:       []string{"json", badDoc},
			wantCode:   1,
			wantStdout: "",
			wantStderr: wantBadErr,
		},
		{
			name:       "file with parse error and --json",
			args:       []string{"json", "--json", badDoc},
			wantCode:   1,
			wantStdout: "",
			wantStderr: wantBadJSONErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := execRun(t, tc.args)
			if code != tc.wantCode || stdout != tc.wantStdout || stderr != tc.wantStderr {
				t.Errorf("run(%v):\nexit code: got %d, want %d\nstdout: got %q, want %q\nstderr: got %q, want %q",
					tc.args, code, tc.wantCode, stdout, tc.wantStdout, stderr, tc.wantStderr)
			}
		})
	}
}

func TestFromJSON(t *testing.T) {
	dir := t.TempDir()
	goodJSON := writeTemp(t, dir, "doc.json", "{\n  \"$lkal\": \"0.1\",\n  \"a\": 1\n}\n")
	nullJSON := writeTemp(t, dir, "null.json", "{\"$lkal\": \"0.1\", \"a\": null}")
	noVersionJSON := writeTemp(t, dir, "no_version.json", "{\"a\": null}")

	wantLKAL := "@lkal \"0.1\"\n\na = 1\n"
	wantNullErr := nullJSON + ":1:23: L302 null value\n  hint: omit the key instead of writing null\n"
	wantNullJSONErr := fmt.Sprintf(`[{"file":%q,"line":1,"col":23,"code":"L302","message":"null value","hint":"omit the key instead of writing null"}]`+"\n", nullJSON)

	wantNoVersionErr := noVersionJSON + ":1:2: L105 missing, misplaced or repeated version declaration\n  hint: start the top-level object with \"$lkal\": \"0.1\"\n" +
		noVersionJSON + ":1:7: L302 null value\n  hint: omit the key instead of writing null\n"
	wantNoVersionJSONErr := fmt.Sprintf(`[{"file":%q,"line":1,"col":2,"code":"L105","message":"missing, misplaced or repeated version declaration","hint":"start the top-level object with \"$lkal\": \"0.1\""},{"file":%q,"line":1,"col":7,"code":"L302","message":"null value","hint":"omit the key instead of writing null"}]`+"\n", noVersionJSON, noVersionJSON)

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "valid small JSON",
			args:       []string{"from-json", goodJSON},
			wantCode:   0,
			wantStdout: wantLKAL,
			wantStderr: "",
		},
		{
			name:       "JSON with null error",
			args:       []string{"from-json", nullJSON},
			wantCode:   1,
			wantStdout: "",
			wantStderr: wantNullErr,
		},
		{
			name:       "JSON with null error and --json",
			args:       []string{"from-json", "--json", nullJSON},
			wantCode:   1,
			wantStdout: "",
			wantStderr: wantNullJSONErr,
		},
		{
			name:       "JSON with missing version and null error",
			args:       []string{"from-json", noVersionJSON},
			wantCode:   1,
			wantStdout: "",
			wantStderr: wantNoVersionErr,
		},
		{
			name:       "JSON with missing version and null error and --json",
			args:       []string{"from-json", "--json", noVersionJSON},
			wantCode:   1,
			wantStdout: "",
			wantStderr: wantNoVersionJSONErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := execRun(t, tc.args)
			if code != tc.wantCode || stdout != tc.wantStdout || stderr != tc.wantStderr {
				t.Errorf("run(%v):\nexit code: got %d, want %d\nstdout: got %q, want %q\nstderr: got %q, want %q",
					tc.args, code, tc.wantCode, stdout, tc.wantStdout, stderr, tc.wantStderr)
			}
		})
	}
}

func TestGet(t *testing.T) {
	dir := t.TempDir()
	specFile := writeTemp(t, dir, "spec.lkal", specExampleDoc)
	recordFile := writeTemp(t, dir, "record.lkal", "@lkal \"0.1\"\nr { x = 1, y = 2 }\n")

	wantPortRecord := "{\n  http {\n    number = 8080\n    protocol = .tcp\n  }\n  metrics {\n    number = 9090\n    protocol = .tcp\n  }\n}\n"

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "spec example int",
			args:       []string{"get", specFile, "service/web/container/app/port/http/number"},
			wantCode:   0,
			wantStdout: "8080\n",
			wantStderr: "",
		},
		{
			name:       "spec example int with -r",
			args:       []string{"get", "-r", specFile, "service/web/container/app/port/http/number"},
			wantCode:   0,
			wantStdout: "8080\n",
			wantStderr: "",
		},
		{
			name:       "spec example int with json flag on success",
			args:       []string{"get", "--json", specFile, "service/web/container/app/port/http/number"},
			wantCode:   0,
			wantStdout: "8080\n",
			wantStderr: "",
		},
		{
			name:       "spec example string",
			args:       []string{"get", specFile, "service/web/container/app/image"},
			wantCode:   0,
			wantStdout: "\"ghcr.io/acme/web:1.4.2\"\n",
			wantStderr: "",
		},
		{
			name:       "spec example string with -r",
			args:       []string{"get", "-r", specFile, "service/web/container/app/image"},
			wantCode:   0,
			wantStdout: "ghcr.io/acme/web:1.4.2\n",
			wantStderr: "",
		},
		{
			name:       "quoted segment string",
			args:       []string{"get", specFile, `service/web/labels/"app.kubernetes.io/name"`},
			wantCode:   0,
			wantStdout: "\"web\"\n",
			wantStderr: "",
		},
		{
			name:       "spec example enum",
			args:       []string{"get", specFile, "service/web/container/app/port/http/protocol"},
			wantCode:   0,
			wantStdout: ".tcp\n",
			wantStderr: "",
		},
		{
			name:       "spec example enum with -r",
			args:       []string{"get", "-r", specFile, "service/web/container/app/port/http/protocol"},
			wantCode:   0,
			wantStdout: "tcp\n",
			wantStderr: "",
		},
		{
			name:       "spec example ref with -r",
			args:       []string{"get", "-r", specFile, "service/web/container/app/secret"},
			wantCode:   0,
			wantStdout: "secret/db-creds\n",
			wantStderr: "",
		},
		{
			name:       "spec example list",
			args:       []string{"get", specFile, "service/web/container/app/args"},
			wantCode:   0,
			wantStdout: "[\"--port\", \"8080\"]\n",
			wantStderr: "",
		},
		{
			name:       "spec example raw string",
			args:       []string{"get", specFile, "service/web/startup"},
			wantCode:   0,
			wantStdout: "\\\\#!/bin/sh\n\\\\exec /app/web --port 8080\n",
			wantStderr: "",
		},
		{
			name:       "spec example raw string with -r",
			args:       []string{"get", "-r", specFile, "service/web/startup"},
			wantCode:   0,
			wantStdout: "#!/bin/sh\nexec /app/web --port 8080\n",
			wantStderr: "",
		},
		{
			name:       "spec example record",
			args:       []string{"get", specFile, "service/web/container/app/port/http"},
			wantCode:   0,
			wantStdout: "{\n  number = 8080\n  protocol = .tcp\n}\n",
			wantStderr: "",
		},
		{
			name:       "nested record from labeled blocks",
			args:       []string{"get", specFile, "service/web/container/app/port"},
			wantCode:   0,
			wantStdout: wantPortRecord,
			wantStderr: "",
		},
		{
			name:       "simple record",
			args:       []string{"get", recordFile, "r"},
			wantCode:   0,
			wantStdout: "{\n  x = 1\n  y = 2\n}\n",
			wantStderr: "",
		},
		{
			name:       "missing path",
			args:       []string{"get", specFile, "service/web/container/app/port/api"},
			wantCode:   1,
			wantStdout: "",
			wantStderr: specFile + ": L402 path not found\n  hint: check the path at segment \"api\"\n",
		},
		{
			name:       "missing path with --json",
			args:       []string{"get", "--json", specFile, "service/web/container/app/port/api"},
			wantCode:   1,
			wantStdout: "",
			wantStderr: fmt.Sprintf(`[{"file":%q,"line":0,"col":0,"code":"L402","message":"path not found","hint":"check the path at segment \"api\""}]`+"\n", specFile),
		},
		{
			name:       "malformed path",
			args:       []string{"get", specFile, "bad//path"},
			wantCode:   1,
			wantStdout: "",
			wantStderr: specFile + ": L401 malformed path\n  hint: separate segments with / and quote segments that contain other characters\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := execRun(t, tc.args)
			if code != tc.wantCode || stdout != tc.wantStdout || stderr != tc.wantStderr {
				t.Errorf("run(%v):\nexit code: got %d, want %d\nstdout: got %q, want %q\nstderr: got %q, want %q",
					tc.args, code, tc.wantCode, stdout, tc.wantStdout, stderr, tc.wantStderr)
			}
		})
	}
}

func TestSet(t *testing.T) {
	t.Run("spec command updates image and keeps comments", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"set", p, "service/web/container/app/image", `"ghcr.io/acme/web:1.5.0"`})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("set:\nexit code: got %d, want 0\nstdout: got %q, want \"\"\nstderr: got %q, want \"\"",
				code, stdout, stderr)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read file: %v", err)
		}
		wantContent := strings.Replace(specExampleDoc, "1.4.2", "1.5.0", 1)
		if string(data) != wantContent {
			t.Errorf("file content mismatch:\ngot:\n%s\nwant:\n%s", string(data), wantContent)
		}
		f, parseErr := lkal.Parse(p, data)
		if parseErr != nil {
			t.Errorf("rewritten file failed to parse: %v", parseErr)
		} else if f.Version() != "0.1" {
			t.Errorf("version: got %q, want \"0.1\"", f.Version())
		}
	})

	t.Run("set adds element under collection", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"set", p, "service/web/container/app/port/admin", "{ number = 8081, protocol = .tcp }"})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("set add element:\nexit code: got %d, want 0\nstdout: got %q, want \"\"\nstderr: got %q, want \"\"",
				code, stdout, stderr)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read file: %v", err)
		}
		content := string(data)
		if !strings.Contains(content, "admin") || !strings.Contains(content, "8081") {
			t.Errorf("new element missing from file: %s", content)
		}
		if _, parseErr := lkal.Parse(p, data); parseErr != nil {
			t.Errorf("rewritten file failed to parse: %v", parseErr)
		}
	})

	t.Run("bad value exits 1 and leaves file unchanged", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"set", p, "service/web/replicas", "tcp"})
		wantStderr := "<value>:1:1: L102 bare word in value position\n  hint: write \"tcp\" for a string or .tcp for an enum\n"
		if code != 1 || stdout != "" || stderr != wantStderr {
			t.Errorf("set bad value:\nexit code: got %d, want 1\nstdout: got %q, want \"\"\nstderr: got %q, want %q",
				code, stdout, stderr, wantStderr)
		}
		data, err := os.ReadFile(p)
		if err != nil || string(data) != specExampleDoc {
			t.Errorf("file was modified on error")
		}
	})

	t.Run("bad value with json flag has file <value>", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"set", "--json", p, "service/web/replicas", "tcp"})
		wantStderr := "[{\"file\":\"<value>\",\"line\":1,\"col\":1,\"code\":\"L102\",\"message\":\"bare word in value position\",\"hint\":\"write \\\"tcp\\\" for a string or .tcp for an enum\"}]\n"
		if code != 1 || stdout != "" || stderr != wantStderr {
			t.Errorf("set bad value --json:\nexit code: got %d, want 1\nstdout: got %q, want \"\"\nstderr: got %q, want %q",
				code, stdout, stderr, wantStderr)
		}
		data, err := os.ReadFile(p)
		if err != nil || string(data) != specExampleDoc {
			t.Errorf("file was modified on error")
		}
	})

	t.Run("scalar value for labeled block converts to labeled assignment", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"set", p, "service/web/container/app/port/http", "8080"})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("set scalar on labeled block:\nexit code: got %d, want 0\nstdout: got %q, want \"\"\nstderr: got %q, want \"\"",
				code, stdout, stderr)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read file: %v", err)
		}
		if !strings.Contains(string(data), `port "http" = 8080`) {
			t.Errorf("expected labeled assignment 'port \"http\" = 8080', got:\n%s", string(data))
		}
	})

	t.Run("dollar-prefixed key rejected with L403", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"set", p, `service/web/container/app/port/"$bad"`, "1"})
		wantStderr := p + ": L403 invalid value\n  hint: rename keys that start with $\n"
		if code != 1 || stdout != "" || stderr != wantStderr {
			t.Errorf("set dollar key:\nexit code: got %d, want 1\nstdout: got %q, want \"\"\nstderr: got %q, want %q",
				code, stdout, stderr, wantStderr)
		}
		data, err := os.ReadFile(p)
		if err != nil || string(data) != specExampleDoc {
			t.Errorf("file was modified on error")
		}
	})

	t.Run("malformed path", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"set", p, "bad//path", "\"val\""})
		wantStderr := p + ": L401 malformed path\n  hint: separate segments with / and quote segments that contain other characters\n"
		if code != 1 || stdout != "" || stderr != wantStderr {
			t.Errorf("set malformed path:\nexit code: got %d, want 1\nstdout: got %q, want \"\"\nstderr: got %q, want %q",
				code, stdout, stderr, wantStderr)
		}
		data, err := os.ReadFile(p)
		if err != nil || string(data) != specExampleDoc {
			t.Errorf("file was modified on error")
		}
	})

	t.Run("missing parent creates labeled entry", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"set", p, "service/web/missing/image", "\"foo\""})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("set new labeled entry:\nexit code: got %d, want 0\nstdout: got %q, want \"\"\nstderr: got %q, want \"\"",
				code, stdout, stderr)
		}
		data, err := os.ReadFile(p)
		if err != nil || !strings.Contains(string(data), `missing "image" = "foo"`) {
			t.Errorf("expected 'missing \"image\" = \"foo\"' in file, got:\n%s", string(data))
		}
	})

	t.Run("scalar parent exits 1 and leaves file unchanged", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"set", p, "service/web/replicas/image", "\"foo\""})
		wantStderr := p + ": L402 path not found\n  hint: check the path at segment \"image\"\n"
		if code != 1 || stdout != "" || stderr != wantStderr {
			t.Errorf("set scalar parent:\nexit code: got %d, want 1\nstdout: got %q, want \"\"\nstderr: got %q, want %q",
				code, stdout, stderr, wantStderr)
		}
		data, err := os.ReadFile(p)
		if err != nil || string(data) != specExampleDoc {
			t.Errorf("file was modified on error")
		}
	})

	t.Run("write failure on read-only file", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("skipping write failure test as root")
		}
		dir := t.TempDir()
		p := writeTempMode(t, dir, "ro.lkal", specExampleDoc, 0400)

		code, stdout, stderr := execRun(t, []string{"set", p, "service/web/container/app/image", `"ghcr.io/acme/web:1.5.0"`})
		if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "lkal: ") {
			t.Errorf("set on read-only file:\nexit code: got %d, want 2\nstdout: got %q, want \"\"\nstderr: got %q, want prefix \"lkal: \"",
				code, stdout, stderr)
		}
	})
}

func TestDel(t *testing.T) {
	t.Run("remove entry rewrites file canonically", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"del", p, "service/web/replicas"})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("del:\nexit code: got %d, want 0\nstdout: got %q, want \"\"\nstderr: got %q, want \"\"",
				code, stdout, stderr)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read file: %v", err)
		}
		wantContent := strings.Replace(specExampleDoc, "  replicas = 3\n", "", 1)
		if string(data) != wantContent {
			t.Errorf("file content mismatch:\ngot:\n%s\nwant:\n%s", string(data), wantContent)
		}
		if _, parseErr := lkal.Parse(p, data); parseErr != nil {
			t.Errorf("rewritten file failed to parse: %v", parseErr)
		}
	})

	t.Run("remove entry with json flag on success", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"del", "--json", p, "service/web/replicas"})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("del --json:\nexit code: got %d, want 0\nstdout: got %q, want \"\"\nstderr: got %q, want \"\"",
				code, stdout, stderr)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read file: %v", err)
		}
		wantContent := strings.Replace(specExampleDoc, "  replicas = 3\n", "", 1)
		if string(data) != wantContent {
			t.Errorf("file content mismatch:\ngot:\n%s\nwant:\n%s", string(data), wantContent)
		}
	})

	t.Run("remove collection element", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"del", p, "service/web/container/app/port/metrics"})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("del element:\nexit code: got %d, want 0\nstdout: got %q, want \"\"\nstderr: got %q, want \"\"",
				code, stdout, stderr)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read file: %v", err)
		}
		content := string(data)
		if strings.Contains(content, "metrics") {
			t.Errorf("deleted collection element still in file: %s", content)
		}
		if !strings.Contains(content, "http") {
			t.Errorf("remaining collection element missing from file: %s", content)
		}
		if _, parseErr := lkal.Parse(p, data); parseErr != nil {
			t.Errorf("rewritten file failed to parse: %v", parseErr)
		}
	})

	t.Run("missing path exits 1 and leaves file unchanged", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"del", p, "service/web/nonexistent"})
		wantStderr := p + ": L402 path not found\n  hint: check the path at segment \"nonexistent\"\n"
		if code != 1 || stdout != "" || stderr != wantStderr {
			t.Errorf("del missing path:\nexit code: got %d, want 1\nstdout: got %q, want \"\"\nstderr: got %q, want %q",
				code, stdout, stderr, wantStderr)
		}
		data, err := os.ReadFile(p)
		if err != nil || string(data) != specExampleDoc {
			t.Errorf("file was modified on error")
		}
	})

	t.Run("missing path with json flag", func(t *testing.T) {
		dir := t.TempDir()
		p := writeTemp(t, dir, "web.lkal", specExampleDoc)

		code, stdout, stderr := execRun(t, []string{"del", "--json", p, "service/web/nonexistent"})
		wantStderr := fmt.Sprintf(`[{"file":%q,"line":0,"col":0,"code":"L402","message":"path not found","hint":"check the path at segment \"nonexistent\""}]`+"\n", p)
		if code != 1 || stdout != "" || stderr != wantStderr {
			t.Errorf("del missing path --json:\nexit code: got %d, want 1\nstdout: got %q, want \"\"\nstderr: got %q, want %q",
				code, stdout, stderr, wantStderr)
		}
		data, err := os.ReadFile(p)
		if err != nil || string(data) != specExampleDoc {
			t.Errorf("file was modified on error")
		}
	})
}

func TestFailedCommandStdout(t *testing.T) {
	dir := t.TempDir()
	goodFile := writeTemp(t, dir, "good.lkal", "@lkal \"0.1\"\na = 1\n")
	badFile := writeTemp(t, dir, "bad.lkal", "@lkal \"0.1\"\na = b\n")
	badJSON := writeTemp(t, dir, "bad.json", "{\"a\": null}")
	missingFile := filepath.Join(dir, "missing.lkal")

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"check parse error", []string{"check", badFile}, 1},
		{"fmt parse error single file", []string{"fmt", badFile}, 1},
		{"json parse error", []string{"json", badFile}, 1},
		{"from-json parse error", []string{"from-json", badJSON}, 1},
		{"get not found", []string{"get", goodFile, "missing"}, 1},
		{"set bad value", []string{"set", goodFile, "a", "tcp"}, 1},
		{"del not found", []string{"del", goodFile, "missing"}, 1},
		{"usage error", []string{"unknown-cmd"}, 2},
		{"io error", []string{"check", missingFile}, 2},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := execRun(t, tc.args)
			if code != tc.wantCode {
				t.Errorf("exit code: got %d, want %d", code, tc.wantCode)
			}
			if stdout != "" {
				t.Errorf("stdout must be empty on failure, got %q", stdout)
			}
			if stderr == "" {
				t.Errorf("stderr must not be empty on failure")
			}
		})
	}
}

func TestPartialIOErrors(t *testing.T) {
	const (
		badContent           = "@lkal \"0.1\"\na = b\n"
		goodContent          = "@lkal \"0.1\"\na = 1\n"
		nonCanonOrigContent  = "@lkal \"0.1\"\na = 1, b = [1,2]\n"
		nonCanonCanonContent = "@lkal \"0.1\"\n\na = 1\nb = [1, 2]\n"
	)

	tests := []struct {
		name           string
		buildArgs      func(bad, good, nonCanon, missing string) []string
		wantStdout     func(canonical string) string
		wantExactErr   bool
		onlyLKALLine   bool
		wantJSONErr    bool
		checkRewritten bool
	}{
		{
			name: "check bad.lkal missing.lkal",
			buildArgs: func(bad, good, nonCanon, missing string) []string {
				return []string{"check", bad, missing}
			},
			wantStdout:   func(string) string { return "" },
			wantExactErr: true,
		},
		{
			name: "check missing.lkal bad.lkal",
			buildArgs: func(bad, good, nonCanon, missing string) []string {
				return []string{"check", missing, bad}
			},
			wantStdout:   func(string) string { return "" },
			wantExactErr: true,
		},
		{
			name: "check good.lkal missing.lkal",
			buildArgs: func(bad, good, nonCanon, missing string) []string {
				return []string{"check", good, missing}
			},
			wantStdout:   func(string) string { return "" },
			onlyLKALLine: true,
		},
		{
			name: "check --json bad.lkal missing.lkal",
			buildArgs: func(bad, good, nonCanon, missing string) []string {
				return []string{"check", "--json", bad, missing}
			},
			wantStdout:  func(string) string { return "" },
			wantJSONErr: true,
		},
		{
			name: "fmt good_noncanonical.lkal missing.lkal",
			buildArgs: func(bad, good, nonCanon, missing string) []string {
				return []string{"fmt", nonCanon, missing}
			},
			wantStdout: func(canonical string) string { return canonical },
		},
		{
			name: "fmt -w good_noncanonical.lkal missing.lkal",
			buildArgs: func(bad, good, nonCanon, missing string) []string {
				return []string{"fmt", "-w", nonCanon, missing}
			},
			wantStdout:     func(string) string { return "" },
			checkRewritten: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bad := writeTemp(t, dir, "bad.lkal", badContent)
			good := writeTemp(t, dir, "good.lkal", goodContent)
			nonCanon := writeTemp(t, dir, "good_noncanonical.lkal", nonCanonOrigContent)
			missing := filepath.Join(dir, "missing.lkal")

			args := tc.buildArgs(bad, good, nonCanon, missing)
			code, stdout, stderr := execRun(t, args)

			wantCode := 2
			if code != wantCode {
				t.Errorf("run(%v) exit code mismatch:\ngot %d, want %d\nstdout: got %q\nstderr: got %q",
					args, code, wantCode, stdout, stderr)
			}

			expectedStdout := tc.wantStdout(nonCanonCanonContent)
			if stdout != expectedStdout {
				t.Errorf("run(%v) stdout mismatch:\ngot %q, want %q\nexit code: got %d\nstderr: got %q",
					args, stdout, expectedStdout, code, stderr)
			}

			var lkalLineIdx = -1
			var jsonLineIdx = -1

			if tc.onlyLKALLine {
				lines := strings.Split(strings.TrimRight(stderr, "\n"), "\n")
				if len(lines) != 1 || !strings.HasPrefix(lines[0], "lkal: ") || !strings.Contains(lines[0], missing) {
					t.Errorf("run(%v) stderr want only 'lkal: ' line mentioning %q:\ngot %q\nexit code: got %d\nstdout: got %q",
						args, missing, stderr, code, stdout)
				}
			} else {
				lines := strings.Split(stderr, "\n")
				for idx, line := range lines {
					if strings.HasPrefix(line, "lkal: ") && strings.Contains(line, missing) {
						lkalLineIdx = idx
						break
					}
				}
				if lkalLineIdx == -1 {
					t.Errorf("run(%v) stderr missing line starting with 'lkal: ' mentioning %q:\ngot %q\nexit code: got %d\nstdout: got %q",
						args, missing, stderr, code, stdout)
				}
			}

			if tc.wantExactErr {
				exactBlock := bad + ":2:5: L102 bare word in value position\n  hint: write \"b\" for a string or .b for an enum\n"
				if !strings.Contains(stderr, exactBlock) {
					t.Errorf("run(%v) stderr missing exact error block %q:\ngot %q\nexit code: got %d\nstdout: got %q",
						args, exactBlock, stderr, code, stdout)
				}
			}

			if tc.wantJSONErr {
				type errEntry struct {
					File    string `json:"file"`
					Line    int    `json:"line"`
					Col     int    `json:"col"`
					Code    string `json:"code"`
					Message string `json:"message"`
					Hint    string `json:"hint"`
				}

				var foundJSON []errEntry
				lines := strings.Split(stderr, "\n")
				for idx, line := range lines {
					trimmed := strings.TrimSpace(line)
					if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
						var parsed []errEntry
						if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
							foundJSON = parsed
							jsonLineIdx = idx
							break
						}
					}
				}
				if foundJSON == nil {
					t.Errorf("run(%v) stderr missing valid JSON array line:\ngot %q\nexit code: got %d\nstdout: got %q",
						args, stderr, code, stdout)
				} else if len(foundJSON) != 1 {
					t.Errorf("run(%v) JSON array entry count: got %d, want 1\nexit code: got %d\nstdout: got %q\nstderr: got %q",
						args, len(foundJSON), code, stdout, stderr)
				} else {
					e := foundJSON[0]
					if e.File != bad || e.Line != 2 || e.Col != 5 || e.Code != "L102" || e.Message != "bare word in value position" || e.Hint != "write \"b\" for a string or .b for an enum" {
						t.Errorf("run(%v) JSON error entry mismatch:\ngot %+v\nexit code: got %d\nstdout: got %q\nstderr: got %q",
							args, e, code, stdout, stderr)
					}
				}
				if lkalLineIdx != -1 && jsonLineIdx != -1 && lkalLineIdx == jsonLineIdx {
					t.Errorf("run(%v) JSON array and 'lkal: ' line must be separate lines\nexit code: got %d\nstdout: got %q\nstderr: got %q",
						args, code, stdout, stderr)
				}
			}

			if tc.checkRewritten {
				data, err := os.ReadFile(nonCanon)
				if err != nil {
					t.Fatalf("os.ReadFile(%q): %v\nexit code: got %d\nstdout: got %q\nstderr: got %q",
						nonCanon, err, code, stdout, stderr)
				}
				if string(data) != nonCanonCanonContent {
					t.Errorf("rewritten file %q mismatch:\ngot %q, want %q\nexit code: got %d\nstdout: got %q\nstderr: got %q",
						nonCanon, string(data), nonCanonCanonContent, code, stdout, stderr)
				}
			} else {
				data, err := os.ReadFile(nonCanon)
				if err == nil && string(data) != nonCanonOrigContent {
					t.Errorf("file %q unexpectedly modified:\ngot %q, want %q\nexit code: got %d\nstdout: got %q\nstderr: got %q",
						nonCanon, string(data), nonCanonOrigContent, code, stdout, stderr)
				}
			}
		})
	}
}

func execRunWithStdin(t *testing.T, args []string, stdin string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, strings.NewReader(stdin), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestStdinStreaming(t *testing.T) {
	const (
		nonCanonLKAL = "@lkal \"0.1\"\na = 1, b = \"hello\"\n"
		canonLKAL    = "@lkal \"0.1\"\n\na = 1\nb = \"hello\"\n"
		invalidLKAL  = "@lkal \"0.1\"\na = b\n"
		validJSON    = "{\n  \"$lkal\": \"0.1\",\n  \"a\": 1,\n  \"b\": \"hello\"\n}\n"
	)

	t.Run("fmt - formats stdin to stdout", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"fmt", "-"}, nonCanonLKAL)
		if code != 0 || stdout != canonLKAL || stderr != "" {
			t.Errorf("fmt -:\ncode=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})

	t.Run("fmt -l - prints - when non-canonical", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"fmt", "-l", "-"}, nonCanonLKAL)
		if code != 0 || stdout != "-\n" || stderr != "" {
			t.Errorf("fmt -l -:\ncode=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})

	t.Run("fmt -w - rejects stdin with exit code 2", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"fmt", "-w", "-"}, nonCanonLKAL)
		if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "lkal: ") {
			t.Errorf("fmt -w -:\ncode=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})

	t.Run("check - validates stdin and reports - in diagnostics", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"check", "-"}, invalidLKAL)
		wantStderr := "-:2:5: L102 bare word in value position\n  hint: write \"b\" for a string or .b for an enum\n"
		if code != 1 || stdout != "" || stderr != wantStderr {
			t.Errorf("check -:\ncode=%d stdout=%q stderr=%q, want stderr=%q", code, stdout, stderr, wantStderr)
		}
	})

	t.Run("json - converts stdin to LKAL-JSON", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"json", "-"}, nonCanonLKAL)
		if code != 0 || stdout != validJSON || stderr != "" {
			t.Errorf("json -:\ncode=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})

	t.Run("from-json - converts stdin to canonical LKAL", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"from-json", "-"}, validJSON)
		if code != 0 || stdout != canonLKAL || stderr != "" {
			t.Errorf("from-json -:\ncode=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})

	t.Run("get - and get -r - read from stdin", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"get", "-r", "-", "b"}, canonLKAL)
		if code != 0 || stdout != "hello\n" || stderr != "" {
			t.Errorf("get -r - b:\ncode=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})

	t.Run("set - writes modified canonical LKAL to stdout", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"set", "-", "a", "42"}, canonLKAL)
		want := "@lkal \"0.1\"\n\na = 42\nb = \"hello\"\n"
		if code != 0 || stdout != want || stderr != "" {
			t.Errorf("set -:\ncode=%d stdout=%q stderr=%q, want stdout=%q", code, stdout, stderr, want)
		}
	})

	t.Run("del - writes modified canonical LKAL to stdout", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"del", "-", "b"}, canonLKAL)
		want := "@lkal \"0.1\"\n\na = 1\n"
		if code != 0 || stdout != want || stderr != "" {
			t.Errorf("del -:\ncode=%d stdout=%q stderr=%q, want stdout=%q", code, stdout, stderr, want)
		}
	})
}

const (
	testAppSchema = `@lkal "0.1"

lkal-schema = "0.2"

root {
  field "service" {
    type = .map
    value {
      type = .record
      field "replicas" { type = .int, min = 1, max = 10, required = true }
      field "image" { type = .string }
    }
  }
}
`
	testValidAppDoc = `@lkal "0.1"

### web service
service "web" {
  replicas = 3
  image = "ghcr.io/acme/web:1.0"
}
`
	testBadTypeAppDoc = `@lkal "0.1"

service "web" {
  replicas = "three"
}
`
	testBadSyntaxAppDoc = `@lkal "0.1"

extra = 1
service "web" {
  replicas = bareword
}
`
	testBadSchemaUnresolved = `@lkal "0.1"

lkal-schema = "0.2"

root {
  field "x" { use = &def/missing }
}
`
	testBadSchemaSyntax = `@lkal "0.1"

lkal-schema = "0.2"

root {
  field "x" { type = int }
}
`
)

func TestSchemaUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"schema no subcommand", []string{"schema"}},
		{"schema unknown subcommand", []string{"schema", "nope"}},
		{"schema flag before check", []string{"schema", "--json", "check", "f"}},
		{"schema check no file", []string{"schema", "check"}},
		{"schema check unknown flag", []string{"schema", "check", "--nope", "f"}},
		{"check --schema missing arg", []string{"check", "--schema"}},
		{"check --schema missing file", []string{"check", "--schema", "s.lkal"}},
		{"set --schema missing arg", []string{"set", "--schema"}},
		{"set --schema missing value", []string{"set", "--schema", "s.lkal", "f", "p"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := execRun(t, tc.args)
			if code != 2 || stdout != "" || !hasUsageLine(stderr) {
				t.Errorf("run(%v):\nexit code: got %d, want 2\nstdout: got %q, want \"\"\nstderr: got %q, want a line starting with \"usage: lkal\"",
					tc.args, code, stdout, stderr)
			}
		})
	}
}

func TestSchemaIOErrors(t *testing.T) {
	dir := t.TempDir()
	validDoc := writeTemp(t, dir, "app.lkal", testValidAppDoc)
	validSchema := writeTemp(t, dir, "app.schema.lkal", testAppSchema)
	badTypeDoc := writeTemp(t, dir, "bad_type.lkal", testBadTypeAppDoc)
	badSchema := writeTemp(t, dir, "bad.schema.lkal", testBadSchemaUnresolved)
	missingSchema := filepath.Join(dir, "missing.schema.lkal")
	missingDoc := filepath.Join(dir, "missing.lkal")

	tests := []struct {
		name           string
		args           []string
		wantExact      string
		wantUnmodified string
	}{
		{
			name: "check missing schema",
			args: []string{"check", "--schema", missingSchema, validDoc},
		},
		{
			name: "check missing schema with --json",
			args: []string{"check", "--schema", missingSchema, "--json", validDoc},
		},
		{
			name:      "check empty --schema",
			args:      []string{"check", "--schema", "", validDoc},
			wantExact: "lkal: empty schema path\n",
		},
		{
			name:      "check empty -schema",
			args:      []string{"check", "-schema", "", validDoc},
			wantExact: "lkal: empty schema path\n",
		},
		{
			name:           "set missing schema",
			args:           []string{"set", "--schema", missingSchema, validDoc, "service/web/replicas", "5"},
			wantUnmodified: validDoc,
		},
		{
			name:           "set empty --schema",
			args:           []string{"set", "--schema", "", validDoc, "service/web/replicas", "5"},
			wantExact:      "lkal: empty schema path\n",
			wantUnmodified: validDoc,
		},
		{
			name:           "set empty -schema",
			args:           []string{"set", "-schema", "", validDoc, "service/web/replicas", "5"},
			wantExact:      "lkal: empty schema path\n",
			wantUnmodified: validDoc,
		},
		{
			name: "schema check missing file",
			args: []string{"schema", "check", missingSchema},
		},
		{
			name: "schema check --json missing file",
			args: []string{"schema", "check", "--json", missingSchema},
		},
		{
			name: "schema check empty path",
			args: []string{"schema", "check", ""},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := execRun(t, tc.args)
			if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "lkal: ") {
				t.Errorf("run(%v):\nexit code: got %d, want 2\nstdout: got %q, want \"\"\nstderr: got %q, want prefix \"lkal: \"",
					tc.args, code, stdout, stderr)
			}
			if tc.wantExact != "" && stderr != tc.wantExact {
				t.Errorf("run(%v) stderr:\ngot  %q\nwant %q", tc.args, stderr, tc.wantExact)
			}
			if tc.wantUnmodified != "" {
				data, err := os.ReadFile(tc.wantUnmodified)
				if err != nil || string(data) != testValidAppDoc {
					t.Errorf("file %q was modified on error", tc.wantUnmodified)
				}
			}
		})
	}

	t.Run("schema check partial IO and compile error", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"schema", "check", badSchema, missingSchema})
		if code != 2 || stdout != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want code=2 stdout=\"\"", code, stdout, stderr)
		}
		if !strings.Contains(stderr, "lkal: ") || !strings.Contains(stderr, "L602") {
			t.Errorf("expected both IO error and L602 diagnostic, got %q", stderr)
		}
	})

	t.Run("check --schema partial IO and validation error", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"check", "--schema", validSchema, missingDoc, badTypeDoc})
		if code != 2 || stdout != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want code=2 stdout=\"\"", code, stdout, stderr)
		}
		if !strings.Contains(stderr, "lkal: ") || !strings.Contains(stderr, "L501") {
			t.Errorf("expected both IO error and L501 diagnostic, got %q", stderr)
		}
	})
}

func TestSchemaCheck(t *testing.T) {
	dir := t.TempDir()
	valid1 := writeTemp(t, dir, "valid1.schema.lkal", testAppSchema)
	valid2 := writeTemp(t, dir, "valid2.schema.lkal", "@lkal \"0.1\"\n\nlkal-schema = \"0.2\"\n\nroot {\n  field \"name\" { type = .string }\n}\n")
	badUnresolved := writeTemp(t, dir, "unresolved.schema.lkal", testBadSchemaUnresolved)
	badSyntax := writeTemp(t, dir, "syntax.schema.lkal", testBadSchemaSyntax)

	t.Run("valid schema file", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"schema", "check", valid1})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want 0/\"\"/\"\"", code, stdout, stderr)
		}
	})

	t.Run("valid schema file with --json", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"schema", "check", "--json", valid1})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want 0/\"\"/\"\"", code, stdout, stderr)
		}
	})

	t.Run("multiple valid schemas", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"schema", "check", valid1, valid2})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want 0/\"\"/\"\"", code, stdout, stderr)
		}
	})

	t.Run("valid schema via stdin", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"schema", "check", "-"}, testAppSchema)
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want 0/\"\"/\"\"", code, stdout, stderr)
		}
	})

	t.Run("invalid schema L602 text", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"schema", "check", badUnresolved})
		if code != 1 || stdout != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want code=1 stdout=\"\"", code, stdout, stderr)
		}
		if !strings.HasPrefix(stderr, badUnresolved+":6:") ||
			!strings.Contains(stderr, "L602 unresolved definition") ||
			!strings.Contains(stderr, "\n  path: root/field/x/use\n") {
			t.Errorf("unexpected stderr:\n%s", stderr)
		}
	})

	t.Run("invalid schema L602 --json includes path after hint", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"schema", "check", "--json", badUnresolved})
		if code != 1 || stdout != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want code=1 stdout=\"\"", code, stdout, stderr)
		}
		var raw []map[string]any
		if err := json.Unmarshal([]byte(stderr), &raw); err != nil {
			t.Fatalf("invalid JSON: %v\nstderr=%q", err, stderr)
		}
		if len(raw) != 1 {
			t.Fatalf("len(raw)=%d, want 1; stderr=%q", len(raw), stderr)
		}
		if raw[0]["file"] != badUnresolved || raw[0]["code"] != "L602" || raw[0]["path"] != "root/field/x/use" {
			t.Errorf("unexpected JSON entry: %#v", raw[0])
		}
		hintIdx := strings.Index(stderr, `"hint":`)
		pathIdx := strings.Index(stderr, `"path":`)
		if hintIdx == -1 || pathIdx == -1 || pathIdx < hintIdx {
			t.Errorf("expected \"path\" after \"hint\" in JSON, got %q", stderr)
		}
	})

	t.Run("invalid schema L602 via stdin", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"schema", "check", "-"}, testBadSchemaUnresolved)
		if code != 1 || stdout != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want code=1 stdout=\"\"", code, stdout, stderr)
		}
		if !strings.HasPrefix(stderr, "-:6:") || !strings.Contains(stderr, "L602") || !strings.Contains(stderr, "  path: root/field/x/use\n") {
			t.Errorf("unexpected stderr:\n%s", stderr)
		}
	})

	t.Run("invalid schema L102 syntax text and --json omits path", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"schema", "check", badSyntax})
		wantText := badSyntax + ":6:22: L102 bare word in value position\n  hint: write \"int\" for a string or .int for an enum\n"
		if code != 1 || stdout != "" || stderr != wantText {
			t.Errorf("text:\ncode=%d stdout=%q\nstderr=%q\nwant  =%q", code, stdout, stderr, wantText)
		}

		code, stdout, stderr = execRun(t, []string{"schema", "check", "--json", badSyntax})
		wantJSON := fmt.Sprintf(`[{"file":%q,"line":6,"col":22,"code":"L102","message":"bare word in value position","hint":"write \"int\" for a string or .int for an enum"}]`+"\n", badSyntax)
		if code != 1 || stdout != "" || stderr != wantJSON {
			t.Errorf("json:\ncode=%d stdout=%q\nstderr=%q\nwant  =%q", code, stdout, stderr, wantJSON)
		}
	})

	t.Run("multiple schemas mixed valid and invalid --json", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"schema", "check", "--json", valid1, badSyntax, badUnresolved})
		if code != 1 || stdout != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want code=1 stdout=\"\"", code, stdout, stderr)
		}
		var raw []map[string]any
		if err := json.Unmarshal([]byte(stderr), &raw); err != nil {
			t.Fatalf("invalid JSON: %v\nstderr=%q", err, stderr)
		}
		if len(raw) != 2 {
			t.Fatalf("len(raw)=%d, want 2; stderr=%q", len(raw), stderr)
		}
		if _, hasPath := raw[0]["path"]; hasPath || raw[0]["code"] != "L102" {
			t.Errorf("entry 0 should be L102 without path, got %#v", raw[0])
		}
		if raw[1]["code"] != "L602" || raw[1]["path"] != "root/field/x/use" {
			t.Errorf("entry 1 should be L602 with path, got %#v", raw[1])
		}
	})
}

func TestCheckWithSchema(t *testing.T) {
	dir := t.TempDir()
	schemaFile := writeTemp(t, dir, "app.schema.lkal", testAppSchema)
	badSchemaFile := writeTemp(t, dir, "bad.schema.lkal", testBadSchemaUnresolved)
	valid1 := writeTemp(t, dir, "valid1.lkal", testValidAppDoc)
	valid2 := writeTemp(t, dir, "valid2.lkal", "@lkal \"0.1\"\n\nservice \"api\" {\n  replicas = 1\n}\n")
	badType := writeTemp(t, dir, "bad_type.lkal", testBadTypeAppDoc)
	badSyntax := writeTemp(t, dir, "bad_syntax.lkal", testBadSyntaxAppDoc)

	t.Run("valid files with --schema and -schema", func(t *testing.T) {
		for _, flagName := range []string{"--schema", "-schema"} {
			code, stdout, stderr := execRun(t, []string{"check", flagName, schemaFile, valid1, valid2})
			if code != 0 || stdout != "" || stderr != "" {
				t.Errorf("%s: got code=%d stdout=%q stderr=%q, want 0/\"\"/\"\"", flagName, code, stdout, stderr)
			}
		}
	})

	t.Run("valid stdin with --schema", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"check", "--schema", schemaFile, "-"}, testValidAppDoc)
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want 0/\"\"/\"\"", code, stdout, stderr)
		}
	})

	t.Run("invalid stdin with --schema reports L501 with path", func(t *testing.T) {
		code, stdout, stderr := execRunWithStdin(t, []string{"check", "--schema", schemaFile, "-"}, testBadTypeAppDoc)
		wantStderr := "-:4:14: L501 type mismatch\n  path: service/web/replicas\n  hint: expected int, got string\n"
		if code != 1 || stdout != "" || stderr != wantStderr {
			t.Errorf("got code=%d stdout=%q\nstderr=%q\nwant  =%q", code, stdout, stderr, wantStderr)
		}
	})

	t.Run("L501 violation in text and --json", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"check", "--schema", schemaFile, badType})
		wantText := badType + ":4:14: L501 type mismatch\n  path: service/web/replicas\n  hint: expected int, got string\n"
		if code != 1 || stdout != "" || stderr != wantText {
			t.Errorf("text:\ncode=%d stdout=%q\nstderr=%q\nwant  =%q", code, stdout, stderr, wantText)
		}

		code, stdout, stderr = execRun(t, []string{"check", "--schema", schemaFile, "--json", badType})
		wantJSON := fmt.Sprintf(`[{"file":%q,"line":4,"col":14,"code":"L501","message":"type mismatch","hint":"expected int, got string","path":"service/web/replicas"}]`+"\n", badType)
		if code != 1 || stdout != "" || stderr != wantJSON {
			t.Errorf("json:\ncode=%d stdout=%q\nstderr=%q\nwant  =%q", code, stdout, stderr, wantJSON)
		}
	})

	t.Run("invalid schema L602 exits 1 in text and --json", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"check", "--schema", badSchemaFile, badType})
		if code != 1 || stdout != "" || !strings.Contains(stderr, "L602") || strings.Contains(stderr, "L501") {
			t.Errorf("text: got code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}

		code, stdout, stderr = execRun(t, []string{"check", "--schema", badSchemaFile, "--json", badType})
		if code != 1 || stdout != "" {
			t.Errorf("json: got code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
		var raw []map[string]any
		if err := json.Unmarshal([]byte(stderr), &raw); err != nil {
			t.Fatalf("invalid JSON: %v\nstderr=%q", err, stderr)
		}
		if len(raw) != 1 || raw[0]["file"] != badSchemaFile || raw[0]["code"] != "L602" || raw[0]["path"] != "root/field/x/use" {
			t.Errorf("unexpected JSON entries: %#v", raw)
		}
	})

	t.Run("multi-file mix skips Validate on L102 file and validates L501 file", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"check", "--schema", schemaFile, "--json", badSyntax, badType})
		if code != 1 || stdout != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want code=1 stdout=\"\"", code, stdout, stderr)
		}
		var raw []map[string]any
		if err := json.Unmarshal([]byte(stderr), &raw); err != nil {
			t.Fatalf("invalid JSON: %v\nstderr=%q", err, stderr)
		}
		if len(raw) != 2 {
			t.Fatalf("expected exactly 2 errors (Validate skipped for bad_syntax), got %d: %s", len(raw), stderr)
		}
		if raw[0]["file"] != badSyntax || raw[0]["code"] != "L102" {
			t.Errorf("entry 0 mismatch: %#v", raw[0])
		}
		if _, hasPath := raw[0]["path"]; hasPath {
			t.Errorf("entry 0 (L102) must omit path key, got %#v", raw[0])
		}
		if raw[1]["file"] != badType || raw[1]["code"] != "L501" || raw[1]["path"] != "service/web/replicas" {
			t.Errorf("entry 1 mismatch: %#v", raw[1])
		}
	})
}

func TestSetWithSchema(t *testing.T) {
	t.Run("valid mutation updates file and keeps comments", func(t *testing.T) {
		dir := t.TempDir()
		schemaFile := writeTemp(t, dir, "app.schema.lkal", testAppSchema)
		docFile := writeTemp(t, dir, "app.lkal", testValidAppDoc)

		code, stdout, stderr := execRun(t, []string{"set", "--schema", schemaFile, docFile, "service/web/replicas", "5"})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want 0/\"\"/\"\"", code, stdout, stderr)
		}
		data, err := os.ReadFile(docFile)
		if err != nil {
			t.Fatalf("read file: %v", err)
		}
		want := strings.Replace(testValidAppDoc, "replicas = 3", "replicas = 5", 1)
		if string(data) != want {
			t.Errorf("file content mismatch:\ngot:\n%s\nwant:\n%s", string(data), want)
		}
	})

	t.Run("valid mutation with -schema on stdin writes stdout", func(t *testing.T) {
		dir := t.TempDir()
		schemaFile := writeTemp(t, dir, "app.schema.lkal", testAppSchema)

		code, stdout, stderr := execRunWithStdin(t, []string{"set", "-schema", schemaFile, "-", "service/web/replicas", "7"}, testValidAppDoc)
		want := strings.Replace(testValidAppDoc, "replicas = 3", "replicas = 7", 1)
		if code != 0 || stdout != want || stderr != "" {
			t.Errorf("got code=%d stderr=%q\nstdout:\n%s\nwant:\n%s", code, stderr, stdout, want)
		}
	})

	invalidMutations := []struct {
		name     string
		path     string
		value    string
		wantCode string
		wantPath string
		wantHint string
	}{
		{
			name:     "L501 type mismatch",
			path:     "service/web/replicas",
			value:    `"three"`,
			wantCode: "L501",
			wantPath: "service/web/replicas",
			wantHint: "expected int, got string",
		},
		{
			name:     "L504 value out of range",
			path:     "service/web/replicas",
			value:    "99",
			wantCode: "L504",
			wantPath: "service/web/replicas",
			wantHint: "must be <= 10",
		},
		{
			name:     "L503 unknown field",
			path:     "service/web/unknown",
			value:    `"x"`,
			wantCode: "L503",
			wantPath: "service/web/unknown",
			wantHint: "allowed fields: replicas, image",
		},
	}

	for _, tc := range invalidMutations {
		t.Run(tc.name+" text leaves file untouched", func(t *testing.T) {
			dir := t.TempDir()
			schemaFile := writeTemp(t, dir, "app.schema.lkal", testAppSchema)
			docFile := writeTemp(t, dir, "app.lkal", testValidAppDoc)

			code, stdout, stderr := execRun(t, []string{"set", "--schema", schemaFile, docFile, tc.path, tc.value})
			if code != 1 || stdout != "" {
				t.Errorf("got code=%d stdout=%q stderr=%q, want code=1 stdout=\"\"", code, stdout, stderr)
			}
			if !strings.Contains(stderr, docFile+":") ||
				!strings.Contains(stderr, tc.wantCode) ||
				!strings.Contains(stderr, "  path: "+tc.wantPath+"\n") ||
				!strings.Contains(stderr, "  hint: "+tc.wantHint+"\n") {
				t.Errorf("unexpected stderr:\n%s", stderr)
			}
			// Replacing an existing key keeps that key's position (replicas is line 5, col 3).
			// A newly inserted key has no source position.
			if tc.wantCode != "L503" && !strings.Contains(stderr, docFile+":5:3: "+tc.wantCode) {
				t.Errorf("stderr missing key position for replaced value:\n%s", stderr)
			}
			data, err := os.ReadFile(docFile)
			if err != nil || string(data) != testValidAppDoc {
				t.Errorf("file was modified on validation failure:\ngot:\n%s\nwant:\n%s", string(data), testValidAppDoc)
			}
		})

		t.Run(tc.name+" --json leaves file untouched", func(t *testing.T) {
			dir := t.TempDir()
			schemaFile := writeTemp(t, dir, "app.schema.lkal", testAppSchema)
			docFile := writeTemp(t, dir, "app.lkal", testValidAppDoc)

			code, stdout, stderr := execRun(t, []string{"set", "--schema", schemaFile, "--json", docFile, tc.path, tc.value})
			if code != 1 || stdout != "" {
				t.Errorf("got code=%d stdout=%q stderr=%q, want code=1 stdout=\"\"", code, stdout, stderr)
			}
			var raw []map[string]any
			if err := json.Unmarshal([]byte(stderr), &raw); err != nil {
				t.Fatalf("invalid JSON: %v\nstderr=%q", err, stderr)
			}
			if len(raw) != 1 || raw[0]["file"] != docFile || raw[0]["code"] != tc.wantCode || raw[0]["path"] != tc.wantPath || raw[0]["hint"] != tc.wantHint {
				t.Errorf("unexpected JSON entry: %#v", raw)
			}
			hintIdx := strings.Index(stderr, `"hint":`)
			pathIdx := strings.Index(stderr, `"path":`)
			if hintIdx == -1 || pathIdx == -1 || pathIdx < hintIdx {
				t.Errorf("expected \"path\" after \"hint\" in JSON, got %q", stderr)
			}
			data, err := os.ReadFile(docFile)
			if err != nil || string(data) != testValidAppDoc {
				t.Errorf("file was modified on validation failure")
			}
		})
	}

	t.Run("invalid mutation on stdin writes nothing to stdout", func(t *testing.T) {
		dir := t.TempDir()
		schemaFile := writeTemp(t, dir, "app.schema.lkal", testAppSchema)

		code, stdout, stderr := execRunWithStdin(t, []string{"set", "--schema", schemaFile, "-", "service/web/replicas", `"three"`}, testValidAppDoc)
		wantText := "-:5:3: L501 type mismatch\n  path: service/web/replicas\n  hint: expected int, got string\n"
		if code != 1 || stdout != "" || stderr != wantText {
			t.Errorf("text:\ncode=%d stdout=%q\nstderr=%q\nwant  =%q", code, stdout, stderr, wantText)
		}

		code, stdout, stderr = execRunWithStdin(t, []string{"set", "--schema", schemaFile, "--json", "-", "service/web/replicas", `"three"`}, testValidAppDoc)
		wantJSON := `[{"file":"-","line":5,"col":3,"code":"L501","message":"type mismatch","hint":"expected int, got string","path":"service/web/replicas"}]` + "\n"
		if code != 1 || stdout != "" || stderr != wantJSON {
			t.Errorf("json:\ncode=%d stdout=%q\nstderr=%q\nwant  =%q", code, stdout, stderr, wantJSON)
		}
	})

	t.Run("invalid schema compiles first before parsing value or reading file", func(t *testing.T) {
		dir := t.TempDir()
		badSchemaFile := writeTemp(t, dir, "bad.schema.lkal", testBadSchemaUnresolved)
		missingDoc := filepath.Join(dir, "missing.lkal")

		code, stdout, stderr := execRun(t, []string{"set", "--schema", badSchemaFile, "--json", missingDoc, "service/web/replicas", "bareword"})
		if code != 1 || stdout != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want code=1 stdout=\"\"", code, stdout, stderr)
		}
		var raw []map[string]any
		if err := json.Unmarshal([]byte(stderr), &raw); err != nil {
			t.Fatalf("invalid JSON: %v\nstderr=%q", err, stderr)
		}
		if len(raw) != 1 || raw[0]["file"] != badSchemaFile || raw[0]["code"] != "L602" || raw[0]["path"] != "root/field/x/use" {
			t.Errorf("expected L602 schema compile error first, got %#v", raw)
		}
	})
}

func TestV03SchemaCLI(t *testing.T) {
	const schemaK1 = `@lkal "0.1"

lkal-schema = "0.3"

def "request" {
  type = .record
  field "kind" { type = .enum, required = true, values = [.gpu, .nic] }
}

def "topology" {
  type = .record
  field "requests" {
    type = .list
    required = true
    min-items = 1
    unique = true
    items { type = .string }
  }
  field "primary" { type = .string }
}

root {
  field "request" {
    type = .map
    value { use = &def/request }
  }
  field "topology" {
    type = .map
    value { use = &def/topology }
  }
  key-ref "topology-requests" { from = "topology/*/requests", to = "request" }
  key-ref "topology-primary" { from = "topology/*/primary", to = "request" }
}
`
	const docA1 = `@lkal "0.1"

request "train-gpu" {
  kind = .gpu
}

request "ib-nic" {
  kind = .nic
}

topology "gpudirect" {
  requests = ["train-gpu", "ib-nic"]
  primary = "ib-nic"
}
`
	const docA2 = `@lkal "0.1"

request "train-gpu" {
  kind = .gpu
}

request "ib-nic" {
  kind = .nic
}

topology "gpudirect" {
  requests = ["train-gup", "ib-nic"]
  primary = "ib-nic"
}
`

	dir := t.TempDir()
	schemaFile := writeTemp(t, dir, "k1.schema.lkal", schemaK1)
	validDoc := writeTemp(t, dir, "a1.lkal", docA1)
	badDoc := writeTemp(t, dir, "a2.lkal", docA2)

	t.Run("schema check accepts v0.3 schema", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"schema", "check", schemaFile})
		if code != 0 || stdout != "" || stderr != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want 0/\"\"/\"\"", code, stdout, stderr)
		}
	})

	t.Run("check --schema reports L512 with did-you-mean hint", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"check", "--schema", schemaFile, badDoc})
		if code != 1 || stdout != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want code=1 stdout=\"\"", code, stdout, stderr)
		}
		if !strings.Contains(stderr, "L512") || !strings.Contains(stderr, `did you mean "train-gpu"?`) {
			t.Errorf("stderr missing L512 or suggestion:\n%s", stderr)
		}
	})

	t.Run("check --schema --json reports L512 and path", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"check", "--schema", schemaFile, "--json", badDoc})
		if code != 1 || stdout != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want code=1 stdout=\"\"", code, stdout, stderr)
		}
		if !strings.Contains(stderr, `"code":"L512"`) || !strings.Contains(stderr, `"path":"topology/gpudirect/requests"`) {
			t.Errorf("stderr missing expected JSON fields:\n%s", stderr)
		}
		var raw []map[string]any
		if err := json.Unmarshal([]byte(stderr), &raw); err != nil {
			t.Errorf("stderr is not valid JSON: %v\nstderr=%q", err, stderr)
		}
	})

	t.Run("set --schema rejects dangling key-ref and leaves file unchanged", func(t *testing.T) {
		code, stdout, stderr := execRun(t, []string{"set", "--schema", schemaFile, validDoc, "topology/gpudirect/primary", `"ghost"`})
		if code != 1 || stdout != "" {
			t.Errorf("got code=%d stdout=%q stderr=%q, want code=1 stdout=\"\"", code, stdout, stderr)
		}
		if !strings.Contains(stderr, "L512") {
			t.Errorf("expected L512 in stderr, got:\n%s", stderr)
		}
		data, err := os.ReadFile(validDoc)
		if err != nil || string(data) != docA1 {
			t.Errorf("file was modified on validation failure:\ngot:\n%s\nwant:\n%s", string(data), docA1)
		}
	})
}
