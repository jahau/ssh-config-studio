package resolve

import (
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/jahau/ssh-config-studio/internal/diag"
	"github.com/jahau/ssh-config-studio/internal/sshconf"
)

const (
	// MaxHops bounds the length of one route.
	MaxHops = 64
	// MaxNodes and MaxEdges bound the graph.
	MaxNodes = 500
	MaxEdges = 2_000
)

// Hop is one computer on the way to a host.
type Hop struct {
	Name string `json:"name"`
	User string `json:"user"` // from the ProxyJump value, not from the section of the hop
	Port string `json:"port"`
}

type Problem string

const (
	Loop      Problem = "loop"
	TooLong   Problem = "too-long"
	Malformed Problem = "malformed"
)

// Route is the way that ssh takes to a host, in the order of the connections.
type Route struct {
	Hops    []Hop   `json:"hops"`
	Problem Problem `json:"problem"`
	// LoopNames starts and ends with the same name.
	LoopNames []string `json:"loopNames"`
}

var errJump = errors.New("not a valid ProxyJump value")

// ParseJump reads a ProxyJump value: hops separated by commas, each [user@]host[:port] or an ssh:// URI.
func ParseJump(value string) ([]Hop, error) {
	hops := []Hop{}
	for _, part := range strings.Split(value, ",") {
		if len(hops) >= MaxHops {
			return nil, errJump
		}
		if uri, ok := strings.CutPrefix(part, "ssh://"); ok {
			part = strings.TrimSuffix(uri, "/")
		}
		var h Hop
		if i := strings.LastIndexByte(part, '@'); i >= 0 {
			h.User, part = part[:i], part[i+1:]
			if h.User == "" {
				return nil, errJump
			}
		}
		if rest, ok := strings.CutPrefix(part, "["); ok {
			name, tail, ok := strings.Cut(rest, "]")
			if !ok || tail != "" && !strings.HasPrefix(tail, ":") {
				return nil, errJump
			}
			h.Name, h.Port = name, strings.TrimPrefix(tail, ":")
			if tail != "" && !ValidPort(h.Port) {
				return nil, errJump
			}
		} else {
			var ok bool
			if h.Name, h.Port, ok = strings.Cut(part, ":"); ok && !ValidPort(h.Port) {
				return nil, errJump // also an IPv6 address without brackets
			}
		}
		if h.Name == "" || strings.HasPrefix(h.Name, "-") || strings.ContainsAny(h.Name, "/ \t\"'`$\\;&<>|(){}") {
			return nil, errJump
		}
		hops = append(hops, h)
	}
	return hops, nil
}

// jumps returns the hops that the configuration of name lists itself.
func (r *Resolver) jumps(name string) ([]Hop, error) {
	h := r.settings(name)
	if h.jump == "" {
		return nil, nil
	}
	hops, err := ParseJump(h.jump)
	if err != nil {
		return nil, err
	}
	for i := range hops {
		if !strings.Contains(hops[i].Name+hops[i].User, "%") {
			continue
		}
		var why, whyUser string
		t := r.tokens(h)
		delete(t, 'd')
		if hops[i].Name, why = r.Env.Expand(hops[i].Name, t); why != "" {
			return nil, errJump
		}
		if hops[i].User, whyUser = r.Env.Expand(hops[i].User, t); whyUser != "" {
			return nil, errJump
		}
	}
	return hops, nil
}

// route follows ProxyJump. For "ProxyJump a,b" ssh connects to b through a, and to a as the
// configuration of a says. So only the first hop of each list is looked up again.
func (r *Resolver) route(name string) Route {
	out := Route{Hops: []Hop{}, LoopNames: []string{}}
	seen := []string{name}
	for at := name; ; {
		hops, err := r.jumps(at)
		if err != nil {
			out.Problem = Malformed
			return out
		}
		if len(hops) == 0 {
			return out
		}
		out.Hops = append(slices.Clone(hops), out.Hops...)
		at = hops[0].Name
		if i := slices.Index(seen, at); i >= 0 {
			out.Problem = Loop
			out.LoopNames = append(slices.Clone(seen[i:]), at)
			// The names were collected from the target outwards. Connections go the other way.
			slices.Reverse(out.LoopNames)
			return out
		}
		if len(out.Hops) > MaxHops {
			out.Hops = out.Hops[len(out.Hops)-MaxHops:]
			out.Problem = TooLong
			return out
		}
		seen = append(seen, at)
	}
}

