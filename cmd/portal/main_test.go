package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGetNtfyToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ntfy-token")
	if err := os.WriteFile(path, []byte("file-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PORTAL_NTFY_TOKEN", "")
	t.Setenv("PORTAL_NTFY_TOKEN_FILE", path)
	if got := getNtfyToken(); got != "file-token" {
		t.Fatalf("file token = %q", got)
	}
	t.Setenv("PORTAL_NTFY_TOKEN", " inline-token \n")
	if got := getNtfyToken(); got != "inline-token" {
		t.Fatalf("inline token precedence/trim = %q", got)
	}
}

func TestGetNtfyTokenAbsent(t *testing.T) {
	t.Setenv("PORTAL_NTFY_TOKEN", "")
	t.Setenv("PORTAL_NTFY_TOKEN_FILE", "")
	if got := getNtfyToken(); got != "" {
		t.Fatalf("absent token = %q", got)
	}
}
