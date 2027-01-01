package mcp

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	// DefaultMaxInputMB is the default global maximum input file size in MiB.
	DefaultMaxInputMB = 256
	// DefaultInlineMaxKB is the default inline base64 payload cap in KiB.
	DefaultInlineMaxKB = 64
	// maxSecretFileBytes bounds password_file reads.
	maxSecretFileBytes = 64 << 10
)

// WriteOptions controls sandboxed file writes.
type WriteOptions struct {
	Overwrite  bool
	CreateDirs bool
	Mode       os.FileMode
}

// FileWriteResult describes a file written inside the sandbox.
type FileWriteResult struct {
	Path   string `json:"path"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// Sandbox confines all file reads and writes to a single root directory via
// os.Root so path traversal, absolute paths, and symlinks escaping the root are
// blocked by construction.
type Sandbox struct {
	RootDir        string
	MaxInputBytes  int64
	InlineMaxBytes int64
	root           *os.Root
}

// OpenSandbox opens rootDir using os.OpenRoot and enforces the configured byte
// ceilings.
func OpenSandbox(rootDir string, maxInputMB, inlineMaxKB int) (*Sandbox, error) {
	if rootDir == "" {
		var err error
		rootDir, err = os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("resolving working directory: %w", err)
		}
	}
	abs, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, fmt.Errorf("resolving root directory: %w", err)
	}
	r, err := os.OpenRoot(abs)
	if err != nil {
		return nil, fmt.Errorf("opening root %q: %w", abs, err)
	}
	if maxInputMB <= 0 {
		maxInputMB = DefaultMaxInputMB
	}
	if inlineMaxKB <= 0 {
		inlineMaxKB = DefaultInlineMaxKB
	}
	return &Sandbox{
		RootDir:        abs,
		MaxInputBytes:  int64(maxInputMB) << 20,
		InlineMaxBytes: int64(inlineMaxKB) << 10,
		root:           r,
	}, nil
}

// Close releases the underlying os.Root handle.
func (s *Sandbox) Close() error {
	if s == nil || s.root == nil {
		return nil
	}
	return s.root.Close()
}

// CleanRelPath validates and normalizes a user-supplied relative path for use
// with os.Root. It rejects empty paths, NUL bytes, absolute paths, Windows
// volume prefixes, backslashes, and ".." traversal components.
func (s *Sandbox) CleanRelPath(raw string) (string, error) {
	if raw == "" {
		return "", ErrPathDenied("path must not be empty")
	}
	if strings.ContainsRune(raw, '\x00') {
		return "", ErrPathDenied("path contains NUL byte")
	}
	if strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "\\") || filepath.IsAbs(raw) {
		return "", ErrPathDenied(fmt.Sprintf("absolute path %q is not allowed; use a path relative to root", raw))
	}
	if strings.Contains(raw, "\\") {
		return "", ErrPathDenied(fmt.Sprintf("backslashes are not allowed in path %q", raw))
	}
	if len(raw) >= 2 && raw[1] == ':' && ((raw[0] >= 'a' && raw[0] <= 'z') || (raw[0] >= 'A' && raw[0] <= 'Z')) {
		return "", ErrPathDenied(fmt.Sprintf("drive-qualified path %q is not allowed", raw))
	}
	cleaned := path.Clean(raw)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || !fs.ValidPath(cleaned) || !filepath.IsLocal(filepath.FromSlash(cleaned)) {
		return "", ErrPathDenied(fmt.Sprintf("path %q escapes root directory", raw))
	}
	return cleaned, nil
}

// OpenRead opens a regular file inside the sandbox for streaming reads and
// returns the open file and its size in bytes. Non-regular files (directories,
// FIFOs, sockets, devices) are rejected before opening so a named pipe cannot
// block the server.
func (s *Sandbox) OpenRead(relPath string) (*os.File, int64, error) {
	clean, err := s.CleanRelPath(relPath)
	if err != nil {
		return nil, 0, err
	}
	preInfo, err := s.root.Stat(clean)
	if err != nil {
		return nil, 0, classifyRootError(clean, err)
	}
	if !preInfo.Mode().IsRegular() {
		return nil, 0, ErrInvalidInput(fmt.Sprintf("%q is not a regular file", clean))
	}
	f, err := s.root.Open(clean)
	if err != nil {
		return nil, 0, classifyRootError(clean, err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, classifyRootError(clean, err)
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, 0, ErrInvalidInput(fmt.Sprintf("%q is not a regular file", clean))
	}
	return f, info.Size(), nil
}

// ReadFile reads a file inside the sandbox while enforcing maxBytes (and the
// global MaxInputBytes ceiling).
func (s *Sandbox) ReadFile(relPath string, maxBytes int64) ([]byte, error) {
	limit := s.MaxInputBytes
	if maxBytes > 0 && maxBytes < limit {
		limit = maxBytes
	}
	f, size, err := s.OpenRead(relPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	if size > limit {
		return nil, ErrTooLarge(fmt.Sprintf("file %q is %d bytes, exceeding the %d byte limit", relPath, size, limit))
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, ErrInvalidInput(fmt.Sprintf("reading %q: %v", relPath, err))
	}
	if int64(len(data)) > limit {
		return nil, ErrTooLarge(fmt.Sprintf("file %q exceeds the %d byte limit", relPath, limit))
	}
	return data, nil
}

// WriteFile atomically writes data to relPath inside the sandbox. It refuses to
// overwrite an existing file unless opts.Overwrite is true.
func (s *Sandbox) WriteFile(relPath string, data []byte, opts WriteOptions) (FileWriteResult, error) {
	clean, err := s.CleanRelPath(relPath)
	if err != nil {
		return FileWriteResult{}, err
	}
	mode := opts.Mode
	if mode == 0 {
		mode = 0o644
	}
	parent := path.Dir(clean)
	if parent != "." {
		if opts.CreateDirs {
			if err := s.root.MkdirAll(parent, 0o755); err != nil {
				return FileWriteResult{}, classifyRootError(parent, err)
			}
		} else {
			info, err := s.root.Stat(parent)
			if err != nil {
				return FileWriteResult{}, classifyRootError(parent, err)
			}
			if !info.IsDir() {
				return FileWriteResult{}, ErrInvalidInput(fmt.Sprintf("parent %q is not a directory", parent))
			}
		}
	}

	if !opts.Overwrite {
		if _, err := s.root.Lstat(clean); err == nil {
			return FileWriteResult{}, ErrExists(fmt.Sprintf("output file %q already exists (pass overwrite: true to replace)", clean))
		} else if !errors.Is(err, os.ErrNotExist) {
			return FileWriteResult{}, classifyRootError(clean, err)
		}
	}

	tmpName, err := tempSiblingPath(clean)
	if err != nil {
		return FileWriteResult{}, ErrInternal(fmt.Sprintf("creating temp file name: %v", err))
	}
	f, err := s.root.OpenFile(tmpName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return FileWriteResult{}, classifyRootError(tmpName, err)
	}

	cleanup := true
	defer func() {
		if cleanup {
			_ = s.root.Remove(tmpName)
		}
	}()

	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return FileWriteResult{}, ErrInternal(fmt.Sprintf("writing %q: %v", clean, err))
	}
	if err := f.Close(); err != nil {
		return FileWriteResult{}, ErrInternal(fmt.Sprintf("closing %q: %v", clean, err))
	}

	if opts.Overwrite {
		if err := s.root.Rename(tmpName, clean); err != nil {
			return FileWriteResult{}, classifyRootError(clean, err)
		}
		cleanup = false
	} else {
		// Link + Remove avoids TOCTOU overwrite races on filesystems supporting hard links.
		if err := s.root.Link(tmpName, clean); err != nil {
			if errors.Is(err, os.ErrExist) {
				return FileWriteResult{}, ErrExists(fmt.Sprintf("output file %q already exists (pass overwrite: true to replace)", clean))
			}
			// Fallback for filesystems without hard links: re-check then rename.
			if _, statErr := s.root.Lstat(clean); statErr == nil {
				return FileWriteResult{}, ErrExists(fmt.Sprintf("output file %q already exists (pass overwrite: true to replace)", clean))
			}
			if renErr := s.root.Rename(tmpName, clean); renErr != nil {
				return FileWriteResult{}, classifyRootError(clean, renErr)
			}
			cleanup = false
		} else {
			_ = s.root.Remove(tmpName)
			cleanup = false
		}
	}

	sum := sha256.Sum256(data)
	return FileWriteResult{
		Path:   clean,
		Bytes:  len(data),
		SHA256: hex.EncodeToString(sum[:]),
	}, nil
}

// ReadInputBytes reads binary input from either inputPath (relative to root) or
// inputBase64 (capped at InlineMaxBytes). Exactly one must be provided.
func (s *Sandbox) ReadInputBytes(inputPath, inputBase64 string, maxBytes int64) ([]byte, string, error) {
	if inputPath != "" && inputBase64 != "" {
		return nil, "", ErrInvalidInput("provide either input_path or input_base64, not both")
	}
	if inputPath == "" && inputBase64 == "" {
		return nil, "", ErrInvalidInput("either input_path or input_base64 is required")
	}
	if inputPath != "" {
		data, err := s.ReadFile(inputPath, maxBytes)
		if err != nil {
			return nil, "", err
		}
		return data, path.Base(inputPath), nil
	}

	// Base64 inline input is capped at InlineMaxBytes (decoded size).
	trimmed := strings.TrimSpace(inputBase64)
	if int64(base64.StdEncoding.DecodedLen(len(trimmed))) > s.InlineMaxBytes+3 {
		return nil, "", ErrTooLarge(fmt.Sprintf("inline base64 input exceeds %d KiB limit; write to a file and pass input_path instead", s.InlineMaxBytes>>10))
	}
	data, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		// Accept raw standard base64 without padding as a convenience.
		data, err = base64.RawStdEncoding.DecodeString(trimmed)
		if err != nil {
			return nil, "", ErrInvalidInput("invalid input_base64: " + err.Error())
		}
	}
	if int64(len(data)) > s.InlineMaxBytes {
		return nil, "", ErrTooLarge(fmt.Sprintf("inline base64 input is %d bytes, exceeding %d KiB limit; pass input_path instead", len(data), s.InlineMaxBytes>>10))
	}
	if maxBytes > 0 && int64(len(data)) > maxBytes {
		return nil, "", ErrTooLarge(fmt.Sprintf("input is %d bytes, exceeding %d byte limit", len(data), maxBytes))
	}
	return data, "input", nil
}

// WriteOutputBytes writes data to outputPath if provided, or returns inline
// base64 when len(data) <= InlineMaxBytes. If outputPath is empty and data
// exceeds InlineMaxBytes, it returns ErrTooLarge instructing the caller to
// supply output_path.
func (s *Sandbox) WriteOutputBytes(outputPath string, data []byte, opts WriteOptions) (map[string]any, error) {
	if outputPath != "" {
		res, err := s.WriteFile(outputPath, data, opts)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"path":   res.Path,
			"bytes":  res.Bytes,
			"sha256": res.SHA256,
		}, nil
	}
	if int64(len(data)) > s.InlineMaxBytes {
		return nil, ErrTooLarge(fmt.Sprintf("output is %d bytes, exceeding inline limit of %d KiB; pass output_path to write it to a file", len(data), s.InlineMaxBytes>>10))
	}
	sum := sha256.Sum256(data)
	return map[string]any{
		"base64": base64.StdEncoding.EncodeToString(data),
		"bytes":  len(data),
		"sha256": hex.EncodeToString(sum[:]),
	}, nil
}

// ResolveSecret resolves a secret from one of direct, envVar (environment
// variable name), or filePath (sandbox-relative file). At most one source may
// be supplied.
func (s *Sandbox) ResolveSecret(direct, envVar, filePath string) (string, error) {
	count := 0
	if direct != "" {
		count++
	}
	if envVar != "" {
		count++
	}
	if filePath != "" {
		count++
	}
	if count == 0 {
		return "", ErrInvalidInput("a secret is required via password, password_env, or password_file")
	}
	if count > 1 {
		return "", ErrInvalidInput("provide only one of password, password_env, or password_file")
	}
	if direct != "" {
		return direct, nil
	}
	if envVar != "" {
		val, ok := os.LookupEnv(envVar)
		if !ok || val == "" {
			return "", ErrInvalidInput(fmt.Sprintf("environment variable %q is not set or empty", envVar))
		}
		return val, nil
	}
	data, err := s.ReadFile(filePath, maxSecretFileBytes)
	if err != nil {
		return "", err
	}
	val := strings.TrimSuffix(string(data), "\n")
	val = strings.TrimSuffix(val, "\r")
	if val == "" {
		return "", ErrInvalidInput(fmt.Sprintf("secret file %q is empty", filePath))
	}
	return val, nil
}

func tempSiblingPath(clean string) (string, error) {
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", err
	}
	base := ".libreutils-tmp-" + hex.EncodeToString(rnd[:])
	dir := path.Dir(clean)
	if dir == "." {
		return base, nil
	}
	return path.Join(dir, base), nil
}

func classifyRootError(clean string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return ErrInvalidInput(fmt.Sprintf("file not found: %q", clean))
	}
	if errors.Is(err, os.ErrPermission) {
		return ErrPathDenied(fmt.Sprintf("permission denied: %q", clean))
	}
	msg := err.Error()
	if strings.Contains(msg, "escapes from parent") || strings.Contains(msg, "outside root") || strings.Contains(msg, "path escapes") {
		return ErrPathDenied(fmt.Sprintf("path %q escapes root directory", clean))
	}
	return ErrPathDenied(fmt.Sprintf("cannot access %q: %v", clean, err))
}
