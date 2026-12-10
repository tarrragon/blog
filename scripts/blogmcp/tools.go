package main

// 三個工具的實作。輸出是精簡的 Markdown 文字：低階模型讀純文字比讀巢狀 JSON 穩，
// 每筆結果都附網址，讓模型回答時引用得到出處。

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	defaultLimit    = 5
	maxLimit        = 10
	defaultMaxChars = 6000
	snippetRunes    = 220
	topicDescRunes  = 120
	maxTopicEntries = 150
)

type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

var toolDefs = []ToolDef{
	{
		Name: "search_blog",
		Description: "Search Tarragon's blog (technical notes written in Traditional Chinese: backend, devops, LLM, linux, programming, and more) " +
			"and return the best-matching sections, each with its URL. Use the words an article would use; Chinese terms match best. " +
			"Results are short previews: call read_section on a result URL to read the text before answering, and cite the URL. " +
			"If nothing relevant comes back, try other wording once, then say the blog does not cover it.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query":   map[string]any{"type": "string", "description": "Search words, e.g. 連線池 timeout 或 sandbox localhost"},
				"section": map[string]any{"type": "string", "description": "Optional folder to search in, e.g. llm or backend/01-database (see list_topics)"},
				"limit":   map[string]any{"type": "integer", "minimum": 1, "maximum": maxLimit, "description": "Number of results, default 5"},
			},
			"required": []string{"query"},
		},
	},
	{
		Name: "read_section",
		Description: "Read one section of a blog article. Pass a URL from search_blog (the #anchor selects the section), " +
			"or an article URL plus a heading. Without a heading or anchor it returns the article outline: description, opening text and the list of section headings.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url":       map[string]any{"type": "string", "description": "Article URL (may include #anchor), site path, or content/... source path"},
				"heading":   map[string]any{"type": "string", "description": "Optional section anchor or part of the heading text"},
				"offset":    map[string]any{"type": "integer", "minimum": 0, "description": "Character offset to continue a truncated section"},
				"max_chars": map[string]any{"type": "integer", "minimum": 500, "description": "Maximum characters to return, default 6000"},
			},
			"required": []string{"url"},
		},
	},
	{
		Name: "list_topics",
		Description: "List what the blog covers. Without a folder it lists the top-level folders; with a folder (e.g. llm or llm/04-applications) " +
			"it lists the articles and sub-folders directly inside it with their descriptions and URLs. Use it for questions that ask for every article on a topic.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"folder": map[string]any{"type": "string", "description": "Optional folder path under the blog, e.g. backend or llm/04-applications"},
			},
		},
	},
}

func callTool(ix *Index, name string, args map[string]any) (string, error) {
	switch name {
	case "search_blog":
		return toolSearch(ix, str(args["query"]), str(args["section"]), num(args["limit"], defaultLimit))
	case "read_section":
		return toolRead(ix, str(args["url"]), str(args["heading"]), num(args["offset"], 0), num(args["max_chars"], defaultMaxChars))
	case "list_topics":
		return toolTopics(ix, str(args["folder"]))
	}
	return "", fmt.Errorf("unknown tool %q", name)
}

func toolSearch(ix *Index, query, section string, limit int) (string, error) {
	if strings.TrimSpace(query) == "" {
		return "", fmt.Errorf("query is empty")
	}
	if limit < 1 {
		limit = 1
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	hits := ix.Search(query, section, limit)
	var b strings.Builder
	if len(hits) == 0 {
		fmt.Fprintf(&b, "No matching sections for %q", query)
		if section != "" {
			fmt.Fprintf(&b, " in %s", section)
		}
		b.WriteString(". Try other wording, or list_topics to browse.\n")
		return b.String(), nil
	}
	terms := tokenize(query)
	for i, h := range hits {
		s := ix.Secs[h.Sec]
		p := ix.Pages[s.Page]
		heading := s.Heading
		if heading == "" {
			heading = "(opening)"
		}
		fmt.Fprintf(&b, "%d. %s — %s\n   %s\n   %s\n", i+1, p.Title, heading, ix.PageURL(s.Page, s.ID), snippet(s.Text, terms))
	}
	b.WriteString(staleNote(ix))
	return b.String(), nil
}

func toolRead(ix *Index, ref, heading string, offset, maxChars int) (string, error) {
	pi, frag, ok := ix.Lookup(ref)
	if !ok {
		return "", fmt.Errorf("no article matches %q; use a URL returned by search_blog", ref)
	}
	p := ix.Pages[pi]
	want := heading
	if want == "" {
		want = frag
	}
	var b strings.Builder
	if want == "" {
		fmt.Fprintf(&b, "# %s\n%s\n\n", p.Title, ix.PageURL(pi, ""))
		if p.Description != "" {
			fmt.Fprintf(&b, "Description: %s\n\n", p.Description)
		}
		for _, si := range ix.pageSecs[pi] {
			if ix.Secs[si].Heading == "" {
				b.WriteString(absLinks(ix, clip(ix.Secs[si].Text, 0, 2000).text))
				b.WriteString("\n\n")
			}
		}
		b.WriteString("Sections (pass the URL to read_section):\n")
		for _, si := range ix.pageSecs[pi] {
			s := ix.Secs[si]
			if s.Heading != "" {
				fmt.Fprintf(&b, "- %s: %s\n", s.Heading, ix.PageURL(pi, s.ID))
			}
		}
		b.WriteString(staleNote(ix))
		return b.String(), nil
	}
	si := findSection(ix, pi, want)
	if si < 0 {
		var hs []string
		for _, i := range ix.pageSecs[pi] {
			if ix.Secs[i].Heading != "" {
				hs = append(hs, ix.Secs[i].Heading)
			}
		}
		return "", fmt.Errorf("no section %q in %s; headings: %s", want, p.Title, strings.Join(hs, " | "))
	}
	s := ix.Secs[si]
	if maxChars < 500 {
		maxChars = 500
	}
	c := clip(s.Text, offset, maxChars)
	fmt.Fprintf(&b, "# %s — %s\n%s\n\n%s\n", p.Title, s.Heading, ix.PageURL(pi, s.ID), absLinks(ix, c.text))
	if c.next > 0 {
		fmt.Fprintf(&b, "\n[truncated: %d of %d characters shown; call read_section again with offset=%d]\n", c.next, c.total, c.next)
	}
	b.WriteString(staleNote(ix))
	return b.String(), nil
}

func findSection(ix *Index, pi int, want string) int {
	w := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(want, "#")))
	for _, si := range ix.pageSecs[pi] {
		if s := ix.Secs[si]; s.ID != "" && strings.ToLower(s.ID) == w {
			return si
		}
	}
	for _, si := range ix.pageSecs[pi] {
		if s := ix.Secs[si]; s.Heading != "" && strings.Contains(strings.ToLower(s.Heading), w) {
			return si
		}
	}
	return -1
}

