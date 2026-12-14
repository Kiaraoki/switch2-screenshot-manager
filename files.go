package gamesscreenshotmanager

import (
	"bytes"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

var ErrCopyFileDestinationExists = errors.New("copy destination exists")

type FileManager struct {
	config Config
	log    *slog.Logger
}

func NewFileManager(config Config) *FileManager {
	return &FileManager{
		config: config,
		log:    slog.Default().With("component", "file_manager"),
	}
}

// renameToNFC renames an entry to its NFC form. It goes through a temporary
// name, because a normalization-insensitive volume such as APFS resolves both
// forms to one file, and POSIX rename is a no-op in that case.
func renameToNFC(path, name, normalized string) error {
	oldPath := filepath.Join(path, name)
	newPath := filepath.Join(path, normalized)
	tempPath := filepath.Join(path, fmt.Sprintf(".nfc-%d-%s", os.Getpid(), normalized))

	if err := os.Rename(oldPath, tempPath); err != nil {
		return fmt.Errorf("failed to rename %s to a temporary name: %w", oldPath, err)
	}

	if err := os.Rename(tempPath, newPath); err != nil {
		if restoreErr := os.Rename(tempPath, oldPath); restoreErr != nil {
			return fmt.Errorf("failed to rename %s to %s, and %s is left behind: %w", oldPath, newPath, tempPath, err)
		}
		return fmt.Errorf("failed to rename %s to %s: %w", oldPath, newPath, err)
	}

	return nil
}

// adoptExistingDir returns the directory to use for path. Where a segment below
// base is missing, but a sibling holds the same name in another Unicode form,
// that sibling is renamed to its NFC name. An earlier run's directory is
// therefore reused, not duplicated beside it.
func (f *FileManager) adoptExistingDir(base, path string) string {
	base = filepath.Clean(base)
	path = filepath.Clean(path)

	if !strings.HasPrefix(path, base+string(filepath.Separator)) {
		return path
	}

	parent := f.adoptExistingDir(base, filepath.Dir(path))
	name := filepath.Base(path)
	path = filepath.Join(parent, name)

	if f.FileExists(path) {
		return path
	}

	items, err := os.ReadDir(parent)
	if err != nil {
		return path
	}

	for _, item := range items {
		if item.Name() == name || normalizeName(item.Name()) != name {
			continue
		}

		oldPath := filepath.Join(parent, item.Name())

		if f.config.DryRun {
			f.log.Info("rename to NFC form", slog.String("old_path", oldPath), slog.String("new_path", path))
			return oldPath
		}

		if err := renameToNFC(parent, item.Name(), name); err != nil {
			f.log.Error("failed to rename to NFC form", slog.String("path", oldPath), slog.String("err", err.Error()))
			return oldPath
		}

		f.log.Info("renamed to NFC form", slog.String("old_path", oldPath), slog.String("new_path", path))

		return path
	}

	return path
}

func (f *FileManager) FileExists(path string) bool {
	_, err := os.Stat(path)
	return !os.IsNotExist(err)
}

func (f *FileManager) copyFile(src, dst string) (int64, error) {
	sourceFileStat, err := os.Stat(src)
	if err != nil {
		return 0, fmt.Errorf("error getting source file stat: %w", err)
	}

	if !sourceFileStat.Mode().IsRegular() {
		return 0, fmt.Errorf("%s is not a regular file", src)
	}

	source, err := os.Open(src)
	if err != nil {
		return 0, fmt.Errorf("error opening source file: %w", err)
	}
	defer source.Close()

	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		return 0, ErrCopyFileDestinationExists
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return 0, fmt.Errorf("error creating destination directory: %w", err)
	}

	destination, err := os.Create(dst)
	if err != nil {
		return 0, fmt.Errorf("error creating destination file: %w", err)
	}

	nBytes, copyErr := io.Copy(destination, source)
	closeErr := destination.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return 0, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return 0, closeErr
	}

	return nBytes, nil
}

