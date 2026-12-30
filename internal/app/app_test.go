package app

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/jahau/ssh-config-studio/internal/report"
	"github.com/jahau/ssh-config-studio/internal/snapshot"
)

var update = flag.Bool("update", false, "write the golden files")

type answers struct{ open, folder, save string }

func (a *answers) Open(context.Context, string, string) (string, error)   { return a.open, nil }
func (a *answers) Folder(context.Context, string, string) (string, error) { return a.folder, nil }
func (a *answers) Save(context.Context, string, string) (string, error)   { return a.save, nil }

// home makes a home folder with a configuration and returns the application and the folder.
func home(t *testing.T, config string) (*App, *answers, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, ".ssh", "config"), config)
	d := &answers{open: filepath.Join(dir, ".ssh", "config")}
	return &App{Version: "test", Dialogs: d}, d, dir
}

func put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// tree returns the contents and times of everything below dir, by path.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Not d.Info(): on Windows it comes from the listing of the folder, whose times can lag behind.
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		all[p] = info.Mode().String() + " " + info.ModTime().String()
		if !d.IsDir() {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			all[p] += " " + string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func TestRealFiles(t *testing.T) {
	a, _, dir := home(t, "Include extra.conf\nHost web\n  IdentityFile ~/.ssh/key\n  IdentityFile ~/.ssh/gone\n")
	put(t, filepath.Join(dir, ".ssh", "extra.conf"), "Host db\n  Port 2200\n")
	put(t, filepath.Join(dir, ".ssh", "key"), "not a real key")
	before := tree(t, dir)
	v, err := a.ChooseConfig()
	if err != nil {
		t.Fatal(err)
	}
	if v.Home != dir || len(v.Files) != 2 || len(v.Hosts) != 2 || v.Hosts[0].Port != "2200" {
		t.Errorf("got %+v", v)
	}
	if ids := v.Hosts[1].Identity; ids[0].Status != "present" || ids[1].Status != "missing" {
		t.Errorf("got %+v", ids)
	}
	if h, err := a.Lookup(" other.example "); err != nil || h.HostName != "other.example" {
		t.Errorf("got %+v, %v", h, err)
	}
	for _, bad := range []string{"", "-oProxyCommand=x", "a b", "a\nb", strings.Repeat("a", 300)} {
		if _, err := a.Lookup(bad); err == nil {
			t.Errorf("%q was looked up", bad)
		}
	}
	if _, err := a.Reload(); err != nil {
		t.Error(err)
	}
	if _, err := a.PreviewReport(report.Options{}, "markdown"); err != nil {
		t.Error(err)
	}
	after := tree(t, dir)
	for p, was := range before {
		if after[p] != was {
			t.Errorf("looking at a configuration changed %s\nfrom %q\nto   %q", p, was, after[p])
		}
	}
	if len(after) != len(before) {
		t.Errorf("looking at a configuration left %d files and folders, there were %d", len(after), len(before))
	}
}

func TestCommandsAreNotRun(t *testing.T) {
	a, _, dir := home(t, "")
	mark := filepath.ToSlash(filepath.Join(dir, "ran"))
	put(t, filepath.Join(dir, ".ssh", "config"), `Match exec "touch `+mark+`"
  User x
Host web
  ProxyCommand touch `+mark+`
  LocalCommand touch `+mark+`
  PermitLocalCommand yes
  KnownHostsCommand /usr/bin/touch `+mark+`
  RemoteCommand touch `+mark+`
`)
	if _, err := a.ChooseConfig(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Error("a command from the configuration was run")
	}
}

func TestSaving(t *testing.T) {
	const config = "Host web\n  User ann\n"
	a, d, dir := home(t, config)
	if _, err := a.SaveSnapshot(); err == nil {
		t.Error("saved without an open configuration")
	}
	put(t, filepath.Join(dir, "main.json"), config)
	if _, err := a.ChooseConfig(); err != nil {
		t.Fatal(err)
	}

	d.save = filepath.Join(dir, "one")
	path, err := a.SaveSnapshot()
	if err != nil || path != d.save+".json" {
		t.Fatalf("got %q, %v", path, err)
	}
	if st, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("a snapshot must be private: %v, %v", st.Mode(), err)
	}
	if _, err := a.SaveSnapshot(); err == nil {
		t.Error("a file was replaced although the dialog asked about another name")
	}
	d.save = path
	if _, err := a.SaveSnapshot(); err != nil {
		t.Errorf("replacing after the question of the dialog: %v", err)
	}
	d.save = ""
	if p, err := a.SaveSnapshot(); p != "" || err != nil {
		t.Errorf("cancelling gave %q, %v", p, err)
	}

	for _, target := range []string{filepath.Join(dir, ".ssh", "new.json"), filepath.Join(dir, ".ssh", "config"), filepath.Join(dir, "missing", "x.json")} {
		d.save = target
		if p, err := a.SaveSnapshot(); err == nil {
			t.Errorf("wrote %s", p)
		}
	}
	// A configuration outside .ssh, even with a matching ending.
	d.open = filepath.Join(dir, "main.json")
	if _, err := a.ChooseConfig(); err != nil {
		t.Fatal(err)
	}
	d.save = d.open
	if _, err := a.SaveReport(report.Options{}, "json"); err == nil {
		t.Error("the open configuration was overwritten")
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "main.json")); string(data) != config {
		t.Error("the configuration changed")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".ssh-config-studio-*")); len(left) > 0 {
		t.Errorf("temporary files are left: %v", left)
	}
}

