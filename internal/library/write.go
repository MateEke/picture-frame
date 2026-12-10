package library

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"strings"
)

const tmpSuffix = ".tmp"

// WriteFile writes name in root through a temp file that is synced before the rename,
// and the directory after it, so a power cut leaves the old file or the whole new one.
func WriteFile(root *os.Root, name string, write func(io.Writer) error) error {
	tmp := name + tmpSuffix
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("library: create %s: %w", name, err)
	}
	err = write(f)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = root.Rename(tmp, name)
	}
	if err != nil {
		_ = root.Remove(tmp)
		return fmt.Errorf("library: write %s: %w", name, err)
	}
	dir, err := root.Open(".")
	if err != nil {
		return fmt.Errorf("library: sync dir for %s: %w", name, err)
	}
	if err := errors.Join(dir.Sync(), dir.Close()); err != nil {
		return fmt.Errorf("library: sync dir for %s: %w", name, err)
	}
	return nil
}

// RemoveTempFiles deletes temp files a crash left behind mid-WriteFile.
func RemoveTempFiles(log *slog.Logger, root *os.Root) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		log.Warn("library: temp cleanup failed", "err", err)
		return
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), tmpSuffix) {
			if err := root.Remove(e.Name()); err != nil {
				log.Warn("library: remove temp file failed", "name", e.Name(), "err", err)
			}
		}
	}
}
