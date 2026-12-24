package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/raster"
	"github.com/pauvalls/grimorio/internal/repository"
)

// FlowchartService generates campaign flowcharts in Mermaid and PNG.
type FlowchartService struct {
	canonRepo repository.CanonRepository
	actRepo   repository.ActRepository
	baseDir   string
}

// NewFlowchartService creates a new flowchart service. Optional baseDir
// enables writing flowchart.png into the campaign directory.
func NewFlowchartService(canonRepo repository.CanonRepository, actRepo repository.ActRepository, baseDir ...string) *FlowchartService {
	dir := ""
	if len(baseDir) > 0 {
		dir = baseDir[0]
	}
	return &FlowchartService{canonRepo: canonRepo, actRepo: actRepo, baseDir: dir}
}

// GenerateMermaid generates Mermaid flowchart syntax for the campaign
func (s *FlowchartService) GenerateMermaid(ctx context.Context, campaignID string, detailLevel string) (string, error) {
	if detailLevel != "overview" && detailLevel != "act" && detailLevel != "decision" {
		return "", fmt.Errorf("invalid detail_level: %s (must be overview, act, or decision)", detailLevel)
	}

	doc, err := s.canonRepo.Load(campaignID)
	if err != nil {
		// If canon doesn't exist, create a minimal one
		doc = &domain.CanonDocument{CampaignID: campaignID}
	}

	nodes := s.buildNodes(ctx, campaignID, doc, detailLevel)
	if len(nodes) == 0 {
		return "", fmt.Errorf("campaign has no acts or chapters to chart")
	}

	var sb strings.Builder
	sb.WriteString("flowchart TD\n")

	// Write node definitions
	for _, node := range nodes {
		label := strings.ReplaceAll(node.Label, `"`, `\"`)
		switch node.Type {
		case "act":
			fmt.Fprintf(&sb, "    %s[%s]\n", node.ID, label)
		case "decision":
			fmt.Fprintf(&sb, "    %s{%s}\n", node.ID, label)
		case "event":
			fmt.Fprintf(&sb, "    %s(%s)\n", node.ID, label)
		default:
			fmt.Fprintf(&sb, "    %s[%s]\n", node.ID, label)
		}
	}

	// Write edges
	for _, node := range nodes {
		for _, dep := range node.Dependencies {
			fmt.Fprintf(&sb, "    %s --> %s\n", dep, node.ID)
		}
	}

	return sb.String(), nil
}

// GeneratePNG renders the campaign flowchart as a detailed PNG.
func (s *FlowchartService) GeneratePNG(ctx context.Context, campaignID string, detailLevel string) ([]byte, error) {
	doc, err := s.canonRepo.Load(campaignID)
	if err != nil {
		doc = &domain.CanonDocument{CampaignID: campaignID}
	}
	nodes := s.buildNodes(ctx, campaignID, doc, detailLevel)
	if len(nodes) == 0 {
		return nil, fmt.Errorf("campaign has no acts or chapters to chart")
	}
	rasterNodes := make([]raster.FlowchartNode, 0, len(nodes))
	for _, n := range nodes {
		rasterNodes = append(rasterNodes, raster.FlowchartNode{
			ID: n.ID, Label: n.Label, Type: n.Type, Dependencies: n.Dependencies,
		})
	}
	return raster.GenerateFlowchartPNG(rasterNodes)
}

// WriteFlowchartPNG writes <campaign>/flowchart.png when baseDir is set.
func (s *FlowchartService) WriteFlowchartPNG(ctx context.Context, campaignID string, detailLevel string) ([]byte, string, error) {
	pngBytes, err := s.GeneratePNG(ctx, campaignID, detailLevel)
	if err != nil {
		return nil, "", err
	}
	path := ""
	if s.baseDir != "" {
		campaignDir := filepath.Join(s.baseDir, campaignID)
		if err := os.MkdirAll(campaignDir, 0755); err != nil {
			return nil, "", err
		}
		path = filepath.Join(campaignDir, "flowchart.png")
		if err := writeFileAtomic(path, pngBytes); err != nil {
			return nil, "", err
		}
		// Also expose under assets/ so markdown links in skills/examples resolve.
		assetsPath := filepath.Join(campaignDir, "assets", "flowchart.png")
		if err := os.MkdirAll(filepath.Dir(assetsPath), 0755); err == nil {
			_ = writeFileAtomic(assetsPath, pngBytes)
		}
	}
	return pngBytes, path, nil
}

