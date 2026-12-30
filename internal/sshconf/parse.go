// Package sshconf reads OpenSSH client configuration files into a flat list of settings that keeps
// the file and line of each one. It never runs anything that a configuration mentions.
package sshconf

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/jahau/ssh-config-studio/internal/diag"
	"github.com/jahau/ssh-config-studio/internal/fsys"
)

// Limits bound the work that a configuration can cause.
type Limits struct {
	FileSize   int64 // bytes in one file
	LineLength int
	Depth      int // nested Include levels; OpenSSH uses 16
	Files      int // files read, counting a file each time it is included
	Directives int
	DirEntries int // folder entries looked at for one Include pattern
	Findings   int
}

var DefaultLimits = Limits{
	FileSize: 1 << 20, LineLength: 16 << 10, Depth: 16, Files: 256, Directives: 20_000,
	DirEntries: 10_000, Findings: 2_000,
}

// Env is the surrounding that a configuration is read in.
type Env struct {
	FS     fsys.FS
	Style  fsys.Style
	Home   string // what "~" stands for
	Limits Limits
}

// SSHDir is the base folder of relative Include paths in a user's configuration.
func (e Env) SSHDir() string { return e.Style.Join(e.Home, ".ssh") }

type File struct {
	Path         string    `json:"path"`
	IncludedFrom *diag.Pos `json:"includedFrom,omitempty"`
	Lines        []string  `json:"lines"`
}

// Criterion is one condition of a Match line.
type Criterion struct {
	Name    string `json:"name"`
	Arg     string `json:"arg"`
	Negated bool   `json:"negated"`
}

type BlockKind string

const (
	Global BlockKind = "global" // before the first Host or Match line
	Host   BlockKind = "host"
	Match  BlockKind = "match"
)

// Block is a Host or Match section. Parent is the section that contained the Include line of the
// file, or -1. A section can only apply when its parent does.
type Block struct {
	Kind     BlockKind   `json:"kind"`
	Pos      diag.Pos    `json:"pos"`
	Parent   int         `json:"parent"`
	Patterns []string    `json:"patterns,omitempty"`
	Criteria []Criterion `json:"criteria,omitempty"`
}

type Directive struct {
	Keyword string   `json:"keyword"` // lower case
	Name    string   `json:"name"`    // as written
	Args    []string `json:"args"`
	Value   string   `json:"value"`
	Pos     diag.Pos `json:"pos"`
	Block   int      `json:"block"`
	Status  Status   `json:"status"`
}

type Config struct {
	Files      []File
	Blocks     []Block
	Directives []Directive
	Findings   []diag.Finding
	// Incomplete is set when a limit stopped the reading, so that results may lack settings.
	Incomplete bool
}

type parser struct {
	env   Env
	cfg   *Config
	stack []string // canonical paths of the files being read
	reads int
	full  bool // the findings list is full
	// parents has the section that included each file, or -1.
	parents []int
	// identities has the canonical paths that IdentityFile lines name. They are never opened.
	identities map[string]bool
}

// Load reads the configuration file at root and the files that it includes.
func Load(env Env, root string) (*Config, error) {
	if env.Limits == (Limits{}) {
		env.Limits = DefaultLimits
	}
	if env.Style.IsNetwork(root) {
		return nil, errors.New("network paths are not opened")
	}
	p := &parser{env: env, cfg: &Config{Blocks: []Block{{Kind: Global, Parent: -1}}}, identities: map[string]bool{}}
	data, err := p.read(root)
	if err != nil {
		return nil, err
	}
	p.file(root, data, nil, 0)
	return p.cfg, nil
}

func (p *parser) add(sev diag.Severity, code string, pos diag.Pos, parts ...diag.Part) {
	if p.full {
		return
	}
	if len(p.cfg.Findings) >= p.env.Limits.Findings {
		p.full = true
		p.cfg.Incomplete = true
		p.cfg.Findings = append(p.cfg.Findings, diag.New(diag.Notice, "limit-findings", nil,
			diag.T(fmt.Sprintf("Only the first %d findings from reading the files are listed.", p.env.Limits.Findings))))
		return
	}
	p.cfg.Findings = append(p.cfg.Findings, diag.New(sev, code, &pos, parts...))
}

