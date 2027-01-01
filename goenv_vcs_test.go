package k6foundry

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCompileVCSInTemporaryWorkdir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a shell script as git")
	}
	root := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	work := filepath.Join(root, "build")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{"go.mod": "module example.test/build\ngo 1.26\n", "main.go": "package main\nfunc main() {}\n"} {
		if err := os.WriteFile(filepath.Join(work, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(t.TempDir(), "git")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 128\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	goenv := filepath.Join(t.TempDir(), "goenv")
	if err := os.WriteFile(goenv, []byte("GOFLAGS=-buildvcs=true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, goflags, goenv string
		flags                []string
		wantVCSError         bool
	}{
		{name: "default", goenv: "off", flags: []string{"-trimpath"}},
		{name: "build flag", goenv: "off", flags: []string{"-buildvcs=true"}, wantVCSError: true},
		{name: "GOFLAGS", goenv: "off", goflags: "-buildvcs=true"},
		{name: "go env file", goenv: goenv},
		{name: "build flag overrides GOFLAGS", goenv: "off", goflags: "-buildvcs=true", flags: []string{"-buildvcs=false"}},
		{name: "flag value is not an option", goenv: "off", flags: []string{"-tags", "-buildvcs=true"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GOFLAGS", tc.goflags)
			t.Setenv("GOENV", tc.goenv)
			var stderr bytes.Buffer
			e := goEnv{env: os.Environ(), workDir: work, stderr: &stderr}
			err := e.compile(context.Background(), filepath.Join(t.TempDir(), "app"), tc.flags...)
			if tc.wantVCSError {
				if err == nil || !strings.Contains(stderr.String(), "error obtaining VCS status") {
					t.Fatalf("explicit VCS stamping not honored: err=%v stderr=%s", err, stderr.String())
				}
			} else if err != nil {
				t.Fatalf("compile in temporary workdir: %v: %s", err, stderr.String())
			}
		})
	}
}
