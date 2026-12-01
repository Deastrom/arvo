package format

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const bodySnipLen = 1000

// PageSummary is the curated default view of a Confluence page.
type PageSummary struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Space        string `json:"space,omitempty"`
	Status       string `json:"status,omitempty"`
	Version      int    `json:"version,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	ModifiedBy   string `json:"modified_by,omitempty"`
	URL          string `json:"url,omitempty"`
	BodySnip     string `json:"body_snip,omitempty"`
	CommentCount int    `json:"comment_count"`
}

// PageDetail extends PageSummary with the full body and comments.
type PageDetail struct {
	PageSummary
	Body     string    `json:"body,omitempty"`
	Comments []Comment `json:"comments,omitempty"`
}

// ParsePage extracts a curated PageSummary from a getConfluenceContent
// response requested with detail:"summary".
func ParsePage(text string) (*PageSummary, error) {
	data, err := decodeV2(text, "page")
	if err != nil {
		return nil, err
	}
	return extractPageSummary(data), nil
}

// ParsePageDetail extracts a PageDetail from a getConfluenceContent response
// requested with detail:"full". v2 returns no comments with the page;
// callers fill Comments from ParsePageComments.
func ParsePageDetail(text string) (*PageDetail, error) {
	data, err := decodeV2(text, "page detail")
	if err != nil {
		return nil, err
	}
	return &PageDetail{
		PageSummary: *extractPageSummary(data),
		Body:        strPath(data, "body", "value"),
	}, nil
}

// ParsePageComments extracts comments from a listConfluenceComments response.
// v2 comments carry only the author's account ID, not a display name.
func ParsePageComments(text string) ([]Comment, error) {
	data, err := decodeV2(text, "page comments")
	if err != nil {
		return nil, err
	}
	items, err := requireArray(data, "comments", "page comments")
	if err != nil {
		return nil, err
	}
	out := make([]Comment, 0, len(items))
	for _, item := range items {
		cm, ok := item.(map[string]any)
		if !ok {
			continue
		}
		out = append(out, Comment{
			Author: strVal(cm, "authorAccountId"),
			Date:   fmtDate(strVal(cm, "createdAt")),
			Body:   strPath(cm, "body", "value"),
		})
	}
	return out, nil
}

// PrintPageSummary writes the default curated text view to w.
func PrintPageSummary(w io.Writer, p *PageSummary) {
	fmt.Fprintf(w, "%q  (Page %s)\n", p.Title, p.ID)
	meta := []string{}
	if p.Space != "" {
		meta = append(meta, "Space: "+p.Space)
	}
	if p.Status != "" {
		meta = append(meta, "Status: "+p.Status)
	}
	if p.Version > 0 {
		meta = append(meta, fmt.Sprintf("Version: %d", p.Version))
	}
	if len(meta) > 0 {
		fmt.Fprintln(w, strings.Join(meta, "  "))
	}
	if p.LastModified != "" {
		line := "Last modified: " + p.LastModified
		if p.ModifiedBy != "" {
			line += " by " + p.ModifiedBy
		}
		fmt.Fprintln(w, line)
	}
	if p.URL != "" {
		fmt.Fprintln(w, "URL: "+p.URL)
	}
	if p.BodySnip != "" {
		fmt.Fprintf(w, "\nBody (%d chars):\n  %s\n", utf8.RuneCountInString(p.BodySnip), wordWrap(p.BodySnip, 76, "  "))
	}
	if p.CommentCount > 0 {
		fmt.Fprintf(w, "\nComments: %d\n", p.CommentCount)
	}
}

// PrintPageDetail writes the full page view (body + comments) to w.
func PrintPageDetail(w io.Writer, d *PageDetail) {
	// Print summary without the snip — full body follows below.
	p := d.PageSummary
	savedSnip := p.BodySnip
	p.BodySnip = ""
	PrintPageSummary(w, &p)
	if d.Body != "" {
		fmt.Fprintf(w, "\nBody:\n%s\n", indent(d.Body, "  "))
	} else if savedSnip != "" {
		fmt.Fprintf(w, "\nBody:\n%s\n", indent(savedSnip, "  "))
	}
	if len(d.Comments) > 0 {
		fmt.Fprintf(w, "\n--- Comments (%d) ---\n", len(d.Comments))
		for i, c := range d.Comments {
			fmt.Fprintf(w, "[%d] %s  %s\n%s\n\n", i+1, c.Author, c.Date, indent(c.Body, "  "))
		}
	}
}

// --- extraction helpers ---

// extractPageSummary reads getConfluenceContent's data payload. v2 exposes
// only spaceId (no space key), and the page URL is not returned.
func extractPageSummary(data map[string]any) *PageSummary {
	version := mapGet[map[string]any](mapGet[map[string]any](data, "metadata"), "version")
	return &PageSummary{
		ID:           strVal(data, "id"),
		Title:        strVal(data, "title"),
		Status:       strVal(data, "status"),
		Space:        strVal(data, "spaceId"),
		Version:      int(numVal(version, "number")),
		LastModified: fmtDate(strVal(version, "createdAt")),
		ModifiedBy:   strPath(version, "author", "displayName"),
		BodySnip:     runeSnip(strPath(data, "summary", "excerpt"), bodySnipLen),
	}
}
