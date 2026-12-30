package report

import (
	"strings"
	"testing"

	"github.com/jahau/ssh-config-studio/internal/fsys"
	"github.com/jahau/ssh-config-studio/internal/resolve"
	"github.com/jahau/ssh-config-studio/internal/sshconf"
)

// Every value that should stay private contains one of the marks.
const config = `Host ALIAS-web ALIAS-*
  HostName ADDR-web.example
  User USER-ann
  IdentityFile ~/.ssh/PATH-key
  IdentityFile /srv/PATH-shared/key
  ProxyJump USER-ops@ALIAS-gate
  ProxyJump ALIAS-other
  SetEnv TOKEN=SECRET-env
  LocalCommand SECRET-local
Host ALIAS-gate
  ProxyJump ALIAS-gate
  RemoteCommand SECRET-remote
  Port SECRET-port
Host ALIAS-cmd
  ProxyCommand SECRET-command %h
SECRET-stray SECRET-word
Match exec "SECRET-exec" SECRET-condition SECRET-value
  User USER-match
Include PATH-missing/*.conf
Include PATH-extra
Host "ALIAS-broken
`

func build(t *testing.T, opt Options) string {
	t.Helper()
	const home = "/home/USER-sam"
	env := sshconf.Env{Home: home, FS: &fsys.Mem{Files: map[string]fsys.MemFile{
		home + "/.ssh/config": {Data: config}, home + "/.ssh/PATH-extra": {Data: "Host ALIAS-late\n  User USER-late\n", Mode: 0o666},
	}}}
	cfg, err := sshconf.Load(env, home+"/.ssh/config")
	if err != nil {
		t.Fatal(err)
	}
	r := resolve.New(cfg, env)
	rep := Build(r, cfg.Aliases(), r.Findings(cfg.Aliases()), opt, "test")
	data, err := JSON(rep)
	if err != nil {
		t.Fatal(err)
	}
	return string(Markdown(rep)) + string(data)
}

func TestNothingPrivateByDefault(t *testing.T) {
	out := build(t, Options{})
	for _, mark := range []string{"ALIAS", "ADDR", "USER-", "PATH", "SECRET", "/home", "example"} {
		if i := strings.Index(out, mark); i >= 0 {
			t.Errorf("%s is in the report: …%s…", mark, out[max(0, i-60):min(len(out), i+40)])
		}
	}
	for _, need := range []string{"host-1", "address-1", "user-1", "file-1", "path-", "[hidden]", "SetEnv", "ProxyCommand", "missing"} {
		if !strings.Contains(out, need) {
			t.Errorf("%s is missing from the report", need)
		}
	}
}

func TestEachOptionOpensOnlyItsKind(t *testing.T) {
	for _, c := range []struct {
		opt    Options
		shown  []string
		hidden []string
	}{
		{Options{Names: true}, []string{"ALIAS-web", "ALIAS-gate"}, []string{"ADDR", "USER-", "PATH", "SECRET"}},
		{Options{Addresses: true}, []string{"ADDR-web.example", "USER-ann"}, []string{"ALIAS", "PATH", "SECRET", "USER-sam"}},
		{Options{Paths: true}, []string{"~/.ssh/PATH-key", "/srv/PATH-shared/key"}, []string{"ALIAS", "ADDR", "SECRET", "USER-"}},
		{Options{Names: true, Addresses: true, Paths: true}, []string{"ALIAS-web"}, []string{"SECRET", "USER-sam"}},
	} {
		out := strings.ReplaceAll(build(t, c.opt), `\~`, "~")
		for _, s := range c.shown {
			if !strings.Contains(out, s) {
				t.Errorf("%+v: %s is missing", c.opt, s)
			}
		}
		for _, s := range c.hidden {
			if i := strings.Index(out, s); i >= 0 {
				t.Errorf("%+v: %s is shown: …%s…", c.opt, s, out[max(0, i-60):min(len(out), i+40)])
			}
		}
	}
}

func TestMarkdownIsText(t *testing.T) {
	env := sshconf.Env{Home: "/h", FS: &fsys.Mem{Files: map[string]fsys.MemFile{"/h/.ssh/config": {
		Data: "Host a|b<img> [x](https://evil.example) `c` @someone\n  User \x1b[31m\u202e_x_\n"}}}}
	cfg, err := sshconf.Load(env, "/h/.ssh/config")
	if err != nil {
		t.Fatal(err)
	}
	r := resolve.New(cfg, env)
	out := string(Markdown(Build(r, cfg.Aliases(), nil, Options{Names: true, Addresses: true}, "test")))
	unescaped := strings.NewReplacer(`\[`, "", `\]`, "").Replace(out)
	if strings.ContainsAny(unescaped, "[]") {
		t.Error("a link is not escaped")
	}
	for _, bad := range []string{"<img>", "https://", " `c`", "\x1b", "\u202e", "@someone", " _x_"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q is not escaped", bad)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "| ") && strings.Count(strings.ReplaceAll(line, `\|`, ""), "|") != 8 {
			t.Errorf("a value breaks the table: %s", line)
		}
	}
}
