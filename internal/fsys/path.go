// Package fsys is the only way the application looks at the file system. It offers metadata, folder
// listings and guarded reads of configuration files. It has no function that writes.
package fsys

import (
	"path"
	"strings"
)

// Style selects how paths are written. It is a value, not a build constraint, so that Windows paths
// can be tested on Linux and the other way round.
type Style int

const (
	Posix Style = iota
	Windows
)

func (s Style) slashed(p string) string {
	if s == Windows {
		return strings.ReplaceAll(p, `\`, "/")
	}
	return p
}

func (s Style) native(p string) string {
	if s == Windows {
		return strings.ReplaceAll(p, "/", `\`)
	}
	return p
}

func hasDrive(p string) bool {
	return len(p) >= 2 && p[1] == ':' && (p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z')
}

// IsAbs reports whether p does not depend on a base folder.
func (s Style) IsAbs(p string) bool {
	q := s.slashed(p)
	if s == Windows && hasDrive(q) {
		return true
	}
	return strings.HasPrefix(q, "/")
}

// IsNetwork reports whether looking at p could contact another computer: a UNC path such as
// \\server\share, or a \\?\ or \\.\ device path. Even asking whether such a file exists makes
// Windows open a connection and offer credentials.
func (s Style) IsNetwork(p string) bool {
	return s == Windows && strings.HasPrefix(s.slashed(p), "//")
}

// Clean removes "." and ".." elements and doubled separators.
func (s Style) Clean(p string) string {
	q := s.slashed(p)
	if s == Windows && hasDrive(q) {
		rest := path.Clean("/" + q[2:])
		return s.native(q[:2] + rest)
	}
	return s.native(path.Clean(q))
}

// Join appends name to dir.
func (s Style) Join(dir, name string) string {
	return s.Clean(s.slashed(dir) + "/" + s.slashed(name))
}

// Base returns the last element of p.
func (s Style) Base(p string) string { return path.Base(s.slashed(p)) }

// Dir returns everything except the last element of p.
func (s Style) Dir(p string) string {
	q := s.slashed(p)
	if s == Windows && hasDrive(q) {
		return s.native(q[:2] + path.Dir("/"+q[2:]))
	}
	return s.native(path.Dir(q))
}

// Split returns the root of an absolute path and its remaining elements.
func (s Style) Split(p string) (root string, elements []string) {
	q := s.slashed(s.Clean(p))
	root = "/"
	if s == Windows && hasDrive(q) {
		root, q = q[:2]+"/", q[2:]
	}
	q = strings.Trim(q, "/")
	if q != "" {
		elements = strings.Split(q, "/")
	}
	return s.native(root), elements
}

// Key returns a form of p that is equal for two spellings of the same path.
func (s Style) Key(p string) string {
	if s == Windows {
		return strings.ToLower(s.Clean(p))
	}
	return s.Clean(p)
}
