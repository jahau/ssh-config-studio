// Package snapshot stores the evaluated settings of a configuration and compares two of them.
// A snapshot has names, addresses, paths and commands in clear text. It is not a report.
package snapshot

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/jahau/ssh-config-studio/internal/resolve"
	"github.com/jahau/ssh-config-studio/internal/sshconf"
)

const (
	Format  = "ssh-config-studio/snapshot"
	Version = 1
	// MaxSize bounds a snapshot file, MaxItems each list in it.
	MaxSize  = 32 << 20
	MaxItems = 100_000
)

type Setting struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
	// Uncertain means that an unevaluated Match section could change the values.
	Uncertain bool `json:"uncertain,omitempty"`
}

// Entry is a host, or a section that is not about named hosts.
type Entry struct {
	Name     string    `json:"name"`
	Settings []Setting `json:"settings"`
}

type Snapshot struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	// Incomplete means that something could not be read or evaluated.
	Incomplete bool    `json:"incomplete"`
	Hosts      []Entry `json:"hosts"`
	Sections   []Entry `json:"sections"`
}

// Take records the settings of all named hosts, and the general sections as they are written.
func Take(r *resolve.Resolver, names []string) *Snapshot {
	s := &Snapshot{Format: Format, Version: Version, Incomplete: r.Cfg.Incomplete, Hosts: []Entry{}, Sections: []Entry{}}
	for _, n := range names {
		h := r.Host(n)
		e := Entry{Name: n, Settings: []Setting{}}
		for _, v := range h.Settings {
			if len(v.Values) == 0 && len(v.Possible) == 0 {
				continue
			}
			set := Setting{Name: v.Keyword, Values: []string{}, Uncertain: len(v.Possible) > 0}
			for _, x := range v.Values {
				set.Values = append(set.Values, x.Value)
			}
			e.Settings = append(e.Settings, set)
		}
		sortSettings(e.Settings)
		s.Hosts = append(s.Hosts, e)
	}
	sort.Slice(s.Hosts, func(i, j int) bool { return s.Hosts[i].Name < s.Hosts[j].Name })

	index := map[string]int{}
	for _, d := range r.Cfg.Directives {
		if d.Status == sshconf.Unknown || d.Keyword == "include" {
			continue
		}
		title, general := sectionTitle(r.Cfg, d.Block)
		if !general {
			continue
		}
		i, ok := index[title]
		if !ok {
			i = len(s.Sections)
			index[title] = i
			s.Sections = append(s.Sections, Entry{Name: title, Settings: []Setting{}})
		}
		sec := &s.Sections[i]
		j := slices.IndexFunc(sec.Settings, func(x Setting) bool { return x.Name == d.Keyword })
		if j < 0 {
			sec.Settings = append(sec.Settings, Setting{Name: d.Keyword, Values: []string{d.Value}})
		} else if sshconf.IsMulti(d.Keyword) {
			sec.Settings[j].Values = append(sec.Settings[j].Values, d.Value)
		}
	}
	for i := range s.Sections {
		sortSettings(s.Sections[i].Settings)
	}
	sort.Slice(s.Sections, func(i, j int) bool { return s.Sections[i].Name < s.Sections[j].Name })
	return s
}

func sortSettings(s []Setting) {
	sort.Slice(s, func(i, j int) bool { return s[i].Name < s[j].Name })
}

// sectionTitle names a section, and reports whether it applies to more than literally named hosts.
func sectionTitle(cfg *sshconf.Config, block int) (title string, general bool) {
	b := cfg.Blocks[block]
	switch b.Kind {
	case sshconf.Global:
		return "All hosts (before the first section)", true
	case sshconf.Match:
		title = "Match"
		for _, c := range b.Criteria {
			title += " "
			if c.Negated {
				title += "!"
			}
			title += c.Name
			if c.Arg != "" {
				title += " " + c.Arg
			}
		}
		return title, true
	}
	return "Host " + strings.Join(b.Patterns, " "), slices.ContainsFunc(b.Patterns, sshconf.IsPattern)
}

// Encode writes a snapshot. The same configuration always gives the same bytes.
func Encode(s *Snapshot) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	err := e.Encode(s)
	return b.Bytes(), err
}

// Decode reads and validates a snapshot file.
func Decode(data []byte) (*Snapshot, error) {
	if len(data) > MaxSize {
		return nil, errors.New("the snapshot is too large")
	}
	var head struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, errors.New("the file is not valid JSON")
	}
	if head.Format != Format {
		return nil, errors.New("the file is not a snapshot of SSH Config Studio")
	}
	if head.Version != Version {
		return nil, fmt.Errorf("the snapshot has version %d; this application reads version %d", head.Version, Version)
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	s := &Snapshot{}
	if err := d.Decode(s); err != nil {
		return nil, errors.New("the snapshot has unexpected contents")
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("the snapshot has data after its end")
	}
	for _, list := range [][]Entry{s.Hosts, s.Sections} {
		if len(list) > MaxItems {
			return nil, errors.New("the snapshot has too many entries")
		}
		seen := map[string]bool{}
		for _, e := range list {
			if e.Name == "" || seen[e.Name] {
				return nil, errors.New("the snapshot has an empty or repeated name")
			}
			seen[e.Name] = true
			settings := map[string]bool{}
			for _, v := range e.Settings {
				if v.Name == "" || settings[v.Name] {
					return nil, errors.New("the snapshot has an empty or repeated setting")
				}
				settings[v.Name] = true
			}
		}
	}
	return s, nil
}

// IsSnapshot reports whether data looks like JSON rather than an OpenSSH configuration.
func IsSnapshot(data []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(data, " \t\r\n"), []byte("{"))
}
