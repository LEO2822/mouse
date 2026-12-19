package ui

import (
	"net/url"
	"regexp"
	"strings"
)

// The last span may still be arriving. Style it without waiting for a newline.
var span = regexp.MustCompile("[*]{1,3}|__|~~|\x60|!?\\[")
var orderedMarker = regexp.MustCompile("^[0-9]{1,9}[.)] *$")

func destination(s string) (string, string, bool) {
	depth := 0
	for i, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return s[:i], s[i+1:], true
			}
			depth--
		}
	}
	return "", "", false
}

func rich(s string, partial bool) string {
	return spans(s, partial, 0)
}

func spans(s string, partial bool, depth int) string {
	var out strings.Builder
	for s != "" {
		match := span.FindStringIndex(s)
		if match == nil {
			if partial && (strings.HasSuffix(s, "~") || strings.HasSuffix(s, "_")) {
				s = s[:len(s)-1]
			}
			out.WriteString(s)
			break
		}
		out.WriteString(s[:match[0]])
		marker := s[match[0]:match[1]]
		s = s[match[1]:]
		if marker == "[" || marker == "![" {
			label, rest, bracket := strings.Cut(s, "]")
			style := codeInk.Underline(true)
			if partial && (!bracket || rest == "") {
				out.WriteString(style.Render(label))
				break
			}
			if href, ok := strings.CutPrefix(rest, "("); ok {
				href, tail, closed := destination(href)
				if !closed && partial {
					out.WriteString(style.Render(label))
					break
				}
				link, err := url.Parse(href)
				if closed && err == nil && link.Host != "" && (link.Scheme == "https" || link.Scheme == "http") {
					out.WriteString(style.Hyperlink(href).Render(label))
					s = tail
					continue
				}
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
		if !closed && len(marker) > 1 {
			body = strings.TrimRight(body, marker[:1])
		}
		style := bold
		switch marker {
		case "`":
			style = codeInk
		case "***":
			style = style.Italic(true)
		case "~~":
			style = style.Bold(false).Strikethrough(true)
		case "*":
			style = style.Bold(false).Italic(true)
		}
		if marker != "`" && depth < 3 && span.MatchString(body) {
			body = spans(body, partial && !closed, depth+1)
		}
		out.WriteString(style.Render(body))
		s = rest
	}
	return out.String()
}

func paragraph(s string, partial bool) string {
	text := strings.TrimLeft(s, " ")
	indent := s[:len(s)-len(text)]
	if partial && (text == "-" || text == "--" || text == "*" || text == "+" || text == ">" || orderedMarker.MatchString(text)) {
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
			item := text[2:]
			switch {
			case strings.HasPrefix(item, "[ ] "):
				return indent + dim.Render("☐ ") + rich(item[4:], partial)
			case strings.HasPrefix(item, "[x] "), strings.HasPrefix(item, "[X] "):
				return indent + mint.Render("☑ ") + rich(item[4:], partial)
			}
			return indent + dim.Render("• ") + rich(item, partial)
		}
	}
	if strings.HasPrefix(text, "> ") {
		return indent + dim.Render("│ ") + rich(text[2:], partial)
	}
	return rich(s, partial)
}
