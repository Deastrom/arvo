package format_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Deastrom/arvo/internal/format"
)

// All fixtures are synthetic and follow the Atlassian MCP v2 response shapes,
// which wrap every payload in a {"data": ...} envelope.

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func v2(data any) string {
	return mustJSON(map[string]any{"data": data})
}

// evidenceIssue mirrors getJiraIssue with view:"evidence".
func evidenceIssue(key string, extras map[string]any) string {
	fields := map[string]any{
		"summary":   "Test Summary",
		"issuetype": map[string]any{"name": "Story"},
		"status":    map[string]any{"name": "In Progress"},
		"priority":  map[string]any{"name": "High"},
		"assignee":  map[string]any{"displayName": "Alice"},
		"reporter":  map[string]any{"displayName": "Bob"},
		"created":   "2024-03-01T10:00:00.000+0000",
		"updated":   "2024-04-15T09:30:00.000+0000",
		"comment":   map[string]any{"total": float64(2)},
	}
	for k, v := range extras {
		fields[k] = v
	}
	return v2(map[string]any{"key": key, "fields": fields})
}

// jiraComments mirrors listJiraIssueComments.
func jiraComments() string {
	return v2(map[string]any{
		"total": float64(2),
		"comments": []any{
			map[string]any{
				"author":  map[string]any{"displayName": "Charlie"},
				"created": "2024-04-14T08:00:00.000+0000",
				"body":    "First comment body",
			},
			map[string]any{
				"author":  map[string]any{"displayName": "Dana"},
				"created": "2024-04-15T07:00:00.000+0000",
				"body":    "Latest comment body",
			},
		},
	})
}

// ---- envelope ---------------------------------------------------------------

func TestParseIssue_GivenNoDataEnvelope_ThenFailsNamingIt(t *testing.T) {
	_, err := format.ParseIssue(mustJSON(map[string]any{"key": "PROJ-1"}))
	if err == nil || !strings.Contains(err.Error(), `missing "data" envelope`) {
		t.Errorf("error = %v, want one containing %q", err, `missing "data" envelope`)
	}
}

func TestParseIssueSearch_GivenNoDataEnvelope_ThenFailsNamingIt(t *testing.T) {
	_, err := format.ParseIssueSearch(mustJSON(map[string]any{"issues": []any{}}))
	if err == nil || !strings.Contains(err.Error(), `missing "data" envelope`) {
		t.Errorf("error = %v, want one containing %q", err, `missing "data" envelope`)
	}
}

func TestParseIssue_GivenInvalidJSON_ThenFails(t *testing.T) {
	if _, err := format.ParseIssue("not json"); err == nil {
		t.Error("expected error for invalid JSON")
	}
}

// ---- ParseIssue / ParseIssueDetail -----------------------------------------

func TestParseIssue_GivenEvidenceView_ThenFillsCuratedFields(t *testing.T) {
	s, err := format.ParseIssue(evidenceIssue("PROJ-42", nil))
	if err != nil {
		t.Fatalf("ParseIssue error: %v", err)
	}
	got := []string{s.Key, s.IssueType, s.Status, s.Priority, s.Assignee, s.Reporter, s.Created}
	want := []string{"PROJ-42", "Story", "In Progress", "High", "Alice", "Bob", "2024-03-01"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("curated fields = %v, want %v", got, want)
	}
}

func TestParseIssue_GivenCommentTotal_ThenCountsComments(t *testing.T) {
	s, err := format.ParseIssue(evidenceIssue("PROJ-42", nil))
	if err != nil {
		t.Fatalf("ParseIssue error: %v", err)
	}
	if s.CommentCount != 2 {
		t.Errorf("CommentCount = %d, want 2", s.CommentCount)
	}
}

func TestParseIssue_GivenOnlySummary_ThenOptionalFieldsEmpty(t *testing.T) {
	s, err := format.ParseIssue(v2(map[string]any{"key": "MIN-1", "fields": map[string]any{"summary": "Minimal"}}))
	if err != nil {
		t.Fatalf("ParseIssue error: %v", err)
	}
	if s.CommentCount != 0 {
		t.Errorf("CommentCount = %d, want 0", s.CommentCount)
	}
}

func TestParseIssue_GivenLongMarkdownDescription_ThenSnipped(t *testing.T) {
	s, err := format.ParseIssue(evidenceIssue("PROJ-99", map[string]any{"description": strings.Repeat("x", 600)}))
	if err != nil {
		t.Fatalf("ParseIssue error: %v", err)
	}
	if !strings.HasSuffix(s.DescSnip, "…") {
		t.Errorf("DescSnip should end with ellipsis, got %d chars", len(s.DescSnip))
	}
}

