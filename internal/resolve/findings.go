package resolve

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/jahau/ssh-config-studio/internal/diag"
	"github.com/jahau/ssh-config-studio/internal/sshconf"
)

// Findings checks the settings of the given names and returns the results together with the
// findings from reading the files: errors first, then in the order of the lines.
func (r *Resolver) Findings(names []string) []diag.Finding {
	out := slices.Clone(r.Cfg.Findings)
	seen := map[string]bool{}
	add := func(key string, sev diag.Severity, code string, pos *diag.Pos, parts ...diag.Part) {
		key = code + "\x00" + key
		if !seen[key] {
			seen[key] = true
			out = append(out, diag.New(sev, code, pos, parts...))
		}
	}
	checked := map[diag.Pos]bool{}
	for _, name := range names {
		h := r.Host(name)
		r.shadowed(h, add)
		for _, id := range h.Identity {
			checked[id.Pos] = true
			identityFinding(id, add)
		}
		routeFindings(h, add)
	}
	for i := range r.Cfg.Directives {
		d := &r.Cfg.Directives[i]
		switch d.Keyword {
		case "port":
			if !ValidPort(d.Value) {
				add(place(d.Pos), diag.Error, "port-invalid", &d.Pos, diag.T("Port “"), diag.V(d.Value), diag.T("” is not a number from 1 to 65535. Service names are not looked up."))
			}
		case "proxyjump":
			if _, err := ParseJump(d.Value); err != nil && !strings.EqualFold(d.Value, "none") {
				add(place(d.Pos), diag.Error, "proxyjump-invalid", &d.Pos, diag.T("The ProxyJump value is not a list of [user@]host[:port] entries, separated by commas without spaces. Quotation marks are not allowed, and IPv6 addresses need brackets."))
			}
		case "proxycommand":
			if !strings.EqualFold(d.Value, "none") {
				add(place(d.Pos), diag.Notice, "command-not-run", &d.Pos, diag.T("ProxyCommand was not run. The way it connects is not part of the jump graph."))
			}
		case "hostname":
			if _, why := r.Env.Expand(d.Value, map[byte]string{'h': ""}); why != "" {
				add(place(d.Pos), diag.Notice, "hostname-unevaluated", &d.Pos, diag.T("HostName is shown as written: "+why+"."))
			}
		case "identityfile":
			// Lines that no named host uses, such as those for “Host *.example.com”.
			if !checked[d.Pos] && !strings.EqualFold(d.Value, "none") {
				id := Identity{Value: d.Value, Path: d.Value, Pos: d.Pos}
				r.check(&id, map[byte]string{'d': r.Env.Home})
				if id.Status == Unchecked && strings.Contains(id.Note, "token") {
					id.Note = "it depends on the host name"
				}
				identityFinding(id, add)
			}
		}
	}
	rank := map[diag.Severity]int{diag.Error: 0, diag.Warning: 1, diag.Notice: 2}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if rank[a.Severity] != rank[b.Severity] {
			return rank[a.Severity] < rank[b.Severity]
		}
		if a.Pos == nil || b.Pos == nil {
			return a.Pos == nil && b.Pos != nil
		}
		if a.Pos.File != b.Pos.File {
			return a.Pos.File < b.Pos.File
		}
		return a.Pos.Line < b.Pos.Line
	})
	return out
}

type adder func(key string, sev diag.Severity, code string, pos *diag.Pos, parts ...diag.Part)

func place(p diag.Pos) string { return fmt.Sprintf("%d:%d", p.File, p.Line) }

func (r *Resolver) line(p diag.Pos, from diag.Pos) []diag.Part {
	if p.File == from.File {
		return []diag.Part{diag.T(fmt.Sprintf("line %d", p.Line))}
	}
	return []diag.Part{diag.T(fmt.Sprintf("line %d of ", p.Line)), diag.P(r.Cfg.Files[p.File].Path)}
}

// names reports whether a section lists the host literally rather than through a wildcard.
func (r *Resolver) names(block int, host string) bool {
	return slices.Contains(r.Cfg.Blocks[block].Patterns, host)
}