// keyName recognizes files that must not be opened at all, whatever they contain.
func keyName(base string) bool {
	b := strings.ToLower(base)
	for _, suffix := range []string{".pub", ".pem", ".key", ".ppk", ".p12", ".pfx"} {
		if strings.HasSuffix(b, suffix) {
			return true
		}
	}
	return strings.HasPrefix(b, "id_") || strings.HasPrefix(b, "known_hosts") || strings.HasPrefix(b, "authorized_keys") ||
		strings.HasPrefix(b, "ssh_host_") && strings.Contains(b, "_key")
}

func (p *parser) read(file string) ([]byte, error) {
	if keyName(p.env.Style.Base(file)) || p.identities[p.env.FS.Canonical(file)] {
		return nil, fsys.ErrKeyMaterial
	}
	p.reads++
	return p.env.FS.ReadConfig(file, p.env.Limits.FileSize)
}

// noteIdentity remembers a private key, so that an Include pattern cannot lead to opening it.
func (p *parser) noteIdentity(value string) {
	if q, why := p.env.Expand(value, nil); why == "" && !p.env.Style.IsNetwork(q) {
		p.identities[p.env.FS.Canonical(q)] = true
	}
}

func (p *parser) file(name string, data []byte, from *diag.Pos, block int) {
	id := len(p.cfg.Files)
	p.cfg.Files = append(p.cfg.Files, File{Path: name, IncludedFrom: from})
	parent := block
	if p.cfg.Blocks[block].Kind == Global {
		parent = -1
	}
	p.parents = append(p.parents, parent)
	p.stack = append(p.stack, p.env.FS.Canonical(name))
	defer func() { p.stack = p.stack[:len(p.stack)-1] }()

	if bytes.IndexByte(data, 0) >= 0 {
		p.add(diag.Error, "not-text", diag.Pos{File: id, Line: 1}, diag.T("The file contains zero bytes, so it is not a text file. It was not evaluated. UTF-16 files have to be saved as UTF-8."))
		return
	}
	text := string(data)
	if strings.HasPrefix(text, "\ufeff") {
		p.add(diag.Error, "byte-order-mark", diag.Pos{File: id, Line: 1}, diag.T("The file starts with a byte order mark. OpenSSH reads it as part of the first keyword and stops. Save the file as UTF-8 without BOM. The rest was evaluated as if the mark was not there."))
		text = strings.TrimPrefix(text, "\ufeff")
	}
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	shown := make([]string, len(lines))
	for i, l := range lines {
		l = strings.TrimSuffix(l, "\r")
		if len(l) > p.env.Limits.LineLength {
			l = l[:min(200, p.env.Limits.LineLength)] + " … (line shortened)"
		}
		shown[i] = strings.ToValidUTF8(l, "\ufffd")
	}
	p.cfg.Files[id].Lines = shown

	for i, line := range lines {
		pos := diag.Pos{File: id, Line: i + 1}
		if len(p.cfg.Directives) >= p.env.Limits.Directives {
			if !p.cfg.Incomplete {
				p.cfg.Incomplete = true
				p.add(diag.Error, "limit-directives", pos, diag.T(fmt.Sprintf("Reading stopped here after %d settings. Results do not include the rest.", p.env.Limits.Directives)))
			}
			return
		}
		block = p.line(line, pos, block)
	}
}

