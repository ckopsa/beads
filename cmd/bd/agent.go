package main

import (
	"fmt"
	"slices"

	"github.com/spf13/cobra"
	"github.com/steveyegge/beads/internal/hooks"
	"github.com/steveyegge/beads/internal/ui"
)

// validAgentStates defines the allowed values for the agent_state column.
var validAgentStates = []string{"spawning", "working", "done", "stuck", "idle"}

var agentCmd = &cobra.Command{
	Use:     "agent",
	GroupID: "issues",
	Short:   "Agent management commands",
	Long:    `Commands for managing agent state on beads.`,
}

var agentStateCmd = &cobra.Command{
	Use:   "state <bead-id> <state>",
	Short: "Set the agent_state column on a bead",
	Long: `Set the agent_state column on a bead.

Valid states: spawning, working, done, stuck, idle

This command updates the agent_state column directly via SQL.
Supports cross-prefix routing via routes.jsonl.

Examples:
  bd agent state br-abc spawning
  bd agent state gt-xyz working
  bd agent state br-abc ""         # clear agent state`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		CheckReadonly("agent state")

		id := args[0]
		newState := args[1]

		// Validate state (empty string allowed to clear)
		if newState != "" && !slices.Contains(validAgentStates, newState) {
			FatalErrorRespectJSON("invalid agent state %q; valid states: %v", newState, validAgentStates)
		}

		ctx := rootCtx

		result, err := resolveAndGetIssueWithRouting(ctx, store, id)
		if err != nil {
			if result != nil {
				result.Close()
			}
			FatalErrorRespectJSON("resolving %s: %v", id, err)
		}
		if result == nil || result.Issue == nil {
			if result != nil {
				result.Close()
			}
			FatalErrorRespectJSON("issue %s not found", id)
		}
		defer result.Close()

		issueStore := result.Store

		updates := map[string]interface{}{
			"agent_state": newState,
		}
		if err := issueStore.UpdateIssue(ctx, result.ResolvedID, updates, actor); err != nil {
			FatalErrorRespectJSON("updating %s: %v", id, err)
		}

		// Flush Dolt commit for embedded mode
		if isEmbeddedDolt && store != nil {
			if _, err := store.CommitPending(ctx, actor); err != nil {
				FatalErrorRespectJSON("failed to commit: %v", err)
			}
		}

		// Run update hook
		updatedIssue, _ := issueStore.GetIssue(ctx, result.ResolvedID)
		if updatedIssue != nil && hookRunner != nil {
			hookRunner.Run(hooks.EventUpdate, updatedIssue)
		}

		SetLastTouchedID(result.ResolvedID)

		title := ""
		if updatedIssue != nil {
			title = updatedIssue.Title
		}
		if jsonOutput {
			outputJSON(map[string]interface{}{
				"id":          result.ResolvedID,
				"agent_state": newState,
				"title":       title,
			})
		} else {
			if newState == "" {
				fmt.Printf("%s Cleared agent_state on %s\n", ui.RenderPass("✓"), formatFeedbackID(result.ResolvedID, title))
			} else {
				fmt.Printf("%s Set agent_state=%s on %s\n", ui.RenderPass("✓"), newState, formatFeedbackID(result.ResolvedID, title))
			}
		}
	},
}

func init() {
	agentCmd.AddCommand(agentStateCmd)
	rootCmd.AddCommand(agentCmd)
}