// copyFileAtomic writes src to dst through a temporary file in dst's directory,
// replacing dst if it already exists.
func (f *FileManager) copyFileAtomic(src, dst string) error {
	sourceStat, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("error getting source file stat: %w", err)
	}

	if !sourceStat.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}

	source, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("error opening source file: %w", err)
	}
	defer source.Close()

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("error creating destination directory: %w", err)
	}

	return f.WriteFile(dst, source)
}

// moveFile moves src to dst, creating parent directories if needed. It uses
// os.Rename first and falls back to an atomic copy-and-remove when moving across
// filesystem boundaries.
func (f *FileManager) moveFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("error creating destination directory: %w", err)
	}

	if err := os.Rename(src, dst); err == nil {
		return nil
	} else if _, statErr := os.Stat(dst); statErr == nil {
		return fmt.Errorf("destination already exists %s: %w", dst, err)
	}

	sourceStat, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("error getting source file stat: %w", err)
	}
	if !sourceStat.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}

	if err := f.copyFileAtomic(src, dst); err != nil {
		return err
	}

	destStat, err := os.Stat(dst)
	if err != nil {
		return fmt.Errorf("error verifying copied file %s: %w", dst, err)
	}
	if destStat.Size() != sourceStat.Size() {
		_ = os.Remove(dst)
		return fmt.Errorf("copied file size mismatch for %s: got %d, want %d", dst, destStat.Size(), sourceStat.Size())
	}

	if err := os.Remove(src); err != nil {
		return fmt.Errorf("error removing source file %s after copy: %w", src, err)
	}

	return nil
}

// filesEqualSHA1 reports whether two files on disk have identical size and SHA-1
// content. Size is checked first to avoid hashing large video files unnecessarily.
func filesEqualSHA1(pathA, pathB string) (bool, error) {
	infoA, err := os.Stat(pathA)
	if err != nil {
		return false, err
	}
	infoB, err := os.Stat(pathB)
	if err != nil {
		return false, err
	}

	if infoA.Size() != infoB.Size() {
		return false, nil
	}

	hashA, err := sha1File(pathA)
	if err != nil {
		return false, err
	}
	hashB, err := sha1File(pathB)
	if err != nil {
		return false, err
	}

	return bytes.Equal(hashA, hashB), nil
}

func sha1File(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	hasher := sha1.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return nil, err
	}

	return hasher.Sum(nil), nil
}

// WriteFile puts the data at path in one step. It writes a temporary file in
// the same directory and renames it, so a failure part way cannot leave a
// truncated file where a complete one was.
func (f *FileManager) WriteFile(path string, data io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("error creating parent directory: %w", err)
	}

	temp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("error creating temporary file: %w", err)
	}

	defer os.Remove(temp.Name())

	if _, err := io.Copy(temp, data); err != nil {
		temp.Close()
		return fmt.Errorf("error writing temporary file: %w", err)
	}

	if err := temp.Close(); err != nil {
		return fmt.Errorf("error closing temporary file: %w", err)
	}

	if err := os.Chmod(temp.Name(), 0o644); err != nil {
		return fmt.Errorf("error setting the file mode: %w", err)
	}

	if err := os.Rename(temp.Name(), path); err != nil {
		return fmt.Errorf("error moving the file into place: %w", err)
	}

	return nil
}

func (f *FileManager) WriteFileIfModified(path string, data []byte) error {
	_, err := f.WriteFileIfModifiedWithStatus(path, data)
	return err
}

// WriteFileIfModifiedWithStatus writes data to path only when its bytes differ
// from what is already on disk, reporting whether a write occurred.
func (f *FileManager) WriteFileIfModifiedWithStatus(path string, data []byte) (bool, error) {
	existingData, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("error reading existing file: %w", err)
	}

	if err == nil && bytes.Equal(existingData, data) {
		return false, nil
	}

	if err := f.WriteFile(path, bytes.NewReader(data)); err != nil {
		return false, err
	}

	return true, nil
}