// line handles one line and returns the section that the next line belongs to.
func (p *parser) line(line string, pos diag.Pos, block int) int {
	line = strings.TrimLeft(line, space)
	line = strings.TrimRight(line, space+"\f")
	if line == "" || line[0] == '#' {
		return block
	}
	if len(line) > p.env.Limits.LineLength {
		p.cfg.Incomplete = true
		p.add(diag.Error, "limit-line", pos, diag.T(fmt.Sprintf("The line is longer than %d bytes and was not evaluated.", p.env.Limits.LineLength)))
		return block
	}
	if !utf8.ValidString(line) {
		p.add(diag.Notice, "not-utf8", pos, diag.T("The line is not valid UTF-8. Characters may be displayed wrongly."))
	}
	name, rest := splitKeyword(line)
	d := Directive{Keyword: strings.ToLower(name), Name: strings.ToValidUTF8(name, "\ufffd"), Pos: pos, Block: block}
	d.Status = StatusOf(d.Keyword)
	if d.Status == Unknown {
		if p.ignored(d.Keyword, block) {
			return block
		}
		p.add(diag.Error, "unknown-keyword", pos, diag.T("“"), diag.V(d.Name), diag.T("” is not a keyword that this version knows. OpenSSH stops at keywords it does not know, unless IgnoreUnknown lists them."))
		// The value is not kept: a stray line could be anything, such as a password.
		p.cfg.Directives = append(p.cfg.Directives, Directive{Keyword: d.Keyword, Name: d.Name, Args: []string{}, Pos: pos, Block: block, Status: Unknown})
		return block
	}
	args, err := splitArgs(rest)
	// Commands take the rest of the line as it is, including quotes and "#". ProxyJump ends at a
	// space or "#", and quotation marks are part of its value.
	if d.Keyword == "proxyjump" {
		if i := strings.IndexAny(rest, space+"#"); i >= 0 {
			rest = rest[:i]
		}
	}
	if IsCommand(d.Keyword) || d.Keyword == "proxyjump" {
		d.Value, d.Args, err = rest, []string{rest}, nil
		if rest == "" {
			d.Args = []string{}
		}
	} else {
		d.Args, d.Value = args, strings.Join(args, " ")
	}
	if err != nil {
		p.add(diag.Error, "syntax", pos, diag.T(d.Name+": "+err.Error()+". The line was not evaluated."))
		return p.unusable(d, block)
	}
	if len(d.Args) == 0 || d.Args[0] == "" && d.Keyword != "match" {
		p.add(diag.Error, "syntax", pos, diag.T(d.Name+" has no value. The line was not evaluated."))
		return p.unusable(d, block)
	}
	switch d.Keyword {
	case "host":
		return p.host(d)
	case "match":
		return p.match(d)
	case "include":
		p.cfg.Directives = append(p.cfg.Directives, d)
		for _, a := range d.Args {
			p.include(a, pos, block)
		}
		return block
	case "hostname", "user", "port", "identityfile":
		if len(d.Args) > 1 {
			p.add(diag.Error, "syntax", pos, diag.T(d.Name+" takes one value, but the line has more. Put a value with spaces in quotation marks. The line was not evaluated."))
			return block
		}
		if d.Keyword == "identityfile" {
			p.noteIdentity(d.Value)
		}
	}
	p.cfg.Directives = append(p.cfg.Directives, d)
	return block
}

// unusable decides what follows a broken line. After a broken Host or Match line it is unknown
// which section the next lines belong to, so they go to a section that never applies.
func (p *parser) unusable(d Directive, block int) int {
	if d.Keyword == "host" || d.Keyword == "match" {
		return p.block(Block{Kind: Host, Pos: d.Pos, Patterns: []string{}})
	}
	return block
}

// block starts a section. Its parent is the section that contained the Include line of the file.
func (p *parser) block(b Block) int {
	b.Parent = p.parents[b.Pos.File]
	p.cfg.Blocks = append(p.cfg.Blocks, b)
	return len(p.cfg.Blocks) - 1
}

func (p *parser) host(d Directive) int {
	positive := false
	for _, a := range d.Args {
		positive = positive || !strings.HasPrefix(a, "!")
		if strings.Contains(a, ",") {
			p.add(diag.Warning, "host-comma", d.Pos, diag.T("The pattern “"), diag.A(a), diag.T("” contains a comma. Host patterns are separated by spaces."))
		}
	}
	if !positive {
		p.add(diag.Warning, "host-never", d.Pos, diag.T("This Host line has only negated patterns, so its section never applies. Add “*” to match all other hosts."))
	}
	return p.block(Block{Kind: Host, Pos: d.Pos, Patterns: d.Args})
}

func (p *parser) match(d Directive) int {
	b := Block{Kind: Match, Pos: d.Pos}
	for i := 0; i < len(d.Args); i++ {
		name, arg, hasArg := strings.Cut(d.Args[i], "=")
		c := Criterion{Arg: arg}
		name, c.Negated = strings.CutPrefix(name, "!")
		c.Name = strings.ToLower(name)
		if c.Name != "all" && c.Name != "canonical" && c.Name != "final" && !hasArg {
			i++
			if i >= len(d.Args) {
				p.add(diag.Error, "syntax", d.Pos, diag.T("A condition on this Match line has no value. The section was not evaluated."))
				return p.block(Block{Kind: Host, Pos: d.Pos, Patterns: []string{}})
			}
			c.Arg = d.Args[i]
		}
		b.Criteria = append(b.Criteria, c)
	}
	var skipped []string
	for _, c := range b.Criteria {
		if c.Name == "all" && (len(b.Criteria) > 1 && b.Criteria[0].Name != "canonical" && b.Criteria[0].Name != "final" || c.Negated) {
			p.add(diag.Error, "syntax", d.Pos, diag.T("“Match all” cannot be combined with other conditions. The section was not evaluated."))
			return p.block(Block{Kind: Host, Pos: d.Pos, Patterns: []string{}})
		}
		if !Supported(c.Name) {
			name := c.Name
			switch name {
			case "canonical", "final", "exec", "localnetwork", "user", "localuser", "tagged", "command", "version", "sessiontype":
			default:
				name = "an unknown condition"
			}
			skipped = append(skipped, name)
		}
	}
	if len(skipped) > 0 {
		text := "This Match line uses " + strings.Join(skipped, ", ") + ", which this application does not evaluate. Settings in the section are listed as possible, not as effective."
		for _, s := range skipped {
			if s == "exec" {
				text += " The exec command was not run."
				break
			}
		}
		p.add(diag.Notice, "match-unevaluated", d.Pos, diag.T(text))
	}
	return p.block(b)
}

