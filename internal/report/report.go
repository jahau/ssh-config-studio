// Package report writes a summary that is meant to be shared. Names, addresses, users and paths are
// replaced unless the user asks for them. Commands, environment values and unknown words are never
// included, and private keys cannot be, because nothing in the application reads them.
package report

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/jahau/ssh-config-studio/internal/diag"
	"github.com/jahau/ssh-config-studio/internal/resolve"
	"github.com/jahau/ssh-config-studio/internal/sshconf"
)

// Options says what is included in clear text.
type Options struct {
	Names     bool `json:"names"`     // Host names and patterns
	Addresses bool `json:"addresses"` // HostName values and user names
	Paths     bool `json:"paths"`     // with "~" for the home folder
}

type Report struct {
	Format     string    `json:"format"`
	Version    int       `json:"version"`
	Tool       string    `json:"tool"`
	Included   Options   `json:"included"`
	Incomplete bool      `json:"incomplete"`
	Files      []File    `json:"files"`
	Hosts      []Host    `json:"hosts"`
	Findings   []Finding `json:"findings"`
}

type File struct {
	Name  string `json:"name"`
	Lines int    `json:"lines"`
}

type Host struct {
	Name     string     `json:"name"`
	Address  string     `json:"address"`
	User     string     `json:"user,omitempty"`
	Port     string     `json:"port"`
	Route    []string   `json:"route"`
	Problem  string     `json:"routeProblem,omitempty"`
	Identity []Identity `json:"identity"`
	// Other has the names of further settings, without their values.
	Other     []string `json:"otherSettings"`
	Uncertain bool     `json:"uncertain"`
}

type Identity struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}

type Finding struct {
	Severity diag.Severity `json:"severity"`
	Code     string        `json:"code"`
	File     string        `json:"file,omitempty"`
	Line     int           `json:"line,omitempty"`
	Message  string        `json:"message"`
}

type redactor struct {
	opt   Options
	env   sshconf.Env
	seen  map[string]string
	count map[string]int
}

func (r *redactor) replace(group, text string) string {
	key := group + "\x00" + text
	if s, ok := r.seen[key]; ok {
		return s
	}
	r.count[group]++
	s := fmt.Sprintf("%s-%d", group, r.count[group])
	r.seen[key] = s
	return s
}

func (r *redactor) alias(s string) string {
	if r.opt.Names || s == "*" {
		return clean(s)
	}
	if strings.ContainsAny(s, "*?!") {
		return r.replace("pattern", s)
	}
	return r.replace("host", s)
}

func (r *redactor) address(s string) string {
	if r.opt.Addresses {
		return clean(s)
	}
	return r.replace("address", s)
}

func (r *redactor) user(s string) string {
	if r.opt.Addresses {
		return clean(s)
	}
	return r.replace("user", s)
}

func (r *redactor) path(s string) string {
	if !r.opt.Paths {
		if f, ok := r.seen["file\x00"+s]; ok {
			return f
		}
		return r.replace("path", s)
	}
	st := r.env.Style
	home := st.Key(r.env.Home)
	if rest, ok := strings.CutPrefix(st.Key(s), home); ok && home != "" && (rest == "" || rest[0] == '/' || rest[0] == '\\') {
		return clean("~" + st.Clean(s)[len(st.Clean(r.env.Home)):])
	}
	return clean(s)
}

func (r *redactor) part(p diag.Part) string {
	switch p.Kind {
	case diag.Text:
		return p.Text
	case diag.Alias:
		return r.alias(p.Text)
	case diag.Host:
		return r.address(p.Text)
	case diag.User:
		return r.user(p.Text)
	case diag.Path:
		return r.path(p.Text)
	}
	return "[hidden]"
}

// clean removes control and formatting characters, which could rearrange the text around them.
func clean(s string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			return '\ufffd'
		}
		return c
	}, s)
}

