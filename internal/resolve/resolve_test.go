package resolve

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jahau/ssh-config-studio/internal/fsys"
	"github.com/jahau/ssh-config-studio/internal/sshconf"
)

func open(t *testing.T, style fsys.Style, home, config string, files map[string]fsys.MemFile) *Resolver {
	t.Helper()
	root := style.Join(home, ".ssh/config")
	m := &fsys.Mem{Style: style, Files: map[string]fsys.MemFile{root: {Data: config}}}
	for n, f := range files {
		m.Files[n] = f
	}
	env := sshconf.Env{FS: m, Style: style, Home: home}
	cfg, err := sshconf.Load(env, root)
	if err != nil {
		t.Fatal(err)
	}
	return New(cfg, env)
}

func posix(t *testing.T, config string) *Resolver {
	t.Helper()
	return open(t, fsys.Posix, "/home/sam", config, nil)
}

func findings(r *Resolver) []string {
	out := []string{}
	for _, f := range r.Findings(r.Cfg.Aliases()) {
		line := 0
		if f.Pos != nil {
			line = f.Pos.Line
		}
		out = append(out, fmt.Sprintf("%s %d", f.Code, line))
	}
	return out
}

func want(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestUnevaluatedMatchIsNeverEffective(t *testing.T) {
	r := posix(t, `Match host web exec "true"
  User maybe
  HostName maybe.example
Match host maybe.example
  Port 1
Host web
  User sure
Match exec "true" host db
  User never
Match user x
  User late
`)
	h := r.Host("web")
	if h.User != "sure" || h.HostName != "web" || h.Port != "22" {
		t.Errorf("got %+v", h)
	}
	if !h.Uncertain() || h.setting("user").Possible[0].Value != "maybe" {
		t.Error("the unevaluated value must be listed as possible")
	}
	// "Match host" depends on a HostName that may come from the unevaluated section.
	if len(h.setting("port").Possible) != 1 {
		t.Error("the port must be uncertain")
	}
	if u := h.setting("user"); len(u.Possible) != 1 {
		t.Errorf("a section that cannot apply, or comes after the first value, was listed: %+v", u.Possible)
	}
	if o := r.Host("other"); o.setting("user") == nil || len(o.setting("user").Possible) != 1 || o.User != "" {
		t.Error("“other” can only get the last user")
	}
}

func TestShadowedAndDuplicateSettings(t *testing.T) {
	want(t, findings(posix(t, `Host *.example.com web
  Port 1
Host *
  User general
Host web
  User special
  Port 2
Host a
  Port 5
  Port 6
  Port 5
Host b
  ProxyJump a
  ProxyCommand nc x
Host b
  Compression no
  Compression no
`)), "shadowed-setting 6", "duplicate-host 7", "duplicate-setting 10", "proxy-conflict 14", "command-not-run 14")
	// The usual order, with general sections last, is not a problem.
	want(t, findings(posix(t, "Host web\n User special\nHost *\n User general\n")))
}

func TestStaticChecks(t *testing.T) {
	want(t, findings(posix(t, `Host *.x
  Port ssh
  ProxyJump a, b
  HostName %k.example
  IdentityFile ~/.ssh/gone
  IdentityFile ~/.ssh/%n
Host none
  IdentityFile none
  ProxyJump none
  ProxyCommand none
`)), "port-invalid 2", "proxyjump-invalid 3", "identity-missing 5", "hostname-unevaluated 4", "identity-unchecked 6")
}

func TestIdentityFiles(t *testing.T) {
	config := `Host web
  HostName 192.0.2.1
  User bob
  IdentityFile ~/.ssh/ok
  IdentityFile ~/.ssh/open
  IdentityFile ~/.ssh/pubonly
  IdentityFile ~/.ssh
  IdentityFile keys/relative
  IdentityFile ${HOME}/x
  IdentityFile %d/.ssh/%r-%h-%p-%n%%
  IdentityFile ~/.ssh/%C
  IdentityFile ~bob/x
`
	r := open(t, fsys.Posix, "/home/100%sam", config, map[string]fsys.MemFile{
		"/home/100%sam/.ssh/ok": {}, "/home/100%sam/.ssh/open": {Mode: 0o640}, "/home/100%sam/.ssh/pubonly.pub": {},
		"/home/100%sam/.ssh/bob-192.0.2.1-22-web%": {},
	})
	got := []string{}
	for _, id := range r.Host("web").Identity {
		got = append(got, string(id.Status))
	}
	want(t, got, "present", "too-open", "missing", "folder", "unchecked", "unchecked", "present", "unchecked", "unchecked")
	if !strings.Contains(r.Host("web").Identity[2].Note, "public key") {
		t.Error("the public key was not noticed")
	}
	if reads := r.Env.FS.(*fsys.Mem).Reads; len(reads) != 1 {
		t.Errorf("key files were opened: %v", reads)
	}
}

func TestPathsOfThreeSystems(t *testing.T) {
	config := "Include conf.d/*.conf\nHost web\n  IdentityFile ~/.ssh/key\n"
	for _, c := range []struct {
		name  string
		style fsys.Style
		home  string
	}{{"Linux", fsys.Posix, "/home/sam"}, {"macOS", fsys.Posix, "/Users/Sam Smith"}, {"Windows", fsys.Windows, `C:\Users\Sam Smith`}} {
		t.Run(c.name, func(t *testing.T) {
			at := func(p string) string { return c.style.Join(c.home, p) }
			r := open(t, c.style, c.home, config, map[string]fsys.MemFile{
				at(".ssh/key"): {}, at(".ssh/conf.d/a.conf"): {Data: "Host web\r\n  Port 2200\r\n"},
			})
			h := r.Host("web")
			if h.Port != "2200" || h.Identity[0].Status != Present || h.Identity[0].Path != at(".ssh/key") {
				t.Errorf("got %+v", h)
			}
			want(t, findings(r))
		})
	}
	// On Windows, asking for a file on another computer would already contact it.
	// OpenSSH reads two backslashes as one, so a UNC path is written with four, or with slashes.
	r := open(t, fsys.Windows, `C:\Users\sam`, `Include \\\\server\\share\\config //server/x
Host web
  IdentityFile \\\\server\share\key
  IdentityFile "D:\Keys\my key"
  IdentityFile C:/Users/sam/.ssh/slash
`, map[string]fsys.MemFile{`D:\Keys\my key`: {}, `c:\users\sam\.ssh\SLASH`: {}, `\\server\share\key`: {}, `\\server\share\config`: {}})
	want(t, findings(r), "network-path 1", "network-path 1", "identity-unchecked 3")
	if ids := r.Host("web").Identity; ids[1].Status != Present || ids[2].Status != Present {
		t.Errorf("got %+v", ids)
	}
}

func TestParseJump(t *testing.T) {
	hops, err := ParseJump("ann@a:22,[fe80::1]:23,ssh://bob@c.example:24,x@y@z,[::1]")
	if got := fmt.Sprint(hops); err != nil || got != "[{a ann 22} {fe80::1  23} {c.example bob 24} {z x@y } {::1  }]" {
		t.Errorf("got %s, %v", got, err)
	}
	for _, bad := range []string{"", "a,", "a:b", "a:0", "a:70000", "@a", "fe80::1", "[::1", "[::1]x", `"a"`, "a;b", "-oX", "ssh://a/b", strings.Repeat("a,", 100) + "a"} {
		if _, err := ParseJump(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}

func route(r *Resolver, name string) string {
	h := r.Host(name)
	names := []string{}
	for _, x := range h.Route.Hops {
		names = append(names, x.Name)
	}
	return strings.TrimSpace(strings.Join(names, " ") + " " + string(h.Route.Problem) + " " + strings.Join(h.Route.LoopNames, ">"))
}

func TestRoutes(t *testing.T) {
	r := posix(t, `Host inner
  ProxyJump middle
Host middle
  ProxyJump edge.example
Host list
  ProxyJump middle,inner
Host a
  ProxyJump b
Host b
  ProxyJump a
Host behind
  ProxyJump a
Host self
  ProxyJump self
Host bad
  ProxyJump x:y
`)
	for name, w := range map[string]string{
		"inner": "edge.example middle", "middle": "edge.example", "edge.example": "",
		// ssh passes the rest of the list on, so the ProxyJump of “inner” itself does not count here.
		"list": "edge.example middle inner",
		"a":    "a b loop a>b>a", "behind": "a b a loop a>b>a", "self": "self loop self>self", "bad": "malformed",
	} {
		if got := route(r, name); got != w {
			t.Errorf("%s: got %q, want %q", name, got, w)
		}
	}
	want(t, findings(r), "proxyjump-loop 8", "proxyjump-to-loop 12", "proxyjump-loop 14", "proxyjump-invalid 16")
}

func TestJumpHostUsesGeneralSection(t *testing.T) {
	r := posix(t, "Host web\n Port 1\nHost *\n ProxyJump gate\n")
	if got := route(r, "web"); got != "gate gate loop gate>gate" {
		t.Errorf("got %q", got)
	}
	r = posix(t, "Host web\n Port 1\nHost gate\n ProxyJump none\nHost *\n ProxyJump gate\n")
	if got := route(r, "web"); got != "gate" {
		t.Errorf("got %q", got)
	}
}

func TestLongRoutesAreCut(t *testing.T) {
	var b strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&b, "Host h%d\n ProxyJump h%d\n", i, i+1)
	}
	r := posix(t, b.String())
	h := r.Host("h0")
	if h.Route.Problem != TooLong || len(h.Route.Hops) != MaxHops {
		t.Errorf("got %d hops, %q", len(h.Route.Hops), h.Route.Problem)
	}
	if g := r.Graph(r.Cfg.Aliases()); !g.Truncated || len(g.Nodes) > MaxNodes {
		t.Errorf("the graph has %d nodes", len(g.Nodes))
	}
}

func TestGraph(t *testing.T) {
	g := posix(t, `Host web db
  ProxyJump ops@gate:22,inner
Host gate
  HostName gate.example
Host a
  ProxyJump b
Host b
  ProxyJump a
Host behind
  ProxyJump a
Host *.lab !x.lab
  ProxyJump lab-gate
Host direct
  Port 1
`)
	graph := g.Graph(g.Cfg.Aliases())
	nodes, edges := []string{}, []string{}
	for _, n := range graph.Nodes {
		nodes = append(nodes, n.Name+":"+string(n.Kind))
	}
	for _, e := range graph.Edges {
		s := e.From + ">" + e.To
		if e.Loop {
			s += " loop"
		}
		edges = append(edges, s)
	}
	want(t, nodes, "*.lab !x.lab:pattern", "a:host", "b:host", "behind:host", "db:host", "gate:host", "inner:external", "lab-gate:external", "web:host")
	want(t, edges, "a>b loop", "a>behind", "b>a loop", "gate>inner", "inner>db", "inner>web", "lab-gate>*.lab !x.lab")
}
