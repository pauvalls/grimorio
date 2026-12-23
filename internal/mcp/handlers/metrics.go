package handlers

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/services"
)

// MetricsHandlers exposes run metrics tools to the orchestrator.
type MetricsHandlers struct {
	service *services.MetricsService
}

// NewMetricsHandlers creates metrics handlers.
func NewMetricsHandlers(service *services.MetricsService) *MetricsHandlers {
	return &MetricsHandlers{service: service}
}

// HandleMetricsRecord handles metrics_record.
func (h *MetricsHandlers) HandleMetricsRecord() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		phase := getStringArg(args, "phase")
		if campaign == "" || phase == "" {
			return mcp.NewToolResultError("campaign and phase are required"), nil
		}
		metric := services.RunMetric{
			Campaign:     campaign,
			Phase:        phase,
			Tool:         getStringArg(args, "tool"),
			DurationMS:   int64(getIntArg(args, "duration_ms")),
			BytesIn:      getIntArg(args, "bytes_in"),
			BytesOut:     getIntArg(args, "bytes_out"),
			FilesScanned: getIntArg(args, "files_scanned"),
			Issues:       getIntArg(args, "issues"),
			Attempt:      getIntArg(args, "attempt"),
			Outcome:      getStringArg(args, "outcome"),
			Notes:        getStringArg(args, "notes"),
		}
		if err := h.service.Record(metric); err != nil {
			return playErr(err)
		}
		return playJSON(map[string]any{"recorded": true, "phase": phase}), nil
	}
}

// HandleMetricsSummary handles metrics_summary.
func (h *MetricsHandlers) HandleMetricsSummary() server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args, ok := playArgs(request)
		if !ok {
			return mcp.NewToolResultError("invalid arguments"), nil
		}
		campaign := getStringArg(args, "campaign")
		if campaign == "" {
			return mcp.NewToolResultError("campaign is required"), nil
		}
		res, err := h.service.Summary(campaign)
		if err != nil {
			return playErr(err)
		}
		return playJSON(res), nil
	}
}
