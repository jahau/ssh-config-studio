package snapshot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/jahau/ssh-config-studio/internal/fsys"
	"github.com/jahau/ssh-config-studio/internal/resolve"
	"github.com/jahau/ssh-config-studio/internal/sshconf"
)

func take(t *testing.T, config string) *Snapshot {
	t.Helper()
	env := sshconf.Env{FS: &fsys.Mem{Files: map[string]fsys.MemFile{"/h/.ssh/config": {Data: config}}}, Home: "/h"}
	cfg, err := sshconf.Load(env, "/h/.ssh/config")
	if err != nil {
		t.Fatal(err)
	}
	return Take(resolve.New(cfg, env), cfg.Aliases())
}

func describe(d Diff) string {
	var b strings.Builder
	for _, list := range [][]EntryDiff{d.Hosts, d.Sections} {
		for _, e := range list {
			fmt.Fprintf(&b, "%s %s\n", e.Kind, e.Name)
			for _, c := range e.Changes {
				fmt.Fprintf(&b, "  %s %s %q %q\n", c.Kind, c.Name, c.Before, c.After)
			}
		}
	}
	return b.String()
}

func TestCompare(t *testing.T) {
	before := take(t, "Host web\n User a\n IdentityFile x\nHost old\n Port 1\nHost same\n Port 2\nHost *\n Compression no\nMatch user z\n Port 9\n")
	after := take(t, "# moved\nHost same\n Port 2\n\nHost web new\n User b\n IdentityFile x\n IdentityFile y\nHost *\n Compression no\n Port 7\n")
	d := Compare(before, after)
	want := `added new
  added compression [] ["no"]
  added identityfile [] ["x" "y"]
  added port [] ["7"]
  added user [] ["b"]
removed old
  removed compression ["no"] []
  removed port ["1"] []
changed web
  changed identityfile ["x"] ["x" "y"]
  changed port [] ["7"]
  changed user ["a"] ["b"]
changed Host *
  added port [] ["7"]
removed Match user z
  removed port ["9"] []
`
	// The port of “web” was only possible before, and is certain after.
	if got := describe(d); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if d.Unchanged != 1 {
		t.Errorf("%d unchanged", d.Unchanged)
	}
	if s := describe(Compare(before, before)); s != "" {
		t.Errorf("a snapshot differs from itself: %s", s)
	}
}

func TestRoundTrip(t *testing.T) {
	const config = "Host web <x>\n ProxyCommand nc %h\nMatch exec x\n User y\n"
	a, err := Encode(take(t, config))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Encode(take(t, config))
	if !bytes.Equal(a, b) {
		t.Error("the same configuration gives different snapshots")
	}
	s, err := Decode(a)
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := Encode(s); !bytes.Equal(a, c) {
		t.Error("the snapshot changes when it is read and written")
	}
}

func TestDecodeRefuses(t *testing.T) {
	good := `{"format":"ssh-config-studio/snapshot","version":1,"incomplete":false,"hosts":[{"name":"a","settings":[]}],"sections":[]}`
	if _, err := Decode([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"", "[]", "{}", good + "x", good + good,
		strings.Replace(good, `"version":1`, `"version":2`, 1),
		strings.Replace(good, `"incomplete"`, `"other"`, 1),
		strings.Replace(good, `"name":"a"`, `"name":""`, 1),
		strings.Replace(good, `"settings":[]}`, `"settings":[]},{"name":"a","settings":[]}`, 1),
		strings.Replace(good, `"settings":[]`, `"settings":[{"name":"user","values":[]},{"name":"user","values":[]}]`, 1),
		strings.Replace(good, `"hosts":[`, `"hosts":["x",`, 1),
		strings.Repeat("[", 20000),
	} {
		if s, err := Decode([]byte(bad)); err == nil {
			out, _ := json.Marshal(s)
			t.Errorf("%.80q was accepted as %.80s", bad, out)
		}
	}
}
