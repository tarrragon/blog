package chunk

import (
	"regexp"
	"strings"
)

// Version identifies the chunking scheme. Ingest stores it in the index and
// rebuilds every file when it changes, because chunks made by different
// schemes cannot be mixed in one index.
const Version = "sections-v2"

var (
	frontmatterRe = regexp.MustCompile(`(?s)^---\n.*?\n---\n`)
	blankLineRe   = regexp.MustCompile(`\n\s*\n`)
	h2Re          = regexp.MustCompile(`^## +(.+?)\s*$`)
	fenceRe       = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
)

type Chunk struct {
	Text     string
	Heading  string
	ChunkIdx int
}

// Sections splits a markdown article at its `##` headings and packs each
// section's paragraphs into chunks of roughly softTokenCap tokens. Every chunk
// starts with "<title> › <heading>" (or just the title for text before the
// first heading) and the article description, so a chunk read on its own
// still says which article and section it came from.
func Sections(text, title, description string, softTokenCap int) []Chunk {
	body := frontmatterRe.ReplaceAllString(text, "")

	type section struct{ heading, body string }
	var sections []section
	locs := h2Locations(body)
	if len(locs) == 0 {
		sections = append(sections, section{"", body})
	} else {
		if pre := body[:locs[0][0]]; strings.TrimSpace(pre) != "" {
			sections = append(sections, section{"", pre})
		}
		for i, loc := range locs {
			end := len(body)
			if i+1 < len(locs) {
				end = locs[i+1][0]
			}
			heading := strings.TrimSpace(body[loc[2]:loc[3]])
			sections = append(sections, section{heading, body[loc[1]:end]})
		}
	}

	var chunks []Chunk
	for _, s := range sections {
		prefix := title
		if s.heading != "" {
			prefix = title + " › " + s.heading
		}
		if description != "" {
			prefix += "\n" + description
		}
		chunks = append(chunks, packParagraphs(s.body, softTokenCap, prefix, s.heading, len(chunks))...)
	}
	return chunks
}

// h2Locations returns the `##` headings that are not inside fenced code, each
// as {line start, line end, heading start, heading end}.
//
// A fence closes only on a line with the same character, at least as many of
// them, and nothing after it, so a ```` block can show a ``` block. Fences
// indented by 4 or more spaces (inside list items) are ignored: their content
// is indented too, so it cannot match h2Re.
func h2Locations(body string) [][]int {
	var out [][]int
	fence := "" // the marker that opened the current fence; "" outside one
	for start := 0; start < len(body); {
		end := len(body)
		if i := strings.IndexByte(body[start:], '\n'); i >= 0 {
			end = start + i
		}
		line := body[start:end]
		if m := fenceRe.FindStringSubmatch(line); m != nil {
			marker, rest := m[1], m[2]
			switch {
			case fence == "":
				// A backtick in the info string means inline code, not a fence.
				if marker[0] != '`' || !strings.Contains(rest, "`") {
					fence = marker
				}
			case marker[0] == fence[0] && len(marker) >= len(fence) && strings.TrimSpace(rest) == "":
				fence = ""
			}
		} else if fence == "" {
			if m := h2Re.FindStringSubmatchIndex(line); m != nil {
				out = append(out, []int{start, end, start + m[2], start + m[3]})
			}
		}
		start = end + 1
	}
	return out
}

func packParagraphs(text string, softTokenCap int, prefix, heading string, startIdx int) []Chunk {
	paragraphs := blankLineRe.Split(text, -1)

	var chunks []Chunk
	var buf []string
	bufLen := 0
	flush := func() {
		if len(buf) == 0 {
			return
		}
		body := strings.Join(buf, "\n\n")
		if prefix != "" {
			body = prefix + "\n\n" + body
		}
		chunks = append(chunks, Chunk{Text: body, Heading: heading, ChunkIdx: startIdx + len(chunks)})
		buf = buf[:0]
		bufLen = 0
	}

	for _, para := range paragraphs {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		for _, p := range splitOversized(para, softTokenCap) {
			pLen := estimateTokens(p)
			if len(buf) > 0 && bufLen+pLen > softTokenCap {
				flush()
			}
			buf = append(buf, p)
			bufLen += pLen
		}
	}
	flush()
	return chunks
}

// splitOversized breaks a paragraph larger than capTokens (a long table or
// code block with no blank lines) into line groups, and a single overlong
// line into rune slices, so no chunk exceeds the embedding model's context.
func splitOversized(p string, capTokens int) []string {
	if estimateTokens(p) <= capTokens {
		return []string{p}
	}
	var out []string
	var cur []string
	curLen := 0
	for _, line := range strings.Split(p, "\n") {
		for _, piece := range splitLine(line, capTokens) {
			l := estimateTokens(piece)
			if len(cur) > 0 && curLen+l > capTokens {
				out = append(out, strings.Join(cur, "\n"))
				cur, curLen = nil, 0
			}
			cur = append(cur, piece)
			curLen += l
		}
	}
	if len(cur) > 0 {
		out = append(out, strings.Join(cur, "\n"))
	}
	return out
}

func splitLine(line string, capTokens int) []string {
	if estimateTokens(line) <= capTokens {
		return []string{line}
	}
	var out []string
	rs := []rune(line)
	start := 0
	n := 0
	for i, r := range rs {
		n++
		if r >= 0x4E00 {
			n++
		}
		if n/2 >= capTokens {
			out = append(out, string(rs[start:i+1]))
			start, n = i+1, 0
		}
	}
	if start < len(rs) {
		out = append(out, string(rs[start:]))
	}
	return out
}

func estimateTokens(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r >= 0x4E00 {
			n++
		}
	}
	return n / 2
}
