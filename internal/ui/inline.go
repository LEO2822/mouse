package ui

import (
	"net/url"
	"regexp"
	"strings"
)

// The last span may still be arriving. Style it without waiting for a newline.
var span = regexp.MustCompile("\\*\\*|__|\x60|\\[|\\*")

func rich(s string, partial bool) string {
	var out strings.Builder
	for s != "" {
		match := span.FindStringIndex(s)
		if match == nil {
			out.WriteString(s)
			break
		}
		out.WriteString(s[:match[0]])
		marker := s[match[0]:match[1]]
		s = s[match[1]:]
		if marker == "[" {
			label, rest, ok := strings.Cut(s, "](")
			if ok {
				href, tail, closed := strings.Cut(rest, ")")
				if !closed && partial {
					out.WriteString(label)
					break
				}
				link, err := url.Parse(href)
				if closed && err == nil && link.Host != "" && (link.Scheme == "https" || link.Scheme == "http") {
					out.WriteString(codeInk.Underline(true).Hyperlink(href).Render(label))
					s = tail
					continue
				}
			} else if partial && !strings.Contains(s, "]") {
				out.WriteString(s)
				break
			}
			out.WriteString(marker)
			continue
		}
		if marker == "*" && strings.HasPrefix(s, " ") {
			out.WriteString(marker)
			continue
		}
		body, rest, closed := strings.Cut(s, marker)
		if !closed && !partial {
			out.WriteString(marker)
			continue
		}
		if !closed && len(marker) == 2 {
			body = strings.TrimSuffix(body, marker[:1])
		}
		style := bold
		switch marker {
		case "`":
			style = codeInk
		case "*":
			style = style.Bold(false).Italic(true)
		}
		out.WriteString(style.Render(body))
		s = rest
	}
	return out.String()
}

func paragraph(s string, partial bool) string {
	text := strings.TrimLeft(s, " ")
	indent := s[:len(s)-len(text)]
	if partial && (text == "-" || text == "*" || text == "+" || text == ">") {
		return ""
	}
	if rest := strings.TrimLeft(text, "#"); rest != text {
		if rest == "" && partial {
			return ""
		}
		if strings.HasPrefix(rest, " ") {
			return indent + bold.Render(rich(strings.TrimSpace(rest), partial))
		}
	}
	for _, prefix := range []string{"- ", "* ", "+ "} {
		if strings.HasPrefix(text, prefix) {
			return indent + dim.Render("• ") + rich(text[2:], partial)
		}
	}
	if strings.HasPrefix(text, "> ") {
		return indent + dim.Render("│ ") + rich(text[2:], partial)
	}
	return rich(s, partial)
}
