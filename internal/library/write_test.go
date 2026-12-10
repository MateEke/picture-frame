package library_test

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MateEke/picture-frame/internal/library"
)

func writeString(s string) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := io.WriteString(w, s)
		return err
	}
}

func readFile(t *testing.T, root *os.Root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root.Name(), name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWriteFileReplacesExisting(t *testing.T) {
	root, _ := setup(t)
	if err := library.WriteFile(root, "x.jpg", writeString("old")); err != nil {
		t.Fatal(err)
	}
	if err := library.WriteFile(root, "x.jpg", writeString("new")); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, root, "x.jpg"); got != "new" {
		t.Errorf("content = %q, want new", got)
	}
	if got := names(t, root); !slices.Equal(got, []string{"x.jpg"}) {
		t.Errorf("files = %v, want only x.jpg", got)
	}
}

func TestWriteFileFailureKeepsOldFile(t *testing.T) {
	root, _ := setup(t)
	if err := library.WriteFile(root, "x.jpg", writeString("old")); err != nil {
		t.Fatal(err)
	}
	err := library.WriteFile(root, "x.jpg", func(w io.Writer) error {
		_, _ = io.WriteString(w, "par")
		return errors.New("upload cut off")
	})
	if err == nil || !strings.Contains(err.Error(), "upload cut off") {
		t.Fatalf("err = %v, want the write error", err)
	}
	if got := readFile(t, root, "x.jpg"); got != "old" {
		t.Errorf("content = %q, want old", got)
	}
	if got := names(t, root); !slices.Equal(got, []string{"x.jpg"}) {
		t.Errorf("files = %v, want no temp file left", got)
	}
}

func TestWriteFileCreateError(t *testing.T) {
	root, _ := setup(t)
	_ = root.Close()
	if err := library.WriteFile(root, "x.jpg", writeString("data")); err == nil {
		t.Fatal("want an error from a closed root")
	}
}

func TestRemoveTempFiles(t *testing.T) {
	root, _ := setup(t)
	for _, n := range []string{"a.tmp", "x.jpg.tmp", "keep.jpg", ".order.json"} {
		if err := os.WriteFile(filepath.Join(root.Name(), n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := root.Mkdir("d.tmp", 0o750); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	library.RemoveTempFiles(slog.New(slog.NewTextHandler(&logs, nil)), root)

	if got, want := names(t, root), []string{".order.json", "d.tmp", "keep.jpg"}; !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
	if logs.Len() > 0 {
		t.Errorf("unexpected log: %s", logs.String())
	}
}

func TestRemoveTempFilesWarnsOnClosedRoot(t *testing.T) {
	root, _ := setup(t)
	_ = root.Close()
	var logs bytes.Buffer
	library.RemoveTempFiles(slog.New(slog.NewTextHandler(&logs, nil)), root)
	if !strings.Contains(logs.String(), "temp cleanup failed") {
		t.Errorf("log = %q, want a cleanup warning", logs.String())
	}
}
