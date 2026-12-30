package sshconf

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jahau/ssh-config-studio/internal/diag"
	"github.com/jahau/ssh-config-studio/internal/fsys"
)

const home = "/home/sam"

func mem(files map[string]string) *fsys.Mem {
	m := &fsys.Mem{Files: map[string]fsys.MemFile{}}
	for name, data := range files {
		if !strings.HasPrefix(name, "/") {
			name = home + "/.ssh/" + name
		}
		m.Files[name] = fsys.MemFile{Data: data}
	}
	return m
}

func loadMem(t *testing.T, m *fsys.Mem, limits Limits) *Config {
	t.Helper()
	cfg, err := Load(Env{FS: m, Home: home, Limits: limits}, home+"/.ssh/config")
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func codes(cfg *Config) []string {
	out := []string{}
	for _, f := range cfg.Findings {
		out = append(out, f.Code)
	}
	return out
}

func TestSplitArgs(t *testing.T) {
	for in, want := range map[string][]string{
		`a b	c`:            {"a", "b", "c"},
		`"a b" 'c d'`:      {"a b", "c d"},
		`a\ b "c\"d" e\\f`: {"a b", `c"d`, `e\f`},
		`C:\Users\x`:       {`C:\Users\x`},
		`a"b c"d`:          {"ab cd"},
		`a # b`:            {"a"},
		`a#b`:              {"a#b"},
		`"" x`:             {"", "x"},
		``:                 {},
		`"\ x"`:            {`\ x`},
	} {
		if got, err := splitArgs(in); err != nil || !slices.Equal(got, want) {
			t.Errorf("splitArgs(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{`"a`, `'a`, `a "b' c`, `"a\"`} {
		if _, err := splitArgs(in); err == nil {
			t.Errorf("splitArgs(%q) must fail", in)
		}
	}
}

func TestPatterns(t *testing.T) {
	for _, c := range []struct {
		name, pattern string
		want          bool
	}{
		{"web", "web", true}, {"web", "Web", false}, {"web", "w?b", true}, {"web", "w?", false}, {"web", "*", true},
		{"", "*", true}, {"a.example.com", "*.example.com", true}, {"example.com", "*.example.com", false},
		{"abcabd", "*abd", true}, {"web", "", false}, {"web", "web*?", false},
	} {
		if got := MatchPattern(c.name, c.pattern); got != c.want {
			t.Errorf("MatchPattern(%q, %q) = %v", c.name, c.pattern, got)
		}
	}
	if MatchHost("web", []string{"*", "!web"}) || MatchHost("web", []string{"!db"}) || !MatchHost("web", []string{"!db", "w*"}) {
		t.Error("negation is wrong")
	}
	if MatchPattern(strings.Repeat("a", 5000), strings.Repeat("*a", 2000)+"b") {
		t.Error("must not match")
	}
}

func TestIncludes(t *testing.T) {
	cfg := loadMem(t, mem(map[string]string{
		"config":           "Host web\n  Include conf.d/*.conf ~/.ssh/extra\n  User after\n",
		"conf.d/b.conf":    "Port 2\n",
		"conf.d/a.conf":    "Port 1\nHost db\nPort 3\n",
		"conf.d/.c.conf":   "Port 4\n",
		"conf.d/d.conf~":   "Port 5\n",
		"/home/sam/unused": "",
		"extra":            "Compression yes\n",
	}), Limits{})
	got := []string{}
	for _, d := range cfg.Directives {
		if d.Keyword != "include" {
			got = append(got, fmt.Sprintf("%s %s in %d", d.Name, d.Value, d.Block))
		}
	}
	// "Host db" in a.conf ends with that file. The lines after Include belong to "Host web" again.
	want := []string{"Port 1 in 1", "Port 3 in 2", "Port 2 in 1", "Compression yes in 1", "User after in 1"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if cfg.Blocks[2].Parent != 1 {
		t.Error("a section in an included file must depend on the section with the Include line")
	}
	if len(cfg.Findings) != 0 {
		t.Errorf("findings: %v", cfg.Findings)
	}
}

func TestRecursiveIncludes(t *testing.T) {
	m := mem(map[string]string{"config": "Include a\nUser x\n", "a": "Include b\n", "b": "Include link\nInclude config\n"})
	m.Files[home+"/.ssh/link"] = fsys.MemFile{Link: home + "/.ssh/a"}
	cfg := loadMem(t, m, Limits{})
	if got := codes(cfg); !slices.Equal(got, []string{"include-recursive", "include-recursive"}) {
		t.Errorf("got %v", got)
	}
	if len(cfg.Files) != 3 || cfg.Directives[len(cfg.Directives)-1].Keyword != "user" {
		t.Error("reading must continue after a recursive Include")
	}
	// The same file twice, one after the other, is not recursive.
	if cfg := loadMem(t, mem(map[string]string{"config": "Include a\nInclude a\n", "a": "User x\n"}), Limits{}); len(cfg.Findings) != 0 || len(cfg.Files) != 3 {
		t.Errorf("got %v", cfg.Findings)
	}
}

func TestLimits(t *testing.T) {
	limits := DefaultLimits
	deep := map[string]string{"config": "Include 1\n"}
	for i := 1; i < 30; i++ {
		deep[fmt.Sprint(i)] = fmt.Sprintf("Include %d\n", i+1)
	}
	if cfg := loadMem(t, mem(deep), limits); !slices.Contains(codes(cfg), "include-depth") || len(cfg.Files) != 17 || !cfg.Incomplete {
		t.Errorf("depth: %v, %d files", codes(cfg), len(cfg.Files))
	}

	// Each level includes the next one twice. Without a limit this would read 2^15 files.
	wide := map[string]string{"config": "Include 1 1\n", "15": ""}
	for i := 1; i < 15; i++ {
		wide[fmt.Sprint(i)] = fmt.Sprintf("Include %d %d\n", i+1, i+1)
	}
	if cfg := loadMem(t, mem(wide), limits); !slices.Contains(codes(cfg), "limit-files") || len(cfg.Files) > limits.Files {
		t.Errorf("files: %v, %d files", codes(cfg), len(cfg.Files))
	}

	limits.Directives, limits.LineLength, limits.DirEntries, limits.Findings = 3, 50, 2, 4
	if cfg := loadMem(t, mem(map[string]string{"config": strings.Repeat("User x\n", 10)}), limits); len(cfg.Directives) != 3 || !slices.Equal(codes(cfg), []string{"limit-directives"}) {
		t.Errorf("directives: %v", codes(cfg))
	}
	if cfg := loadMem(t, mem(map[string]string{"config": "User " + strings.Repeat("x", 60) + "\n"}), limits); !slices.Equal(codes(cfg), []string{"limit-line"}) {
		t.Errorf("line: %v", codes(cfg))
	}
	if cfg := loadMem(t, mem(map[string]string{"config": "Include d/*\n", "d/1": "", "d/2": "", "d/3": ""}), limits); !slices.Contains(codes(cfg), "limit-include") {
		t.Errorf("entries: %v", codes(cfg))
	}
	if cfg := loadMem(t, mem(map[string]string{"config": strings.Repeat("User\n", 20)}), limits); len(cfg.Findings) != 5 || cfg.Findings[4].Code != "limit-findings" {
		t.Errorf("findings: %v", codes(cfg))
	}
	limits.FileSize = 5
	if _, err := Load(Env{FS: mem(map[string]string{"config": "User xyz\n"}), Home: home, Limits: limits}, home+"/.ssh/config"); err == nil {
		t.Error("a large file must be refused")
	}
}

func TestMalformedFiles(t *testing.T) {
	for text, want := range map[string]string{
		"Host \"web\nUser x\n":               "syntax",
		"Host\n":                             "syntax",
		"User\n":                             "syntax",
		"User a b\n":                         "syntax",
		"HostName \"\"\n":                    "syntax",
		"Match host\n":                       "syntax",
		"Match\n":                            "syntax",
		"Match all host x\n":                 "syntax",
		"Nonsense 1\n":                       "unknown-keyword",
		"\x00\x01\x02":                       "not-text",
		"\xff\xfeH\x00o\x00s\x00t\x00":       "not-text",
		"\ufeffHost web\n":                   "byte-order-mark",
		"User \xff\n":                        "not-utf8",
		"Host !web\n":                        "host-never",
		"Host a,b\n":                         "host-comma",
		"Include [\n":                        "include-pattern",
		"Include nothing\n":                  "include-missing",
		"Include ${DIR}/x\n":                 "include-unevaluated",
		"Include ~bob/x\n":                   "include-unevaluated",
		"Include /home\n":                    "include-unreadable",
		"Match exec \"touch /tmp/x\"\n":      "match-unevaluated",
		"Match user bob\n":                   "match-unevaluated",
		"Match nonsense secret-value all\n":  "syntax",
		"Match nonsense secret-value\n":      "match-unevaluated",
		"Host web\n = \n":                    "unknown-keyword",
		"IgnoreUnknown x*\nXyz 1\nAbc 1\n":   "unknown-keyword",
		"Match host=\nUser x\nMatch host \n": "syntax",
	} {
		cfg := loadMem(t, mem(map[string]string{"config": text}), Limits{})
		if got := codes(cfg); !slices.Equal(got, []string{want}) {
			t.Errorf("%q: got %v, want %s", text, got, want)
		}
	}
}

// A stray line can contain anything, such as a password. Only the first word is kept.
func TestUnknownLinesKeepNoValue(t *testing.T) {
	cfg := loadMem(t, mem(map[string]string{"config": "Passwort hunter2\nMatch nonsense hunter2\nUser \"hunter2\n"}), Limits{})
	if strings.Contains(fmt.Sprint(cfg.Findings, cfg.Directives), "hunter2") {
		t.Error("the value of a line that is not understood was kept")
	}
	for _, f := range cfg.Findings {
		for _, p := range f.Parts {
			if p.Kind == diag.Text && strings.Contains(p.Text, "Passwort") {
				t.Error("an unknown word must be marked as a value")
			}
		}
	}
}

func TestBrokenHostLineDoesNotLeakSettings(t *testing.T) {
	cfg := loadMem(t, mem(map[string]string{"config": "Host web\nPort 1\nHost \"db\nPort 2\n"}), Limits{})
	last := cfg.Directives[len(cfg.Directives)-1]
	if b := cfg.Blocks[last.Block]; len(b.Patterns) != 0 {
		t.Errorf("settings after a broken Host line went to %v", b)
	}
}

func TestKeysAreNeverOpened(t *testing.T) {
	const key = "-----BEGIN OPENSSH PRIVATE KEY-----\nMADE-UP\n"
	m := mem(map[string]string{
		"config": "IdentityFile ~/.ssh/work\nInclude *\n", "work": key, "id_rsa": key, "id_rsa.pub": "ssh-rsa AAAA", "server.pem": key,
		"known_hosts": "x", "authorized_keys": "x", "unlisted": key, "other": "Host other\n",
	})
	cfg := loadMem(t, m, Limits{})
	opened := map[string]bool{}
	for _, r := range m.Reads {
		opened[strings.TrimPrefix(r, home+"/.ssh/")] = true
	}
	// "unlisted" can only be recognized by its first bytes. TestKeyIsNotReadBeyondItsHeader covers it.
	if len(opened) != 3 || !opened["config"] || !opened["other"] || !opened["unlisted"] {
		t.Errorf("opened %v", opened)
	}
	if len(cfg.Files) != 2 {
		t.Errorf("%d files were evaluated", len(cfg.Files))
	}
	if strings.Contains(fmt.Sprint(cfg), "MADE-UP") {
		t.Error("key data is in the result")
	}
	if _, err := Load(Env{FS: m, Home: home}, home+"/.ssh/id_rsa"); err == nil {
		t.Error("a key was opened as a configuration")
	}
}

func TestPermissionsOfIncludedFiles(t *testing.T) {
	m := mem(map[string]string{"config": "Include a\n"})
	m.Files[home+"/.ssh/a"] = fsys.MemFile{Data: "User x\n", Mode: 0o664}
	if cfg := loadMem(t, m, Limits{}); !slices.Equal(codes(cfg), []string{"config-permissions"}) {
		t.Errorf("got %v", codes(cfg))
	}
}

func FuzzLoad(f *testing.F) {
	f.Add("Host a b !c\n HostName %h\nMatch host \"x\" exec y\nInclude a*\n")
	f.Add("\"User\"=\"x\\\"\n\\\nHost\t=\t'\r\n")
	f.Fuzz(func(t *testing.T, text string) {
		m := mem(map[string]string{"config": text, "a": text})
		cfg, err := Load(Env{FS: m, Home: home}, home+"/.ssh/config")
		if err != nil {
			return
		}
		for _, d := range cfg.Directives {
			if d.Block < 0 || d.Block >= len(cfg.Blocks) || d.Pos.File >= len(cfg.Files) || d.Pos.Line < 1 || d.Pos.Line > len(cfg.Files[d.Pos.File].Lines) {
				t.Fatalf("bad position: %+v", d)
			}
		}
	})
}
