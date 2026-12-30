// Package app connects the user interface to the packages that read configurations. Paths come from
// file dialogs, the command line or the fixed default location, never from the interface itself.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"github.com/jahau/ssh-config-studio/examples"
	"github.com/jahau/ssh-config-studio/internal/diag"
	"github.com/jahau/ssh-config-studio/internal/fsys"
	"github.com/jahau/ssh-config-studio/internal/report"
	"github.com/jahau/ssh-config-studio/internal/resolve"
	"github.com/jahau/ssh-config-studio/internal/snapshot"
	"github.com/jahau/ssh-config-studio/internal/sshconf"
)

// Dialogs asks the user for files. An empty path means that the user cancelled.
type Dialogs interface {
	Open(ctx context.Context, title, folder string) (string, error)
	Folder(ctx context.Context, title, folder string) (string, error)
	Save(ctx context.Context, title, name string) (string, error)
}

// View is everything the interface shows about an open configuration.
type View struct {
	Path       string          `json:"path"`
	Home       string          `json:"home"`
	Sample     bool            `json:"sample"`
	Files      []sshconf.File  `json:"files"`
	Hosts      []*resolve.Host `json:"hosts"`
	Graph      resolve.Graph   `json:"graph"`
	Findings   []diag.Finding  `json:"findings"`
	Incomplete bool            `json:"incomplete"`
}

// Comparison has the names of the chosen sides, and the result once both are chosen.
type Comparison struct {
	Before string         `json:"before"`
	After  string         `json:"after"`
	Diff   *snapshot.Diff `json:"diff"`
}

// Start is what was asked for on the command line.
type Start struct {
	Version    string      `json:"version"`
	View       *View       `json:"view"`
	Comparison *Comparison `json:"comparison"`
	Error      string      `json:"error"`
}

type open struct {
	path   string
	env    sshconf.Env
	sample bool
	res    *resolve.Resolver
	names  []string
	view   *View
}

type side struct {
	label  string
	snap   *snapshot.Snapshot
	source *open // nil for a snapshot file
}

type App struct {
	Version string
	Args    Arguments
	Dialogs Dialogs
	// OnReady is called when the interface has drawn its first screen.
	OnReady func(hosts int)

	mu    sync.Mutex
	ctx   context.Context
	cur   *open
	sides [2]*side
}

// Startup keeps the context of the window, which dialogs need.
func (a *App) Startup(ctx context.Context) { a.ctx = ctx }

var errNothingOpen = errors.New("open a configuration first")

func load(path, home string) (*open, error) {
	style := fsys.HostStyle()
	if style.IsNetwork(path) || style.IsNetwork(home) {
		return nil, errors.New("network paths are not opened")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, errors.New("the path is not valid")
	}
	if home == "" {
		home = guessHome(path)
	} else if home, err = filepath.Abs(home); err != nil {
		return nil, errors.New("the home folder is not valid")
	}
	return evaluate(path, sshconf.Env{FS: fsys.OS{}, Style: style, Home: home}, false)
}

// guessHome uses the folder above ".ssh" for a file in it, so that a copied or mounted home folder
// is read as a whole. Otherwise it is the home folder of the user.
func guessHome(path string) string {
	if dir := filepath.Dir(path); filepath.Base(dir) == ".ssh" {
		return filepath.Dir(dir)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Dir(path)
	}
	return home
}

