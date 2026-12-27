package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/compliance"
	"github.com/pauvalls/grimorio/internal/services"
)

// ComplianceHandlers exposes the deterministic SRD 5.2.1 compliance checker.
type ComplianceHandlers struct {
	svc *services.ComplianceService
}

// NewComplianceHandlers creates the compliance handlers.
func NewComplianceHandlers(svc *services.ComplianceService) *ComplianceHandlers {
	return &ComplianceHandlers{svc: svc}
}

// HandleComplianceCheck handles compliance_check: scans a campaign (by id)
// or an arbitrary path and returns the compliance.Report with violations and
// the required attribution statement.
func (h *ComplianceHandlers) HandleComplianceCheck() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		path := getStringArg(args, "path")
		if campaign == "" && path == "" {
			return mcp.NewToolResultError("campaign or path is required"), nil
		}
		var (
			report *compliance.Report
			err    error
		)
		if campaign != "" {
			report, err = h.svc.CheckCampaign(campaign)
		} else {
			report, err = h.svc.CheckPath(path)
		}
		if err != nil {
			return playErr(err)
		}
		return playJSON(report), nil
	}
}
