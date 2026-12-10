package chunk

import (
	"regexp"
	"strings"
)

// Version identifies the chunking scheme. Ingest stores it in the index and
// rebuilds every file when it changes, because chunks made by different
// schemes cannot be mixed in one index.
const Version = "sections-v1"

var (
	frontmatterRe = regexp.MustCompile(`(?s)^---\n.*?\n---\n`)
	blankLineRe   = regexp.MustCompile(`\n\s*\n`)
	h2Re          = regexp.MustCompile(`(?m)^## +(.+?)\s*$`)
	fenceRe       = regexp.MustCompile("(?m)^(```|~~~)")
)

type Chunk struct {
	Text     string
	Heading  string
	ChunkIdx int
}

// Markdown splits text into paragraph groups of roughly softTokenCap tokens.
// It is the pre-sections-v1 scheme, kept for callers that want plain chunks.
func Markdown(text string, softTokenCap int) []Chunk {
	text = frontmatterRe.ReplaceAllString(text, "")
	return packParagraphs(text, softTokenCap, "", "", 0)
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

// h2Locations returns `##` heading matches that are not inside fenced code.
func h2Locations(body string) [][]int {
	inFence := make([]bool, len(body)+1)
	open := false
	last := 0
	for _, f := range fenceRe.FindAllStringIndex(body, -1) {
		for i := last; i < f[0]; i++ {
			inFence[i] = open
		}
		open = !open
		last = f[0]
	}
	for i := last; i < len(body); i++ {
		inFence[i] = open
	}

	var out [][]int
	for _, loc := range h2Re.FindAllStringSubmatchIndex(body, -1) {
		if !inFence[loc[0]] {
			out = append(out, loc)
		}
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
