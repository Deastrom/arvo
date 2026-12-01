package format

import (
	"fmt"
	"io"
	"strings"
)

// IssueRow is a single row in a Jira search result table.
type IssueRow struct {
	Key      string `json:"key"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	Priority string `json:"priority"`
	Assignee string `json:"assignee,omitempty"`
	Summary  string `json:"summary"`
}

// PageRow is a single row in a Confluence search result table.
type PageRow struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Space        string `json:"space,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
	ModifiedBy   string `json:"modified_by,omitempty"`
}

// IssueSearchResult holds parsed Jira search results.
type IssueSearchResult struct {
	Total  int        `json:"total"`
	Issues []IssueRow `json:"issues"`
}

// PageSearchResult holds parsed Confluence search results.
type PageSearchResult struct {
	Total int       `json:"total"`
	Pages []PageRow `json:"pages"`
}

// ParseIssueSearch parses a searchJiraIssuesUsingJql response. v2 pages
// with nextPageToken and returns no total, so Total is the row count.
func ParseIssueSearch(text string) (*IssueSearchResult, error) {
	data, err := decodeV2(text, "issue search")
	if err != nil {
		return nil, err
	}
	issues, err := requireArray(data, "issues", "issue search")
	if err != nil {
		return nil, err
	}
	result := &IssueSearchResult{}
	for _, item := range issues {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		fields := mapGet[map[string]any](m, "fields")
		result.Issues = append(result.Issues, IssueRow{
			Key:      strVal(m, "key"),
			Type:     strPath(fields, "issuetype", "name"),
			Status:   strPath(fields, "status", "name"),
			Priority: strPath(fields, "priority", "name"),
			Assignee: strPath(fields, "assignee", "displayName"),
			Summary:  strVal(fields, "summary"),
		})
	}
	result.Total = len(result.Issues)
	return result, nil
}

// ParsePageSearch parses a searchConfluence response. Each result wraps the
// content (id, type) under "content"; title, lastModified and the space
// title (resultGlobalContainer) sit on the result itself. v2 search results
// carry no author, so ModifiedBy stays empty.
func ParsePageSearch(text string) (*PageSearchResult, error) {
	data, err := decodeV2(text, "page search")
	if err != nil {
		return nil, err
	}
	results, err := requireArray(data, "results", "page search")
	if err != nil {
		return nil, err
	}
	result := &PageSearchResult{Total: int(numVal(data, "totalSize"))}
	for _, item := range results {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		result.Pages = append(result.Pages, PageRow{
			ID:           strPath(m, "content", "id"),
			Title:        strVal(m, "title"),
			Space:        strPath(m, "resultGlobalContainer", "title"),
			LastModified: fmtDate(strVal(m, "lastModified")),
		})
	}
	return result, nil
}

// PrintIssueSearch writes a table of issue search results to w.
func PrintIssueSearch(w io.Writer, r *IssueSearchResult) {
	fmt.Fprintf(w, "Total: %d\n\n", r.Total)
	if len(r.Issues) == 0 {
		fmt.Fprintln(w, "(no results)")
		return
	}

	// Column widths. NOTE: len() counts bytes; columns may misalign for
	// non-ASCII values (CJK etc). Acceptable for the ASCII-dominant Jira case.
	wKey, wType, wStatus, wPri, wAss := 10, 8, 12, 8, 12
	for _, row := range r.Issues {
		if l := len(row.Key); l > wKey {
			wKey = l
		}
		if l := len(row.Type); l > wType {
			wType = l
		}
		if l := len(row.Status); l > wStatus {
			wStatus = l
		}
		if l := len(row.Priority); l > wPri {
			wPri = l
		}
		if l := len(row.Assignee); l > wAss {
			wAss = l
		}
	}

	hdr := fmt.Sprintf("%-*s  %-*s  %-*s  %-*s  %-*s  %s",
		wKey, "KEY", wType, "TYPE", wStatus, "STATUS", wPri, "PRIORITY", wAss, "ASSIGNEE", "SUMMARY")
	fmt.Fprintln(w, hdr)
	fmt.Fprintln(w, strings.Repeat("-", len(hdr)+20))

	for _, row := range r.Issues {
		summary := runeSnip(row.Summary, 60)
		fmt.Fprintf(w, "%-*s  %-*s  %-*s  %-*s  %-*s  %s\n",
			wKey, row.Key,
			wType, row.Type,
			wStatus, row.Status,
			wPri, row.Priority,
			wAss, row.Assignee,
			summary)
	}
}

// PrintPageSearch writes a table of page search results to w.
func PrintPageSearch(w io.Writer, r *PageSearchResult) {
	fmt.Fprintf(w, "Total: %d\n\n", r.Total)
	if len(r.Pages) == 0 {
		fmt.Fprintln(w, "(no results)")
		return
	}

	wID, wSpace, wDate, wBy := 12, 20, 12, 16
	for _, row := range r.Pages {
		if l := len(row.ID); l > wID {
			wID = l
		}
		if l := len(row.Space); l > wSpace && l <= 30 {
			wSpace = l
		}
		if l := len(row.LastModified); l > wDate {
			wDate = l
		}
		if l := len(row.ModifiedBy); l > wBy && l <= 25 {
			wBy = l
		}
	}

	hdr := fmt.Sprintf("%-*s  %-*s  %-*s  %-*s  %s",
		wID, "ID", wSpace, "SPACE", wDate, "MODIFIED", wBy, "BY", "TITLE")
	fmt.Fprintln(w, hdr)
	fmt.Fprintln(w, strings.Repeat("-", len(hdr)+20))

	for _, row := range r.Pages {
		space := runeSnip(row.Space, wSpace)
		by := runeSnip(row.ModifiedBy, wBy)
		title := runeSnip(row.Title, 60)
		fmt.Fprintf(w, "%-*s  %-*s  %-*s  %-*s  %s\n",
			wID, row.ID,
			wSpace, space,
			wDate, row.LastModified,
			wBy, by,
			title)
	}
}
