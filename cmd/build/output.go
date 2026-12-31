package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/FumingPower3925/libreutils/internal/site"
)

// sentinel is the file that marks a directory as made by this tool. A
// directory that holds it may be replaced without asking.
const sentinel = ".libreutils-build"

// sentinelText is constant, so that two builds are the same byte for byte.
const sentinelText = "This directory was made by the LibreUtils build (go run ./cmd/build).\n" +
	"The next build replaces everything in it.\n"

// checkOutput decides whether a new site may take the place of dir, and
// returns the absolute path of the directory that will be replaced.
//
// Replacing means deleting what is there, so:
//
//   - the root of the file system, the directory the build runs in and the
//     directories above it are never replaced;
//   - a directory that holds a Go module or a repository is never replaced;
//   - a directory that is not empty is replaced only if a previous build
//     left its mark in it, or if force is set.
//
// A directory that does not exist yet is always fine.
func checkOutput(dir string, force bool) (string, error) {
	if dir == "" {
		return "", errors.New("the output directory has no name")
	}
	target, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(target)
	if errors.Is(err, fs.ErrNotExist) {
		return target, nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", target)
	}
	// Follow links, so that the directory is replaced and not a link to it.
	if target, err = filepath.EvalSymlinks(target); err != nil {
		return "", err
	}

	if filepath.Dir(target) == target {
		return "", fmt.Errorf("%s is the root of the file system; it cannot be the output directory", target)
	}
	inside, err := holdsWorkingDirectory(info)
	if err != nil {
		return "", err
	}
	if inside {
		return "", fmt.Errorf("%s holds the directory the build is running in; it cannot be the output directory", target)
	}
	for _, name := range []string{"go.mod", ".git"} {
		if _, err := os.Lstat(filepath.Join(target, name)); err == nil {
			return "", fmt.Errorf("%s holds %s, so it looks like a source tree; it cannot be the output directory", target, name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}

	entries, err := os.ReadDir(target)
	if err != nil {
		return "", err
	}
	if len(entries) == 0 || force {
		return target, nil
	}
	if mark, err := os.Lstat(filepath.Join(target, sentinel)); err == nil && mark.Mode().IsRegular() {
		return target, nil
	}
	return "", fmt.Errorf("%s is not empty and was not made by this tool (it has no %s file); "+
		"choose another directory, or pass -force to delete what is in it", target, sentinel)
}

// holdsWorkingDirectory reports whether the directory described by info is
// the working directory or one of the directories above it.
func holdsWorkingDirectory(info fs.FileInfo) (bool, error) {
	dir, err := os.Getwd()
	if err != nil {
		return false, err
	}
	for {
		if other, err := os.Stat(dir); err == nil && os.SameFile(info, other) {
			return true, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false, nil
		}
		dir = parent
	}
}

// replaceOutput writes the site to dir, replacing what was there. The site
// is written to a new directory next to dir first and moved into place at
// the end, so that dir always holds a complete site: the previous one until
// the last moment, the new one from then on. If anything fails, the previous
// site stays.
func replaceOutput(dir string, force bool, files []site.File) (err error) {
	target, err := checkOutput(dir, force)
	if err != nil {
		return err
	}
	parent, name := filepath.Dir(target), filepath.Base(target)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}

	staging, err := os.MkdirTemp(parent, name+".tmp-")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(staging)
		}
	}()
	// A temporary directory is private to its owner; a site is not.
	if err := os.Chmod(staging, 0o755); err != nil {
		return err
	}
	if err := writeFiles(staging, files); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(staging, sentinel), []byte(sentinelText), 0o644); err != nil {
		return err
	}
	return swap(staging, target)
}

// writeFiles writes the files below dir, and nowhere else.
func writeFiles(dir string, files []site.File) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, file := range files {
		if file.Path == sentinel {
			return fmt.Errorf("the site has a file named %s, which the build reserves", sentinel)
		}
		// Paths in a site use forward slashes; so does os.Root.
		if folder := path.Dir(file.Path); folder != "." {
			if err := root.MkdirAll(folder, 0o755); err != nil {
				return err
			}
		}
		if err := root.WriteFile(file.Path, file.Data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// swap moves staging to target. What was at target is moved aside first, put
// back if the move fails, and deleted once the move has worked.
func swap(staging, target string) error {
	if _, err := os.Lstat(target); errors.Is(err, fs.ErrNotExist) {
		return os.Rename(staging, target)
	} else if err != nil {
		return err
	}

	// The previous site waits inside a new directory, where its name cannot
	// clash with anything.
	holding, err := os.MkdirTemp(filepath.Dir(target), filepath.Base(target)+".old-")
	if err != nil {
		return err
	}
	previous := filepath.Join(holding, "site")
	if err := os.Rename(target, previous); err != nil {
		os.Remove(holding)
		return fmt.Errorf("moving the previous site out of the way: %w", err)
	}
	if err := os.Rename(staging, target); err != nil {
		if restoreErr := os.Rename(previous, target); restoreErr != nil {
			return fmt.Errorf("%w; the previous site could not be put back and is now in %s: %w", err, previous, restoreErr)
		}
		os.Remove(holding)
		return err
	}
	if err := os.RemoveAll(holding); err != nil {
		return fmt.Errorf("the new site is in place, but the previous one could not be deleted from %s: %w", holding, err)
	}
	return nil
}
