// Package resolve works out which settings apply to a host name, following the documented subset of
// ssh_config(5): the first value that applies is used, in the order of the lines.
package resolve

import (
	"errors"
	"io/fs"
	"strconv"
	"strings"

	"github.com/jahau/ssh-config-studio/internal/diag"
	"github.com/jahau/ssh-config-studio/internal/fsys"
	"github.com/jahau/ssh-config-studio/internal/sshconf"
)

// MaxHosts bounds how many names are resolved for one configuration.
const MaxHosts = 2_000

// applies has three values, because Match conditions can be unevaluated.
type applies int

const (
	no applies = iota
	maybe
	yes
)

func and(a, b applies) applies { return min(a, b) }

// Value is one occurrence of a setting.
type Value struct {
	Value string   `json:"value"`
	Pos   diag.Pos `json:"pos"`
	block int
}

// Setting is a keyword with the values that a host gets.
type Setting struct {
	Keyword string `json:"keyword"`
	Name    string `json:"name"`
	// Values are in effect. A keyword that is not a list has at most one.
	Values []Value `json:"values"`
	// Ignored values came later than the one in effect.
	Ignored []Value `json:"ignored"`
	// Possible values are in sections with unevaluated Match conditions and would come first.
	Possible []Value        `json:"possible"`
	Status   sshconf.Status `json:"status"`
}

type IdentityStatus string

const (
	Present   IdentityStatus = "present"
	Missing   IdentityStatus = "missing"
	Folder    IdentityStatus = "folder"
	TooOpen   IdentityStatus = "too-open"
	Unchecked IdentityStatus = "unchecked"
	NoFile    IdentityStatus = "none"
)

// Identity is an IdentityFile with what the file system says about it. The file is never opened.
type Identity struct {
	Value  string         `json:"value"`
	Path   string         `json:"path"`
	Status IdentityStatus `json:"status"`
	Note   string         `json:"note"`
	Pos    diag.Pos       `json:"pos"`
}

type Host struct {
	Name     string     `json:"name"`
	HostName string     `json:"hostName"`
	User     string     `json:"user"` // empty: the local user name, which is not looked up
	Port     string     `json:"port"`
	Settings []Setting  `json:"settings"`
	Identity []Identity `json:"identity"`
	// Sections has the positions of the Host and Match lines that apply, Unevaluated those that may.
	Sections    []diag.Pos `json:"sections"`
	Unevaluated []diag.Pos `json:"unevaluated"`
	Route       Route      `json:"route"`

	jump string
}

// Uncertain reports whether an unevaluated Match section could change the result.
func (h *Host) Uncertain() bool {
	for _, s := range h.Settings {
		if len(s.Possible) > 0 {
			return true
		}
	}
	return false
}

func (h *Host) setting(keyword string) *Setting {
	for i := range h.Settings {
		if h.Settings[i].Keyword == keyword {
			return &h.Settings[i]
		}
	}
	return nil
}

func (h *Host) value(keyword string) string {
	if s := h.setting(keyword); s != nil && len(s.Values) > 0 {
		return s.Values[0].Value
	}
	return ""
}

// Resolver resolves names against one configuration and remembers the results.
type Resolver struct {
	Cfg   *sshconf.Config
	Env   sshconf.Env
	cache map[string]*Host
}

func New(cfg *sshconf.Config, env sshconf.Env) *Resolver {
	return &Resolver{Cfg: cfg, Env: env, cache: map[string]*Host{}}
}

// Host returns the settings for name as typed on the ssh command line.
func (r *Resolver) Host(name string) *Host {
	h := r.settings(name)
	if h.Route.Hops == nil {
		h.Route = r.route(name)
	}
	return h
}

func (r *Resolver) settings(name string) *Host {
	if h, ok := r.cache[name]; ok {
		return h
	}
	h := &Host{Name: name, Settings: []Setting{}, Sections: []diag.Pos{}, Unevaluated: []diag.Pos{}, Identity: []Identity{}}
	state := make([]applies, len(r.Cfg.Blocks))
	index := map[string]int{}
	entry := func(d sshconf.Directive) *Setting {
		i, ok := index[d.Keyword]
		if !ok {
			i = len(h.Settings)
			index[d.Keyword] = i
			h.Settings = append(h.Settings, Setting{Keyword: d.Keyword, Name: d.Name, Status: d.Status,
				Values: []Value{}, Ignored: []Value{}, Possible: []Value{}})
		}
		return &h.Settings[i]
	}
	// A section is evaluated when its line is reached, because "Match host" uses the HostName that
	// is known at that point.
	next := 0
	reach := func(upTo int) {
		for ; next <= upTo && next < len(r.Cfg.Blocks); next++ {
			b := r.Cfg.Blocks[next]
			s := r.section(b, name, h)
			if b.Parent >= 0 {
				s = and(s, state[b.Parent])
			}
			state[next] = s
			if b.Kind == sshconf.Global {
				continue
			}
			switch s {
			case yes:
				h.Sections = append(h.Sections, b.Pos)
			case maybe:
				h.Unevaluated = append(h.Unevaluated, b.Pos)
			}
		}
	}
	for _, d := range r.Cfg.Directives {
		reach(d.Block)
		if d.Status == sshconf.Unknown || d.Keyword == "include" || state[d.Block] == no {
			continue
		}
		v := Value{Value: d.Value, Pos: d.Pos, block: d.Block}
		s := entry(d)
		switch {
		case sshconf.IsMulti(d.Keyword):
			if state[d.Block] == maybe {
				s.Possible = append(s.Possible, v)
			} else if !contains(s.Values, v.Value) {
				s.Values = append(s.Values, v)
			}
		case r.taken(h, d.Keyword):
			if state[d.Block] == yes {
				s.Ignored = append(s.Ignored, v)
			}
		case state[d.Block] == maybe:
			s.Possible = append(s.Possible, v)
		default:
			s.Values = append(s.Values, v)
		}
	}
	reach(len(r.Cfg.Blocks) - 1)
	// Entries that only had values from later unevaluated sections carry no information.
	kept := h.Settings[:0]
	for _, s := range h.Settings {
		if len(s.Values)+len(s.Ignored)+len(s.Possible) > 0 {
			kept = append(kept, s)
		}
	}
	h.Settings = kept

	h.HostName = r.hostName(h)
	h.User = h.value("user")
	h.Port = h.value("port")
	if h.Port == "" {
		h.Port = "22"
	}
	h.jump = h.value("proxyjump")
	if strings.EqualFold(h.jump, "none") {
		h.jump = ""
	}
	h.Identity = r.identities(h)
	if len(r.cache) < 2*MaxHosts {
		r.cache[name] = h
	}
	return h
}