func evaluate(path string, env sshconf.Env, sample bool) (*open, error) {
	cfg, err := sshconf.Load(env, path)
	if err != nil {
		return nil, fmt.Errorf("%s: %s", path, sshconf.Reason(err))
	}
	o := &open{path: path, env: env, sample: sample, res: resolve.New(cfg, env), names: cfg.Aliases()}
	if len(o.names) > resolve.MaxHosts {
		cfg.Incomplete = true
		cfg.Findings = append(cfg.Findings, diag.New(diag.Notice, "limit-hosts", nil,
			diag.T(fmt.Sprintf("The configuration names %d hosts. Only the first %d are listed. Others can be looked up by name.", len(o.names), resolve.MaxHosts))))
		o.names = o.names[:resolve.MaxHosts]
	}
	v := &View{Path: path, Home: env.Home, Sample: sample, Files: cfg.Files, Hosts: []*resolve.Host{}}
	for _, n := range o.names {
		v.Hosts = append(v.Hosts, o.res.Host(n))
	}
	v.Graph = o.res.Graph(o.names)
	v.Findings = o.res.Findings(o.names)
	v.Incomplete = cfg.Incomplete
	for i := range v.Files {
		if v.Files[i].Lines == nil {
			v.Files[i].Lines = []string{}
		}
	}
	o.view = v
	return o, nil
}

func (a *App) show(o *open, err error) (*View, error) {
	if err != nil {
		return nil, err
	}
	a.cur = o
	return o.view, nil
}

// Start opens what the command line names.
func (a *App) Start() Start {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := Start{Version: a.Version}
	fail := func(err error) Start {
		s.Error = err.Error()
		return s
	}
	if a.Args.Config != "" {
		v, err := a.show(load(a.Args.Config, a.Args.Home))
		if err != nil {
			return fail(err)
		}
		s.View = v
	}
	for i, p := range []string{a.Args.Before, a.Args.After} {
		if p == "" {
			continue
		}
		x, err := readSide(p)
		if err != nil {
			return fail(err)
		}
		a.sides[i] = x
		c := a.comparison()
		s.Comparison = &c
	}
	return s
}

// Ready tells the program that the interface works. Only the smoke test uses it.
func (a *App) Ready(hosts int) {
	if a.OnReady != nil {
		a.OnReady(hosts)
	}
}

