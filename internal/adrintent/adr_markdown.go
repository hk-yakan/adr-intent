package adrintent

import (
	"fmt"
	"strings"
	"unicode"
)

// DecisionBullet is one directly authored, top-level Markdown bullet in a Decision section.
type DecisionBullet struct {
	Text string
	Line int
}

// DecisionSection contains the source-preserving Decision section and its direct bullets.
type DecisionSection struct {
	OriginalText string
	StartLine    int
	EndLine      int
	Bullets      []DecisionBullet
}

// ParseDecisionSection extracts and validates the entire canonical ADR Decision section.
// Only top-level, single-line bullet items are supported; unsupported prose or nested
// structure fails closed so callers cannot evaluate a partial list.
func ParseDecisionSection(markdown string) (DecisionSection, error) {
	lines := markdownLines(markdown)
	var fences []int
	inFence := false
	inHTMLComment := false
	inHTMLBlock := false
	htmlBlockTag := ""
	fenceMarker := byte(0)
	fenceLength := 0
	headings := make([]markdownHeading, 0)
	for index := range lines {
		line := &lines[index]
		if inFence {
			if closesFence(line.text, fenceMarker, fenceLength) {
				inFence = false
			}
			continue
		}
		if inHTMLBlock {
			line.inHTMLBlock = true
			if isRawHTMLBlockTag(htmlBlockTag) {
				if closesHTMLBlock(line.text, htmlBlockTag) {
					inHTMLBlock = false
					htmlBlockTag = ""
				}
			} else if strings.TrimSpace(line.text) == "" {
				inHTMLBlock = false
				htmlBlockTag = ""
			}
			continue
		}
		if inHTMLComment {
			line.inHTMLComment = true
			if strings.Contains(line.text, "-->") {
				inHTMLComment = false
			}
			continue
		}
		if strings.Contains(line.text, "<!--") {
			line.inHTMLComment = true
			inHTMLComment = !strings.Contains(line.text, "-->")
			continue
		}
		if marker, length, ok := opensFence(line.text); ok {
			inFence = true
			fenceMarker, fenceLength = marker, length
			fences = append(fences, line.number)
			continue
		}
		if tag, ok := opensHTMLBlock(line.text); ok {
			line.inHTMLBlock = true
			if !isRawHTMLBlockTag(tag) || !closesHTMLBlock(line.text, tag) {
				inHTMLBlock = true
				htmlBlockTag = tag
			}
			continue
		}
		if heading, ok := parseATXHeading(*line); ok {
			headings = append(headings, heading)
			continue
		}
		if index > 0 && isSetextUnderline(line.text) && isSetextTitle(lines[index-1].text) && !lines[index-1].inHTMLComment && !lines[index-1].inHTMLBlock {
			title := strings.TrimSpace(lines[index-1].text)
			if title != "" && !isBlockLine(title) {
				level := 2
				if strings.HasPrefix(strings.TrimSpace(line.text), "=") {
					level = 1
				}
				headings = append(headings, markdownHeading{
					line: lines[index-1], level: level, text: title, setext: true,
				})
			}
		}
	}
	if inFence {
		return DecisionSection{}, fmt.Errorf("unclosed fenced code block opened at line %d", fences[len(fences)-1])
	}

	canonical := make([]int, 0, 2)
	for index, heading := range headings {
		if isDecisionHeading(heading.text) {
			canonical = append(canonical, index)
		}
	}
	if len(canonical) == 0 {
		for _, line := range lines {
			if line.inHTMLBlock {
				return DecisionSection{}, fmt.Errorf("missing canonical Decision heading; HTML block content was ignored at line %d", line.number)
			}
		}
		return DecisionSection{}, fmt.Errorf("missing canonical Decision heading")
	}
	if len(canonical) > 1 {
		return DecisionSection{}, fmt.Errorf("ambiguous Decision section: found %d canonical headings at lines %d and %d", len(canonical), headings[canonical[0]].line.number, headings[canonical[1]].line.number)
	}

	start := headings[canonical[0]]
	if start.setext {
		return DecisionSection{}, fmt.Errorf("Setext Decision heading is unsupported at line %d", start.line.number)
	}
	if start.level != 2 {
		return DecisionSection{}, fmt.Errorf("Decision heading must be level 2 at line %d", start.line.number)
	}
	endOffset := len(markdown)
	endLine := len(lines)
	for _, heading := range headings[canonical[0]+1:] {
		if heading.level == 2 {
			endOffset = heading.line.start
			endLine = heading.line.number - 1
			break
		}
		if heading.level < 2 {
			endOffset = heading.line.start
			endLine = heading.line.number - 1
			break
		}
		return DecisionSection{}, fmt.Errorf("nested heading in Decision section at line %d", heading.line.number)
	}

	section := DecisionSection{
		OriginalText: markdown[start.line.start:endOffset],
		StartLine:    start.line.number,
		EndLine:      endLine,
		Bullets:      make([]DecisionBullet, 0),
	}
	sectionLines := linesInRange(lines, start.line.number, endLine)
	for _, line := range sectionLines[1:] {
		trimmed := strings.TrimSpace(line.text)
		if line.inHTMLComment {
			return DecisionSection{}, fmt.Errorf("HTML comment is unsupported in Decision section at line %d", line.number)
		}
		if line.inHTMLBlock {
			return DecisionSection{}, fmt.Errorf("HTML block is unsupported in Decision section at line %d", line.number)
		}
		if trimmed == "" {
			continue
		}
		if _, _, ok := opensFence(line.text); ok {
			return DecisionSection{}, fmt.Errorf("fenced code is unsupported in Decision section at line %d", line.number)
		}
		if isThematicBreak(line.text) {
			return DecisionSection{}, fmt.Errorf("thematic break is not a Decision item at line %d", line.number)
		}
		if indent, _, body, ok := parseBullet(line.text); ok {
			if indent > 0 {
				return DecisionSection{}, fmt.Errorf("nested item is unsupported in Decision section at line %d", line.number)
			}
			if strings.TrimSpace(body) == "" {
				return DecisionSection{}, fmt.Errorf("empty top-level bullet in Decision section at line %d", line.number)
			}
			if reason := unsupportedBulletBody(body); reason != "" {
				return DecisionSection{}, fmt.Errorf("%s in Decision bullet at line %d", reason, line.number)
			}
			section.Bullets = append(section.Bullets, DecisionBullet{
				Text: strings.TrimSpace(body),
				Line: line.number,
			})
			continue
		}
		if isListItem(trimmed) {
			return DecisionSection{}, fmt.Errorf("nested or non-bullet list item is unsupported in Decision section at line %d", line.number)
		}
		return DecisionSection{}, fmt.Errorf("unsupported non-bullet content in Decision section at line %d", line.number)
	}
	if len(section.Bullets) == 0 {
		return DecisionSection{}, fmt.Errorf("Decision section at line %d has no top-level bullet items", start.line.number)
	}
	return section, nil
}