// Build makes a report about the named hosts.
func Build(r *resolve.Resolver, names []string, findings []diag.Finding, opt Options, tool string) Report {
	red := &redactor{opt: opt, env: r.Env, seen: map[string]string{}, count: map[string]int{}}
	out := Report{Format: "ssh-config-studio/report", Version: 1, Tool: tool, Included: opt, Incomplete: r.Cfg.Incomplete,
		Files: []File{}, Hosts: []Host{}, Findings: []Finding{}}
	// Numbered first, so that the placeholders follow the order of the lists.
	for _, f := range r.Cfg.Files {
		red.replace("file", f.Path)
	}
	for _, n := range names {
		red.replace("host", n)
	}
	for _, f := range r.Cfg.Files {
		out.Files = append(out.Files, File{Name: red.path(f.Path), Lines: len(f.Lines)})
	}
	for _, n := range names {
		h := r.Host(n)
		e := Host{Name: red.alias(n), Address: "same as the name", Port: h.Port, Route: []string{}, Problem: string(h.Route.Problem),
			Identity: []Identity{}, Other: []string{}, Uncertain: h.Uncertain()}
		if !resolve.ValidPort(h.Port) {
			e.Port = "invalid"
		}
		if h.HostName != n {
			e.Address = red.address(h.HostName)
		}
		if h.User != "" {
			e.User = red.user(h.User)
		}
		for _, hop := range h.Route.Hops {
			e.Route = append(e.Route, red.alias(hop.Name))
		}
		for _, id := range h.Identity {
			p := red.path(id.Path)
			if id.Status == resolve.NoFile {
				p = "none"
			}
			e.Identity = append(e.Identity, Identity{Path: p, Status: string(id.Status)})
		}
		for _, s := range h.Settings {
			if !slices.Contains([]string{"hostname", "user", "port", "identityfile", "proxyjump"}, s.Keyword) && len(s.Values) > 0 {
				e.Other = append(e.Other, s.Name)
			}
		}
		out.Hosts = append(out.Hosts, e)
	}
	for _, f := range findings {
		var msg strings.Builder
		for _, p := range f.Parts {
			msg.WriteString(red.part(p))
		}
		e := Finding{Severity: f.Severity, Code: f.Code, Message: msg.String()}
		if f.Pos != nil {
			e.File, e.Line = red.path(r.Cfg.Files[f.Pos.File].Path), f.Pos.Line
		}
		out.Findings = append(out.Findings, e)
	}
	return out
}

// JSON writes the report as JSON.
func JSON(r Report) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	err := e.Encode(r)
	return b.Bytes(), err
}

var mdSpecial = strings.NewReplacer(`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "|", `\|`,
	"<", "&lt;", ">", "&gt;", "&", "&amp;", "#", `\#`, "!", `\!`, "~", `\~`, "@", "@\u200b", "://", ":\u200b//")

func md(s string) string { return mdSpecial.Replace(s) }

// Markdown writes the report for people.
func Markdown(r Report) []byte {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	p("# SSH configuration report\n\nMade with %s. No host was contacted, no key was read and no command was run.\n\n", md(r.Tool))
	shown := []string{}
	for _, x := range []struct {
		on   bool
		text string
	}{{r.Included.Names, "host names"}, {r.Included.Addresses, "addresses and user names"}, {r.Included.Paths, "file paths"}} {
		if x.on {
			shown = append(shown, x.text)
		}
	}
	if len(shown) == 0 {
		p("Names, addresses, users and paths are replaced with numbered placeholders.\n\n")
	} else {
		p("**Contains %s in clear text.** Everything else is replaced with numbered placeholders.\n\n", strings.Join(shown, ", "))
	}
	if r.Incomplete {
		p("**Incomplete:** some parts of the configuration could not be read or evaluated. See the findings.\n\n")
	}
	p("## Hosts\n\n")
	if len(r.Hosts) == 0 {
		p("No Host line names a single host.\n\n")
	} else {
		p("| Host | Address | User | Port | Connects through | Key files | Other settings |\n| --- | --- | --- | --- | --- | --- | --- |\n")
		for _, h := range r.Hosts {
			ids := []string{}
			for _, i := range h.Identity {
				if i.Path == "none" {
					ids = append(ids, "none")
				} else {
					ids = append(ids, i.Path+" ("+i.Status+")")
				}
			}
			route := strings.Join(h.Route, " → ")
			if h.Problem != "" {
				route = strings.TrimSpace(route + " (" + h.Problem + ")")
			}
			name := md(h.Name)
			if h.Uncertain {
				name += " (uncertain)"
			}
			p("| %s | %s | %s | %s | %s | %s | %s |\n", name, md(h.Address), dash(h.User), h.Port, dash(route),
				dash(strings.Join(ids, ", ")), dash(strings.Join(h.Other, ", ")))
		}
		p("\n“Uncertain” means that a Match condition was not evaluated and could change the settings.\n\n")
	}
	p("## Findings\n\n")
	if len(r.Findings) == 0 {
		p("None.\n\n")
	}
	for _, f := range r.Findings {
		p("- **%s** ", f.Severity)
		if f.Line > 0 {
			p("%s, line %d: ", md(f.File), f.Line)
		}
		p("%s\n", md(f.Message))
	}
	if len(r.Findings) > 0 {
		p("\n")
	}
	p("## Files\n\n")
	for _, f := range r.Files {
		p("- %s, %d lines\n", md(f.Name), f.Lines)
	}
	return []byte(b.String())
}

func dash(s string) string {
	if s == "" {
		return "–"
	}
	return md(s)
}