type NodeKind string

const (
	Configured NodeKind = "host"     // named on a Host line
	External   NodeKind = "external" // only mentioned by ProxyJump
	Pattern    NodeKind = "pattern"  // a Host line with wildcards that sets ProxyJump
)

type Node struct {
	Name     string    `json:"name"`
	Kind     NodeKind  `json:"kind"`
	HostName string    `json:"hostName"`
	Pos      *diag.Pos `json:"pos"`
}

// Edge means that the connection to To goes through From.
type Edge struct {
	From string   `json:"from"`
	To   string   `json:"to"`
	Loop bool     `json:"loop"`
	Pos  diag.Pos `json:"pos"` // the ProxyJump line
}

type Graph struct {
	Nodes     []Node `json:"nodes"`
	Edges     []Edge `json:"edges"`
	Truncated bool   `json:"truncated"`
}

// Graph returns all ProxyJump connections of the configuration.
func (r *Resolver) Graph(names []string) Graph {
	g := Graph{Nodes: []Node{}, Edges: []Edge{}}
	configured := map[string]*diag.Pos{}
	for i := range r.Cfg.Blocks {
		b := &r.Cfg.Blocks[i]
		for _, p := range b.Patterns {
			if _, ok := configured[p]; !ok && !sshconf.IsPattern(p) {
				configured[p] = &b.Pos
			}
		}
	}
	nodes := map[string]bool{}
	node := func(n Node) bool {
		if nodes[n.Name] {
			return true
		}
		if len(g.Nodes) >= MaxNodes {
			g.Truncated = true
			return false
		}
		nodes[n.Name] = true
		g.Nodes = append(g.Nodes, n)
		return true
	}
	named := func(name string) Node {
		n := Node{Name: name, Kind: External, HostName: r.settings(name).HostName}
		if pos, ok := configured[name]; ok {
			n.Kind, n.Pos = Configured, pos
		}
		return n
	}
	edges := map[[2]string]bool{}
	var queue []string
	chain := func(target Node, hops []Hop, pos diag.Pos, loop bool) {
		for i, h := range hops {
			to := target
			if i+1 < len(hops) {
				to = named(hops[i+1].Name)
			}
			key := [2]string{h.Name, to.Name}
			if edges[key] {
				continue
			}
			if len(g.Edges) >= MaxEdges || !node(named(h.Name)) || !node(to) {
				g.Truncated = true
				return
			}
			edges[key] = true
			g.Edges = append(g.Edges, Edge{From: h.Name, To: to.Name, Loop: loop, Pos: pos})
		}
		queue = append(queue, hops[0].Name)
	}
	queue = append(queue, names...)
	done := map[string]bool{}
	follow := func() {
		for len(queue) > 0 && !g.Truncated {
			name := queue[0]
			queue = queue[1:]
			if done[name] {
				continue
			}
			done[name] = true
			hops, err := r.jumps(name)
			if err != nil || len(hops) == 0 {
				continue
			}
			rt := r.route(name)
			loop := rt.Problem == Loop && slices.Contains(rt.LoopNames, name)
			chain(named(name), hops, r.settings(name).setting("proxyjump").Values[0].Pos, loop)
		}
	}
	follow()
	for _, d := range r.Cfg.Directives {
		b := r.Cfg.Blocks[d.Block]
		if g.Truncated || d.Keyword != "proxyjump" || b.Kind != sshconf.Host || !slices.ContainsFunc(b.Patterns, isWild) {
			continue
		}
		if hops, err := ParseJump(d.Value); err == nil && !strings.EqualFold(d.Value, "none") {
			pos := b.Pos
			chain(Node{Name: strings.Join(b.Patterns, " "), Kind: Pattern, Pos: &pos}, hops, d.Pos, false)
		}
	}
	follow()
	sort.SliceStable(g.Nodes, func(i, j int) bool { return g.Nodes[i].Name < g.Nodes[j].Name })
	sort.SliceStable(g.Edges, func(i, j int) bool {
		a, b := g.Edges[i], g.Edges[j]
		if a.From != b.From {
			return a.From < b.From
		}
		return a.To < b.To
	})
	return g
}

func isWild(p string) bool { return strings.ContainsAny(p, "*?") && !strings.HasPrefix(p, "!") }
