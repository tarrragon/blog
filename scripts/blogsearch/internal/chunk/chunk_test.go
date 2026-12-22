package chunk

import (
	"reflect"
	"strings"
	"testing"
)

func headings(body string) []string {
	var out []string
	for _, loc := range h2Locations(body) {
		out = append(out, body[loc[2]:loc[3]])
	}
	return out
}

func TestH2LocationsSkipsFences(t *testing.T) {
	cases := []struct {
		name, body string
		want       []string
	}{
		{"plain", "## A\ntext\n## B  \n", []string{"A", "B"}},
		{"simple fence", "## A\n```sh\n## no\n```\n## B\n", []string{"A", "B"}},
		{"nested fence", "## A\n````md\n```sh\n## no\n```\n## no\n````\n## B\n", []string{"A", "B"}},
		{"opening line inside a fence", "## A\n```md\n```sh\n## no\n```\n## B\n", []string{"A", "B"}},
		{"fence indented by 3", "   ```sh\n## no\n   ```\n## B\n", []string{"B"}},
		{"marker indented by 4 is not a fence", "text\n\n    ```\n\n## B\n", []string{"B"}},
		{"tilde fence", "~~~\n```\n## no\n~~~\n## B\n", []string{"B"}},
		{"inline code line", "```a``` text\n## B\n", []string{"B"}},
		{"no trailing newline", "text\n## B", []string{"B"}},
		{"h3 is not h2", "### C\n", nil},
	}
	for _, c := range cases {
		if got := headings(c.body); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSectionsPrefix(t *testing.T) {
	got := Sections("---\ntitle: T\n---\nintro\n\n## A\n\nbody\n", "T", "", 400)
	if len(got) != 2 {
		t.Fatalf("got %d chunks, want 2", len(got))
	}
	if got[0].Heading != "" || !strings.HasPrefix(got[0].Text, "T\n\nintro") {
		t.Errorf("text before the first heading: got %+v", got[0])
	}
	if got[1].Heading != "A" || !strings.HasPrefix(got[1].Text, "T › A\n\nbody") {
		t.Errorf("section chunk: got %+v", got[1])
	}
}

func TestSectionsFrontmatterOnly(t *testing.T) {
	if got := Sections("---\ntitle: T\n---\n", "T", "", 400); len(got) != 0 {
		t.Errorf("got %d chunks, want 0", len(got))
	}
}
