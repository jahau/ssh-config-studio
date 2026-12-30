// Package oracle compares the results with those of an installed OpenSSH. "ssh -G" prints the
// configuration for a host and exits without connecting. The fixtures contain no "Match exec", the
// one condition that would run a program here.
package oracle

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jahau/ssh-config-studio/internal/fsys"
	"github.com/jahau/ssh-config-studio/internal/resolve"
	"github.com/jahau/ssh-config-studio/internal/sshconf"
)

func sshG(t *testing.T, config, host string) map[string][]string {
	t.Helper()
	out, err := exec.Command("ssh", "-G", "-F", config, "--", host).CombinedOutput()
	if err != nil {
		t.Fatalf("ssh -G %s: %v\n%s", host, err, out)
	}
	m := map[string][]string{}
	for _, l := range strings.Split(string(out), "\n") {
		k, v, _ := strings.Cut(l, " ")
		m[k] = append(m[k], v)
	}
	return m
}

func need(t *testing.T) {
	if os.Getenv("SCS_OPENSSH") == "" {
		t.Skip("set SCS_OPENSSH=1 to compare with the installed ssh")
	}
}

func compare(t *testing.T, dir, root string, hosts []string) {
	t.Helper()
	env := sshconf.Env{FS: fsys.OS{}, Style: fsys.Posix, Home: dir}
	cfg, err := sshconf.Load(env, root)
	if err != nil {
		t.Fatal(err)
	}
	r := resolve.New(cfg, env)
	for _, host := range hosts {
		want, got := sshG(t, root, host), r.Host(host)
		check := func(what, g string, w []string) {
			t.Helper()
			if len(w) == 0 {
				w = []string{""}
			}
			if g != w[0] {
				t.Errorf("%s %s: got %q, ssh -G says %q", host, what, g, w[0])
			}
		}
		check("hostname", strings.ToLower(got.HostName), want["hostname"])
		check("port", got.Port, want["port"])
		if got.User != "" {
			check("user", got.User, want["user"])
		}
		value := func(k string) string {
			for _, s := range got.Settings {
				if s.Keyword == k && len(s.Values) > 0 && s.Values[0].Value != "none" {
					return s.Values[0].Value
				}
			}
			return ""
		}
		check("proxyjump", value("proxyjump"), want["proxyjump"])
		check("proxycommand", value("proxycommand"), want["proxycommand"])
		if v := value("serveraliveinterval"); v != "" {
			check("serveraliveinterval", v, want["serveraliveinterval"])
		}
		ids := []string{}
		for _, id := range got.Identity {
			ids = append(ids, id.Value)
		}
		if len(ids) > 0 && !slices.Equal(ids, want["identityfile"]) {
			t.Errorf("%s identityfile: got %q, ssh -G says %q", host, ids, want["identityfile"])
		}
	}
	if t.Failed() {
		data, _ := os.ReadFile(root)
		t.Logf("config:\n%s", data)
	}
}

