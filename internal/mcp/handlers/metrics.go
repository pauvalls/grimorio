package handlers

import (
	"context"
	"time"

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

// WithMetrics wraps a tool handler to record duration/bytes/outcome metrics
// under the given phase/tool name. Campaign is resolved from the request args
// (campaign, campaign_id or name).
func WithMetrics(metrics *services.MetricsService, phase string, h server.ToolHandlerFunc) server.ToolHandlerFunc {
	if metrics == nil {
		return h
	}
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		start := time.Now()
		campaign := ""
		if args, ok := request.Params.Arguments.(map[string]any); ok {
			for _, key := range []string{"campaign", "campaign_id", "name"} {
				if v := getStringArg(args, key); v != "" {
					campaign = v
					break
				}
			}
		}
		res, err := h(ctx, request)
		outcome := "ok"
		if err != nil {
			outcome = "error"
		} else if res != nil && res.IsError {
			outcome = "error"
		}
		if campaign == "" {
			campaign = "unknown"
		}
		_ = metrics.Record(services.RunMetric{
			Campaign:   campaign,
			Phase:      phase,
			Tool:       phase,
			DurationMS: time.Since(start).Milliseconds(),
			Outcome:    outcome,
		})
		return res, err
	}
}