type markdownLine struct {
	number        int
	start         int
	text          string
	inHTMLComment bool
	inHTMLBlock   bool
}

type markdownHeading struct {
	line   markdownLine
	level  int
	text   string
	setext bool
}

func markdownLines(input string) []markdownLine {
	parts := strings.SplitAfter(input, "\n")
	lines := make([]markdownLine, 0, len(parts))
	offset := 0
	for index, part := range parts {
		if part == "" && index == len(parts)-1 {
			continue
		}
		text := strings.TrimSuffix(part, "\n")
		text = strings.TrimSuffix(text, "\r")
		lines = append(lines, markdownLine{number: index + 1, start: offset, text: text})
		offset += len(part)
	}
	return lines
}

func isRawHTMLBlockTag(tag string) bool {
	return tag == "pre" || tag == "script" || tag == "style" || tag == "textarea"
}

func opensHTMLBlock(line string) (string, bool) {
	indent := leadingSpaces(line)
	if indent > 3 {
		return "", false
	}
	text := line[indent:]
	if len(text) < 3 || text[0] != '<' || text[1] == '/' {
		return "", false
	}
	end := 1
	if text[end] == '!' || text[end] == '?' {
		return "!", true
	}
	if !isASCIIAlpha(text[end]) {
		return "", false
	}
	for end < len(text) && (isASCIIAlpha(text[end]) || text[end] == '-' || text[end] == ':') {
		end++
	}
	if end < len(text) && text[end] != '>' && text[end] != '/' && !unicode.IsSpace(rune(text[end])) {
		return "", false
	}
	return strings.ToLower(text[1:end]), true
}

func closesHTMLBlock(line, tag string) bool {
	if tag == "!" {
		return strings.Contains(line, "-->") || strings.Contains(line, "]]>") || strings.Contains(line, "?>")
	}
	lower := strings.ToLower(line)
	needle := "</" + tag
	index := strings.Index(lower, needle)
	for index >= 0 {
		end := index + len(needle)
		if end == len(lower) || lower[end] == '>' || lower[end] == '/' || unicode.IsSpace(rune(lower[end])) {
			return true
		}
		next := strings.Index(lower[end:], needle)
		if next < 0 {
			return false
		}
		index = end + next
	}
	return false
}

func isSetextUnderline(line string) bool {
	indent := leadingSpaces(line)
	if indent > 3 || indent < len(line) && line[indent] == '\t' {
		return false
	}
	text := strings.TrimRight(line[indent:], " \t")
	if text == "" {
		return false
	}
	marker := text[0]
	if marker != '-' && marker != '=' {
		return false
	}
	for _, r := range text {
		if byte(r) != marker {
			return false
		}
	}
	return true
}

