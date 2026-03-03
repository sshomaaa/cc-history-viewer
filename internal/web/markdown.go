package web

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

var (
	reBoldItalic    = regexp.MustCompile(`\*\*\*([^*]+)\*\*\*`)
	reBold          = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	reItalic        = regexp.MustCompile(`\*([^*\n]+)\*`)
	reStrike        = regexp.MustCompile(`~~([^~\n]+)~~`)
	reLink          = regexp.MustCompile(`\[([^\]\n]+)\]\(([^)\n]+)\)`)
	reInlineCode    = regexp.MustCompile("`([^`\n]+)`")
	reOrderedItem   = regexp.MustCompile(`^( *)\d+\. +(.*)$`)
	reUnorderedItem = regexp.MustCompile(`^( *)[-*+] +(.*)$`)
)

// renderMarkdown converts Markdown text to HTML using only the Go standard library.
// Supports a subset of CommonMark/GFM suitable for Claude's output.
func renderMarkdown(input string) string {
	lines := strings.Split(input, "\n")
	var buf strings.Builder
	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		// Fenced code block
		if strings.HasPrefix(line, "```") {
			lang := html.EscapeString(strings.TrimSpace(line[3:]))
			i++
			var codeLines []string
			for i < len(lines) && !strings.HasPrefix(lines[i], "```") {
				codeLines = append(codeLines, lines[i])
				i++
			}
			if i < len(lines) {
				i++ // consume closing ```
			}
			code := html.EscapeString(strings.Join(codeLines, "\n"))
			if lang != "" {
				buf.WriteString(fmt.Sprintf("<pre><code class=\"language-%s\">%s</code></pre>\n", lang, code))
			} else {
				buf.WriteString("<pre><code>" + code + "</code></pre>\n")
			}
			continue
		}

		// ATX headings
		if strings.HasPrefix(trimmed, "#") {
			level := 0
			for level < len(trimmed) && trimmed[level] == '#' {
				level++
			}
			if level <= 6 && level < len(trimmed) && trimmed[level] == ' ' {
				content := strings.TrimSpace(trimmed[level+1:])
				buf.WriteString(fmt.Sprintf("<h%d>%s</h%d>\n", level, applyInline(content), level))
				i++
				continue
			}
		}

		// Horizontal rule (3+ of the same char: -, *, _)
		if isHRule(trimmed) {
			buf.WriteString("<hr>\n")
			i++
			continue
		}

		// Blockquote
		if strings.HasPrefix(trimmed, ">") {
			var quoteLines []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				rest := strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")
				if strings.HasPrefix(rest, " ") {
					rest = rest[1:]
				}
				quoteLines = append(quoteLines, rest)
				i++
			}
			buf.WriteString("<blockquote>\n" + renderMarkdown(strings.Join(quoteLines, "\n")) + "</blockquote>\n")
			continue
		}

		// Table (GFM): header row + separator row + data rows
		if isTableRow(trimmed) && i+1 < len(lines) && isTableSep(strings.TrimSpace(lines[i+1])) {
			headers := splitRow(trimmed)
			i += 2
			buf.WriteString("<table>\n<thead>\n<tr>")
			for _, h := range headers {
				buf.WriteString("<th>" + applyInline(strings.TrimSpace(h)) + "</th>")
			}
			buf.WriteString("</tr>\n</thead>\n<tbody>\n")
			for i < len(lines) {
				rt := strings.TrimSpace(lines[i])
				if !isTableRow(rt) {
					break
				}
				cells := splitRow(rt)
				buf.WriteString("<tr>")
				for _, c := range cells {
					buf.WriteString("<td>" + applyInline(strings.TrimSpace(c)) + "</td>")
				}
				buf.WriteString("</tr>\n")
				i++
			}
			buf.WriteString("</tbody>\n</table>\n")
			continue
		}

		// Unordered list (top-level items only)
		if m := reUnorderedItem.FindStringSubmatch(line); m != nil && m[1] == "" {
			buf.WriteString(buildList(lines, &i, false, 0))
			continue
		}

		// Ordered list (top-level items only)
		if m := reOrderedItem.FindStringSubmatch(line); m != nil && m[1] == "" {
			buf.WriteString(buildList(lines, &i, true, 0))
			continue
		}

		// Blank line
		if trimmed == "" {
			i++
			continue
		}

		// Paragraph: collect consecutive non-block lines
		var para []string
		for i < len(lines) {
			l := lines[i]
			if strings.TrimSpace(l) == "" || isBlockStarter(l) {
				break
			}
			para = append(para, strings.TrimSpace(l))
			i++
		}
		if len(para) > 0 {
			buf.WriteString("<p>" + applyInline(strings.Join(para, " ")) + "</p>\n")
		}
	}
	return buf.String()
}