func TestParseIssue_GivenUTF8Description_ThenSnipKeepsRunesWhole(t *testing.T) {
	s, err := format.ParseIssue(evidenceIssue("UTF-1", map[string]any{"description": strings.Repeat("×", 600)}))
	if err != nil {
		t.Fatalf("ParseIssue error: %v", err)
	}
	if strings.ContainsRune(s.DescSnip, '\uFFFD') || !strings.HasPrefix(s.DescSnip, "×") {
		t.Errorf("DescSnip is not clean UTF-8: %q", s.DescSnip[:min(20, len(s.DescSnip))])
	}
}

func TestParseIssue_GivenSprintField_ThenSprintName(t *testing.T) {
	s, err := format.ParseIssue(evidenceIssue("PROJ-10", map[string]any{"sprint": map[string]any{"name": "Sprint 5"}}))
	if err != nil {
		t.Fatalf("ParseIssue error: %v", err)
	}
	if s.Sprint != "Sprint 5" {
		t.Errorf("Sprint = %q, want Sprint 5", s.Sprint)
	}
}

func TestParseIssue_GivenSprintSlice_ThenFirstSprintName(t *testing.T) {
	s, err := format.ParseIssue(evidenceIssue("PROJ-30", map[string]any{
		"customfield_10020": []any{map[string]any{"name": "Sprint 7"}},
	}))
	if err != nil {
		t.Fatalf("ParseIssue error: %v", err)
	}
	if s.Sprint != "Sprint 7" {
		t.Errorf("Sprint = %q, want Sprint 7", s.Sprint)
	}
}

func TestParseIssue_GivenLabels_ThenLabels(t *testing.T) {
	s, err := format.ParseIssue(evidenceIssue("PROJ-11", map[string]any{"labels": []any{"backend", "urgent"}}))
	if err != nil {
		t.Fatalf("ParseIssue error: %v", err)
	}
	if strings.Join(s.Labels, ",") != "backend,urgent" {
		t.Errorf("Labels = %v, want [backend urgent]", s.Labels)
	}
}

func TestParseIssue_GivenInwardLink_ThenLinkLine(t *testing.T) {
	s, err := format.ParseIssue(evidenceIssue("PROJ-12", map[string]any{
		"issuelinks": []any{map[string]any{
			"type":        map[string]any{"name": "Blocks", "outward": "blocks", "inward": "is blocked by"},
			"inwardIssue": map[string]any{"key": "PROJ-99"},
		}},
	}))
	if err != nil {
		t.Fatalf("ParseIssue error: %v", err)
	}
	if strings.Join(s.Links, ",") != "is blocked by PROJ-99" {
		t.Errorf("Links = %v, want [is blocked by PROJ-99]", s.Links)
	}
}

func TestParseIssue_GivenParent_ThenParentKey(t *testing.T) {
	s, err := format.ParseIssue(evidenceIssue("PROJ-13", map[string]any{"parent": map[string]any{"key": "PROJ-1"}}))
	if err != nil {
		t.Fatalf("ParseIssue error: %v", err)
	}
	if s.Parent != "PROJ-1" {
		t.Errorf("Parent = %q, want PROJ-1", s.Parent)
	}
}

func TestParseIssueDetail_GivenMarkdownDescription_ThenFullDescription(t *testing.T) {
	d, err := format.ParseIssueDetail(evidenceIssue("PROJ-20", map[string]any{"description": "## Steps\n- one"}))
	if err != nil {
		t.Fatalf("ParseIssueDetail error: %v", err)
	}
	if d.Description != "## Steps\n- one" {
		t.Errorf("Description = %q", d.Description)
	}
}

func TestParseFmtDate_GivenJiraTimestampFormats_ThenDateOnly(t *testing.T) {
	cases := map[string]string{
		"2024-01-15T10:30:00.000+01:00": "2024-01-15",
		"2024-01-15T10:30:00.000+0100":  "2024-01-15",
		"2024-01-15T10:30:00.000Z":      "2024-01-15",
		"2024-01-15T10:30:00Z":          "2024-01-15",
		"2024-01-15":                    "2024-01-15",
		"not-a-date":                    "not-a-date",
	}
	for input, want := range cases {
		s, err := format.ParseIssue(evidenceIssue("DATE-1", map[string]any{"created": input}))
		if err != nil {
			t.Fatalf("ParseIssue error for %q: %v", input, err)
		}
		if s.Created != want {
			t.Errorf("fmtDate(%q) = %q, want %q", input, s.Created, want)
		}
	}
}