func isSetextTitle(line string) bool {
	indent := leadingSpaces(line)
	return indent <= 3 && indent < len(line) && line[indent] != '\t'
}

func isBlockLine(text string) bool {
	if strings.HasPrefix(text, ">") {
		return true
	}
	if _, ok := parseATXHeading(markdownLine{text: text}); ok {
		return true
	}
	if _, _, _, ok := parseBullet(text); ok {
		return true
	}
	if isListItem(text) || isThematicBreak(text) {
		return true
	}
	if _, _, ok := opensFence(text); ok {
		return true
	}
	_, ok := opensHTMLBlock(text)
	return ok
}

func isASCIIAlpha(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
}

func parseATXHeading(line markdownLine) (markdownHeading, bool) {
	text := line.text
	indent := leadingSpaces(text)
	if indent > 3 {
		return markdownHeading{}, false
	}
	text = text[indent:]
	level := 0
	for level < len(text) && level < 6 && text[level] == '#' {
		level++
	}
	if level == 0 || (len(text) > level && !unicode.IsSpace(rune(text[level]))) {
		return markdownHeading{}, false
	}
	title := strings.TrimSpace(text[level:])
	hashes := len(title)
	for hashes > 0 && title[hashes-1] == '#' {
		hashes--
	}
	if hashes < len(title) && hashes > 0 && unicode.IsSpace(rune(title[hashes-1])) {
		title = strings.TrimSpace(title[:hashes])
	}
	return markdownHeading{line: line, level: level, text: title}, true
}

func isDecisionHeading(text string) bool {
	normalized := strings.ToLower(strings.TrimSpace(text))
	return normalized == "decision" || normalized == "決定 (decision)"
}

func isThematicBreak(line string) bool {
	text := strings.TrimSpace(line)
	if text == "" {
		return false
	}
	marker := text[0]
	if marker != '-' && marker != '*' && marker != '_' {
		return false
	}
	count := 0
	for _, r := range text {
		if byte(r) == marker {
			count++
			continue
		}
		if r != ' ' && r != '\t' {
			return false
		}
	}
	return count >= 3
}

func unsupportedBulletBody(body string) string {
	trimmed := strings.TrimLeft(body, " \t")
	if len(trimmed) >= 2 && (trimmed[0] == '-' || trimmed[0] == '*' || trimmed[0] == '+') && unicode.IsSpace(rune(trimmed[1])) {
		return "nested list syntax is unsupported"
	}
	if _, ok := parseATXHeading(markdownLine{text: trimmed}); ok {
		return "heading syntax is unsupported"
	}
	if _, _, ok := opensFence(trimmed); ok {
		return "fenced code syntax is unsupported"
	}
	return ""
}

func parseBullet(line string) (indent int, marker byte, body string, ok bool) {
	indent = leadingSpaces(line)
	if indent > len(line) || indent > 0 {
		return indent, 0, "", false
	}
	text := line[indent:]
	if len(text) < 2 || (text[0] != '-' && text[0] != '*' && text[0] != '+') || !unicode.IsSpace(rune(text[1])) {
		return indent, 0, "", false
	}
	return indent, text[0], strings.TrimLeft(text[2:], " \t"), true
}

func isListItem(text string) bool {
	if _, _, _, ok := parseBullet(text); ok {
		return true
	}
	dot := strings.IndexAny(text, ".)")
	return dot > 0 && dot <= 9 && allDigits(text[:dot]) && len(text) > dot+1 && unicode.IsSpace(rune(text[dot+1]))
}

func allDigits(value string) bool {
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return value != ""
}

func leadingSpaces(value string) int {
	count := 0
	for count < len(value) && value[count] == ' ' {
		count++
	}
	return count
}

func opensFence(line string) (byte, int, bool) {
	indent := leadingSpaces(line)
	if indent > 3 {
		return 0, 0, false
	}
	text := line[indent:]
	if len(text) < 3 || (text[0] != '`' && text[0] != '~') {
		return 0, 0, false
	}
	marker := text[0]
	length := 0
	for length < len(text) && text[length] == marker {
		length++
	}
	if length < 3 {
		return 0, 0, false
	}
	return marker, length, true
}

func closesFence(line string, marker byte, minimumLength int) bool {
	indent := leadingSpaces(line)
	if indent > 3 {
		return false
	}
	text := line[indent:]
	length := 0
	for length < len(text) && text[length] == marker {
		length++
	}
	return length >= minimumLength && strings.TrimSpace(text[length:]) == ""
}

func linesInRange(lines []markdownLine, first, last int) []markdownLine {
	selected := make([]markdownLine, 0, last-first+1)
	for _, line := range lines {
		if line.number >= first && line.number <= last {
			selected = append(selected, line)
		}
	}
	return selected
}
