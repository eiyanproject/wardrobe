package photo

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var (
	ErrDiskFull = errors.New("the disk is nearly full")
	errName     = errors.New("not a plain file name")
)

// fullAt leaves room for the database to keep working.
const fullAt = 0.90

const partial = ".part-"

// Files is the photo folder.
type Files struct {
	Dir  string
	Free func(dir string) (usedShare float64, err error) // DiskUsed outside tests
}

// DiskUsed is the share of the disk under dir that is taken, 0 to 1.
func DiskUsed(dir string) (float64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return 0, err
	}
	if s.Blocks == 0 {
		return 0, nil
	}
	return 1 - float64(s.Bavail)/float64(s.Blocks), nil
}

func (f Files) path(name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", errName
	}
	return filepath.Join(f.Dir, name), nil
}

// Save writes to a temporary name and renames, so a file with the final name
// is always complete.
func (f Files) Save(name string, b []byte) error {
	to, err := f.path(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(f.Dir, 0o750); err != nil {
		return err
	}
	used, err := f.Free(f.Dir)
	if err != nil {
		return err
	}
	if used >= fullAt {
		return ErrDiskFull
	}
	tmp, err := os.CreateTemp(f.Dir, partial+"*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // after the rename there is nothing to remove
	_, err = tmp.Write(b)
	if err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(tmp.Name(), to)
	}
	if errors.Is(err, syscall.ENOSPC) {
		return ErrDiskFull
	}
	return err
}

func (f Files) Open(name string) (*os.File, error) {
	p, err := f.path(name)
	if err != nil {
		return nil, err
	}
	return os.Open(p)
}

// Remove deletes a file; one that is already gone is fine.
func (f Files) Remove(name string) error {
	p, err := f.path(name)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Before lists the files last written before t, unfinished ones included.
func (f Files) Before(t time.Time) ([]string, error) {
	entries, err := os.ReadDir(f.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var out []string
	for _, e := range entries {
		if i, err := e.Info(); err == nil && !e.IsDir() && i.ModTime().Before(t) {
			out = append(out, e.Name())
		}
	}
	return out, err
}

// Bytes is the size of all photos together.
func (f Files) Bytes() (total int64, err error) {
	entries, err := os.ReadDir(f.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	for _, e := range entries {
		if i, err := e.Info(); err == nil && !e.IsDir() {
			total += i.Size()
		}
	}
	return total, err
}
