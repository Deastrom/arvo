package cmd

import (
	"fmt"
	"os"

	"github.com/Deastrom/arvo/internal/format"
	"github.com/Deastrom/arvo/internal/mcp"
	"github.com/spf13/cobra"
)

var (
	confluenceRaw  bool
	confluenceJSON bool
	confluenceFull bool
)

var confluenceCmd = &cobra.Command{
	Use:   "confluence",
	Short: "Interact with Confluence",
}

var confluenceGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get a Confluence page by ID",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := session()
		if err != nil {
			return err
		}
		result, err := s.client.CallTool("getConfluenceContent", pageArgs(s.cloudID, args[0], confluenceFull))
		if err != nil {
			return err
		}
		// v2 returns no comments with the page; --full fetches them separately.
		var comments *mcp.ToolCallResult
		if confluenceFull && !confluenceWantRaw() {
			comments, err = s.client.CallTool("executeRead", map[string]any{
				"name":    "listConfluenceComments",
				"cloudId": s.cloudID,
				"inputs":  map[string]any{"content-id": args[0]},
			})
			if err != nil {
				return err
			}
		}
		return printPage(result, comments)
	},
}

var confluenceSearchCmd = &cobra.Command{
	Use:   "search <cql>",
	Short: "Search Confluence pages with CQL",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := session()
		if err != nil {
			return err
		}
		result, err := s.client.CallTool("searchConfluence", map[string]any{
			"cloudId": s.cloudID,
			"cql":     args[0],
		})
		if err != nil {
			return err
		}
		return printPageSearch(result)
	},
}

func confluenceWantRaw() bool {
	if jsonOutput {
		fmt.Fprintln(os.Stderr, "warning: global --json is deprecated; use --raw for raw output or --json on the subcommand for curated JSON")
		return true
	}
	return confluenceRaw
}

func confluenceWantJSON() bool { return confluenceJSON }

// pageArgs builds getConfluenceContent's v2 arguments: a cheap summary by
// default, the full markdown body with --full.
func pageArgs(cloudID, pageID string, full bool) map[string]any {
	args := map[string]any{
		"cloudId":    cloudID,
		"content_id": pageID,
		"detail":     "summary",
	}
	if full {
		args["detail"] = "full"
		args["content_format"] = "markdown"
	}
	return args
}

// printPage renders a getConfluenceContent result. comments is the
// listConfluenceComments result for --full, or nil.
func printPage(result, comments *mcp.ToolCallResult) error {
	if confluenceWantRaw() {
		return printToolResult(result)
	}
	text := mcp.TextContent(result)
	if text == "" {
		return printToolResult(result)
	}
	if confluenceFull {
		d, err := format.ParsePageDetail(text)
		if err != nil {
			return err
		}
		if comments != nil {
			if d.Comments, err = format.ParsePageComments(mcp.TextContent(comments)); err != nil {
				return err
			}
			d.CommentCount = len(d.Comments)
		}
		if confluenceWantJSON() {
			return printJSON(d)
		}
		format.PrintPageDetail(os.Stdout, d)
		return nil
	}
	p, err := format.ParsePage(text)
	if err != nil {
		return err
	}
	if confluenceWantJSON() {
		return printJSON(p)
	}
	format.PrintPageSummary(os.Stdout, p)
	return nil
}

func printPageSearch(result *mcp.ToolCallResult) error {
	if confluenceWantRaw() {
		return printToolResult(result)
	}
	text := mcp.TextContent(result)
	if text == "" {
		return printToolResult(result)
	}
	r, err := format.ParsePageSearch(text)
	if err != nil {
		return err
	}
	if confluenceWantJSON() {
		return printJSON(r)
	}
	format.PrintPageSearch(os.Stdout, r)
	return nil
}

func init() {
	for _, c := range []*cobra.Command{confluenceGetCmd, confluenceSearchCmd} {
		c.Flags().BoolVar(&confluenceRaw, "raw", false, "Print raw MCP response")
		c.Flags().BoolVar(&confluenceJSON, "json", false, "Print curated JSON")
		c.Flags().BoolVar(&confluenceFull, "full", false, "Include full body and comments")
	}

	confluenceCmd.AddCommand(confluenceGetCmd, confluenceSearchCmd)
	rootCmd.AddCommand(confluenceCmd)
}