func TestCompareSides(t *testing.T) {
	a, d, dir := home(t, "Host web\n  User ann\n")
	if _, err := a.ChooseConfig(); err != nil {
		t.Fatal(err)
	}
	d.save = filepath.Join(dir, "old.json")
	if _, err := a.SaveSnapshot(); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, ".ssh", "config"), "Host web\n  User bob\n")
	if _, err := a.Reload(); err != nil {
		t.Fatal(err)
	}
	d.open = d.save
	c, err := a.ChooseSide("before")
	if err != nil || c.Diff != nil {
		t.Fatalf("got %+v, %v", c, err)
	}
	c, err = a.UseOpen("after")
	if err != nil || c.Diff == nil || len(c.Diff.Hosts) != 1 || !slices.Equal(c.Diff.Hosts[0].Changes[0].After, []string{"bob"}) {
		t.Errorf("got %+v, %v", c, err)
	}
	d.open = filepath.Join(dir, ".ssh", "config")
	if c, err = a.ChooseSide("before"); err != nil || len(c.Diff.Hosts) != 0 || c.Diff.Unchanged != 1 {
		t.Errorf("got %+v, %v", c, err)
	}
	put(t, filepath.Join(dir, "bad.json"), "{}")
	d.open = filepath.Join(dir, "bad.json")
	if _, err := a.ChooseSide("before"); err == nil {
		t.Error("an invalid snapshot was accepted")
	}
}

func TestStart(t *testing.T) {
	_, d, dir := home(t, "Host web\n")
	a := &App{Args: Arguments{Config: d.open}}
	if s := a.Start(); s.Error != "" || s.View == nil || s.View.Home != dir {
		t.Errorf("got %+v", s)
	}
	a = &App{Args: Arguments{Before: d.open, After: d.open}}
	if s := a.Start(); s.Error != "" || s.View != nil || s.Comparison.Diff == nil {
		t.Errorf("got %+v", s)
	}
	a = &App{Args: Arguments{Config: filepath.Join(dir, "nothing")}}
	if s := a.Start(); !strings.Contains(s.Error, "does not exist") {
		t.Errorf("got %+v", s)
	}
}

func TestParseArguments(t *testing.T) {
	for line, want := range map[string]Arguments{
		"":                     {},
		"c":                    {Config: "c"},
		"--home h c":           {Home: "h", Config: "c"},
		"--compare a b":        {Before: "a", After: "b"},
		"--smoke-test c":       {SmokeTest: true, Config: "c"},
		"--version":            {Version: true},
		"--home h -- -strange": {Home: "h", Config: "-strange"},
	} {
		if got, err := ParseArguments(strings.Fields(line)); err != nil || got != want {
			t.Errorf("%q: got %+v, %v", line, got, err)
		}
	}
	for _, bad := range []string{"a b", "--compare a", "--compare a b c", "--unknown", "--home"} {
		if _, err := ParseArguments(strings.Fields(bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("..", "..", filepath.FromSlash(name))
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
		t.Errorf("%s is out of date (%v). Run: go test ./internal/app -update", name, err)
	}
}

// The files are also used by the tests of the interface and as examples in the documentation.
func TestSampleResults(t *testing.T) {
	a := &App{Version: "0.1.0"}
	v, err := a.OpenSample()
	if err != nil {
		t.Fatal(err)
	}
	c, err := a.CompareSample()
	if err != nil {
		t.Fatal(err)
	}
	for name, x := range map[string]any{"view": v, "comparison": c} {
		data, err := json.MarshalIndent(x, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		golden(t, "frontend/tests/fixtures/"+name+".json", append(data, '\n'))
	}
	md, err := a.PreviewReport(report.Options{}, "markdown")
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "examples/report.md", []byte(md))
	js, err := a.PreviewReport(report.Options{}, "json")
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "examples/report.json", []byte(js))
	snap, err := snapshot.Encode(snapshot.Take(a.cur.res, a.cur.names))
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "examples/orchard.snapshot.json", snap)
}
