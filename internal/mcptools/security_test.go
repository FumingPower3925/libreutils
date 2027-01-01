package mcptools

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/FumingPower3925/libreutils/internal/mcp"
)

func TestFileIOSecurityAndSecrets(t *testing.T) {
	rootDir := t.TempDir()
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "outside.txt")
	if err := os.WriteFile(outsideFile, []byte("secret-outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(rootDir, "link_out.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	sb, err := mcp.OpenSandbox(rootDir, 1, 8) // 1 MiB max input, 8 KiB inline
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sb.Close() }()

	reg, err := BuildTools(sb, Config{Mode: ModeFull})
	if err != nil {
		t.Fatal(err)
	}
	srv := mcp.NewServer(mcp.ServerOptions{Version: "test"}, reg)

	call := func(tool string, args map[string]any) (bool, map[string]any) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": tool, "arguments": args},
		})
		raw := srv.ProcessMessage(t.Context(), b)
		var resp mcp.Response
		if err := json.Unmarshal(raw, &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Error != nil {
			t.Fatalf("%s RPC error: %+v", tool, resp.Error)
		}
		resMap, _ := resp.Result.(map[string]any)
		isErr, _ := resMap["isError"].(bool)
		sc, _ := resMap["structuredContent"].(map[string]any)
		return isErr, sc
	}

	getCode := func(sc map[string]any) string {
		e, _ := sc["error"].(map[string]any)
		c, _ := e["code"].(string)
		return c
	}

	t.Run("traversal, absolute path, and symlink escape blocked in tools", func(t *testing.T) {
		for _, p := range []string{"../outside.txt", outsideFile, "link_out.txt"} {
			isErr, sc := call("checksum_generator", map[string]any{
				"operation":  "hash",
				"input_path": p,
			})
			if !isErr || getCode(sc) != mcp.CodePathDenied {
				t.Errorf("checksum_generator(%q): isErr=%v code=%q, want path_denied", p, isErr, getCode(sc))
			}
		}
	})

	t.Run("SSH keygen writes 0600 private key and omits it from response by default", func(t *testing.T) {
		isErr, sc := call("ssh_keygen", map[string]any{
			"operation":   "generate",
			"algorithm":   "ed25519",
			"output_path": "keys/id_ed25519",
			"create_dirs": true,
		})
		if isErr {
			t.Fatalf("ssh_keygen failed: %+v", sc)
		}
		if _, leaked := sc["private_key"]; leaked {
			t.Error("ssh_keygen leaked private_key inline without inline_private:true")
		}
		info, err := os.Stat(filepath.Join(rootDir, "keys", "id_ed25519"))
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("SSH private key permissions = %o, want 0600", perm)
		}

		// Refuses overwrite without overwrite:true.
		isErr, sc = call("ssh_keygen", map[string]any{
			"operation":   "generate",
			"algorithm":   "ed25519",
			"output_path": "keys/id_ed25519",
		})
		if !isErr || getCode(sc) != mcp.CodeExists {
			t.Errorf("duplicate write without overwrite: isErr=%v code=%q, want exists", isErr, getCode(sc))
		}
	})

	t.Run("password_env and password_file across encryption, JWT, and password-hasher", func(t *testing.T) {
		t.Setenv("LU_MCP_TEST_PW", "env-secret-value")
		if _, err := sb.WriteFile("pw.secret", []byte("file-secret-value\n"), mcp.WriteOptions{Mode: 0o600}); err != nil {
			t.Fatal(err)
		}

		// Encryption roundtrip using password_env then password_file.
		isErr, encSC := call("encryption_decryption", map[string]any{
			"operation":    "encrypt",
			"text":         "classified",
			"password_env": "LU_MCP_TEST_PW",
			"kdf":          "pbkdf2-sha256",
		})
		if isErr {
			t.Fatalf("encrypt with password_env failed: %+v", encSC)
		}
		ct, _ := encSC["ciphertext"].(string)
		isErr, decSC := call("encryption_decryption", map[string]any{
			"operation":    "decrypt",
			"text":         ct,
			"password_env": "LU_MCP_TEST_PW",
		})
		if isErr || decSC["plaintext"] != "classified" {
			t.Fatalf("decrypt with password_env = isErr=%v %+v", isErr, decSC)
		}

		// JWT sign & verify using password_file.
		isErr, signSC := call("jwt_inspector", map[string]any{
			"operation":     "sign",
			"algorithm":     "HS256",
			"payload":       `{"sub":"alice"}`,
			"password_file": "pw.secret",
		})
		if isErr {
			t.Fatalf("jwt sign with password_file failed: %+v", signSC)
		}
		tok, _ := signSC["token"].(string)
		isErr, verSC := call("jwt_inspector", map[string]any{
			"operation":     "verify",
			"token":         tok,
			"password_file": "pw.secret",
		})
		if isErr || verSC["valid"] != true {
			t.Fatalf("jwt verify with password_file = isErr=%v %+v", isErr, verSC)
		}

		// Password hasher hash & verify using password_env.
		isErr, hashSC := call("password_hasher", map[string]any{
			"operation":    "hash",
			"algorithm":    "bcrypt",
			"bcrypt_cost":  4,
			"password_env": "LU_MCP_TEST_PW",
		})
		if isErr {
			t.Fatalf("password_hasher hash failed: %+v", hashSC)
		}
		h, _ := hashSC["hash"].(string)
		isErr, pvSC := call("password_hasher", map[string]any{
			"operation":    "verify",
			"hash":         h,
			"password_env": "LU_MCP_TEST_PW",
		})
		if isErr || pvSC["matched"] != true {
			t.Fatalf("password_hasher verify = isErr=%v %+v", isErr, pvSC)
		}
	})

	t.Run("hostile traversal zip archive cannot escape root", func(t *testing.T) {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, err := zw.Create("../../escaped.txt")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("evil"))
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := sb.WriteFile("hostile.zip", buf.Bytes(), mcp.WriteOptions{Overwrite: true}); err != nil {
			t.Fatal(err)
		}

		// ExtractAll must NOT write anything outside rootDir.
		isErr, sc := call("archive_manager", map[string]any{
			"operation":  "extract_all",
			"input_path": "hostile.zip",
			"output_dir": "extracted",
		})
		if _, err := os.Stat(filepath.Join(filepath.Dir(rootDir), "escaped.txt")); err == nil {
			t.Fatal("hostile zip escaped root directory!")
		}
		// Either skipped cleanly with 0 files extracted or rejected with error.
		if !isErr {
			if count, _ := sc["count"].(float64); count != 0 {
				t.Errorf("hostile traversal entry was extracted: %+v", sc)
			}
		}
	})

	t.Run("archive extract_one enforces max-input-mb against zip bomb", func(t *testing.T) {
		// 2 MiB of zeros compresses to ~2 KiB inside a ZIP, exceeding the 1 MiB sandbox cap.
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, err := zw.Create("bomb.bin")
		if err != nil {
			t.Fatal(err)
		}
		zeros := make([]byte, 2<<20)
		if _, err := w.Write(zeros); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := sb.WriteFile("bomb.zip", buf.Bytes(), mcp.WriteOptions{Overwrite: true}); err != nil {
			t.Fatal(err)
		}

		isErr, sc := call("archive_manager", map[string]any{
			"operation":   "extract_one",
			"input_path":  "bomb.zip",
			"entry_name":  "bomb.bin",
			"output_path": "bomb.out",
		})
		if !isErr || getCode(sc) != mcp.CodeTooLarge {
			t.Errorf("extract_one zip bomb: isErr=%v code=%q (%+v), want too_large", isErr, getCode(sc), sc)
		}
		if _, err := os.Stat(filepath.Join(rootDir, "bomb.out")); err == nil {
			t.Error("extract_one wrote bomb.out despite exceeding max-input-mb")
		}
	})
}
