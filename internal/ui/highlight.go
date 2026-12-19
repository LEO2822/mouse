package ui

import (
	"regexp"
	"strings"
)

const (
	goWords     = " break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var nil true false "
	jsWords     = " as async await break case class const continue declare default else enum export extends false for from function if implements import in interface let new null of private public return static switch this throw true try catch type typeof undefined var while yield "
	pythonWords = " and as assert async await break class continue def del elif else except False finally for from global if import in is lambda None not or pass raise return True try while with yield "
	rustWords   = " as async await break const continue crate dyn else enum extern false fn for if impl in let loop match mod move mut pub ref return self static struct super trait true type unsafe use where while "
	shellWords  = " case do done echo elif else esac exit export fi for function if in local printf return set then unset while "
)

var token = regexp.MustCompile("[a-zA-Z_$][a-zA-Z_0-9$]*|[0-9]+(?:[.][0-9]+)?|//|/[*]|[\"'\x60#]")

func (t *transcript) highlight(line string) string {
	var words string
	hash, slash, ticks := false, false, false
	switch strings.ToLower(t.language) {
	case "go", "golang":
		words, slash, ticks = goWords, true, true
	case "js", "jsx", "javascript", "ts", "tsx", "typescript":
		words, slash, ticks = jsWords, true, true
	case "rs", "rust":
		words, slash = rustWords, true
	case "py", "python":
		words, hash = pythonWords, true
	case "sh", "bash", "shell", "zsh":
		words, hash, ticks = shellWords, true, true
	case "json", "jsonc":
		words, slash = " true false null ", true
	case "diff", "patch":
		switch {
		case strings.HasPrefix(line, "+"):
			return mint.Render(line)
		case strings.HasPrefix(line, "-"):
			return warn.Render(line)
		case strings.HasPrefix(line, "@@"):
			return codeInk.Render(line)
		}
		return line
	default:
		return line
	}

	var out strings.Builder
	for line != "" {
		if t.comment {
			_, rest, ok := strings.Cut(line, "*/")
			if !ok {
				out.WriteString(dim.Render(line))
				break
			}
			out.WriteString(dim.Render(line[:len(line)-len(rest)]))
			line = rest
			t.comment = false
			continue
		}
		m := token.FindStringIndex(line)
		if m == nil {
			out.WriteString(line)
			break
		}
		out.WriteString(line[:m[0]])
		word := line[m[0]:m[1]]
		line = line[m[1]:]
		switch {
		case slash && word == "//", hash && word == "#":
			out.WriteString(dim.Render(word + line))
			return out.String()
		case slash && word == "/*":
			out.WriteString(dim.Render(word))
			t.comment = true
		case word == "\"" || word == "'" || ticks && word == "\x60":
			n := 0
			for n < len(line) {
				c := line[n]
				n++
				if c == word[0] {
					break
				}
				if c == '\\' && n < len(line) {
					n++
				}
			}
			out.WriteString(mint.Render(word + line[:n]))
			line = line[n:]
		case word[0] >= '0' && word[0] <= '9':
			out.WriteString(warn.Render(word))
		case strings.Contains(words, " "+word+" "):
			out.WriteString(accent.Render(word))
		case strings.HasPrefix(line, "(") || word[0] == '$':
			out.WriteString(codeInk.Render(word))
		default:
			out.WriteString(word)
		}
	}
	return out.String()
}