func (s *FlowchartService) buildNodes(ctx context.Context, campaignID string, doc *domain.CanonDocument, detailLevel string) []domain.FlowchartNode {
	// Pre-index entities by sanitized ID for O(1) lookups
	entityByID := make(map[string]domain.CanonEntity, len(doc.Entities))
	for _, e := range doc.Entities {
		entityByID[sanitizeNodeID(e.ID)] = e
	}

	// Build dead NPC set
	deadSet := make(map[string]bool)
	for _, e := range doc.Entities {
		if e.Type == domain.EntityTypeNPC && e.CanonState == domain.EntityStateDead {
			deadSet[sanitizeNodeID(e.ID)] = true
		}
	}

	// Pre-index relationships by sanitized target ID for O(1) edge lookup
	relsByTo := make(map[string][]domain.CanonRelationship, len(doc.Relationships))
	for _, rel := range doc.Relationships {
		toID := sanitizeNodeID(rel.To)
		relsByTo[toID] = append(relsByTo[toID], rel)
	}

	var nodes []domain.FlowchartNode
	nodeMap := make(map[string]domain.FlowchartNode)

	// Collect act nodes from canon
	for _, e := range doc.Entities {
		if e.Role == "act" || strings.HasPrefix(e.ID, "act-") {
			node := domain.FlowchartNode{
				ID:    sanitizeNodeID(e.ID),
				Label: e.Name,
				Type:  "act",
			}
			nodeMap[node.ID] = node
		}
	}

	// If no acts in canon, try loading from filesystem acts
	if len(nodeMap) == 0 && s.actRepo != nil {
		acts, err := s.actRepo.List(campaignID)
		if err == nil {
			for _, act := range acts {
				// Extract title from content (first H1 heading)
				title := fmt.Sprintf("Act %d", act.Number)
				lines := strings.Split(act.Content, "\n")
				for _, line := range lines {
					line = strings.TrimSpace(line)
					if strings.HasPrefix(line, "# ") {
						title = strings.TrimPrefix(line, "# ")
						title = strings.TrimSpace(title)
						break
					}
				}
				nodeID := sanitizeNodeID(fmt.Sprintf("act-%02d", act.Number))
				node := domain.FlowchartNode{
					ID:    nodeID,
					Label: title,
					Type:  "act",
				}
				// Link acts sequentially
				if act.Number > 1 {
					prevID := sanitizeNodeID(fmt.Sprintf("act-%02d", act.Number-1))
					node.Dependencies = append(node.Dependencies, prevID)
				}
				nodeMap[nodeID] = node
			}
		}
	}

	// Fallback for modern campaigns that store chapters/ instead of acts/.
	if len(nodeMap) == 0 && s.baseDir != "" {
		s.addChapterNodes(campaignID, nodeMap)
	}

	// If overview, only return act nodes with inter-act relationships
	if detailLevel == "overview" {
		for id, node := range nodeMap {
			for _, rel := range relsByTo[id] {
				fromID := sanitizeNodeID(rel.From)
				if nodeMap[fromID].ID != "" {
					node.Dependencies = append(node.Dependencies, fromID)
				}
			}
			nodeMap[id] = node
		}
		for _, n := range nodeMap {
			nodes = append(nodes, n)
		}
		sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
		return nodes
	}

	// For act and decision levels, include NPCs and other entities
	for _, e := range doc.Entities {
		id := sanitizeNodeID(e.ID)
		if deadSet[id] {
			continue
		}
		if e.Role == "act" || strings.HasPrefix(e.ID, "act-") {
			continue // already handled
		}

		nodeType := "event"
		if e.Type == domain.EntityTypeNPC {
			nodeType = "event"
		}

		node := domain.FlowchartNode{
			ID:    id,
			Label: e.Name,
			Type:  nodeType,
		}
		nodeMap[node.ID] = node
	}

	// Build edges from pre-indexed relationships
	for id, node := range nodeMap {
		for _, rel := range relsByTo[id] {
			fromID := sanitizeNodeID(rel.From)
			if nodeMap[fromID].ID != "" {
				node.Dependencies = append(node.Dependencies, fromID)
			}
		}
		nodeMap[id] = node
	}

	// For decision level, add decision nodes from timeline events
	if detailLevel == "decision" {
		for _, ev := range doc.Timeline {
			if ev.IsRevealed {
				nodeID := sanitizeNodeID("event-" + ev.ID)
				node := domain.FlowchartNode{
					ID:    nodeID,
					Label: ev.Description,
					Type:  "event",
				}
				// Connect to involved entities
				for _, inv := range ev.Involved {
					invID := sanitizeNodeID(inv)
					if nodeMap[invID].ID != "" {
						node.Dependencies = append(node.Dependencies, invID)
					}
				}
				nodeMap[nodeID] = node
			}
		}
	}

	for _, n := range nodeMap {
		nodes = append(nodes, n)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	return nodes
}

// addChapterNodes derives act-style nodes from chapters/chapter_*.md files.
// Campaigns generated after the acts→chapters migration have no acts/ dir;
// this keeps the flowchart usable for them.
func (s *FlowchartService) addChapterNodes(campaignID string, nodeMap map[string]domain.FlowchartNode) {
	chaptersDir := filepath.Join(s.baseDir, campaignID, "chapters")
	entries, err := os.ReadDir(chaptersDir)
	if err != nil {
		return
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, "chapter_") && strings.HasSuffix(strings.ToLower(name), ".md") {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	for i, name := range names {
		content, err := os.ReadFile(filepath.Join(chaptersDir, name))
		if err != nil {
			continue
		}
		title := fmt.Sprintf("Chapter %d", i+1)
		for _, line := range strings.Split(string(content), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "# ") {
				title = strings.TrimSpace(strings.TrimPrefix(line, "# "))
				break
			}
		}
		number := chapterNumberFromFilename(name)
		if number < 0 {
			number = i
		}
		nodeID := sanitizeNodeID(fmt.Sprintf("chapter-%02d", number))
		node := domain.FlowchartNode{ID: nodeID, Label: title, Type: "act"}
		if i > 0 {
			prevName := names[i-1]
			prevNumber := chapterNumberFromFilename(prevName)
			if prevNumber < 0 {
				prevNumber = i - 1
			}
			node.Dependencies = append(node.Dependencies, sanitizeNodeID(fmt.Sprintf("chapter-%02d", prevNumber)))
		}
		nodeMap[nodeID] = node
	}
}

func chapterNumberFromFilename(name string) int {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	base = strings.TrimPrefix(base, "chapter_")
	if base == "" {
		return -1
	}
	n := 0
	for _, r := range base {
		if r < '0' || r > '9' {
			return -1
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func sanitizeNodeID(id string) string {
	// Mermaid IDs must be alphanumeric with limited special chars
	result := strings.ReplaceAll(id, " ", "_")
	result = strings.ReplaceAll(result, ".", "_")
	return result
}
