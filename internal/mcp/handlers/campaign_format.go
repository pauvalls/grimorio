package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/services"
)

// CampaignFormatHandlers exposes the format gate and continuation tools.
type CampaignFormatHandlers struct {
	campaignService  *services.CampaignService
	validationEngine *services.ValidationEngine
}

// NewCampaignFormatHandlers creates the format handlers.
func NewCampaignFormatHandlers(campaignService *services.CampaignService, validationEngine *services.ValidationEngine) *CampaignFormatHandlers {
	return &CampaignFormatHandlers{
		campaignService:  campaignService,
		validationEngine: validationEngine,
	}
}

// HandleCheckCampaignFormat handles check_campaign_format: the deterministic
// format gate for every campaign format, with consistency errors/criticals
// merged into the blocking issues.
func (h *CampaignFormatHandlers) HandleCheckCampaignFormat() server.ToolHandlerFunc {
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

		result, err := h.campaignService.CheckCampaignFormat(campaign)
		if err != nil {
			return playErr(err)
		}

		if h.validationEngine != nil {
			report, cerr := h.validationEngine.CheckConsistency(ctx, campaign, domain.ConsistencyScopeFull)
			if cerr != nil {
				result.Issues = append(result.Issues, domain.CheckResult{
					Rule: "campaign_format_consistency", Passed: false, Severity: "error",
					Code: "consistency_failed", Message: cerr.Error(),
					SuggestedFix: "Ensure canon exists (generate_adventure_bible) and re-run check_campaign_format",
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

// HandleContinueCampaign handles continue_campaign, transitioning a continuable
// campaign into a longer format while preserving canon, chapters and budgets.
func (h *CampaignFormatHandlers) HandleContinueCampaign() server.ToolHandlerFunc {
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
		format := getStringArg(args, "format")
		if format == "" {
			return mcp.NewToolResultError("format is required"), nil
		}

		result, err := h.campaignService.ContinueCampaign(campaign, format)
		if err != nil {
			return playErr(err)
		}
		return playJSON(result), nil
	}
}