// Supported reports whether a Match condition is evaluated.
func Supported(name string) bool { return name == "all" || name == "host" || name == "originalhost" }

// ignored applies IgnoreUnknown lines that came earlier in the same section or in a global one.
func (p *parser) ignored(keyword string, block int) bool {
	for _, d := range p.cfg.Directives {
		if d.Keyword == "ignoreunknown" && (d.Block == block || p.cfg.Blocks[d.Block].Kind == Global) {
			return MatchList(keyword, strings.ToLower(strings.Join(d.Args, ",")))
		}
	}
	return false
}

func (p *parser) include(arg string, pos diag.Pos, block int) {
	target, why := p.env.Expand(arg, nil)
	if why != "" {
		p.cfg.Incomplete = true
		p.add(diag.Notice, "include-unevaluated", pos, diag.T("Include “"), diag.P(arg), diag.T("” was not followed: "+why+"."))
		return
	}
	st := p.env.Style
	if st.IsNetwork(target) {
		p.cfg.Incomplete = true
		p.add(diag.Notice, "network-path", pos, diag.T("Include “"), diag.P(arg), diag.T("” is a network path and was not opened."))
		return
	}
	if !st.IsAbs(target) {
		target = st.Join(p.env.SSHDir(), target)
	}
	matches, more, err := p.glob(target)
	if err != nil {
		p.add(diag.Error, "include-pattern", pos, diag.T("Include “"), diag.P(arg), diag.T("”: the pattern is not valid."))
		return
	}
	if more {
		p.cfg.Incomplete = true
		p.add(diag.Error, "limit-include", pos, diag.T(fmt.Sprintf("The Include pattern covers more than %d folder entries. Some files may be missing from the results.", p.env.Limits.DirEntries)))
	}
	if len(matches) == 0 {
		p.add(diag.Warning, "include-missing", pos, diag.T("Include “"), diag.P(arg), diag.T("” matches no file. OpenSSH skips it without a message."))
	}
	for _, m := range matches {
		p.includeFile(m, pos, block)
	}
}

func (p *parser) includeFile(name string, pos diag.Pos, block int) {
	canonical := p.env.FS.Canonical(name)
	for _, s := range p.stack {
		if s == canonical {
			p.add(diag.Error, "include-recursive", pos, diag.T("“"), diag.P(name), diag.T("” is already being read, so this Include is recursive. It was skipped. OpenSSH stops with an error after 16 levels."))
			return
		}
	}
	if len(p.stack) > p.env.Limits.Depth {
		p.cfg.Incomplete = true
		p.add(diag.Error, "include-depth", pos, diag.T(fmt.Sprintf("Include lines are nested more than %d levels deep. “", p.env.Limits.Depth)), diag.P(name), diag.T("” was skipped. OpenSSH stops with an error here."))
		return
	}
	if p.reads >= p.env.Limits.Files {
		if !p.cfg.Incomplete {
			p.add(diag.Error, "limit-files", pos, diag.T(fmt.Sprintf("Reading stopped after %d files. Results do not include the rest.", p.env.Limits.Files)))
		}
		p.cfg.Incomplete = true
		return
	}
	info, err := p.env.FS.Stat(name)
	if err == nil && info.Dir {
		p.add(diag.Warning, "include-unreadable", pos, diag.T("“"), diag.P(name), diag.T("” is a folder and was skipped."))
		return
	}
	var data []byte
	if err == nil {
		data, err = p.read(name)
	}
	if err != nil {
		p.includeError(name, pos, err)
		return
	}
	if p.env.Style == fsys.Posix && info.Mode.Perm()&0o022 != 0 {
		p.add(diag.Error, "config-permissions", pos, diag.T("“"), diag.P(name), diag.T("” can be changed by other users. OpenSSH refuses such an included file."))
	}
	p.file(name, data, &pos, block)
}

