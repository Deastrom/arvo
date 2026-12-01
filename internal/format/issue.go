package format

import (
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

const descSnipLen = 500

// IssueSummary is the curated default view of a Jira issue.
type IssueSummary struct {
	Key          string   `json:"key"`
	IssueType    string   `json:"type"`
	Status       string   `json:"status"`
	Priority     string   `json:"priority"`
	Summary      string   `json:"summary"`
	Assignee     string   `json:"assignee,omitempty"`
	Reporter     string   `json:"reporter,omitempty"`
	Created      string   `json:"created,omitempty"`
	Updated      string   `json:"updated,omitempty"`
	Sprint       string   `json:"sprint,omitempty"`
	Labels       []string `json:"labels,omitempty"`
	Parent       string   `json:"parent,omitempty"`
	Links        []string `json:"links,omitempty"`
	URL          string   `json:"url,omitempty"`
	DescSnip     string   `json:"description_snip,omitempty"`
	CommentCount int      `json:"comment_count"`
}

// IssueDetail extends IssueSummary with full description and comments.
type IssueDetail struct {
	IssueSummary
	Description string    `json:"description,omitempty"`
	Comments    []Comment `json:"comments,omitempty"`
}

// Comment is a full comment body.
type Comment struct {
	Author string `json:"author"`
	Date   string `json:"date"`
	Body   string `json:"body"`
}

// ParseIssue extracts a curated IssueSummary from the MCP text response.
// text is the string from mcp.TextContent(result).
func ParseIssue(text string) (*IssueSummary, error) {
	data, err := decodeV2(text, "issue")
	if err != nil {
		return nil, err
	}
	return extractSummary(data), nil
}

// ParseIssueDetail extracts an IssueDetail with the full description.
// v2 returns no comment text with the issue; callers fill Comments from
// ParseIssueComments.
func ParseIssueDetail(text string) (*IssueDetail, error) {
	data, err := decodeV2(text, "issue detail")
	if err != nil {
		return nil, err
	}
	summary := extractSummary(data)
	fields := mapGet[map[string]any](data, "fields")
	return &IssueDetail{IssueSummary: *summary, Description: strVal(fields, "description")}, nil
}

// PrintIssueSummary writes the default curated text view to w.
func PrintIssueSummary(w io.Writer, s *IssueSummary) {
	fmt.Fprintf(w, "%s  %s  %s  %s\n", s.Key, s.IssueType, s.Status, s.Priority)
	fmt.Fprintf(w, "%q\n", s.Summary)
	if s.Assignee != "" {
		fmt.Fprintf(w, "%-12s %s\n", "Assignee:", s.Assignee)
	}
	if s.Reporter != "" {
		fmt.Fprintf(w, "%-12s %s\n", "Reporter:", s.Reporter)
	}
	if s.Created != "" || s.Updated != "" {
		fmt.Fprintf(w, "%-12s %s  Updated: %s\n", "Created:", s.Created, s.Updated)
	}
	if s.Sprint != "" {
		fmt.Fprintf(w, "%-12s %s\n", "Sprint:", s.Sprint)
	}
	if len(s.Labels) > 0 {
		fmt.Fprintf(w, "%-12s %s\n", "Labels:", strings.Join(s.Labels, ", "))
	}
	if s.Parent != "" {
		fmt.Fprintf(w, "%-12s %s\n", "Parent:", s.Parent)
	}
	if len(s.Links) > 0 {
		fmt.Fprintf(w, "%-12s %s\n", "Links:", strings.Join(s.Links, " · "))
	}
	if s.URL != "" {
		fmt.Fprintf(w, "%-12s %s\n", "URL:", s.URL)
	}
	if s.DescSnip != "" {
		fmt.Fprintf(w, "\nDescription (%d chars):\n  %s\n", utf8.RuneCountInString(s.DescSnip), wordWrap(s.DescSnip, 76, "  "))
	}
	if s.CommentCount > 0 {
		fmt.Fprintf(w, "\nComments: %d\n", s.CommentCount)
	}
}

// PrintIssueDetail writes the full detail view (description + comments) to w.
func PrintIssueDetail(w io.Writer, d *IssueDetail) {
	// Print the summary without the snip — full description follows below.
	s := d.IssueSummary
	savedSnip := s.DescSnip
	s.DescSnip = ""
	PrintIssueSummary(w, &s)
	if d.Description != "" {
		fmt.Fprintf(w, "\nDescription:\n%s\n", indent(d.Description, "  "))
	} else if savedSnip != "" {
		fmt.Fprintf(w, "\nDescription:\n%s\n", indent(savedSnip, "  "))
	}
	if len(d.Comments) > 0 {
		fmt.Fprintf(w, "\n--- Comments (%d) ---\n", len(d.Comments))
		for i, c := range d.Comments {
			fmt.Fprintf(w, "[%d] %s  %s\n%s\n\n", i+1, c.Author, c.Date, indent(c.Body, "  "))
		}
	}
}

// --- extraction helpers ---

func extractSummary(raw map[string]any) *IssueSummary {
	s := &IssueSummary{}
	s.Key = strVal(raw, "key")
	fields := mapGet[map[string]any](raw, "fields")

	s.IssueType = strPath(fields, "issuetype", "name")
	s.Status = strPath(fields, "status", "name")
	s.Priority = strPath(fields, "priority", "name")
	s.Summary = strVal(fields, "summary")
	s.Assignee = strPath(fields, "assignee", "displayName")
	s.Reporter = strPath(fields, "reporter", "displayName")
	s.Created = fmtDate(strVal(fields, "created"))
	s.Updated = fmtDate(strVal(fields, "updated"))
	s.Parent = strPath(fields, "parent", "key")
	s.Labels = stringSlice(fields, "labels")
	s.Sprint = extractSprint(fields)
	s.Links = extractLinks(fields)

	s.DescSnip = runeSnip(strVal(fields, "description"), descSnipLen)
	s.CommentCount = int(numVal(mapGet[map[string]any](fields, "comment"), "total"))

	return s
}

func extractSprint(fields map[string]any) string {
	if fields == nil {
		return ""
	}
	// Sprint may be under various custom field names; MCP normalises to "sprint".
	for _, key := range []string{"sprint", "customfield_10020"} {
		switch v := fields[key].(type) {
		case map[string]any:
			return strVal(v, "name")
		case []any:
			if len(v) > 0 {
				if m, ok := v[0].(map[string]any); ok {
					return strVal(m, "name")
				}
			}
		}
	}
	return ""
}

func extractLinks(fields map[string]any) []string {
	if fields == nil {
		return nil
	}
	items, ok := fields["issuelinks"].([]any)
	if !ok {
		return nil
	}
	var links []string
	for _, item := range items {
		link, ok := item.(map[string]any)
		if !ok {
			continue
		}
		lt := mapGet[map[string]any](link, "type")
		if lt == nil {
			continue
		}
		if out := mapGet[map[string]any](link, "outwardIssue"); out != nil {
			links = append(links, strVal(lt, "outward")+" "+strVal(out, "key"))
		}
		if in := mapGet[map[string]any](link, "inwardIssue"); in != nil {
			links = append(links, strVal(lt, "inward")+" "+strVal(in, "key"))
		}
	}
	return links
}

// IssueURL constructs a browser browse URL for a Jira issue given the
// tenant base URL (e.g. "https://example.atlassian.net") and the issue key.
// Returns empty string if either argument is empty.
func IssueURL(cloudURL, key string) string {
	if cloudURL == "" || key == "" {
		return ""
	}
	return strings.TrimRight(cloudURL, "/") + "/browse/" + key
}

// runeSnip truncates s to at most maxRunes runes, appending "…" if truncated.
func runeSnip(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes]) + "…"
}