func TestIssueURL_GivenCloudURLAndKey_ThenBrowseLink(t *testing.T) {
	cases := []struct{ cloudURL, key, want string }{
		{"https://example.atlassian.net", "PROJ-55", "https://example.atlassian.net/browse/PROJ-55"},
		{"https://example.atlassian.net/", "PROJ-55", "https://example.atlassian.net/browse/PROJ-55"},
		{"", "PROJ-55", ""},
		{"https://example.atlassian.net", "", ""},
	}
	for _, tc := range cases {
		if got := format.IssueURL(tc.cloudURL, tc.key); got != tc.want {
			t.Errorf("IssueURL(%q, %q) = %q, want %q", tc.cloudURL, tc.key, got, tc.want)
		}
	}
}

// ---- ParseIssueComments -----------------------------------------------------

func TestParseIssueComments_GivenComments_ThenAuthorDateBody(t *testing.T) {
	cs, err := format.ParseIssueComments(jiraComments())
	if err != nil {
		t.Fatalf("ParseIssueComments error: %v", err)
	}
	want := []format.Comment{
		{Author: "Charlie", Date: "2024-04-14", Body: "First comment body"},
		{Author: "Dana", Date: "2024-04-15", Body: "Latest comment body"},
	}
	if mustJSON(cs) != mustJSON(want) {
		t.Errorf("comments = %+v, want %+v", cs, want)
	}
}

func TestParseIssueComments_GivenNoCommentsArray_ThenFailsNamingIt(t *testing.T) {
	_, err := format.ParseIssueComments(v2(map[string]any{"total": float64(0)}))
	if err == nil || !strings.Contains(err.Error(), `"data.comments"`) {
		t.Errorf("error = %v, want one naming \"data.comments\"", err)
	}
}

// ---- PrintIssueSummary / PrintIssueDetail -----------------------------------

func TestPrintIssueSummary_GivenIssue_ThenShowsKeyStatusAssigneeDate(t *testing.T) {
	s, err := format.ParseIssue(evidenceIssue("PROJ-42", nil))
	if err != nil {
		t.Fatalf("ParseIssue error: %v", err)
	}
	var buf bytes.Buffer
	format.PrintIssueSummary(&buf, s)
	for _, want := range []string{"PROJ-42", "In Progress", "Alice", "2024-03-01"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("output missing %q:\n%s", want, buf.String())
		}
	}
}

func TestPrintIssueDetail_GivenComments_ThenListsThem(t *testing.T) {
	d, err := format.ParseIssueDetail(evidenceIssue("PROJ-42", nil))
	if err != nil {
		t.Fatalf("ParseIssueDetail error: %v", err)
	}
	d.Comments, err = format.ParseIssueComments(jiraComments())
	if err != nil {
		t.Fatalf("ParseIssueComments error: %v", err)
	}
	var buf bytes.Buffer
	format.PrintIssueDetail(&buf, d)
	if !strings.Contains(buf.String(), "[2] Dana  2024-04-15\n  Latest comment body") {
		t.Errorf("detail output missing second comment:\n%s", buf.String())
	}
}

// ---- ParsePage / ParsePageDetail / ParsePageComments -------------------------

// summaryPage mirrors getConfluenceContent with detail:"summary".
func summaryPage(extras map[string]any) string {
	page := map[string]any{
		"id":      "12345",
		"title":   "My Page Title",
		"status":  "current",
		"type":    "page",
		"spaceId": "98765",
		"metadata": map[string]any{
			"version": map[string]any{
				"number":    float64(3),
				"createdAt": "2024-04-01T12:00:00.000Z",
				"author":    map[string]any{"displayName": "Eve"},
			},
		},
		"summary": map[string]any{"excerpt": "Hello world"},
	}
	for k, v := range extras {
		page[k] = v
	}
	return v2(page)
}

func TestParsePage_GivenSummaryDetail_ThenFillsCuratedFields(t *testing.T) {
	p, err := format.ParsePage(summaryPage(nil))
	if err != nil {
		t.Fatalf("ParsePage error: %v", err)
	}
	got := mustJSON(map[string]any{"id": p.ID, "title": p.Title, "status": p.Status, "space": p.Space,
		"version": p.Version, "by": p.ModifiedBy, "modified": p.LastModified, "snip": p.BodySnip})
	want := mustJSON(map[string]any{"id": "12345", "title": "My Page Title", "status": "current", "space": "98765",
		"version": 3, "by": "Eve", "modified": "2024-04-01", "snip": "Hello world"})
	if got != want {
		t.Errorf("curated fields = %s, want %s", got, want)
	}
}

