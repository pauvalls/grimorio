package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/services"
)

// OneShotHandlers exposes the one-shot readiness gate.
type OneShotHandlers struct {
	campaignService  *services.CampaignService
	validationEngine *services.ValidationEngine
}

// NewOneShotHandlers creates the one-shot handlers.
func NewOneShotHandlers(campaignService *services.CampaignService, validationEngine *services.ValidationEngine) *OneShotHandlers {
	return &OneShotHandlers{campaignService: campaignService, validationEngine: validationEngine}
}

// HandleCheckOneShot handles the check_oneshot tool: the single blocking gate
// for one-shot generation. It combines the deterministic one-shot structure
// check (mode, single finalized chapter, one-shot budget lint) with the
// consistency engine's errors/criticals for the campaign.
func (h *OneShotHandlers) HandleCheckOneShot() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			campaign = getStringArg(args, "campaign_id")
		}
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}

		result, err := h.campaignService.CheckOneShot(campaign)
		if err != nil {
			return playErr(err)
		}

		if result.Mode == domain.ModeOneShot && h.validationEngine != nil {
			report, cerr := h.validationEngine.CheckConsistency(ctx, campaign, domain.ConsistencyScopeFull)
			if cerr != nil {
				result.Issues = append(result.Issues, domain.CheckResult{
					Rule: "oneshot_consistency", Passed: false, Severity: "error",
					Code: "consistency_failed", Message: cerr.Error(),
					SuggestedFix: "Ensure canon exists (generate_adventure_bible) and re-run check_oneshot",
				})
			} else {
				for _, issue := range report.Issues {
					if issue.Passed {
						continue
					}
					if issue.Severity == "error" || issue.Severity == "critical" {
						result.Issues = append(result.Issues, issue)
					} else {
						result.Warnings = append(result.Warnings, issue)
					}
				}
			}
		}

		result.Ready = len(result.Issues) == 0
		return playJSON(result), nil
	}
}
