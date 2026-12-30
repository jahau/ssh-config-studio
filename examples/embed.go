// Package examples holds the sample configurations, so that the application can show them without
// touching the file system.
package examples

import (
	"embed"
	"io/fs"
	"strings"

	"github.com/jahau/ssh-config-studio/internal/fsys"
)

//go:embed all:orchard all:orchard-before
var files embed.FS

// Home is the made-up home folder of the samples.
const Home = "/home/sam"

// Load returns a sample folder as a file system in memory. Key files are empty stand-ins, so that
// the checks find them.
func Load(name string) *fsys.Mem {
	m := &fsys.Mem{Files: map[string]fsys.MemFile{}}
	_ = fs.WalkDir(files, name, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := files.ReadFile(p)
		m.Files[Home+strings.TrimPrefix(p, name)] = fsys.MemFile{Data: strings.ReplaceAll(string(data), "\r\n", "\n")}
		return err
	})
	m.Files[Home+"/.ssh/gateway_ed25519"] = fsys.MemFile{}
	m.Files[Home+"/.ssh/shop_ed25519"] = fsys.MemFile{Mode: 0o644}
	return m
}