func TestParsePage_GivenNoDataEnvelope_ThenFailsNamingIt(t *testing.T) {
	_, err := format.ParsePage(mustJSON(map[string]any{"id": "1"}))
	if err == nil || !strings.Contains(err.Error(), `missing "data" envelope`) {
		t.Errorf("error = %v, want one containing %q", err, `missing "data" envelope`)
	}
}

func TestParsePage_GivenLongExcerpt_ThenSnipped(t *testing.T) {
	p, err := format.ParsePage(summaryPage(map[string]any{"summary": map[string]any{"excerpt": strings.Repeat("a", 1100)}}))
	if err != nil {
		t.Fatalf("ParsePage error: %v", err)
	}
	if !strings.HasSuffix(p.BodySnip, "…") {
		t.Errorf("BodySnip should end with ellipsis, got %d chars", len(p.BodySnip))
	}
}

func TestParsePageDetail_GivenMarkdownBody_ThenBodyVerbatim(t *testing.T) {
	d, err := format.ParsePageDetail(summaryPage(map[string]any{
		"body": map[string]any{"format": "markdown", "value": "# Heading\n\nText"},
	}))
	if err != nil {
		t.Fatalf("ParsePageDetail error: %v", err)
	}
	if d.Body != "# Heading\n\nText" {
		t.Errorf("Body = %q", d.Body)
	}
}

func TestParsePageComments_GivenComments_ThenAuthorIDDateBody(t *testing.T) {
	cs, err := format.ParsePageComments(v2(map[string]any{
		"ok": true,
		"comments": []any{map[string]any{
			"authorAccountId": "acct-1",
			"createdAt":       "2024-05-02T09:00:00.000Z",
			"body":            map[string]any{"format": "markdown", "value": "Looks good"},
		}},
	}))
	if err != nil {
		t.Fatalf("ParsePageComments error: %v", err)
	}
	want := []format.Comment{{Author: "acct-1", Date: "2024-05-02", Body: "Looks good"}}
	if mustJSON(cs) != mustJSON(want) {
		t.Errorf("comments = %+v, want %+v", cs, want)
	}
}

func TestPrintPageSummary_GivenPage_ThenShowsTitleSpaceAuthorDate(t *testing.T) {
	p, err := format.ParsePage(summaryPage(nil))
	if err != nil {
		t.Fatalf("ParsePage error: %v", err)
	}
	var buf bytes.Buffer
	format.PrintPageSummary(&buf, p)
	for _, want := range []string{"My Page Title", "98765", "Eve", "2024-04-01"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("output missing %q:\n%s", want, buf.String())
		}
	}
}

// ---- ParseIssueSearch / ParsePageSearch -------------------------------------

func issueSearch() string {
	return v2(map[string]any{
		"issues": []any{
			map[string]any{"key": "PROJ-1", "fields": map[string]any{
				"summary":   "First issue",
				"issuetype": map[string]any{"name": "Bug"},
				"status":    map[string]any{"name": "Open"},
				"priority":  map[string]any{"name": "High"},
				"assignee":  map[string]any{"displayName": "Frank"},
			}},
			map[string]any{"key": "PROJ-2", "fields": map[string]any{
				"summary":   "Second issue",
				"issuetype": map[string]any{"name": "Task"},
				"status":    map[string]any{"name": "Done"},
				"priority":  map[string]any{"name": "Low"},
			}},
		},
		"nextPageToken": "tok",
	})
}

func TestParseIssueSearch_GivenIssues_ThenRows(t *testing.T) {
	r, err := format.ParseIssueSearch(issueSearch())
	if err != nil {
		t.Fatalf("ParseIssueSearch error: %v", err)
	}
	want := []format.IssueRow{
		{Key: "PROJ-1", Type: "Bug", Status: "Open", Priority: "High", Assignee: "Frank", Summary: "First issue"},
		{Key: "PROJ-2", Type: "Task", Status: "Done", Priority: "Low", Summary: "Second issue"},
	}
	if mustJSON(r.Issues) != mustJSON(want) {
		t.Errorf("rows = %+v, want %+v", r.Issues, want)
	}
}

func TestParseIssueSearch_GivenNoTotal_ThenTotalIsRowCount(t *testing.T) {
	r, err := format.ParseIssueSearch(issueSearch())
	if err != nil {
		t.Fatalf("ParseIssueSearch error: %v", err)
	}
	if r.Total != 2 {
		t.Errorf("Total = %d, want 2", r.Total)
	}
}