func toolTopics(ix *Index, folder string) (string, error) {
	folder = strings.Trim(strings.TrimPrefix(strings.TrimSpace(folder), "content/"), "/")
	var b strings.Builder
	if folder == "" {
		b.WriteString("Top-level folders (pass one to list_topics):\n")
		for _, sec := range ix.Sections {
			n := 0
			for pi := range ix.Pages {
				if ix.underPrefix(pi, sec) {
					n++
				}
			}
			title, desc := sec, ""
			if pi, ok := ix.byKey["content/"+sec+"/_index.md"]; ok {
				title, desc = ix.Pages[pi].Title, ix.Pages[pi].Description
			}
			fmt.Fprintf(&b, "- %s (%s, %d pages): %s\n", sec, title, n, runeClip(desc, topicDescRunes))
		}
		return b.String(), nil
	}
	var lines []string
	for pi, p := range ix.Pages {
		f := strings.TrimPrefix(p.File, "content/")
		rest, ok := strings.CutPrefix(f, folder+"/")
		if !ok || rest == "_index.md" {
			continue
		}
		parts := strings.Split(rest, "/")
		switch {
		case len(parts) == 1:
			lines = append(lines, fmt.Sprintf("- %s: %s\n  %s", p.Title, runeClip(p.Description, topicDescRunes), ix.PageURL(pi, "")))
		case len(parts) == 2 && parts[1] == "_index.md":
			lines = append(lines, fmt.Sprintf("- [folder %s/%s] %s: %s", folder, parts[0], p.Title, runeClip(p.Description, topicDescRunes)))
		}
	}
	if len(lines) == 0 {
		return "", fmt.Errorf("no folder %q; call list_topics without a folder to see the top level", folder)
	}
	if pi, ok := ix.byKey["content/"+folder+"/_index.md"]; ok {
		fmt.Fprintf(&b, "# %s\n%s\n\n", ix.Pages[pi].Title, ix.PageURL(pi, ""))
	}
	for i, l := range lines {
		if i == maxTopicEntries {
			fmt.Fprintf(&b, "... %d more; narrow the folder or use search_blog\n", len(lines)-i)
			break
		}
		b.WriteString(l + "\n")
	}
	return b.String(), nil
}

// absLinks 把原文裡的站內連結（](/llm/...)）換成完整網址，模型引用時點得開。
func absLinks(ix *Index, text string) string {
	return strings.ReplaceAll(text, "](/", "]("+strings.TrimSuffix(ix.Base, "/")+"/")
}

func staleNote(ix *Index) string {
	if ix.Stale {
		return "\n(Note: the site could not be reached; these results come from a cached copy built " + ix.Generated + ".)\n"
	}
	return ""
}

var spaceRE = regexp.MustCompile(`\s+`)

// snippet 取第一個命中詞附近的一段文字；沒有命中時取段落開頭。
func snippet(text string, terms []string) string {
	flat := spaceRE.ReplaceAllString(text, " ")
	lower := strings.ToLower(flat)
	pos := -1
	for _, t := range terms {
		if i := strings.Index(lower, t); i >= 0 && (pos < 0 || i < pos) {
			pos = i
		}
	}
	rs := []rune(flat)
	start := 0
	if pos > 0 {
		start = utf8.RuneCountInString(flat[:pos]) - 40
		if start < 0 {
			start = 0
		}
	}
	end := start + snippetRunes
	if end > len(rs) {
		end = len(rs)
	}
	out := string(rs[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(rs) {
		out += "…"
	}
	return out
}

type clipped struct {
	text  string
	next  int // 下一段的起點（字元數）；0 代表已經到結尾
	total int
}

func clip(text string, offset, max int) clipped {
	rs := []rune(text)
	c := clipped{total: len(rs)}
	if offset < 0 {
		offset = 0
	}
	if offset > len(rs) {
		offset = len(rs)
	}
	end := offset + max
	if end >= len(rs) {
		end = len(rs)
	} else {
		c.next = end
	}
	c.text = string(rs[offset:end])
	return c
}

func runeClip(s string, n int) string {
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	return string(rs[:n]) + "…"
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any, def int) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	}
	return def
}
