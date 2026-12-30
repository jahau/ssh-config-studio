// Package diag holds findings. The text of a finding is kept in typed parts, so that a report can
// replace names and paths without guessing which words are sensitive.
package diag

import "strings"

type Severity string

const (
	Error   Severity = "error"   // OpenSSH would refuse the configuration or the connection
	Warning Severity = "warning" // works, but probably not as intended
	Notice  Severity = "notice"  // not evaluated or not checked
)

// Kind says what a part of a message is.
type Kind string

const (
	Text  Kind = "text"
	Alias Kind = "alias" // a Host name or pattern
	Host  Kind = "host"  // a HostName value
	User  Kind = "user"
	Path  Kind = "path"
	Value Kind = "value" // anything else copied from the configuration
)

type Part struct {
	Kind Kind   `json:"kind"`
	Text string `json:"text"`
}

// Pos is a place in the configuration. File is an index into the list of files.
type Pos struct {
	File int `json:"file"`
	Line int `json:"line"`
}

type Finding struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Pos      *Pos     `json:"pos,omitempty"`
	Parts    []Part   `json:"parts"`
	Message  string   `json:"message"`
}

func T(s string) Part { return Part{Text, s} }
func A(s string) Part { return Part{Alias, s} }
func H(s string) Part { return Part{Host, s} }
func U(s string) Part { return Part{User, s} }
func P(s string) Part { return Part{Path, s} }
func V(s string) Part { return Part{Value, s} }

// New builds a finding. A nil pos means that it is about the configuration as a whole.
func New(sev Severity, code string, pos *Pos, parts ...Part) Finding {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return Finding{Code: code, Severity: sev, Pos: pos, Parts: parts, Message: b.String()}
}