func (p *parser) includeError(name string, pos diag.Pos, err error) {
	if errors.Is(err, fsys.ErrKeyMaterial) {
		p.add(diag.Warning, "include-key", pos, diag.T("“"), diag.P(name), diag.T("” is a key or a list of keys, not a configuration file. Its contents were not read. Use a narrower Include pattern."))
		return
	}
	p.cfg.Incomplete = true
	p.add(diag.Error, "include-unreadable", pos, diag.T("“"), diag.P(name), diag.T("” could not be read: "+Reason(err)+"."))
}

// Reason describes a file error without repeating the path, which would bypass the typed parts.
func Reason(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "the file does not exist"
	case errors.Is(err, fs.ErrPermission):
		return "access is denied"
	case errors.Is(err, fsys.ErrKeyMaterial), errors.Is(err, fsys.ErrTooLarge), errors.Is(err, fsys.ErrNotRegular):
		return err.Error()
	}
	return "the system reported an error"
}

// glob expands a pattern like glob(3): sorted, and without names that start with a dot unless the
// pattern element does, too.
func (p *parser) glob(pattern string) (matches []string, more bool, err error) {
	st := p.env.Style
	root, elements := st.Split(pattern)
	paths := []string{root}
	budget := p.env.Limits.DirEntries
	for i, el := range elements {
		var next []string
		wild := strings.ContainsAny(el, "*?[")
		if wild {
			if _, err := path.Match(el, "x"); err != nil {
				return nil, false, err
			}
		}
		for _, dir := range paths {
			if !wild {
				next = append(next, st.Join(dir, el))
				continue
			}
			names, cut, err := p.env.FS.ReadDir(dir, budget)
			if err != nil {
				continue
			}
			more = more || cut
			budget -= len(names)
			for _, n := range names {
				if strings.HasPrefix(n, ".") && !strings.HasPrefix(el, ".") {
					continue
				}
				if ok, _ := path.Match(el, n); ok {
					next = append(next, st.Join(dir, n))
				}
			}
			if budget <= 0 {
				more = true
				break
			}
		}
		paths = next
		if i < len(elements)-1 && len(paths) == 0 {
			return nil, more, nil
		}
	}
	for _, m := range paths {
		if _, err := p.env.FS.Stat(m); err == nil || !errors.Is(err, fs.ErrNotExist) {
			matches = append(matches, m)
		}
	}
	return matches, more, nil
}

// Expand replaces "~" and the given %-tokens in a path. When it meets something that it does not
// evaluate, it returns the reason instead.
func (e Env) Expand(p string, tokens map[byte]string) (expanded, unevaluated string) {
	if strings.Contains(p, "${") {
		return "", "environment variables are not evaluated"
	}
	if strings.Contains(p, "__PROGRAMDATA__") {
		return "", "__PROGRAMDATA__ is not evaluated"
	}
	if strings.HasPrefix(p, "~") {
		rest := p[1:]
		if rest != "" && rest[0] != '/' && !(e.Style == fsys.Windows && rest[0] == '\\') {
			return "", "the home folder of another user is not looked up"
		}
		p = e.Home + rest
		if tokens != nil {
			// A "%" in the home folder itself is not a token.
			p = strings.ReplaceAll(e.Home, "%", "%%") + rest
		}
	}
	if tokens == nil {
		return p, ""
	}
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		if p[i] != '%' {
			b.WriteByte(p[i])
			continue
		}
		i++
		if i >= len(p) {
			return "", "it ends with a single “%”"
		}
		if p[i] == '%' {
			b.WriteByte('%')
		} else if v, ok := tokens[p[i]]; ok {
			b.WriteString(v)
		} else {
			return "", "the token %" + string(rune(p[i])) + " is not evaluated"
		}
	}
	return b.String(), ""
}

// Aliases returns the names on Host lines that are not patterns, in order of appearance.
func (c *Config) Aliases() []string {
	seen := map[string]bool{}
	names := []string{}
	for _, b := range c.Blocks {
		for _, p := range b.Patterns {
			if !IsPattern(p) && p != "" && !seen[p] {
				seen[p] = true
				names = append(names, p)
			}
		}
	}
	return names
}
