package mcp

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSandboxSecurity(t *testing.T) {
	rootDir := t.TempDir()
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("top-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Create a symlink inside rootDir pointing outside rootDir.
	if err := os.Symlink(outsideFile, filepath.Join(rootDir, "escape.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(rootDir, "escape_dir")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	sb, err := OpenSandbox(rootDir, 1, 4) // 1 MiB max input, 4 KiB inline max
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sb.Close() }()

	t.Run("path traversal and absolute paths blocked", func(t *testing.T) {
		badPaths := []string{
			"",
			"..",
			"../secret.txt",
			"a/../../secret.txt",
			"/etc/passwd",
			outsideFile,
			`sub\file.txt`,
			"C:file.txt",
			"bad\x00name.txt",
		}
		for _, p := range badPaths {
			_, err := sb.ReadFile(p, 0)
			var te *ToolError
			if !errors.As(err, &te) || te.Code != CodePathDenied {
				t.Errorf("ReadFile(%q) = %v, want path_denied", p, err)
			}
		}
	})

	t.Run("symlink escape blocked on read and write", func(t *testing.T) {
		for _, p := range []string{"escape.txt", "escape_dir/secret.txt"} {
			_, err := sb.ReadFile(p, 0)
			var te *ToolError
			if !errors.As(err, &te) || te.Code != CodePathDenied {
				t.Errorf("ReadFile(%q) = %v, want path_denied", p, err)
			}
		}
		_, err := sb.WriteFile("escape_dir/pwn.txt", []byte("x"), WriteOptions{Overwrite: true})
		var te *ToolError
		if !errors.As(err, &te) || te.Code != CodePathDenied {
			t.Errorf("WriteFile via symlink dir = %v, want path_denied", err)
		}
	})

	t.Run("overwrite refusal and opt-in overwrite", func(t *testing.T) {
		res, err := sb.WriteFile("out.txt", []byte("v1"), WriteOptions{})
		if err != nil {
			t.Fatalf("first WriteFile failed: %v", err)
		}
		if res.Path != "out.txt" || res.Bytes != 2 || len(res.SHA256) != 64 {
			t.Errorf("unexpected write result: %+v", res)
		}

		// Refuses overwrite without flag.
		_, err = sb.WriteFile("out.txt", []byte("v2"), WriteOptions{})
		var te *ToolError
		if !errors.As(err, &te) || te.Code != CodeExists {
			t.Fatalf("second WriteFile = %v, want exists", err)
		}

		// Original contents intact.
		got, err := sb.ReadFile("out.txt", 0)
		if err != nil || string(got) != "v1" {
			t.Fatalf("file after refused overwrite = %q, %v", got, err)
		}

		// Succeeds with Overwrite: true.
		if _, err := sb.WriteFile("out.txt", []byte("v2"), WriteOptions{Overwrite: true}); err != nil {
			t.Fatalf("overwrite failed: %v", err)
		}
		got, err = sb.ReadFile("out.txt", 0)
		if err != nil || string(got) != "v2" {
			t.Fatalf("file after overwrite = %q, %v", got, err)
		}
	})

	t.Run("create_dirs and 0600 key permissions", func(t *testing.T) {
		if _, err := sb.WriteFile("nested/key", []byte("secret"), WriteOptions{Mode: 0o600}); err == nil {
			t.Fatal("expected failure when parent dir missing and create_dirs=false")
		}
		if _, err := sb.WriteFile("nested/key", []byte("secret"), WriteOptions{CreateDirs: true, Mode: 0o600}); err != nil {
			t.Fatalf("WriteFile with CreateDirs failed: %v", err)
		}
		info, err := os.Stat(filepath.Join(rootDir, "nested", "key"))
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("key file mode = %o, want 0600", perm)
		}
	})

	t.Run("size caps on file read and inline base64", func(t *testing.T) {
		big := make([]byte, 5*1024) // > 4 KiB inline limit
		if _, err := sb.WriteFile("big.bin", big, WriteOptions{}); err != nil {
			t.Fatal(err)
		}
		// File read with tighter cap fails with too_large.
		_, err := sb.ReadFile("big.bin", 1024)
		var te *ToolError
		if !errors.As(err, &te) || te.Code != CodeTooLarge {
			t.Errorf("ReadFile over cap = %v, want too_large", err)
		}
		// Inline base64 input over cap fails with too_large.
		_, _, err = sb.ReadInputBytes("", base64.StdEncoding.EncodeToString(big), 0)
		if !errors.As(err, &te) || te.Code != CodeTooLarge {
			t.Errorf("ReadInputBytes over inline cap = %v, want too_large", err)
		}
		// Inline output over cap fails with too_large.
		_, err = sb.WriteOutputBytes("", big, WriteOptions{})
		if !errors.As(err, &te) || te.Code != CodeTooLarge {
			t.Errorf("WriteOutputBytes over inline cap = %v, want too_large", err)
		}
	})

	t.Run("ResolveSecret direct, env, and file", func(t *testing.T) {
		t.Setenv("LU_TEST_SECRET", "from-env")
		if _, err := sb.WriteFile("pass.txt", []byte("from-file\n"), WriteOptions{Mode: 0o600}); err != nil {
			t.Fatal(err)
		}

		if got, err := sb.ResolveSecret("direct", "", ""); err != nil || got != "direct" {
			t.Errorf("direct = %q, %v", got, err)
		}
		if got, err := sb.ResolveSecret("", "LU_TEST_SECRET", ""); err != nil || got != "from-env" {
			t.Errorf("env = %q, %v", got, err)
		}
		if got, err := sb.ResolveSecret("", "", "pass.txt"); err != nil || got != "from-file" {
			t.Errorf("file = %q, %v", got, err)
		}
		if _, err := sb.ResolveSecret("a", "LU_TEST_SECRET", ""); err == nil {
			t.Error("expected error when both direct and env provided")
		}
		if _, err := sb.ResolveSecret("", "LU_UNSET_SECRET_XYZ", ""); err == nil {
			t.Error("expected error for unset env var")
		}
	})
}
