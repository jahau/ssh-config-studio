package fsys

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

var (
	// ErrKeyMaterial means that the file looks like a key. Reading stopped before the key data.
	ErrKeyMaterial = errors.New("looks like a key file, so it was not read")
	// ErrTooLarge means that the file is larger than the limit for configuration files.
	ErrTooLarge = errors.New("larger than the size limit for configuration files")
	// ErrNotRegular means that the path is a folder, a pipe, a socket or a device.
	ErrNotRegular = errors.New("not a regular file")
)

// Info is the metadata the application uses. It never includes file contents.
type Info struct {
	Dir     bool
	Regular bool
	Mode    fs.FileMode
}

// FS is what the parser and the checks may do with the file system.
type FS interface {
	// Stat follows symbolic links. It does not open the file.
	Stat(path string) (Info, error)
	// ReadDir returns at most max names in a folder, sorted, and whether there were more.
	ReadDir(path string, max int) (names []string, more bool, err error)
	// Canonical resolves symbolic links where possible, to recognize a file under another name.
	Canonical(path string) string
	// ReadConfig returns the contents of a configuration file of at most limit bytes.
	ReadConfig(path string, limit int64) ([]byte, error)
}

// sniffLength is enough for the first line of a PEM, OpenSSH or PuTTY key and too short to reach
// the key data behind it.
const sniffLength = 27

func isKeyHeader(b []byte) bool {
	b = bytes.TrimLeft(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), " \t\r\n")
	return bytes.HasPrefix(b, []byte("-----BEGIN")) || bytes.HasPrefix(b, []byte("---- BEGIN")) ||
		bytes.HasPrefix(b, []byte("PuTTY-User-Key-File")) || bytes.HasPrefix(b, []byte("openssh-key-v1"))
}

// ReadGuarded reads r up to limit bytes. It looks at the first few bytes only, and stops there when
// they are the header of a key.
func ReadGuarded(r io.Reader, limit int64) ([]byte, error) {
	head := make([]byte, sniffLength)
	n, err := io.ReadFull(r, head)
	head = head[:n]
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	if isKeyHeader(head) {
		return nil, ErrKeyMaterial
	}
	rest, err := io.ReadAll(io.LimitReader(r, limit-int64(n)+1))
	if err != nil {
		return nil, err
	}
	data := append(head, rest...)
	if int64(len(data)) > limit {
		return nil, ErrTooLarge
	}
	return data, nil
}

// OS is the file system of this computer.
type OS struct{}

// HostStyle is the path style of this computer.
func HostStyle() Style {
	if runtime.GOOS == "windows" {
		return Windows
	}
	return Posix
}

func (OS) Stat(path string) (Info, error) {
	st, err := os.Stat(path)
	if err != nil {
		return Info{}, err
	}
	return Info{Dir: st.IsDir(), Regular: st.Mode().IsRegular(), Mode: st.Mode()}, nil
}

func (OS) ReadDir(path string, max int) ([]string, bool, error) {
	d, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer d.Close()
	names, err := d.Readdirnames(max + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, false, err
	}
	more := len(names) > max
	if more {
		names = names[:max]
	}
	sort.Strings(names)
	return names, more, nil
}

func (OS) Canonical(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return HostStyle().Key(path)
}

func (OS) ReadConfig(path string, limit int64) ([]byte, error) {
	// Checked before opening, because opening a named pipe would wait for a writer.
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, ErrNotRegular
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err = f.Stat(); err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, ErrNotRegular
	}
	if st.Size() > limit {
		return nil, ErrTooLarge
	}
	return ReadGuarded(f, limit)
}

// MemFile is a file in a Mem file system.
type MemFile struct {
	Data string
	Mode fs.FileMode // 0 means 0600
	Link string      // a symbolic link to this path
}

// Mem is a file system in memory. It holds the built-in sample and the test fixtures.
type Mem struct {
	Style Style
	Files map[string]MemFile
	Reads []string // paths whose contents were requested, for tests
}

func (m *Mem) lookup(path string) (string, MemFile, bool) {
	for range 40 {
		found := false
		for name, f := range m.Files {
			if m.Style.Key(name) == m.Style.Key(path) {
				if f.Link == "" {
					return name, f, true
				}
				path, found = f.Link, true
				break
			}
		}
		if !found {
			break
		}
	}
	return "", MemFile{}, false
}

func (m *Mem) isDir(path string) bool {
	prefix := strings.TrimSuffix(m.Style.slashed(m.Style.Key(path)), "/") + "/"
	for name := range m.Files {
		if strings.HasPrefix(m.Style.slashed(m.Style.Key(name)), prefix) {
			return true
		}
	}
	return false
}

func (m *Mem) Stat(path string) (Info, error) {
	if _, f, ok := m.lookup(path); ok {
		mode := f.Mode
		if mode == 0 {
			mode = 0o600
		}
		return Info{Regular: true, Mode: mode}, nil
	}
	if m.isDir(path) {
		return Info{Dir: true, Mode: fs.ModeDir | 0o700}, nil
	}
	return Info{}, fs.ErrNotExist
}

func (m *Mem) ReadDir(path string, max int) ([]string, bool, error) {
	if !m.isDir(path) {
		return nil, false, fs.ErrNotExist
	}
	prefix := strings.TrimSuffix(m.Style.slashed(m.Style.Key(path)), "/") + "/"
	seen := map[string]bool{}
	names := []string{}
	for name := range m.Files {
		clean := m.Style.slashed(m.Style.Clean(name))
		if !strings.HasPrefix(m.Style.slashed(m.Style.Key(name)), prefix) {
			continue
		}
		first, _, _ := strings.Cut(clean[len(prefix):], "/")
		if !seen[first] {
			seen[first] = true
			names = append(names, first)
		}
	}
	sort.Strings(names)
	if len(names) > max {
		return names[:max], true, nil
	}
	return names, false, nil
}

func (m *Mem) Canonical(path string) string {
	if name, _, ok := m.lookup(path); ok {
		path = name
	}
	return m.Style.Key(path)
}

func (m *Mem) ReadConfig(path string, limit int64) ([]byte, error) {
	_, f, ok := m.lookup(path)
	if !ok {
		if m.isDir(path) {
			return nil, ErrNotRegular
		}
		return nil, fs.ErrNotExist
	}
	m.Reads = append(m.Reads, path)
	return ReadGuarded(strings.NewReader(f.Data), limit)
}