// ChooseConfig lets the user pick a file. It returns nothing when the user cancels.
func (a *App) ChooseConfig() (*View, error) {
	path, err := a.Dialogs.Open(a.ctx, "Open an OpenSSH client configuration", sshFolder())
	if err != nil || path == "" {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.show(load(path, ""))
}

// OpenDefault opens the user's own configuration, after a click on the button that says so.
func (a *App) OpenDefault() (*View, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, errors.New("the home folder is not known")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.show(load(filepath.Join(home, ".ssh", "config"), home))
}

func sample(name string) (*open, error) {
	return evaluate(examples.Home+"/.ssh/config", sshconf.Env{FS: examples.Load(name), Style: fsys.Posix, Home: examples.Home}, true)
}

// OpenSample shows the built-in sample. It also offers its earlier version for the comparison.
func (a *App) OpenSample() (*View, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.show(sample("orchard"))
}

// Reload reads the open files again.
func (a *App) Reload() (*View, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cur == nil {
		return nil, errNothingOpen
	}
	return a.show(evaluate(a.cur.path, a.cur.env, a.cur.sample))
}

// ChooseHome changes what "~" and relative Include paths refer to.
func (a *App) ChooseHome() (*View, error) {
	a.mu.Lock()
	cur := a.cur
	a.mu.Unlock()
	if cur == nil {
		return nil, errNothingOpen
	}
	if cur.sample {
		return nil, errors.New("the home folder of the sample is fixed")
	}
	home, err := a.Dialogs.Folder(a.ctx, "Choose the home folder that “~” stands for", cur.env.Home)
	if err != nil || home == "" {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.show(load(cur.path, home))
}

// Lookup resolves any name, as if it was typed after "ssh". Nothing is looked up on the network.
func (a *App) Lookup(name string) (*resolve.Host, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cur == nil {
		return nil, errNothingOpen
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 255 || strings.HasPrefix(name, "-") || strings.ContainsFunc(name, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) }) {
		return nil, errors.New("this is not a host name")
	}
	return a.cur.res.Host(name), nil
}

// SaveSnapshot stores the evaluated settings of the open configuration.
func (a *App) SaveSnapshot() (string, error) {
	a.mu.Lock()
	cur := a.cur
	a.mu.Unlock()
	if cur == nil {
		return "", errNothingOpen
	}
	data, err := snapshot.Encode(snapshot.Take(cur.res, cur.names))
	if err != nil {
		return "", err
	}
	return a.save("Save a private snapshot", "ssh-config.snapshot.json", ".json", data)
}

func readSide(path string) (*side, error) {
	style := fsys.HostStyle()
	if style.IsNetwork(path) {
		return nil, errors.New("network paths are not opened")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, errors.New("the path is not valid")
	}
	if strings.EqualFold(filepath.Ext(path), ".json") {
		data, err := (fsys.OS{}).ReadConfig(path, snapshot.MaxSize)
		if err != nil {
			return nil, fmt.Errorf("%s: %s", path, sshconf.Reason(err))
		}
		s, err := snapshot.Decode(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		return &side{label: path, snap: s}, nil
	}
	o, err := load(path, "")
	if err != nil {
		return nil, err
	}
	return &side{label: path, snap: snapshot.Take(o.res, o.names), source: o}, nil
}

func sideIndex(which string) (int, error) {
	switch which {
	case "before":
		return 0, nil
	case "after":
		return 1, nil
	}
	return 0, errors.New("unknown side")
}

func (a *App) comparison() Comparison {
	c := Comparison{}
	if a.sides[0] != nil {
		c.Before = a.sides[0].label
	}
	if a.sides[1] != nil {
		c.After = a.sides[1].label
	}
	if a.sides[0] != nil && a.sides[1] != nil {
		d := snapshot.Compare(a.sides[0].snap, a.sides[1].snap)
		c.Diff = &d
	}
	return c
}

// ChooseSide picks a snapshot or a configuration file for one side of the comparison.
func (a *App) ChooseSide(which string) (*Comparison, error) {
	i, err := sideIndex(which)
	if err != nil {
		return nil, err
	}
	path, err := a.Dialogs.Open(a.ctx, "Choose a snapshot or a configuration file", "")
	if err != nil || path == "" {
		return nil, err
	}
	s, err := readSide(path)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sides[i] = s
	c := a.comparison()
	return &c, nil
}

// UseOpen puts the open configuration on one side of the comparison, as it is now.
func (a *App) UseOpen(which string) (*Comparison, error) {
	i, err := sideIndex(which)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cur == nil {
		return nil, errNothingOpen
	}
	label := a.cur.path
	if a.cur.sample {
		label = "Sample"
	}
	a.sides[i] = &side{label: label, snap: snapshot.Take(a.cur.res, a.cur.names), source: a.cur}
	c := a.comparison()
	return &c, nil
}

// CompareSample compares the two built-in samples.
func (a *App) CompareSample() (*Comparison, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, x := range []struct{ folder, label string }{{"orchard-before", "Sample, earlier version"}, {"orchard", "Sample"}} {
		o, err := sample(x.folder)
		if err != nil {
			return nil, err
		}
		a.sides[i] = &side{label: x.label, snap: snapshot.Take(o.res, o.names), source: o}
	}
	c := a.comparison()
	return &c, nil
}

func (a *App) report(opt report.Options, format string) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cur == nil {
		return nil, errNothingOpen
	}
	r := report.Build(a.cur.res, a.cur.names, a.cur.view.Findings, opt, "SSH Config Studio "+a.Version)
	switch format {
	case "markdown":
		return report.Markdown(r), nil
	case "json":
		return report.JSON(r)
	}
	return nil, errors.New("unknown format")
}

// PreviewReport returns exactly what SaveReport would write.
func (a *App) PreviewReport(opt report.Options, format string) (string, error) {
	data, err := a.report(opt, format)
	return string(data), err
}

func (a *App) SaveReport(opt report.Options, format string) (string, error) {
	data, err := a.report(opt, format)
	if err != nil {
		return "", err
	}
	ext := ".md"
	if format == "json" {
		ext = ".json"
	}
	return a.save("Save the report", "ssh-config-report"+ext, ext, data)
}