func TestParseIssueSearch_GivenNoIssuesArray_ThenFailsNamingIt(t *testing.T) {
	_, err := format.ParseIssueSearch(v2(map[string]any{}))
	if err == nil || !strings.Contains(err.Error(), `"data.issues"`) {
		t.Errorf("error = %v, want one naming \"data.issues\"", err)
	}
}

func TestPrintIssueSearch_GivenRows_ThenTable(t *testing.T) {
	r, err := format.ParseIssueSearch(issueSearch())
	if err != nil {
		t.Fatalf("ParseIssueSearch error: %v", err)
	}
	var buf bytes.Buffer
	format.PrintIssueSearch(&buf, r)
	for _, want := range []string{"PROJ-1", "PROJ-2", "Frank", "Bug", "Done"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("table output missing %q:\n%s", want, buf.String())
		}
	}
}

func pageSearch() string {
	return v2(map[string]any{
		"totalSize": float64(1),
		"results": []any{map[string]any{
			"title":                 "A Page",
			"lastModified":          "2024-05-01T00:00:00.000Z",
			"content":               map[string]any{"id": "999", "type": "page", "title": "A Page"},
			"resultGlobalContainer": map[string]any{"title": "Engineering"},
		}},
	})
}

func TestParsePageSearch_GivenResults_ThenRows(t *testing.T) {
	r, err := format.ParsePageSearch(pageSearch())
	if err != nil {
		t.Fatalf("ParsePageSearch error: %v", err)
	}
	want := []format.PageRow{{ID: "999", Title: "A Page", Space: "Engineering", LastModified: "2024-05-01"}}
	if mustJSON(r.Pages) != mustJSON(want) {
		t.Errorf("rows = %+v, want %+v", r.Pages, want)
	}
}

func TestParsePageSearch_GivenNoResultsArray_ThenFailsNamingIt(t *testing.T) {
	_, err := format.ParsePageSearch(v2(map[string]any{"totalSize": float64(0)}))
	if err == nil || !strings.Contains(err.Error(), `"data.results"`) {
		t.Errorf("error = %v, want one naming \"data.results\"", err)
	}
}

func TestPrintPageSearch_GivenRows_ThenTable(t *testing.T) {
	r, err := format.ParsePageSearch(pageSearch())
	if err != nil {
		t.Fatalf("ParsePageSearch error: %v", err)
	}
	var buf bytes.Buffer
	format.PrintPageSearch(&buf, r)
	for _, want := range []string{"999", "A Page", "Engineering"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("table output missing %q:\n%s", want, buf.String())
		}
	}
}

// ---- ParseTransitions / PrintTransitions ------------------------------------

func TestParseTransitions_GivenTransitions_ThenIDAndName(t *testing.T) {
	ts, err := format.ParseTransitions(v2(map[string]any{
		"transitions": []any{
			map[string]any{"id": "1", "name": "Open", "to": map[string]any{"name": "Open"}},
			map[string]any{"id": "2", "name": "Start", "to": map[string]any{"name": "In Progress"}},
		},
	}))
	if err != nil {
		t.Fatalf("ParseTransitions error: %v", err)
	}
	want := []format.Transition{{ID: "1", Name: "Open"}, {ID: "2", Name: "Start"}}
	if mustJSON(ts) != mustJSON(want) {
		t.Errorf("transitions = %+v, want %+v", ts, want)
	}
}

func TestParseTransitions_GivenNoTransitionsArray_ThenFails(t *testing.T) {
	if _, err := format.ParseTransitions(v2(map[string]any{})); err == nil {
		t.Error("expected error for missing transitions array")
	}
}

func TestParseTransitions_GivenMalformedEntries_ThenSkipsThem(t *testing.T) {
	ts, err := format.ParseTransitions(v2(map[string]any{
		"transitions": []any{
			map[string]any{"id": "1", "name": "Valid"},
			map[string]any{"id": 999, "name": "Numeric ID — skip me"},
			"not a map",
		},
	}))
	if err != nil {
		t.Fatalf("ParseTransitions error: %v", err)
	}
	if mustJSON(ts) != mustJSON([]format.Transition{{ID: "1", Name: "Valid"}}) {
		t.Errorf("transitions = %+v, want only the valid one", ts)
	}
}

func TestPrintTransitions_GivenTransitions_ThenTable(t *testing.T) {
	var buf bytes.Buffer
	format.PrintTransitions(&buf, []format.Transition{{ID: "911", Name: "Done"}, {ID: "941", Name: "In Progress"}})
	for _, want := range []string{"ID", "NAME", "911", "Done", "941", "In Progress"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("table missing %q:\n%s", want, buf.String())
		}
	}
}