func (r *Resolver) shadowed(h *Host, add adder) {
	jump, command := h.setting("proxyjump"), h.setting("proxycommand")
	for _, s := range h.Settings {
		if s.Status == sshconf.Unknown {
			continue
		}
		for _, late := range s.Ignored {
			winners := s.Values
			if len(winners) == 0 && s.Keyword == "proxyjump" && command != nil {
				winners = command.Values
			}
			if len(winners) == 0 && s.Keyword == "proxycommand" && jump != nil {
				winners = jump.Values
			}
			if len(winners) == 0 {
				continue
			}
			first := winners[0]
			key := place(late.Pos) + "/" + place(first.Pos)
			at := r.line(first.Pos, late.Pos)
			pos := late.Pos
			specificFirst, specificLate := r.names(first.block, h.Name), r.names(late.block, h.Name)
			switch {
			case len(s.Values) == 0:
				if specificLate {
					add(key, diag.Warning, "proxy-conflict", &pos, append(append([]diag.Part{diag.T(s.Name + " has no effect for “"), diag.A(h.Name), diag.T("”: ProxyJump and ProxyCommand exclude each other, and the other one comes first, on ")}, at...), diag.T("."))...)
				}
			case first.Value == late.Value:
			case first.block == late.block:
				add(key, diag.Warning, "duplicate-setting", &pos, append(append([]diag.Part{diag.T(s.Name + " is set twice in this section with different values. The first one is used, on ")}, at...), diag.T("."))...)
			case !specificFirst && specificLate:
				add(key, diag.Warning, "shadowed-setting", &pos, append(append([]diag.Part{diag.T(s.Name + " for “"), diag.A(h.Name), diag.T("” has no effect: a more general section sets it earlier, on ")}, at...), diag.T(". Move general sections to the end."))...)
			case specificFirst && specificLate:
				add(key, diag.Warning, "duplicate-host", &pos, append(append([]diag.Part{diag.T("“"), diag.A(h.Name), diag.T("” is configured in two sections with different values for " + s.Name + ". The first one is used, on ")}, at...), diag.T("."))...)
			}
		}
	}
}

func identityFinding(id Identity, add adder) {
	pos := id.Pos
	key := place(pos) + id.Path
	parts := func(end string) []diag.Part {
		return []diag.Part{diag.T("IdentityFile “"), diag.P(id.Path), diag.T("”: " + id.Note + "." + end)}
	}
	switch id.Status {
	case Missing:
		add(key, diag.Warning, "identity-missing", &pos, parts("")...)
	case Folder:
		add(key, diag.Error, "identity-folder", &pos, parts("")...)
	case TooOpen:
		add(key, diag.Error, "identity-permissions", &pos, parts("")...)
	case Unchecked:
		add(key, diag.Notice, "identity-unchecked", &pos, parts(" It was not checked.")...)
	}
}

func routeFindings(h *Host, add adder) {
	jump := h.setting("proxyjump")
	if jump == nil || len(jump.Values) == 0 {
		return
	}
	pos := jump.Values[0].Pos
	switch h.Route.Problem {
	case Loop:
		members := slices.Clone(h.Route.LoopNames[1:])
		sort.Strings(members)
		// Reported once per loop, at a member of the loop if there is one among the names.
		if !slices.Contains(members, h.Name) {
			add("via"+strings.Join(members, "\x00")+"\x00"+h.Name, diag.Error, "proxyjump-to-loop", &pos, diag.T("“"), diag.A(h.Name), diag.T("” is reached through a ProxyJump loop, so ssh cannot connect to it."))
			return
		}
		parts := []diag.Part{diag.T("ProxyJump loop: ")}
		for i, n := range h.Route.LoopNames {
			if i > 0 {
				parts = append(parts, diag.T(" → "))
			}
			parts = append(parts, diag.A(n))
		}
		end := ". ssh cannot connect to these hosts."
		if len(members) == 1 {
			end = ". The host uses itself as its jump host, often because of a general section. Add “ProxyJump none” to the section of this host, before the general one."
		}
		add(strings.Join(members, "\x00"), diag.Error, "proxyjump-loop", &pos, append(parts, diag.T(end))...)
	case TooLong:
		add(h.Name, diag.Error, "proxyjump-long", &pos, diag.T("The route to “"), diag.A(h.Name), diag.T(fmt.Sprintf("” has more than %d hops and was not followed further.", MaxHops)))
	}
}