func write(t *testing.T, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAgainstOpenSSH(t *testing.T) {
	need(t)
	cases := map[string]string{
		"first value wins":   "Host web\n User one\n User two\n Port 2200\nHost *\n User three\n Port 1\n",
		"separators":         "Host = web\n\tHostName=web.example.com\n User = \"deploy\"\n   Port\t=  2200  \r\n",
		"quotes":             "Host \"web\"\n IdentityFile \"/k/my key\"\n IdentityFile /k/a\\ b\n IdentityFile '/k/c \"d\"'\n User \"a\\\\b\"\n",
		"comments":           "Host web # production\n User deploy # not root\n HostName web#1.example.com\n",
		"negation":           "Host * !web\n User other\nHost web* !web-1\n User web\nHost !db\n Port 99\n",
		"case":               "Host Web\n User upper\nHost web\n User lower\n",
		"wildcards":          "Host w?b *.example.com\n User wild\nHost ??\n User two\n",
		"hostname token":     "Host web db\n HostName %h.example.com\n Port 2200\n",
		"match host":         "Host web\n HostName web.example.com\nMatch host *.example.com\n User matched\nMatch originalhost web,db\n Port 77\nMatch !host web.example.com\n Port 88\nMatch all\n ServerAliveInterval 9\n",
		"match before name":  "Match host web.example.com\n User early\nHost web\n HostName web.example.com\nMatch host web.example.com\n User late\n",
		"jump":               "Host web\n ProxyJump bastion,ops@inner:2222\nHost db\n ProxyJump none\nHost *\n ProxyJump edge\n",
		"jump then command":  "Host web\n ProxyJump edge\n ProxyCommand nc %h %p\nHost db\n ProxyCommand nc \"%h\" %p # x\n ProxyJump edge\n",
		"jump none, command": "ProxyJump none\nProxyCommand nc x\nProxyJump edge\n",
		"jump comment":       "Host web\n ProxyJump edge#c\nHost db\n ProxyJump a,b # c\n",
		"quoted keyword":     "\"User\" bob\n",
		"command none":       "Host web\n ProxyCommand none\nHost *\n ProxyJump edge\n",
		"identities collect": "Host web\n IdentityFile /k/a\nHost *\n IdentityFile /k/b\n IdentityFile /k/a\n",
		"global first":       "User everyone\nHost web\n User web\n",
		"ignore unknown":     "IgnoreUnknown Nonsense*,Use*\nNonsenseHere yes\nHost web\n UseFancy yes\n User u\n",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			compare(t, dir, write(t, dir, "config", text), []string{"web", "db", "web-1", "x.example.com", "ab"})
		})
	}
	t.Run("includes", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "10.conf", "User from-include\nHost db\n Port 10\n")
		write(t, dir, "20.conf", "Host web\n Port 20\nHost db\n Port 20\n User twenty\n")
		write(t, dir, ".hidden.conf", "Port 4\n")
		root := write(t, dir, "config", fmt.Sprintf("Host web\n Include %s/*.conf\n User after\nHost *\n Port 5\n Include %s/missing %s/20.conf\n", dir, dir, dir))
		compare(t, dir, root, []string{"web", "db", "other"})
	})
}

// TestRandomConfigs builds many small configurations from the supported subset.
func TestRandomConfigs(t *testing.T) {
	need(t)
	rnd := rand.New(rand.NewSource(1))
	pick := func(s ...string) string { return s[rnd.Intn(len(s))] }
	patterns := func() string {
		out := []string{}
		for range 1 + rnd.Intn(3) {
			out = append(out, pick("web", "db", "w*", "*", "!web", "!d?", "*.example.com", "w?b", "db.example.com"))
		}
		return strings.Join(out, " ")
	}
	body := func(n int, include string) string {
		var b strings.Builder
		for range n {
			switch rnd.Intn(10) {
			case 0, 1:
				b.WriteString("Host " + patterns() + "\n")
			case 2:
				b.WriteString("Match " + pick("", "!") + pick("host ", "originalhost ") + strings.ReplaceAll(patterns(), " ", ",") + "\n")
			case 3:
				b.WriteString("HostName " + pick("%h.example.com", "10.0.0.1", "db.example.com") + "\n")
			case 4:
				b.WriteString("User" + pick(" ", "=", " = ") + pick("ann", "\"bo\"", "cy # c") + "\n")
			case 5:
				b.WriteString("Port " + pick("22", "2200", "77") + "\n")
			case 6:
				b.WriteString("IdentityFile " + pick("/k/a", "/k/b", "\"/k/c d\"") + "\n")
			case 7:
				b.WriteString(pick("ProxyJump edge", "ProxyJump a,b@c:9", "ProxyJump none", "ProxyCommand nc %h", "ProxyCommand none") + "\n")
			case 8:
				b.WriteString("ServerAliveInterval " + pick("1", "2") + "\n")
			case 9:
				b.WriteString(include)
			}
		}
		return b.String()
	}
	for i := range 300 {
		dir := t.TempDir()
		write(t, dir, "b.conf", body(6, ""))
		write(t, dir, "a.conf", body(6, "Include "+dir+"/b.conf\n"))
		root := write(t, dir, "config", body(14, "Include "+dir+"/"+pick("a.conf", "*.conf", "b.conf")+"\n"))
		compare(t, dir, root, []string{"web", "db", "db.example.com"})
		if t.Failed() {
			t.Fatalf("configuration %d differs", i)
		}
	}
}
