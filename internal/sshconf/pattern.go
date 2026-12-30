package sshconf

import "strings"

// MatchPattern follows match_pattern in OpenSSH: "*" is any text and "?" is one byte. It is case
// sensitive. The loop is linear in practice: it only ever returns to the last "*".
func MatchPattern(s, pattern string) bool {
	si, pi, star, mark := 0, 0, -1, 0
	for si < len(s) {
		switch {
		case pi < len(pattern) && pattern[pi] == '*':
			star, mark = pi, si
			pi++
		case pi < len(pattern) && (pattern[pi] == '?' || pattern[pi] == s[si]):
			si++
			pi++
		case star >= 0:
			mark++
			si, pi = mark, star+1
		default:
			return false
		}
	}
	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}

// MatchHost evaluates the patterns of a Host line. A negated pattern that matches wins over all others.
func MatchHost(name string, patterns []string) bool {
	matched := false
	for _, p := range patterns {
		if n, ok := strings.CutPrefix(p, "!"); ok {
			if MatchPattern(name, n) {
				return false
			}
		} else if MatchPattern(name, p) {
			matched = true
		}
	}
	return matched
}

// MatchList evaluates a comma-separated pattern list as used by Match.
func MatchList(name, list string) bool { return MatchHost(name, strings.Split(list, ",")) }

// IsPattern reports whether a Host argument contains a wildcard or a negation.
func IsPattern(p string) bool { return strings.ContainsAny(p, "*?") || strings.HasPrefix(p, "!") }
