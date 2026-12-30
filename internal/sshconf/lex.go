package sshconf

import (
	"errors"
	"strings"
)

var errQuotes = errors.New("a quotation mark is not closed")

const space = " \t\r\n"

// splitKeyword separates the keyword from the rest of a line. As in OpenSSH, white space or one "="
// may stand between them.
func splitKeyword(line string) (keyword, rest string) {
	if quoted, ok := strings.CutPrefix(line, `"`); ok {
		if keyword, rest, ok = strings.Cut(quoted, `"`); ok {
			return keyword, strings.TrimLeft(rest, space)
		}
	}
	i := strings.IndexAny(line, space+`"=`)
	if i < 0 {
		return line, ""
	}
	keyword = line[:i]
	if line[i] == '"' {
		return keyword, line[i:]
	}
	rest = strings.TrimLeft(line[i:], space)
	if strings.HasPrefix(rest, "=") {
		rest = strings.TrimLeft(rest[1:], space)
	}
	return keyword, rest
}

// splitArgs follows argv_split in OpenSSH: single and double quotes, a backslash before a quote, a
// backslash or an unquoted space, and a comment that starts with "#" at the beginning of a word.
func splitArgs(s string) ([]string, error) {
	args := []string{}
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			continue
		}
		if s[i] == '#' {
			break
		}
		var quote byte
		var arg strings.Builder
	word:
		for ; i < len(s); i++ {
			c := s[i]
			switch {
			case c == '\\' && i+1 < len(s) &&
				(s[i+1] == '\'' || s[i+1] == '"' || s[i+1] == '\\' || quote == 0 && s[i+1] == ' '):
				i++
				arg.WriteByte(s[i])
			case quote == 0 && (c == ' ' || c == '\t'):
				break word
			case quote == 0 && (c == '"' || c == '\''):
				quote = c
			case quote != 0 && c == quote:
				quote = 0
			default:
				arg.WriteByte(c)
			}
		}
		if quote != 0 {
			return args, errQuotes
		}
		args = append(args, arg.String())
	}
	return args, nil
}
