package snapshot

import (
	"slices"
	"sort"
)

type Kind string

const (
	Added   Kind = "added"
	Removed Kind = "removed"
	Changed Kind = "changed"
)

type Change struct {
	Name      string   `json:"name"`
	Kind      Kind     `json:"kind"`
	Before    []string `json:"before"`
	After     []string `json:"after"`
	Uncertain bool     `json:"uncertain"`
}

type EntryDiff struct {
	Name    string   `json:"name"`
	Kind    Kind     `json:"kind"`
	Changes []Change `json:"changes"`
}

type Diff struct {
	Hosts     []EntryDiff `json:"hosts"`
	Sections  []EntryDiff `json:"sections"`
	Unchanged int         `json:"unchanged"` // hosts with the same settings on both sides
	// Incomplete means that at least one side lacks something, so a difference may be missing.
	Incomplete bool `json:"incomplete"`
}

func Compare(before, after *Snapshot) Diff {
	hosts, same := entries(before.Hosts, after.Hosts)
	sections, _ := entries(before.Sections, after.Sections)
	return Diff{Hosts: hosts, Sections: sections, Unchanged: same, Incomplete: before.Incomplete || after.Incomplete}
}

func entries(before, after []Entry) (diffs []EntryDiff, same int) {
	diffs = []EntryDiff{}
	left, right := byName(before), byName(after)
	for _, n := range union(left, right) {
		b, inB := left[n]
		a, inA := right[n]
		d := EntryDiff{Name: n, Kind: Changed, Changes: settings(b.Settings, a.Settings)}
		switch {
		case !inB:
			d.Kind = Added
		case !inA:
			d.Kind = Removed
		case len(d.Changes) == 0:
			same++
			continue
		}
		diffs = append(diffs, d)
	}
	return diffs, same
}

func byName(list []Entry) map[string]Entry {
	m := map[string]Entry{}
	for _, e := range list {
		m[e.Name] = e
	}
	return m
}

func union[T any](a, b map[string]T) []string {
	names := []string{}
	for n := range a {
		names = append(names, n)
	}
	for n := range b {
		if _, ok := a[n]; !ok {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names
}

func settings(before, after []Setting) []Change {
	index := func(list []Setting) map[string]Setting {
		m := map[string]Setting{}
		for _, s := range list {
			m[s.Name] = s
		}
		return m
	}
	left, right := index(before), index(after)
	out := []Change{}
	for _, n := range union(left, right) {
		b, inB := left[n]
		a, inA := right[n]
		if inB && inA && slices.Equal(b.Values, a.Values) && b.Uncertain == a.Uncertain {
			continue
		}
		c := Change{Name: n, Kind: Changed, Before: list(b.Values), After: list(a.Values), Uncertain: b.Uncertain || a.Uncertain}
		if !inB {
			c.Kind = Added
		} else if !inA {
			c.Kind = Removed
		}
		out = append(out, c)
	}
	return out
}

func list(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}