// --- generic helpers ---

func strVal(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

func strPath(m map[string]any, keys ...string) string {
	cur := m
	for i, k := range keys {
		if cur == nil {
			return ""
		}
		if i == len(keys)-1 {
			return strVal(cur, k)
		}
		cur, _ = cur[k].(map[string]any)
	}
	return ""
}

func numVal(m map[string]any, key string) float64 {
	if m == nil {
		return 0
	}
	f, _ := m[key].(float64)
	return f
}

func mapGet[T any](m map[string]any, key string) T {
	if m == nil {
		var zero T
		return zero
	}
	v, _ := m[key].(T)
	return v
}

func stringSlice(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func fmtDate(s string) string {
	if s == "" {
		return ""
	}
	// Try layouts in order. RFC3339 requires no fractional seconds; add the
	// millisecond variants that Jira/Confluence commonly emit.
	for _, layout := range []string{
		time.RFC3339,                    // 2006-01-02T15:04:05Z07:00
		"2006-01-02T15:04:05.000Z07:00", // RFC3339 + millis (colon offset)
		"2006-01-02T15:04:05.000-0700",  // no colon offset
		"2006-01-02T15:04:05Z",          // UTC no offset
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return s
}

func wordWrap(s string, width int, prefix string) string {
	words := strings.Fields(s)
	var lines []string
	line := ""
	for _, w := range words {
		wLen := utf8.RuneCountInString(w)
		lineLen := utf8.RuneCountInString(line)
		if lineLen+wLen+1 > width && line != "" {
			lines = append(lines, line)
			line = w
		} else {
			if line == "" {
				line = w
			} else {
				line += " " + w
			}
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"+prefix)
}

func indent(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = prefix + l
		}
	}
	return strings.Join(lines, "\n")
}

// ParseIssueComments extracts comments from a listJiraIssueComments response.
func ParseIssueComments(text string) ([]Comment, error) {
	data, err := decodeV2(text, "issue comments")
	if err != nil {
		return nil, err
	}
	items, err := requireArray(data, "comments", "issue comments")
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
			Author: strPath(cm, "author", "displayName"),
			Date:   fmtDate(strVal(cm, "created")),
			Body:   strVal(cm, "body"),
		})
	}
	return out, nil
}