func contains(vs []Value, v string) bool {
	for _, x := range vs {
		if x.Value == v {
			return true
		}
	}
	return false
}

// taken reports whether a keyword already has its value. ProxyJump and ProxyCommand compete: the
// one that comes first disables the other, except that a ProxyCommand still counts after
// "ProxyJump none".
func (r *Resolver) taken(h *Host, keyword string) bool {
	switch keyword {
	case "proxyjump":
		return h.value("proxyjump") != "" || h.value("proxycommand") != ""
	case "proxycommand":
		jump := h.value("proxyjump")
		return h.value("proxycommand") != "" || jump != "" && !strings.EqualFold(jump, "none")
	}
	return h.value(keyword) != ""
}

func (r *Resolver) section(b sshconf.Block, name string, h *Host) applies {
	switch b.Kind {
	case sshconf.Global:
		return yes
	case sshconf.Host:
		if sshconf.MatchHost(name, b.Patterns) {
			return yes
		}
		return no
	}
	result := yes
	for _, c := range b.Criteria {
		s := maybe
		switch c.Name {
		case "all":
			s = yes
		case "originalhost":
			s = truth(sshconf.MatchList(name, c.Arg))
		case "host":
			if hn := h.setting("hostname"); hn == nil || len(hn.Possible) == 0 {
				s = truth(sshconf.MatchList(r.hostName(h), c.Arg))
			}
		}
		if c.Negated {
			s = yes - s
		}
		result = and(result, s)
	}
	return result
}

func truth(b bool) applies {
	if b {
		return yes
	}
	return no
}

// hostName returns the address that ssh connects to, or the HostName as written when it contains
// something that is not evaluated.
func (r *Resolver) hostName(h *Host) string {
	v := h.value("hostname")
	if v == "" {
		return h.Name
	}
	if e, why := r.Env.Expand(v, map[byte]string{'h': h.Name}); why == "" && !strings.HasPrefix(v, "~") {
		return e
	}
	return v
}

func (r *Resolver) tokens(h *Host) map[byte]string {
	t := map[byte]string{'h': h.HostName, 'n': h.Name, 'p': h.Port, 'd': r.Env.Home}
	if h.User != "" {
		t['r'] = h.User
	}
	return t
}

func (r *Resolver) identities(h *Host) []Identity {
	ids := []Identity{}
	s := h.setting("identityfile")
	if s == nil {
		return ids
	}
	for _, v := range s.Values {
		id := Identity{Value: v.Value, Path: v.Value, Pos: v.Pos}
		if strings.EqualFold(v.Value, "none") {
			id.Status, id.Note = NoFile, "no key files are used"
		} else {
			r.check(&id, r.tokens(h))
		}
		ids = append(ids, id)
	}
	return ids
}

// check asks the file system about a key file without opening it.
func (r *Resolver) check(id *Identity, tokens map[byte]string) {
	st := r.Env.Style
	id.Status = Unchecked
	p, why := r.Env.Expand(id.Value, tokens)
	if why != "" {
		id.Note = why
		return
	}
	if st.IsNetwork(p) {
		id.Note = "network paths are not opened"
		return
	}
	if !st.IsAbs(p) {
		id.Note = "it is relative to the folder in which ssh is started"
		return
	}
	id.Path = st.Clean(p)
	info, err := r.Env.FS.Stat(id.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		id.Status, id.Note = Missing, "the file does not exist"
		if pub, err := r.Env.FS.Stat(id.Path + ".pub"); err == nil && pub.Regular {
			id.Note = "the private key does not exist, but the public key does; this works only with the key in an agent"
		}
	case err != nil:
		id.Note = sshconf.Reason(err)
	case info.Dir:
		id.Status, id.Note = Folder, "this is a folder"
	case st == fsys.Posix && info.Mode.Perm()&0o077 != 0 && !strings.HasSuffix(id.Path, ".pub"):
		id.Status, id.Note = TooOpen, "other users have access to the file, so OpenSSH does not use the key"
	default:
		id.Status, id.Note = Present, "the file exists; its contents were not read"
	}
}

// ValidPort reports whether s is a port number. OpenSSH accepts service names, too; those are not
// looked up.
func ValidPort(s string) bool {
	n, err := strconv.ParseUint(s, 10, 16)
	return err == nil && n > 0
}