func isHRule(s string) bool {
	if len(s) < 3 {
		return false
	}
	c := s[0]
	if c != '-' && c != '*' && c != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			count++
		} else if s[i] != ' ' {
			return false
		}
	}
	return count >= 3
}

func isTableRow(s string) bool {
	return strings.HasPrefix(s, "|") && strings.HasSuffix(s, "|") && strings.Count(s, "|") >= 2
}

func isTableSep(s string) bool {
	if !strings.HasPrefix(s, "|") {
		return false
	}
	hasDash := false
	for _, c := range s {
		if c == '-' {
			hasDash = true
		} else if c != '|' && c != ':' && c != ' ' {
			return false
		}
	}
	return hasDash
}

func splitRow(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	return strings.Split(s, "|")
}

// buildList renders an unordered or ordered list, supporting one level of nesting.
func buildList(lines []string, idx *int, ordered bool, indent int) string {
	tag := "ul"
	if ordered {
		tag = "ol"
	}
	re := reUnorderedItem
	if ordered {
		re = reOrderedItem
	}

	var buf strings.Builder
	buf.WriteString("<" + tag + ">\n")

	for *idx < len(lines) {
		m := re.FindStringSubmatch(lines[*idx])
		if m == nil || len(m[1]) != indent {
			break
		}
		content := m[2]
		*idx++

		// Check for nested list at deeper indentation
		var nested string
		if *idx < len(lines) {
			mU := reUnorderedItem.FindStringSubmatch(lines[*idx])
			mO := reOrderedItem.FindStringSubmatch(lines[*idx])
			var nextIndent int
			var nextOrdered bool
			var hasNext bool
			if mU != nil && len(mU[1]) > indent {
				nextIndent, nextOrdered, hasNext = len(mU[1]), false, true
			} else if mO != nil && len(mO[1]) > indent {
				nextIndent, nextOrdered, hasNext = len(mO[1]), true, true
			}
			if hasNext {
				nested = buildList(lines, idx, nextOrdered, nextIndent)
			}
		}

		buf.WriteString("<li>" + applyInline(content) + nested + "</li>\n")
	}

	buf.WriteString("</" + tag + ">\n")
	return buf.String()
}

func isBlockStarter(line string) bool {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(line, "```") || isHRule(trimmed) || isTableRow(trimmed) {
		return true
	}
	if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ">") {
		return true
	}
	if m := reUnorderedItem.FindStringSubmatch(line); m != nil && m[1] == "" {
		return true
	}
	if m := reOrderedItem.FindStringSubmatch(line); m != nil && m[1] == "" {
		return true
	}
	return false
}

// applyInline processes inline Markdown elements.
// Code spans are extracted first to protect them from other transformations.
func applyInline(text string) string {
	parts := reInlineCode.Split(text, -1)
	matches := reInlineCode.FindAllStringSubmatch(text, -1)
	var buf strings.Builder
	for i, part := range parts {
		buf.WriteString(inlineText(part))
		if i < len(matches) {
			buf.WriteString("<code>" + html.EscapeString(matches[i][1]) + "</code>")
		}
	}
	return buf.String()
}

func inlineText(text string) string {
	text = html.EscapeString(text)
	// Order matters: bold+italic before bold before italic
	text = reBoldItalic.ReplaceAllString(text, "<strong><em>$1</em></strong>")
	text = reBold.ReplaceAllString(text, "<strong>$1</strong>")
	text = reItalic.ReplaceAllString(text, "<em>$1</em>")
	text = reStrike.ReplaceAllString(text, "<del>$1</del>")
	text = reLink.ReplaceAllString(text, `<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>`)
	return text
}
