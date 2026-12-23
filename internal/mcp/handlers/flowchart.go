package handlers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/services"
)

// FlowchartHandlers handles flowchart MCP tools
type FlowchartHandlers struct {
	flowchartService *services.FlowchartService
}

// NewFlowchartHandlers creates new flowchart handlers
func NewFlowchartHandlers(flowchartService *services.FlowchartService) *FlowchartHandlers {
	return &FlowchartHandlers{flowchartService: flowchartService}
}

// HandleGenerateFlowchart handles the generate_flowchart tool
func (h *FlowchartHandlers) HandleGenerateFlowchart() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := request.Params.Arguments.(map[string]any)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}

		campaignID := getStringArg(args, "campaign_id")
		detailLevel := getStringArg(args, "detail_level")

		if campaignID == "" {
			return mcp.NewToolResultError("campaign_id is required"), nil
		}

		if detailLevel == "" {
			detailLevel = "overview"
		}

		mermaid, err := h.flowchartService.GenerateMermaid(ctx, campaignID, detailLevel)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		// Also generate a detailed PNG (written to <campaign>/flowchart.png)
		pngBytes, pngPath, err := h.flowchartService.WriteFlowchartPNG(ctx, campaignID, detailLevel)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		result := struct {
			Mermaid   string `json:"mermaid"`
			MimeType  string `json:"mime_type"`
			PNGPath   string `json:"png_path,omitempty"`
			PNGBase64 string `json:"png_base64,omitempty"`
		}{
			Mermaid:  mermaid,
			MimeType: "image/png",
			PNGPath:  pngPath,
		}
		if pngPath == "" {
			result.PNGBase64 = base64.StdEncoding.EncodeToString(pngBytes)
		}

		jsonBytes, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("failed to marshal result: %v", err)), nil
		}

		return mcp.NewToolResultText(string(jsonBytes)), nil
	}
}
