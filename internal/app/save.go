package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/jahau/ssh-config-studio/internal/fsys"
)

func sshFolder() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	dir := filepath.Join(home, ".ssh")
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return home
	}
	return dir
}

// save is the only place where the application writes a file.
func (a *App) save(title, name, ext string, data []byte) (string, error) {
	path, err := a.Dialogs.Save(a.ctx, title, name)
	if err != nil || path == "" {
		return "", err
	}
	if fsys.HostStyle().IsNetwork(path) {
		return "", errors.New("files are not saved to network paths")
	}
	if !strings.EqualFold(filepath.Ext(path), ext) {
		// The dialog asked about replacing the name without the ending, not about this one.
		path += ext
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			return "", errors.New("a file with this name and the ending " + ext + " exists already")
		}
	}
	if err := a.allowed(path); err != nil {
		return "", err
	}
	if err := write(path, data); err != nil {
		return "", err
	}
	return path, nil
}

// allowed refuses targets that would change an SSH configuration.
func (a *App) allowed(path string) error {
	disk := fsys.OS{}
	folder := disk.Canonical(filepath.Dir(path))
	if strings.EqualFold(filepath.Base(folder), ".ssh") {
		return errors.New("nothing is written to a .ssh folder; choose another folder")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	sources := []*open{a.cur}
	for _, s := range a.sides {
		if s != nil {
			sources = append(sources, s.source)
		}
	}
	target := disk.Canonical(path)
	for _, o := range sources {
		if o == nil || o.sample {
			continue
		}
		for _, f := range o.view.Files {
			if disk.Canonical(f.Path) == target {
				return errors.New("this file is part of the configuration and is not overwritten")
			}
		}
	}
	return nil
}

// write replaces path as a whole, readable by the user only.
func write(path string, data []byte) error {
	failed := errors.New("the file could not be written")
	if st, err := os.Lstat(path); err == nil && !st.Mode().IsRegular() {
		return errors.New("the target is not a regular file")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".ssh-config-studio-*")
	if err != nil {
		return failed
	}
	defer os.Remove(f.Name()) // fails after the rename, as intended
	_, err = f.Write(data)
	err = errors.Join(err, f.Chmod(0o600), f.Sync(), f.Close())
	if err != nil {
		return failed
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return failed
	}
	return nil
}
