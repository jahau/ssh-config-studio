package fsys

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWindowsPaths(t *testing.T) {
	w := Windows
	for in, want := range map[string]string{
		`C:\Users\ann\.ssh\..\x`: `C:\Users\ann\x`,
		`c:/Users//ann/.ssh/`:    `c:\Users\ann\.ssh`,
		`C:\..\..\x`:             `C:\x`,
		`a\.\b`:                  `a\b`,
	} {
		if got := w.Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
	for _, p := range []string{`\\server\share\key`, `//server/share`, `\\?\UNC\server\share`, `\\.\pipe\x`, `/\server\x`} {
		if !w.IsNetwork(p) {
			t.Errorf("%q must count as a network path", p)
		}
	}
	if w.IsNetwork(`C:\x`) || Posix.IsNetwork("//tmp") {
		t.Error("local paths count as network paths")
	}
	if !w.IsAbs(`D:/x`) || !w.IsAbs(`\x`) || w.IsAbs(`x\y`) || Posix.IsAbs(`C:\x`) {
		t.Error("IsAbs is wrong")
	}
	if w.Key(`C:\Users\Ann`) != w.Key(`c:/users/ann/`) {
		t.Error("Windows paths are not case sensitive")
	}
	if w.Base(`C:\a\b.txt`) != "b.txt" || w.Dir(`C:\a\b.txt`) != `C:\a` || w.Join(`C:\a`, "b/c") != `C:\a\b\c` {
		t.Error("Base, Dir or Join is wrong")
	}
}

// countingReader records how much was read.
type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func TestKeyIsNotReadBeyondItsHeader(t *testing.T) {
	pem := func(kind string) string { return "-----BEGIN " + kind + "PRIVATE KEY-----" }
	for _, header := range []string{pem("OPENSSH "), pem("RSA "), pem("EC "), "\xef\xbb\xbf" + pem(""), "PuTTY-User-Key-File-3: ssh-ed25519"} {
		c := &countingReader{r: strings.NewReader(header + "\nMADE-UP-KEY-DATA")}
		data, err := ReadGuarded(c, 1<<20)
		if !errors.Is(err, ErrKeyMaterial) || data != nil {
			t.Errorf("%q: got %q, %v", header, data, err)
		}
		if c.n > len(header) {
			t.Errorf("%q: read %d bytes, which is beyond the header", header, c.n)
		}
	}
}

func TestReadLimits(t *testing.T) {
	if d, err := ReadGuarded(strings.NewReader("Host a"), 6); err != nil || string(d) != "Host a" {
		t.Errorf("got %q, %v", d, err)
	}
	if _, err := ReadGuarded(strings.NewReader(strings.Repeat("x", 101)), 100); !errors.Is(err, ErrTooLarge) {
		t.Errorf("got %v", err)
	}
	if d, err := ReadGuarded(strings.NewReader(""), 6); err != nil || len(d) != 0 {
		t.Errorf("got %q, %v", d, err)
	}
}

func TestOS(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config")
	if err := os.WriteFile(file, []byte("Host a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	disk := OS{}
	if _, err := disk.ReadConfig(dir, 100); !errors.Is(err, ErrNotRegular) {
		t.Errorf("a folder was read: %v", err)
	}
	if _, err := disk.ReadConfig(file, 3); !errors.Is(err, ErrTooLarge) {
		t.Errorf("got %v", err)
	}
	if d, err := disk.ReadConfig(file, 100); err != nil || string(d) != "Host a\n" {
		t.Errorf("got %q, %v", d, err)
	}
	if names, more, err := disk.ReadDir(dir, 0); err != nil || !more || len(names) != 0 {
		t.Errorf("got %v %v %v", names, more, err)
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(dir, "link")
		if err := os.Symlink(file, link); err != nil {
			t.Fatal(err)
		}
		if disk.Canonical(link) != disk.Canonical(file) {
			t.Error("a symbolic link is not recognized as the same file")
		}
	}
}
