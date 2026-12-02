// Package legal ships the Terms of Service and Privacy Policy as embedded markdown, parsed to HTML once at process start.
package legal

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	stdhtml "html"
	"strings"
	"sync"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/renderer/html"
)

//go:embed content/terms.md content/privacy.md
var contentFS embed.FS

// Document is a parsed legal document ready for rendering.
type Document struct {
	Slug      string
	Title     string
	HTML      string
	UpdatedAt time.Time
	Headings  []string
	bare      string
}

const (
	contactToken = "%CONTACT%"
	brandToken   = "%BRAND%"
)

// WithContact returns a copy of d with each contact mention naming email as a mailto link; a blank email drops every line that names a contact.
func (d *Document) WithContact(email string) *Document {
	out := *d
	e := strings.TrimSpace(email)
	if e == "" {
		out.HTML = d.bare
		return &out
	}
	esc := stdhtml.EscapeString(e)
	out.HTML = strings.ReplaceAll(d.HTML, contactToken, `<a class="link" href="mailto:`+esc+`">`+esc+`</a>`)
	return &out
}

// WithBrand returns a copy of d naming the product name throughout.
func (d *Document) WithBrand(name string) *Document {
	out := *d
	esc := stdhtml.EscapeString(name)
	out.HTML = strings.ReplaceAll(d.HTML, brandToken, esc)
	out.bare = strings.ReplaceAll(d.bare, brandToken, esc)
	return &out
}

// TermsSlug identifies the Terms of Service document.
const TermsSlug = "terms"

// PrivacySlug identifies the Privacy Policy document.
const PrivacySlug = "privacy"

var docs = sync.OnceValues(loadAll) //nolint:gochecknoglobals // sync.OnceValues memoized cache — package-scoped by design.

// Terms returns the Terms of Service document.
func Terms() (*Document, error) {
	m, err := docs()
	if err != nil {
		return nil, err
	}
	return m[TermsSlug], nil
}

// Privacy returns the Privacy Policy document.
func Privacy() (*Document, error) {
	m, err := docs()
	if err != nil {
		return nil, err
	}
	return m[PrivacySlug], nil
}

// BySlug returns the document registered under slug.
func BySlug(slug string) (*Document, error) {
	m, err := docs()
	if err != nil {
		return nil, err
	}
	d, ok := m[slug]
	if !ok {
		return nil, fmt.Errorf("legal: unknown slug %q", slug)
	}
	return d, nil
}

func loadAll() (map[string]*Document, error) {
	md := goldmark.New(goldmark.WithRendererOptions(html.WithUnsafe()))
	out := make(map[string]*Document, 2)
	for slug, path := range map[string]string{
		TermsSlug:   "content/terms.md",
		PrivacySlug: "content/privacy.md",
	} {
		raw, err := contentFS.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("legal: read %s: %w", path, err)
		}
		meta, body, err := splitFrontmatter(raw)
		if err != nil {
			return nil, fmt.Errorf("legal: parse frontmatter %s: %w", path, err)
		}
		var buf bytes.Buffer
		if err := md.Convert(body, &buf); err != nil {
			return nil, fmt.Errorf("legal: render %s: %w", path, err)
		}
		var bare bytes.Buffer
		if err := md.Convert(withoutContact(body), &bare); err != nil {
			return nil, fmt.Errorf("legal: render %s: %w", path, err)
		}
		out[slug] = &Document{
			Slug:      slug,
			Title:     meta.Title,
			HTML:      buf.String(),
			UpdatedAt: meta.Updated,
			Headings:  headings(body),
			bare:      bare.String(),
		}
	}
	return out, nil
}

type frontmatter struct {
	Title   string
	Updated time.Time
}

func splitFrontmatter(raw []byte) (frontmatter, []byte, error) {
	const delim = "---"
	trimmed := bytes.TrimLeft(raw, "\ufeff\r\n\t ")
	if !bytes.HasPrefix(trimmed, []byte(delim)) {
		return frontmatter{}, raw, nil
	}
	head, body, ok := bytes.Cut(trimmed[len(delim):], []byte("\n"+delim))
	if !ok {
		return frontmatter{}, nil, errors.New("frontmatter opening --- has no closing ---")
	}
	body = bytes.TrimLeft(body, "\r\n")

	var fm frontmatter
	for line := range strings.SplitSeq(strings.TrimSpace(string(head)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch key {
		case "title":
			fm.Title = strings.Trim(value, `"'`)
		case "updated":
			t, err := time.Parse("2006-01-02", strings.Trim(value, `"'`))
			if err != nil {
				return frontmatter{}, nil, fmt.Errorf("updated %q is not YYYY-MM-DD: %w", value, err)
			}
			fm.Updated = t
		}
	}
	return fm, body, nil
}

func headings(body []byte) []string {
	var out []string
	for line := range strings.SplitSeq(string(body), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "## "); ok {
			out = append(out, strings.TrimSpace(rest))
		}
	}
	return out
}

func withoutContact(body []byte) []byte {
	var kept [][]byte
	for _, l := range bytes.Split(body, []byte("\n")) {
		if !bytes.Contains(l, []byte(contactToken)) {
			kept = append(kept, l)
		}
	}
	out := kept[:0]
	for i, l := range kept {
		if level := headingLevel(l); level > 0 && emptySection(level, kept[i+1:]) {
			continue
		}
		out = append(out, l)
	}
	return bytes.Join(out, []byte("\n"))
}

func headingLevel(l []byte) int {
	n := 0
	for n < len(l) && l[n] == '#' {
		n++
	}
	return n
}

// NOTE: a deeper heading counts as content, so a section whose only child is a sub-heading keeps its own heading.
func emptySection(level int, rest [][]byte) bool {
	for _, l := range rest {
		if next := headingLevel(l); next > 0 {
			return next <= level
		}
		if len(bytes.TrimSpace(l)) > 0 {
			return false
		}
	}
	return true
}
