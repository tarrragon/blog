package main

// 檢索索引：每篇文章依 `## ` 切成段（開頭到第一個 `##` 之前算一段），對段落建 BM25。
// 中文沒有空白分詞，所以 CJK 字元用相鄰兩字一組（bigram）當詞，英數字照連續的字母數字切。

import (
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

type Section struct {
	Page    int
	ID      string // 網站上的錨點；對不到時是空字串
	Heading string // 開頭那一段是空字串
	Text    string
	length  float64
}

type posting struct {
	sec int32
	tf  float32
}

type Index struct {
	Base      string // 網站根網址，例如 https://tarrragon.github.io/blog/
	Generated string
	Stale     bool
	Sections  []string // 第一層 section 名
	Pages     []Page
	Secs      []Section
	pageSecs  [][]int // 每篇的段落編號
	postings  map[string][]posting
	avgLen    float64
	byKey     map[string]int // URL、原始檔路徑等各種寫法 → 頁面編號
}

// 欄位權重：段標與標題命中比正文命中更能代表這一段在講這件事。
const (
	weightHeading = 3
	weightTitle   = 2
	weightDesc    = 2
	bm25K1        = 1.2
	bm25B         = 0.75
)

func BuildIndex(l *Loaded) *Index {
	ix := &Index{
		Base:      l.Manifest.Base,
		Generated: l.Manifest.Generated,
		Stale:     l.Stale,
		postings:  map[string][]posting{},
		byKey:     map[string]int{},
	}
	basePath := sitePath(ix.Base)
	for _, sh := range l.Shards {
		ix.Sections = append(ix.Sections, sh.Section)
		for _, p := range sh.Pages {
			pi := len(ix.Pages)
			ix.Pages = append(ix.Pages, p)
			ix.byKey[p.URL] = pi
			ix.byKey[strings.TrimPrefix(p.URL, basePath)] = pi
			if p.File != "" {
				ix.byKey[p.File] = pi
				ix.byKey[strings.TrimPrefix(p.File, "content/")] = pi
			}
			var ids []int
			for _, s := range splitSections(p) {
				s.Page = pi
				ids = append(ids, len(ix.Secs))
				ix.Secs = append(ix.Secs, s)
			}
			ix.pageSecs = append(ix.pageSecs, ids)
		}
	}
	sort.Strings(ix.Sections)

	var total float64
	for si := range ix.Secs {
		s := &ix.Secs[si]
		p := ix.Pages[s.Page]
		tf := map[string]float32{}
		add := func(text string, w float32) {
			for _, t := range tokenize(text) {
				tf[t] += w
			}
		}
		add(s.Text, 1)
		add(s.Heading, weightHeading)
		add(p.Title, weightTitle)
		if s.Heading == "" {
			add(p.Description, weightDesc)
			add(strings.Join(p.Tags, " "), weightDesc)
		}
		var n float32
		for t, c := range tf {
			ix.postings[t] = append(ix.postings[t], posting{int32(si), c})
			n += c
		}
		s.length = float64(n)
		total += s.length
	}
	if len(ix.Secs) > 0 {
		ix.avgLen = total / float64(len(ix.Secs))
	}
	return ix
}

var fenceRE = regexp.MustCompile("^\\s*(```|~~~)")

// splitSections 依 `## ` 切段，跳過程式碼區塊裡的行。錨點依出現順序對到模板給的 h2 清單；
// 數量對不上時（段標由 shortcode 產生、或原文用 HTML 寫標題）改用標題比對。
func splitSections(p Page) []Section {
	type raw struct {
		heading string
		lines   []string
	}
	parts := []raw{{}}
	inFence := false
	for _, line := range strings.Split(p.Markdown, "\n") {
		if fenceRE.MatchString(line) {
			inFence = !inFence
		} else if !inFence && strings.HasPrefix(line, "## ") {
			parts = append(parts, raw{heading: strings.TrimSpace(line[3:])})
			continue
		}
		parts[len(parts)-1].lines = append(parts[len(parts)-1].lines, line)
	}
	headed := len(parts) - 1
	var out []Section
	for i, r := range parts {
		s := Section{Heading: plainHeading(r.heading), Text: strings.TrimSpace(strings.Join(r.lines, "\n"))}
		if i > 0 {
			if headed == len(p.H2) {
				s.ID = p.H2[i-1].ID
			} else {
				for _, h := range p.H2 {
					if h.Title == s.Heading {
						s.ID = h.ID
						break
					}
				}
			}
		}
		if i == 0 && s.Text == "" {
			continue
		}
		out = append(out, s)
	}
	return out
}

var (
	mdLinkRE  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	mdMarksRE = regexp.MustCompile("[*_`]")
)

func plainHeading(h string) string {
	h = mdLinkRE.ReplaceAllString(h, "$1")
	return strings.TrimSpace(mdMarksRE.ReplaceAllString(h, ""))
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// tokenize：英數字以連續的字母、數字、底線為一詞（轉小寫）；CJK 連續字元取相鄰兩字，
// 只有一個字的 CJK 片段取那一個字。
func tokenize(s string) []string {
	var out []string
	var word []rune
	var cjk []rune
	flushWord := func() {
		if len(word) > 0 {
			out = append(out, string(word))
			word = word[:0]
		}
	}
	flushCJK := func() {
		switch {
		case len(cjk) == 1:
			out = append(out, string(cjk))
		case len(cjk) > 1:
			for i := 0; i+1 < len(cjk); i++ {
				out = append(out, string(cjk[i:i+2]))
			}
		}
		cjk = cjk[:0]
	}
	for _, r := range s {
		switch {
		case isCJK(r):
			flushWord()
			cjk = append(cjk, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			flushCJK()
			word = append(word, unicode.ToLower(r))
		default:
			flushWord()
			flushCJK()
		}
	}
	flushWord()
	flushCJK()
	return out
}

type Hit struct {
	Sec   int
	Score float64
}

// Search 回傳分數最高的段落；同一篇最多取兩段，讓結果涵蓋較多篇文章。
// prefix 不是空字串時只看原始檔在 content/<prefix> 底下的頁面。
func (ix *Index) Search(query, prefix string, limit int) []Hit {
	terms := uniq(tokenize(query))
	if len(terms) == 0 {
		return nil
	}
	prefix = strings.Trim(prefix, "/")
	n := float64(len(ix.Secs))
	scores := map[int32]float64{}
	for _, t := range terms {
		ps := ix.postings[t]
		if len(ps) == 0 {
			continue
		}
		idf := math.Log(1 + (n-float64(len(ps))+0.5)/(float64(len(ps))+0.5))
		for _, p := range ps {
			s := &ix.Secs[p.sec]
			tf := float64(p.tf)
			scores[p.sec] += idf * tf * (bm25K1 + 1) / (tf + bm25K1*(1-bm25B+bm25B*s.length/ix.avgLen))
		}
	}
	hits := make([]Hit, 0, len(scores))
	for si, sc := range scores {
		if prefix != "" && !ix.underPrefix(ix.Secs[si].Page, prefix) {
			continue
		}
		hits = append(hits, Hit{int(si), sc})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].Sec < hits[j].Sec
	})
	perPage := map[int]int{}
	var out []Hit
	for _, h := range hits {
		pg := ix.Secs[h.Sec].Page
		if perPage[pg] >= 2 {
			continue
		}
		perPage[pg]++
		out = append(out, h)
		if len(out) == limit {
			break
		}
	}
	return out
}

func (ix *Index) underPrefix(page int, prefix string) bool {
	f := strings.TrimPrefix(ix.Pages[page].File, "content/")
	return f == prefix+".md" || strings.HasPrefix(f, prefix+"/")
}

// PageURL 是頁面在網站上的完整網址；id 不是空字串時帶錨點。
func (ix *Index) PageURL(page int, id string) string {
	u := siteOrigin(ix.Base) + ix.Pages[page].URL
	if id != "" {
		u += "#" + id
	}
	return u
}

// Lookup 接受網站網址（可帶錨點）、站內路徑或 content/ 底下的原始檔路徑，回傳頁面編號與錨點。
func (ix *Index) Lookup(ref string) (int, string, bool) {
	ref = strings.TrimSpace(ref)
	frag := ""
	if i := strings.Index(ref, "#"); i >= 0 {
		ref, frag = ref[:i], ref[i+1:]
	}
	if origin := siteOrigin(ix.Base); origin != "" {
		ref = strings.TrimPrefix(ref, origin)
	}
	ref = strings.TrimPrefix(ref, "http://")
	ref = strings.TrimPrefix(ref, "https://")
	basePath := sitePath(ix.Base)
	cands := []string{ref, "/" + strings.TrimPrefix(ref, "/"), strings.TrimPrefix(ref, "/")}
	for _, c := range cands {
		for _, v := range []string{c, c + "/", strings.TrimPrefix(c, basePath), strings.TrimPrefix(c, basePath) + "/"} {
			if pi, ok := ix.byKey[v]; ok {
				return pi, decodeFragment(frag), true
			}
		}
	}
	return 0, "", false
}

func decodeFragment(f string) string {
	if f == "" {
		return ""
	}
	if d, err := url.PathUnescape(f); err == nil {
		return d
	}
	return f
}

func uniq(ts []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range ts {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}
