package mcp

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/pauvalls/grimorio/internal/config"
	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/image"
	"github.com/pauvalls/grimorio/internal/mcp/handlers"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/repository"
	fsrepo "github.com/pauvalls/grimorio/internal/repository/fs"
	"github.com/pauvalls/grimorio/internal/services"
	"github.com/pauvalls/grimorio/internal/services/monster"
	"github.com/pauvalls/grimorio/internal/tts/piper"
)

// NewServer creates a new MCP server with all tools wired.
// It returns the server and a shutdown function for graceful cleanup.
func NewServer(cfg *config.Config) (*server.MCPServer, func() error) {
	s := server.NewMCPServer(
		"grimorio",
		"1.0.0",
		server.WithResourceCapabilities(true, true),
		server.WithLogging(),
	)

	// Initialize repositories
	campaignRepo := repository.NewFilesystemCampaignRepository(cfg.OutputDir)
	actRepo := repository.NewFilesystemActRepository(cfg.OutputDir)
	charRepo := repository.NewFilesystemCharacterRepository(cfg.OutputDir)
	npcRepo := repository.NewFilesystemNPCRepository(cfg.OutputDir)
	questRepo := repository.NewFilesystemQuestRepository(cfg.OutputDir)
	canonRepo := repository.NewFilesystemCanonRepository(cfg.OutputDir)
	narrativeStateRepo := repository.NewFilesystemNarrativeStateRepository(cfg.OutputDir)
	factionRepo := repository.NewFilesystemFactionRepository(cfg.OutputDir)

	// V3 filesystem repositories
	monsterRepo := fsrepo.NewFilesystemMonsterRepository(cfg.OutputDir)
	encounterRepo := fsrepo.NewFilesystemEncounterRepository(cfg.OutputDir)
	areaRepoV3 := fsrepo.NewFilesystemAreaRepositoryV3(cfg.OutputDir)
	handoutRepoV3 := fsrepo.NewFilesystemHandoutRepositoryV3(cfg.OutputDir)
	milestoneXpRepo := fsrepo.NewFilesystemMilestoneXPRepository(cfg.OutputDir)
	tacticsRepo := fsrepo.NewFilesystemTacticsRepository(cfg.OutputDir)
	playerMapRepo := fsrepo.NewFilesystemPlayerMapRepository(cfg.OutputDir)
	checkpointRepo := repository.NewCheckpointRepository(cfg.OutputDir)
	auditRepo := repository.NewAuditLogRepository(cfg.OutputDir)

	// Initialize services
	campaignService := services.NewCampaignService(
		campaignRepo, actRepo, charRepo, npcRepo, questRepo,
		canonRepo,
		&monsterRepoWrapper{fs: monsterRepo},
		cfg.OutputDir, cfg.PDFEngine,
	)
	characterService := services.NewCharacterService(charRepo)
	questService := services.NewQuestService(questRepo)
	assetService := services.NewAssetService(cfg.OutputDir, cfg.Config)
	// Wire image-generation cache (Fase 4). The cache is best-effort:
	// a failure here must not break MCP server startup, so we log and
	// continue with an un-cached service.
	if imgCache, err := image.NewImageCache(cfg.ImageCacheDir, cfg.ImageCacheSize); err == nil {
		assetService = assetService.WithCache(imgCache)
	} else {
		fmt.Fprintf(os.Stderr, "warning: image cache disabled: %v\n", err)
	}
	canonService := services.NewCanonService(canonRepo, narrativeStateRepo, checkpointRepo)
	campaignService.SetCanonCacheInvalidator(canonService.InvalidateCache)

	// Initialize structured logger
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	// Wire the advisory CR audit hook. The hook is strictly
	// advisory: it logs at WARN for major drift and never
	// blocks the save or the chapter finalize. The audit goes
	// through the same structured logger so DMs can grep the
	// MCP stderr for "cr audit" findings.
	campaignService.SetBestiaryAuditor(
		monster.NewBestiaryAuditor(monster.NewMonsterCRDriftAnalyzer(), logger),
	)

	// Degraded mode: if CANON_LEGACY_MODE is set or repo initialization fails
	if os.Getenv("CANON_LEGACY_MODE") == "1" {
		logger.Warn("CANON_LEGACY_MODE is enabled. Canon consistency gates will be bypassed.", "component", "canon")
		canonService.SetDegraded(true)
	}

	narrativeStateService := services.NewNarrativeStateService(narrativeStateRepo, canonRepo)
	// D2: wire the character repository so PC HP/conditions from
	// update_narrative_state reach characters/*.json.
	narrativeStateService.SetCharacterRepository(charRepo)
	validationEngine := services.NewValidationEngine(canonService, narrativeStateService, factionRepo, cfg.OutputDir)
	consistencyGateService := services.NewConsistencyGateService(canonService, narrativeStateService, validationEngine, checkpointRepo, auditRepo)
	factionService := services.NewFactionService(canonRepo, factionRepo)
	tableService := services.NewRandomTableService(canonRepo)
	handoutService := services.NewHandoutService(questRepo, canonRepo)
	consequenceEngine := services.NewConsequenceEngine(canonRepo)
	adaptationPatchService := services.NewAdaptationPatchService(actRepo, canonRepo)
	sessionPrepService := services.NewSessionPrepService(canonRepo, narrativeStateRepo, factionRepo)
	dmContextService := services.NewDMContextService(
		canonRepo, narrativeStateRepo, charRepo, npcRepo, questRepo,
		monsterRepo, areaRepoV3, factionRepo, sessionPrepService, cfg.OutputDir,
	)
	flowchartService := services.NewFlowchartService(canonRepo, actRepo, cfg.OutputDir)
	hookService := services.NewPlayerHookService(charRepo, canonRepo)
	prologueService := services.NewPrologueService(cfg.OutputDir, canonRepo)
	_ = adaptationPatchService

	// V3 services
	playerMapService := services.NewPlayerMapService(playerMapRepo)
	handoutServiceV3 := services.NewHandoutServiceV3(handoutRepoV3)
	milestoneService := services.NewMilestoneService(milestoneXpRepo)
	tacticsService := services.NewTacticsService(
		monsterRepo,
		encounterRepo,
		areaRepoV3,
		tacticsRepo,
	)

	// Fase 3 product features
	treasureService := services.NewTreasureService()
	campaignHealthCheck := services.NewCampaignHealthCheck(
		canonRepo, narrativeStateRepo, questRepo, factionRepo, npcRepo, cfg.OutputDir,
	)
	campaignHealthScore := services.NewCampaignHealthScore(campaignHealthCheck, validationEngine)
	exportHandlers := handlers.NewExportHandlers(cfg.OutputDir, cfg.PDFEngine)

	// Consolidation: the cross-file consistency engine that wires into
	// validation_engine, campaign_health, and the MCP consolidation tools.
	consolidationAdapter := services.NewConsolidationAdapter(cfg.OutputDir)
	consolidationHandlers := handlers.NewConsolidationHandlers(consolidationAdapter)

	// TTS initialization
	var ttsService *services.TTSService
	var ttsHandlers *handlers.TTSHandlers

	if cfg.TTS.Enabled {
		piperCfg := piper.Config{
			ModelPath:          cfg.TTS.Piper.ModelPath,
			ConfigPath:         cfg.TTS.Piper.ConfigPath,
			Port:               cfg.TTS.Piper.Port,
			Host:               cfg.TTS.Piper.Host,
			LengthScale:        cfg.TTS.Piper.LengthScale,
			Volume:             cfg.TTS.Piper.Volume,
			MaxRestarts:        cfg.TTS.Piper.MaxRestarts,
			HealthcheckTimeout: cfg.TTS.Piper.HealthcheckTimeout,
		}

		lifecycle := piper.NewLifecycleManager(piperCfg)
		if lifecycle.IsInstalled() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			if err := lifecycle.Start(ctx); err != nil {
				logger.Warn("Piper TTS failed to start", "error", err, "component", "tts")
			}
			cancel()
		} else {
			logger.Info("Piper TTS not installed. TTS will be unavailable.", "component", "tts")
		}

		client := piper.NewClient(piperCfg.Host, piperCfg.Port)
		player := piper.NewPlayer(cfg.TTS.Audio.Player, cfg.TTS.Audio.Device)
		filter := &piper.DefaultTextFilter{}
		narrator := piper.NewNarrator(filter, client, player, cfg.TTS.Chunker.MaxChunkSize)

		ttsCacheDir := filepath.Join(cfg.OutputDir, ".tts-cache")
		voiceStore := services.NewFileCampaignVoiceStore(ttsCacheDir)

		ttsService = services.NewTTSService(narrator, lifecycle, voiceStore, cfg.TTS.Enabled)
		ttsHandlers = handlers.NewTTSHandlers(ttsService)
	} else {
		// TTS disabled: create service with nil dependencies so handlers report unavailable
		ttsService = services.NewTTSService(nil, nil, nil, false)
		ttsHandlers = handlers.NewTTSHandlers(ttsService)
	}

	// Initialize handlers
	metricsService := services.NewMetricsService(cfg.OutputDir)
	metricsHandlers := handlers.NewMetricsHandlers(metricsService)
	architectConfigHandlers := handlers.NewArchitectConfigHandlers(cfg.OutputDir)
	oneShotHandlers := handlers.NewOneShotHandlers(campaignService, validationEngine)
	campaignFormatHandlers := handlers.NewCampaignFormatHandlers(campaignService, validationEngine)
	campaignHandlers := handlers.NewCampaignHandlers(campaignService)
	chapterPartHandlers := handlers.NewChapterPartHandlers(campaignService, metricsService)
	characterHandlers := handlers.NewCharacterHandlers(characterService)
	questHandlers := handlers.NewQuestHandlers(questService)
	assetHandlers := handlers.NewAssetHandlers(assetService)
	canonHandlers := handlers.NewCanonHandlers(canonService, narrativeStateService, validationEngine, consistencyGateService, campaignService, metricsService)
	factionHandlers := handlers.NewFactionHandlers(factionService)
	tableHandlers := handlers.NewTableHandlers(tableService)
	handoutHandlers := handlers.NewHandoutHandlers(handoutService)
	consequenceHandlers := handlers.NewConsequenceHandlers(consequenceEngine, narrativeStateService)
	sessionPrepHandlers := handlers.NewSessionPrepHandlers(sessionPrepService)
	dmContextHandlers := handlers.NewDMContextHandlers(dmContextService)
	flowchartHandlers := handlers.NewFlowchartHandlers(flowchartService)
	hookHandlers := handlers.NewHookHandlers(hookService)
	prologueHandlers := handlers.NewPrologueHandlers(prologueService, campaignService)

	// V3 handlers
	tacticsHandlers := handlers.NewTacticsHandlers(tacticsService, encounterRepo, areaRepoV3)
	milestoneHandlers := handlers.NewMilestoneHandlers(milestoneService)
	playerMapHandlers := handlers.NewPlayerMapHandlers(playerMapService)
	handoutV3Handlers := handlers.NewHandoutV3Handlers(handoutServiceV3)

	// Name generation handler
	namegenHandlers := handlers.NewNamegenHandlers()

	// Visualization and dashboard handlers
	vizHandlers := handlers.NewVizHandlers(canonService)
	dashboardHandlers := handlers.NewDashboardHandlers(factionService, canonService)
	timelineHandlers := handlers.NewTimelineHandlers(narrativeStateService)

	// Fase 3 handlers
	healthHandlers := handlers.NewHealthHandlers(campaignHealthScore)
	treasureHandlers := handlers.NewTreasureHandlers(treasureService)

	// Monster design engine (mde-004) — 3 tools for CR validation,
	// suggestion, and campaign-wide audit.
	monsterValidationHandlers := handlers.NewMonsterValidationHandlers(cfg.OutputDir)

	// Live-play system: dice, living sheets, live state/journal, combat,
	// lore/NPC/relationships and DM profile.
	playStore := play.NewStore(cfg.OutputDir)
	playRoller := dice.NewRoller()
	sheetService := services.NewSheetService(charRepo, playStore, playRoller)
	combatService := services.NewCombatService(playStore, sheetService, playRoller)
	monsterLibrary := services.NewMonsterLibrary(cfg.OutputDir)
	combatService.SetMonsterLibrary(monsterLibrary)
	spellService := services.NewSpellService(sheetService, combatService, playStore, playRoller)
	loreService := services.NewLoreService(canonRepo, narrativeStateService, charRepo, playStore, cfg.OutputDir)
	profileService := services.NewProfileService(cfg.OutputDir)
	playHandlers := handlers.NewPlayHandlers(sheetService, combatService, loreService, profileService, playStore, playRoller)
	playHandlers.SetMonsterLibrary(monsterLibrary)
	sessionToolsHandlers := handlers.NewSessionToolsHandlers(checkpointRepo, auditRepo, canonService)
	backgroundService := services.NewBackgroundService(cfg.OutputDir, canonRepo)
	charLoreService := services.NewCharacterLoreService(charRepo, canonRepo, narrativeStateService, playStore)
	charLoreService.SetBackgroundService(backgroundService)
	charLoreHandlers := handlers.NewCharacterLoreHandlers(charLoreService)
	backgroundHandlers := handlers.NewBackgroundHandlers(backgroundService)
	playablePrologueService := services.NewPlayablePrologueService(cfg.OutputDir, playStore, backgroundService, charRepo, narrativeStateService, loreService)
	playablePrologueHandlers := handlers.NewPlayablePrologueHandlers(playablePrologueService)
	stateService := services.NewStateService(cfg.OutputDir, charRepo, canonRepo, narrativeStateService, playStore, sheetService)
	stateService.SetBackgroundService(backgroundService)
	stateService.SetPlayablePrologueService(playablePrologueService)
	stateHandlers := handlers.NewStateHandlers(stateService)
	expressionService := services.NewExpressionService(loreService, profileService, playStore, charRepo)
	playablePrologueService.SetExpressionService(expressionService)
	expressionHandlers := handlers.NewExpressionHandlers(expressionService)
	characterSheetService := services.NewCharacterSheetExportService(cfg.OutputDir, charRepo, backgroundService, cfg.PDFEngine)
	characterSheetHandlers := handlers.NewCharacterSheetHandlers(characterSheetService)
	knowledgeService := services.NewKnowledgeService(cfg.OutputDir, loreService, expressionService)
	knowledgeHandlers := handlers.NewKnowledgeHandlers(knowledgeService)
	continuityService := services.NewContinuityService(cfg.OutputDir, loreService, knowledgeService)
	continuityHandlers := handlers.NewContinuityHandlers(continuityService)
	optionalService := services.NewOptionalRulesService(playRoller, playStore, sheetService)
	loreService.SetKnowledgeService(knowledgeService)
	stateService.SetKnowledgeService(knowledgeService)
	stateService.SetContinuityService(continuityService)
	playHandlers.SetKnowledgeService(knowledgeService)
	playHandlers.SetContinuityService(continuityService)
	optionalService.SetKnowledgeService(knowledgeService)
	rulesService := services.NewRulesService()
	optionalHandlers := handlers.NewOptionalRulesHandlers(optionalService, rulesService)
	homebrewService := services.NewHomebrewService(cfg.OutputDir, playRoller)
	homebrewService.LoadAll()
	homebrewHandlers := handlers.NewHomebrewHandlers(homebrewService, rulesService)
	complianceService := services.NewComplianceService(cfg.OutputDir)
	complianceHandlers := handlers.NewComplianceHandlers(complianceService)
	spellHandlers := handlers.NewSpellHandlers(spellService, homebrewService)
	equipmentService := services.NewEquipmentService(sheetService, playStore)
	itemHandlers := handlers.NewContentHandlers(equipmentService)

	// Register tools
	// Campaign management
	s.AddTool(mcp.NewTool("create_campaign",
		mcp.WithDescription("Create a new campaign directory structure. Formats: oneshot (1 self-contained compact chapter, no session-zero), oneshot-continuable (1 compact chapter + required continuation hook, can continue later), short (2-5 chapters, default campaign format), short-cliffhanger (2-5 chapters ending on a required continuation hook that can continue into long), long (6-12 chapters). Mode is campaign or oneshot; explicit format wins and must be compatible with mode."),
		mcp.WithString("name", mcp.Required(), mcp.Description("Campaign name (kebab-case)"), mcp.Title("Campaign Name")),
		mcp.WithString("title", mcp.Description("Campaign title")),
		mcp.WithString("setting", mcp.Description("Brief setting description")),
		mcp.WithString("template", mcp.Description("Campaign template preset: Urban Fantasy, Gothic Horror, Maritime Adventure, Dungeon Crawl, Political Intrigue")),
		mcp.WithString("mode", mcp.Description("Generation mode: campaign (default) or oneshot")),
		mcp.WithString("format", mcp.Description("Campaign format: oneshot, oneshot-continuable, short (default), short-cliffhanger, long")),
	), campaignHandlers.HandleCreateCampaign())

	s.AddTool(mcp.NewTool("save_chapter",
		mcp.WithDescription("Save a self-contained chapter with inline NPCs, encounters, and areas (SRD format: 10-15 areas per chapter)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithNumber("chapter_number", mcp.Required(), mcp.Description("Chapter number (1, 2, 3...)"), mcp.Title("Chapter Number")),
		mcp.WithString("title", mcp.Required(), mcp.Description("Chapter title")),
		mcp.WithString("content", mcp.Required(), mcp.Description("Full Markdown content with inline NPCs, encounters, and numbered areas (SRD format)")),
	), handlers.WithMetrics(metricsService, "save_chapter", campaignHandlers.HandleSaveChapter()))

	s.AddTool(mcp.NewTool("save_chapter_part",
		mcp.WithDescription("Save a chapter part to the draft directory for sequential generation. Parts: opener, general-features, npcs, encounters, areas-1, areas-2, closing. Returns per-part validation issues and cached draft context; then call finalize_chapter. Use content_path (inside the campaign dir) for large parts."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithNumber("chapter_number", mcp.Required(), mcp.Description("Chapter number (0 for prologue, 1-N for chapters)")),
		mcp.WithString("part_name", mcp.Required(), mcp.Description("Part name: opener, general-features, npcs, encounters, areas-1, areas-2, closing")),
		mcp.WithString("content", mcp.Description("Markdown content for this part (or use content_path)")),
		mcp.WithString("content_path", mcp.Description("Optional path inside the campaign directory to read markdown content from")),
	), chapterPartHandlers.HandleSaveChapterPart())

	s.AddTool(mcp.NewTool("patch_chapter_part",
		mcp.WithDescription("Apply exact literal edits or a section replacement to an existing draft chapter part without resending the whole part. Provide edits [{find, replace, all}] or section {heading, content}."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithNumber("chapter_number", mcp.Required(), mcp.Description("Chapter number (0 for prologue)")),
		mcp.WithString("part_name", mcp.Required(), mcp.Description("Part name: opener, general-features, npcs, encounters, areas-1, areas-2, closing")),
		mcp.WithArray("edits", mcp.Description("Array of {find, replace, all} literal replacements")),
		mcp.WithObject("section", mcp.Description("Section replacement {heading, content}")),
		mcp.WithString("section_heading", mcp.Description("Heading to replace (alternative to section object)")),
		mcp.WithString("section_content", mcp.Description("New section body")),
		mcp.WithBoolean("allow_missing", mcp.Description("Ignore edits whose find is not present and append missing sections")),
	), chapterPartHandlers.HandlePatchChapterPart())

	s.AddTool(mcp.NewTool("save_chapter_outline",
		mcp.WithDescription("Save and deterministically validate a chapter outline/plan (areas, connections, NPCs, encounters, word budgets) before generating prose"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithNumber("chapter_number", mcp.Required(), mcp.Description("Chapter number (0 for prologue)")),
		mcp.WithString("title", mcp.Required(), mcp.Description("Chapter title")),
		mcp.WithString("level_range", mcp.Description("Level range, e.g. 1-3")),
		mcp.WithArray("areas", mcp.Required(), mcp.Description("Array of {id, name, summary, connections[], npcs[], encounters[], word_budget}")),
		mcp.WithArray("npcs", mcp.Description("Planned NPC names")),
		mcp.WithArray("encounters", mcp.Description("Planned encounter names")),
		mcp.WithArray("links", mcp.Description("Planned relative links")),
		mcp.WithNumber("total_word_budget", mcp.Description("Planned chapter word budget")),
	), chapterPartHandlers.HandleSaveChapterOutline())

	s.AddTool(mcp.NewTool("get_chapter_outline",
		mcp.WithDescription("Read the saved outline for a chapter"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithNumber("chapter_number", mcp.Required(), mcp.Description("Chapter number")),
	), chapterPartHandlers.HandleGetChapterOutline())

	s.AddTool(mcp.NewTool("lint_chapter",
		mcp.WithDescription("Read-only deterministic lint of a chapter draft or final chapter file, returning structured issues/warnings and outline validation"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithNumber("chapter_number", mcp.Required(), mcp.Description("Chapter number")),
	), chapterPartHandlers.HandleLintChapter())

	s.AddTool(mcp.NewTool("check_oneshot",
		mcp.WithDescription("Blocking readiness gate for one-shot campaigns: verifies oneshot mode (oneshot or oneshot-continuable), a single finalized chapters/chapter_01.md, one-shot budget lint, continuation hook for oneshot-continuable, and consistency errors/criticals. Returns ready, issues and warnings."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
	), oneShotHandlers.HandleCheckOneShot())

	s.AddTool(mcp.NewTool("check_campaign_format",
		mcp.WithDescription("Blocking format gate for every campaign format: verifies chapter count within the format range, short-cliffhanger continuation hook on the highest-numbered chapter, and consistency errors/criticals. One-shot formats delegate to the one-shot gate. Returns ready, format, chapter range, chapters, continuation_required, budget, issues and warnings."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
	), campaignFormatHandlers.HandleCheckCampaignFormat())

	s.AddTool(mcp.NewTool("continue_campaign",
		mcp.WithDescription("Continue a continuable campaign into a longer format while preserving canon, chapters and generation budgets. Allowed transitions: oneshot-continuable -> short, short-cliffhanger or long; short-cliffhanger -> long. Requires a finalized last chapter with a valid continuation hook and returns next_chapter."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("format", mcp.Required(), mcp.Description("Target campaign format: short, short-cliffhanger or long")),
	), campaignFormatHandlers.HandleContinueCampaign())

	s.AddTool(mcp.NewTool("architect_config_get",
		mcp.WithDescription("Get per-campaign architect mode, format, chapter count range, budgets (areas, words, subtraits) and phase model profiles. One-shot formats return the compact one-shot budgets."),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("phase", mcp.Description("Optional generation phase (foundation, lore, setting-guide, introduction, outline, chapter, patch, gate, art, export) to resolve its model profile")),
	), architectConfigHandlers.HandleGet())

	s.AddTool(mcp.NewTool("architect_config_set",
		mcp.WithDescription("Update per-campaign architect format, mode, chapter count range, budgets and phase model profiles (non-zero fields merge; changing format or mode resets unspecified budgets/chapter counts to the target format defaults; phase_models merges unless replace_models=true)"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("mode", mcp.Description("Generation mode: campaign or oneshot")),
		mcp.WithString("format", mcp.Description("Campaign format: oneshot, oneshot-continuable, short, short-cliffhanger, long")),
		mcp.WithNumber("chapter_count_min", mcp.Description("Minimum finalized main chapters for the format")),
		mcp.WithNumber("chapter_count_max", mcp.Description("Maximum finalized main chapters for the format")),
		mcp.WithString("session_language", mcp.Description("Session language")),
		mcp.WithNumber("chapter_min_areas", mcp.Description("Minimum areas per chapter")),
		mcp.WithNumber("chapter_max_areas", mcp.Description("Maximum areas per chapter")),
		mcp.WithNumber("area_min_words", mcp.Description("Minimum words per area")),
		mcp.WithNumber("area_max_words", mcp.Description("Maximum words per area")),
		mcp.WithNumber("chapter_min_words", mcp.Description("Minimum chapter words")),
		mcp.WithNumber("chapter_max_words", mcp.Description("Maximum chapter words")),
		mcp.WithNumber("min_subtraits", mcp.Description("Minimum ***Sub-trait.*** markers per chapter")),
		mcp.WithObject("phase_models", mcp.Description("Optional map of phase -> model id/profile")),
		mcp.WithBoolean("replace_models", mcp.Description("Replace the whole phase_models map instead of merging")),
	), architectConfigHandlers.HandleSet())

	s.AddTool(mcp.NewTool("finalize_chapter",
		mcp.WithDescription("Assemble draft parts into final chapter, run deterministic validation (structured issues with area/line context), and sync canon. Call after all save_chapter_part calls."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithNumber("chapter_number", mcp.Required(), mcp.Description("Chapter number")),
		mcp.WithString("title", mcp.Required(), mcp.Description("Chapter title")),
		mcp.WithBoolean("is_prologue", mcp.Description("Prologue mode (defaults true when chapter_number is 0)")),
		mcp.WithBoolean("auto_fix", mcp.Description("Apply safe mechanical fixes before validation (duplicate H1, backticks, faction tracker arithmetic, root-relative links)")),
	), chapterPartHandlers.HandleFinalizeChapter())

	s.AddTool(mcp.NewTool("metrics_record",
		mcp.WithDescription("Record an orchestrator/subagent phase metric (duration, bytes, issues, outcome) into the campaign run metrics JSONL"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("phase", mcp.Required(), mcp.Description("Phase name (e.g. foundation_lore, chapter_1_areas)")),
		mcp.WithString("tool", mcp.Description("Tool or actor name")),
		mcp.WithNumber("duration_ms", mcp.Description("Phase duration in milliseconds")),
		mcp.WithNumber("bytes_in", mcp.Description("Input bytes if relevant")),
		mcp.WithNumber("bytes_out", mcp.Description("Output bytes if relevant")),
		mcp.WithNumber("files_scanned", mcp.Description("Files scanned")),
		mcp.WithNumber("issues", mcp.Description("Issues found")),
		mcp.WithNumber("attempt", mcp.Description("Attempt number")),
		mcp.WithString("outcome", mcp.Description("Outcome: ok, approved, rejected, warning, error")),
		mcp.WithString("notes", mcp.Description("Optional notes")),
	), metricsHandlers.HandleMetricsRecord())

	s.AddTool(mcp.NewTool("metrics_summary",
		mcp.WithDescription("Summarize campaign run metrics per phase/tool: counts, total/avg/max duration and issues"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), metricsHandlers.HandleMetricsSummary())

	s.AddTool(mcp.NewTool("save_lore",
		mcp.WithDescription("Save world lore and history for the campaign"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("content", mcp.Required(), mcp.Description("Full Markdown content of the lore")),
	), handlers.WithMetrics(metricsService, "save_lore", campaignHandlers.HandleSaveLore()))

	s.AddTool(mcp.NewTool("save_npcs",
		mcp.WithDescription("Save NPCs and factions for the campaign"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("content", mcp.Required(), mcp.Description("Full Markdown content with NPCs and factions")),
	), handlers.WithMetrics(metricsService, "save_npcs", campaignHandlers.HandleSaveNPCs()))

	s.AddTool(mcp.NewTool("save_encounters",
		mcp.WithDescription("Save combat encounters and challenges for the campaign"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("content", mcp.Required(), mcp.Description("Full Markdown content with encounters")),
	), handlers.WithMetrics(metricsService, "save_encounters", campaignHandlers.HandleSaveEncounters()))

	s.AddTool(mcp.NewTool("save_bestiary",
		mcp.WithDescription("Save monsters and creatures to the bestiary"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("content", mcp.Required(), mcp.Description("Full Markdown content with monster stat blocks")),
	), handlers.WithMetrics(metricsService, "save_bestiary", campaignHandlers.HandleSaveBestiary()))

	s.AddTool(mcp.NewTool("save_maps",
		mcp.WithDescription("Save map descriptions and scene layouts for the campaign"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("content", mcp.Required(), mcp.Description("Full Markdown content with maps and scenes")),
	), handlers.WithMetrics(metricsService, "save_maps", campaignHandlers.HandleSaveMaps()))

	s.AddTool(mcp.NewTool("save_introduction",
		mcp.WithDescription("Save campaign introduction/overview document"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("content", mcp.Required(), mcp.Description("Full Markdown content of the introduction")),
	), handlers.WithMetrics(metricsService, "save_introduction", campaignHandlers.HandleSaveIntroduction()))

	s.AddTool(mcp.NewTool("save_setting_guide",
		mcp.WithDescription("Save campaign setting guide (DM-only, with spoilers)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("content", mcp.Required(), mcp.Description("Full Markdown content of the setting guide")),
	), handlers.WithMetrics(metricsService, "save_setting_guide", campaignHandlers.HandleSaveSettingGuide()))

	s.AddTool(mcp.NewTool("save_appendices",
		mcp.WithDescription("Save campaign appendices (items, monsters, handouts)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("content", mcp.Required(), mcp.Description("Full Markdown content of the appendices")),
	), handlers.WithMetrics(metricsService, "save_appendices", campaignHandlers.HandleSaveAppendices()))

	s.AddTool(mcp.NewTool("compile_pdf",
		mcp.WithDescription("Compile all campaign markdown files into a styled PDF"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("title", mcp.Description("PDF title (defaults to campaign name)")),
	), handlers.WithMetrics(metricsService, "compile_pdf", campaignHandlers.HandleCompilePDF()))

	s.AddTool(mcp.NewTool("get_template",
		mcp.WithDescription("Get the Markdown/CSS template for a specific section type"),
		mcp.WithString("type", mcp.Required(), mcp.Description("Template type: areas, npc, monster, encounter, map, lore")),
	), campaignHandlers.HandleGetTemplate())

	// Character management
	s.AddTool(mcp.NewTool("generate_character",
		mcp.WithDescription("Generate a new player character with stats and abilities"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("race", mcp.Description("Character race (e.g., humano, elfo, enano)")),
		mcp.WithString("class", mcp.Description("Character class (e.g., guerrero, mago, picaro)")),
		mcp.WithNumber("level", mcp.Description("Character level (1-20)"), mcp.DefaultNumber(1)),
		mcp.WithString("background", mcp.Description("Character background")),
		mcp.WithString("alignment", mcp.Description("Character alignment (e.g., LG, NG, CG)")),
		mcp.WithBoolean("with_backstory", mcp.Description("Also generate hooks, secrets, goals and personality depth")),
	), characterHandlers.HandleGenerateCharacter())

	s.AddTool(mcp.NewTool("get_character",
		mcp.WithDescription("Get a character's sheet and details"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
	), characterHandlers.HandleGetCharacter())

	s.AddTool(mcp.NewTool("list_characters",
		mcp.WithDescription("List all characters in a campaign"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name")),
	), characterHandlers.HandleListCharacters())

	s.AddTool(mcp.NewTool("save_characters",
		mcp.WithDescription("Save multiple characters to a campaign"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name")),
		mcp.WithArray("characters", mcp.Required(), mcp.Description("Array of character objects with name, race, class, level, background, alignment")),
	), characterHandlers.HandleSaveCharacters())

	s.AddTool(mcp.NewTool("generate_character_hooks",
		mcp.WithDescription("Generate personalized plot hooks for all player characters in a campaign. Returns hooks organized by character and by area for easy integration."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
	), hookHandlers.HandleGenerateCharacterHooks())

	s.AddTool(mcp.NewTool("generate_names",
		mcp.WithDescription("Generate fantasy names using syllable-based generation"),
		mcp.WithString("category", mcp.Required(), mcp.Description("Name category: character, npc, city, tavern, monster, faction, item")),
		mcp.WithString("style", mcp.Description("Cultural style: generic_fantasy, elven, dwarven, orcish, human_medieval"), mcp.DefaultString("generic_fantasy")),
		mcp.WithNumber("count", mcp.Required(), mcp.Description("Number of names to generate (1-50)")),
		mcp.WithNumber("seed", mcp.Description("Random seed for reproducibility")),
	), namegenHandlers.HandleGenerateNames())

	s.AddTool(mcp.NewTool("grimorio_generate_prologue",
		mcp.WithDescription("Generate a 4-part narrative prologue for a campaign."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("tone", mcp.Description("Tone: grim, heroic, mystery, horror (default: heroic)")),
		mcp.WithArray("character_hooks", mcp.Description("Optional character hook strings to weave into the prologue")),
		mcp.WithBoolean("regenerate", mcp.Description("Force regeneration even if prologue already exists"), mcp.DefaultBool(false)),
	), prologueHandlers.HandleGeneratePrologue())

	// Quest management
	s.AddTool(mcp.NewTool("create_personal_quest",
		mcp.WithDescription("Create a personal quest for a character"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name")),
		mcp.WithString("character_name", mcp.Description("Character this quest is for")),
		mcp.WithString("quest_title", mcp.Required(), mcp.Description("Quest title")),
		mcp.WithString("quest_type", mcp.Description("Quest type (redencion, venganza, descubrimiento, proteccion)")),
		mcp.WithString("hook", mcp.Description("How the quest is introduced")),
		mcp.WithString("stakes", mcp.Description("What's at stake")),
		mcp.WithString("reward", mcp.Description("Quest reward")),
	), questHandlers.HandleCreateQuest())

	s.AddTool(mcp.NewTool("update_quest_status",
		mcp.WithDescription("Update the status of a quest"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name")),
		mcp.WithString("quest_id", mcp.Required(), mcp.Description("Quest ID")),
		mcp.WithString("status", mcp.Required(), mcp.Description("New status (active, completed, failed, on_hold)")),
		mcp.WithString("notes", mcp.Description("Progress notes")),
	), questHandlers.HandleUpdateQuestStatus())

	s.AddTool(mcp.NewTool("list_quests",
		mcp.WithDescription("List all quests in a campaign"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name")),
	), questHandlers.HandleListQuests())

	// Asset generation
	s.AddTool(mcp.NewTool("generate_map",
		mcp.WithDescription("Generate a detailed procedural PNG battle map (2x resolution) and optionally link it to a markdown file"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name")),
		mcp.WithString("filename", mcp.Required(), mcp.Description("Output filename (without extension)")),
		mcp.WithString("style", mcp.Description("Map style: dungeon, landscape, city"), mcp.DefaultString("dungeon")),
		mcp.WithString("title", mcp.Description("Map title")),
		mcp.WithNumber("rooms", mcp.Description("Number of rooms (2-10)"), mcp.DefaultNumber(6)),
		mcp.WithString("labels", mcp.Description("Comma-separated room labels")),
		mcp.WithString("markdown_file", mcp.Description("Optional: markdown file to insert image reference (e.g., 'maps/maps.md')")),
		mcp.WithString("section", mcp.Description("Optional: section heading where to insert the image reference")),
		mcp.WithString("alt", mcp.Description("Optional: alt text for the image (defaults to title or filename)")),
	), assetHandlers.HandleGenerateMap())

	s.AddTool(mcp.NewTool("generate_divider",
		mcp.WithDescription("Generate a decorative PNG divider with transparent background and optionally link it to a markdown file"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name")),
		mcp.WithString("filename", mcp.Required(), mcp.Description("Output filename")),
		mcp.WithString("style", mcp.Description("Divider style: ornate, simple, double"), mcp.DefaultString("ornate")),
		mcp.WithNumber("width", mcp.Description("Width in pixels"), mcp.DefaultNumber(600)),
		mcp.WithString("markdown_file", mcp.Description("Optional: markdown file to insert image reference")),
		mcp.WithString("section", mcp.Description("Optional: section heading where to insert the image reference")),
		mcp.WithString("alt", mcp.Description("Optional: alt text for the image (defaults to filename)")),
	), assetHandlers.HandleGenerateDivider())

	s.AddTool(mcp.NewTool("generate_image",
		mcp.WithDescription("Generate an image using AI and optionally link it to a markdown file"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name")),
		mcp.WithString("filename", mcp.Required(), mcp.Description("Output filename")),
		mcp.WithString("prompt", mcp.Required(), mcp.Description("Image generation prompt")),
		mcp.WithString("type", mcp.Description("Image type: cover, portrait, illustration, scene"), mcp.DefaultString("illustration")),
		mcp.WithString("markdown_file", mcp.Description("Optional: markdown file to insert image reference (e.g., 'npcs/npcs_and_factions.md')")),
		mcp.WithString("section", mcp.Description("Optional: section heading where to insert the image reference")),
		mcp.WithString("alt", mcp.Description("Optional: alt text for the image (defaults to filename)")),
	), assetHandlers.HandleGenerateImage())

	// Canon and narrative coherence tools
	s.AddTool(mcp.NewTool("generate_adventure_bible",
		mcp.WithDescription("Generate the canon initial document for a campaign from a brief"),
		mcp.WithString("name", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("brief_description", mcp.Description("Brief campaign description or story concept")),
		mcp.WithString("level_range", mcp.Description("Level range (e.g., 1-10)")),
		mcp.WithString("tone", mcp.Description("Campaign tone (grim, whimsical, heroic, horror, political, mystery)")),
		mcp.WithString("setting_type", mcp.Description("Setting type (urban, wilderness, dungeon, maritime, planar)")),
		mcp.WithArray("themes", mcp.Description("Campaign themes")),
		mcp.WithString("villain_type", mcp.Description("Type of main villain")),
		mcp.WithString("mcguffin_type", mcp.Description("Type of McGuffin")),
	), canonHandlers.HandleGenerateAdventureBible())

	s.AddTool(mcp.NewTool("validate_canon",
		mcp.WithDescription("Validate content against canon. mode=files (default when content is empty) scans campaign markdown and runs cross-file analyzers, returning structured issues with code/file/line/suggested_fix."),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("proposal_id", mcp.Description("Proposal ID")),
		mcp.WithString("proposal_type", mcp.Description("Type: act, quest, encounter, npc, lore, item, campaign")),
		mcp.WithString("content", mcp.Description("Content markdown or JSON to validate (optional in file-scan mode)")),
		mcp.WithString("faction_context", mcp.Description("Optional faction context for reputation-aware validation")),
		mcp.WithString("mode", mcp.Description("files (scan campaign markdown) or content (validate inline content)")),
		mcp.WithArray("files", mcp.Description("Optional explicit file list (relative to the campaign dir) for file-scan mode")),
		mcp.WithString("severity_min", mcp.Description("Minimum severity to report: info, warning, error, critical")),
		mcp.WithBoolean("include_analyzers", mcp.Description("Run cross-file consolidation analyzers (default true)")),
		mcp.WithBoolean("auto_fix", mcp.Description("Apply safe mechanical fixes (e.g. stray backticks) and report applied_fixes")),
	), canonHandlers.HandleValidateCanon())

	s.AddTool(mcp.NewTool("campaign_brief",
		mcp.WithDescription("Return a compact authoritative canon brief (locked entities, factions, timeline, rules, forbidden terms) for injection into content subagent prompts"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithNumber("max_tokens", mcp.Description("Approximate token budget (default 1200)")),
	), canonHandlers.HandleCampaignBrief())

	s.AddTool(mcp.NewTool("update_narrative_state",
		mcp.WithDescription("Update the narrative state after a session"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithNumber("session_num", mcp.Required(), mcp.Description("Session number (1, 2, 3...)")),
		mcp.WithArray("revealed_clues", mcp.Description("Clues revealed this session (strings or objects with id/description/source_act/is_critical)")),
		mcp.WithArray("completed_quests", mcp.Description("Quest IDs completed this session")),
		mcp.WithArray("dead_npcs", mcp.Description("NPCs who died this session (strings or objects with npc_id/name)")),
		mcp.WithArray("key_decisions", mcp.Description("Key decisions made this session (strings or objects with id/description/choice_made/impact_scope)")),
		mcp.WithArray("active_quests", mcp.Description("Active quests (objects with id/name/status/source_act)")),
		mcp.WithArray("key_items", mcp.Description("Key items acquired this session (objects with id/name/holder/session_found)")),
		mcp.WithString("session_summary", mcp.Description("Summary of what happened this session")),
		mcp.WithNumber("xp_awarded", mcp.Description("XP awarded this session")),
		mcp.WithString("xp_reason", mcp.Description("XP reason: combat, roleplay, milestone, exploration")),
		mcp.WithArray("loot_acquired", mcp.Description("Loot acquired this session")),
		mcp.WithString("dm_notes", mcp.Description("DM notes for this session")),
		mcp.WithString("current_location", mcp.Description("Current party location")),
		mcp.WithString("current_chapter_id", mcp.Description("Current chapter ID (e.g., chapter-1)")),
		mcp.WithArray("completed_chapters", mcp.Description("Chapter IDs completed this session")),
		mcp.WithArray("pc_status", mcp.Description("PC health status (objects with name, hp_current, hp_max, conditions)")),
		mcp.WithString("default_source_act", mcp.Description("Default source act for string clues (e.g., act-1)")),
		mcp.WithString("default_choice_made", mcp.Description("Default choice made for string decisions")),
		mcp.WithString("default_impact_scope", mcp.Description("Default impact scope for string decisions")),
		mcp.WithArray("critical_clue_indices", mcp.Description("0-based indices of critical clues in revealed_clues array")),
		mcp.WithBoolean("replace_session", mcp.Description("Replace existing session log entry instead of appending")),
		mcp.WithBoolean("sync_to_canon", mcp.Description("Sync state changes to canon document (default: false)")),
	), canonHandlers.HandleUpdateNarrativeState())

	s.AddTool(mcp.NewTool("check_consistency",
		mcp.WithDescription("Check campaign consistency across all artifacts. Scopes: full (all checks + analyzers), lore_only, format (chapter/SRD format checks)"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("scope", mcp.Description("Scope: full, lore_only, format"), mcp.DefaultString("full")),
	), canonHandlers.HandleCheckConsistency())

	s.AddTool(mcp.NewTool("process_consistency_gate",
		mcp.WithDescription("Process a batch of content proposals through the consistency gate"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("batch_id", mcp.Required(), mcp.Description("Batch identifier (e.g., batch-1, batch-2)")),
		mcp.WithArray("proposals", mcp.Required(), mcp.Description("Array of content proposals with id, type, content, and optional entity_references")),
		mcp.WithNumber("attempt", mcp.Description("Attempt number (1-3)"), mcp.DefaultNumber(1)),
		mcp.WithBoolean("fast_mode", mcp.Description("Skip non-critical validations for speed"), mcp.DefaultBool(false)),
	), canonHandlers.HandleProcessConsistencyGate())

	// Faction and living world tools
	s.AddTool(mcp.NewTool("update_faction_reputation",
		mcp.WithDescription("Update faction reputation and propagate to allies/enemies"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("faction_id", mcp.Required(), mcp.Description("Target faction ID")),
		mcp.WithString("party_id", mcp.Required(), mcp.Description("Party identifier")),
		mcp.WithNumber("delta", mcp.Required(), mcp.Description("Reputation delta (-100 to 100)")),
		mcp.WithString("reason", mcp.Required(), mcp.Description("Human-readable reason")),
	), factionHandlers.HandleUpdateFactionReputation())

	s.AddTool(mcp.NewTool("generate_random_tables",
		mcp.WithDescription("Generate contextual random tables from canon data"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("table_type", mcp.Required(), mcp.Description("Table type: encounter, rumor, weather, treasure")),
		mcp.WithString("level_range", mcp.Description("Level range filter (e.g., 5-8)")),
		mcp.WithString("setting_type", mcp.Description("Setting type filter")),
		mcp.WithNumber("party_size", mcp.Description("Party size")),
		mcp.WithString("location_hint", mcp.Description("Location hint")),
	), tableHandlers.HandleGenerateRandomTables())

	s.AddTool(mcp.NewTool("generate_handouts",
		mcp.WithDescription("Generate player and/or DM handouts"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("handout_type", mcp.Required(), mcp.Description("Handout type: summary, encounter, quest, lore, faction")),
		mcp.WithArray("content_refs", mcp.Required(), mcp.Description("Content IDs to include")),
		mcp.WithString("version", mcp.Description("Version: player, dm, both (default)")),
	), handoutHandlers.HandleGenerateHandouts())

	s.AddTool(mcp.NewTool("evaluate_consequences",
		mcp.WithDescription("Evaluate consequence rules against narrative state"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
	), consequenceHandlers.HandleEvaluateConsequences())

	s.AddTool(mcp.NewTool("generate_session_prep",
		mcp.WithDescription("Generate a DM prep sheet for the next session"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithNumber("session_num", mcp.Description("Session number (defaults to current+1)")),
		mcp.WithBoolean("with_scenarios", mcp.Description("Include encounter, loot, and NPC scenario recommendations"), mcp.DefaultBool(false)),
	), sessionPrepHandlers.HandleGenerateSessionPrep())

	s.AddTool(mcp.NewTool("generate_flowchart",
		mcp.WithDescription("Generate a campaign flowchart in Mermaid and detailed PNG (written to <campaign>/flowchart.png)"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("detail_level", mcp.Description("Detail level: overview, act, decision"), mcp.DefaultString("overview")),
	), flowchartHandlers.HandleGenerateFlowchart())

	// DM context tool
	s.AddTool(mcp.NewTool("dm_session_context",
		mcp.WithDescription("Aggregate all campaign data into a single JSON payload for the AI Dungeon Master"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithNumber("session_num", mcp.Description("Session number (defaults to current session)")),
		mcp.WithBoolean("include_prologue", mcp.Description("Include prologue in payload"), mcp.DefaultBool(true)),
		mcp.WithBoolean("include_pdf_text", mcp.Description("Extract and include text from compiled PDF if available"), mcp.DefaultBool(false)),
		mcp.WithBoolean("compression_enabled", mcp.Description("Compress older session summaries when the session log is long"), mcp.DefaultBool(false)),
		mcp.WithNumber("compression_threshold", mcp.Description("Session count above which compression applies (default 5)"), mcp.DefaultNumber(5)),
	), dmContextHandlers.HandleDMContext())

	// V3 tools
	s.AddTool(mcp.NewTool("grimorio_generate_tactics",
		mcp.WithDescription("Generate combat tactics for all monsters in an encounter"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("encounter_id", mcp.Required(), mcp.Description("Encounter ID")),
		mcp.WithString("area_id", mcp.Description("Area ID for environmental tactics")),
	), tacticsHandlers.HandleGenerateTactics())

	s.AddTool(mcp.NewTool("grimorio_get_tactics",
		mcp.WithDescription("Retrieve generated tactics for an encounter"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("encounter_id", mcp.Required(), mcp.Description("Encounter ID")),
	), tacticsHandlers.HandleGetTactics())

	s.AddTool(mcp.NewTool("grimorio_generate_xp_table",
		mcp.WithDescription("Generate a milestone XP table for a chapter"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithNumber("chapter_number", mcp.Required(), mcp.Description("Chapter number")),
		mcp.WithNumber("level_min", mcp.Description("Minimum level for this chapter"), mcp.DefaultNumber(1)),
		mcp.WithNumber("level_max", mcp.Description("Maximum level for this chapter"), mcp.DefaultNumber(5)),
	), milestoneHandlers.HandleGenerateXPTable())

	s.AddTool(mcp.NewTool("grimorio_track_party_progress",
		mcp.WithDescription("Track party progress and calculate current level from XP"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("party_id", mcp.Required(), mcp.Description("Party identifier")),
	), milestoneHandlers.HandleTrackPartyProgress())

	s.AddTool(mcp.NewTool("grimorio_generate_player_map",
		mcp.WithDescription("Generate a player-facing map variant with secrets redacted"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("dm_map_id", mcp.Required(), mcp.Description("DM map ID (source)")),
		mcp.WithString("area_id", mcp.Description("Area ID to associate the player map with")),
	), playerMapHandlers.HandleGeneratePlayerMap())

	s.AddTool(mcp.NewTool("grimorio_export_handout",
		mcp.WithDescription("Export a handout in the specified format"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("handout_id", mcp.Required(), mcp.Description("Handout ID")),
		mcp.WithString("format", mcp.Description("Export format (text, pdf)"), mcp.DefaultString("text")),
	), handoutV3Handlers.HandleExportHandout())

	// Visualization tools
	s.AddTool(mcp.NewTool("visualize_relationship_graph",
		mcp.WithDescription("Visualize the entity relationship graph for a campaign as an interactive D3.js force-directed graph"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
	), vizHandlers.HandleGenerateRelationshipGraph())

	s.AddTool(mcp.NewTool("faction_reputation_dashboard",
		mcp.WithDescription("Show a visual dashboard of all faction reputations with color-coded badges and trend sparklines"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
	), dashboardHandlers.HandleFactionDashboard())

	s.AddTool(mcp.NewTool("session_timeline",
		mcp.WithDescription("Show a vertical timeline of all recorded sessions with expandable key decisions"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
	), timelineHandlers.HandleSessionTimeline())

	// Fase 3 product feature tools
	s.AddTool(mcp.NewTool("campaign_health_dashboard",
		mcp.WithDescription("Compute and return campaign health scores (0-100) for OverallHealth, CanonCompleteness, NarrativeCoherence, FactionBalance, FormatCompliance, and HookCoverage"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
	), healthHandlers.HandleCampaignHealthDashboard())

	s.AddTool(mcp.NewTool("generate_treasure",
		mcp.WithDescription("Generate SRD-compliant treasure (individual or hoard)"),
		mcp.WithString("type", mcp.Description("Treasure type: individual or hoard"), mcp.DefaultString("individual")),
		mcp.WithNumber("cr", mcp.Description("Challenge Rating for individual treasure (0-30)"), mcp.DefaultNumber(1)),
		mcp.WithNumber("tier", mcp.Description("Treasure tier for hoards (1-4)"), mcp.DefaultNumber(1)),
	), treasureHandlers.HandleGenerateTreasure())

	s.AddTool(mcp.NewTool("export_campaign",
		mcp.WithDescription("Export campaign to PDF, Markdown, or EPUB"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("format", mcp.Description("Export format: pdf, markdown, epub"), mcp.DefaultString("pdf")),
		mcp.WithString("title", mcp.Description("Export title (defaults to campaign name)")),
	), exportHandlers.HandleExportCampaign())

	// Monster design engine tools (mde-004)
	s.AddTool(mcp.NewTool("validate_monster",
		mcp.WithDescription("Validate a monster (by name from a campaign, or by raw markdown) and return a ValidationResult"),
		mcp.WithString("monster_name", mcp.Description("Name of a monster in the campaign bestiary (optional if markdown is provided)")),
		mcp.WithString("markdown", mcp.Description("Raw markdown stat block to validate (optional if monster_name is provided)")),
		mcp.WithString("campaign", mcp.Description("Campaign ID (required if monster_name is provided)")),
	), monsterValidationHandlers.HandleValidateMonster())

	s.AddTool(mcp.NewTool("suggest_monster_cr",
		mcp.WithDescription("Given a target CR and an optional concept, return a Monster skeleton (as markdown or JSON)"),
		mcp.WithNumber("target_cr", mcp.Required(), mcp.Description("Target CR (0-30, including sub-integers 0.125, 0.25, 0.5)")),
		mcp.WithString("concept", mcp.Description("Optional concept (e.g. 'fire-breathing dragon')")),
		mcp.WithString("output", mcp.Description("Output format: markdown, json (default: markdown)")),
	), monsterValidationHandlers.HandleSuggestMonsterCR())

	s.AddTool(mcp.NewTool("audit_monster_cr",
		mcp.WithDescription("Audit an entire campaign's bestiary and return a summary + per-monster validation"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign ID")),
	), monsterValidationHandlers.HandleAuditMonsterCR())

	// Consolidation tools — cross-file consistency engine
	s.AddTool(mcp.NewTool("consolidate_campaign",
		mcp.WithDescription("Run the full consolidation engine: detect entity, lore, stat-block, event, file, and map drift; apply safe fixes; return a ConsolidationReport."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithBoolean("auto_fix", mcp.Description("Apply safe fixes automatically (default: false)"), mcp.DefaultBool(false)),
		mcp.WithNumber("similarity_threshold", mcp.Description("Entity merge threshold (0.0-1.0, default 0.85)"), mcp.DefaultNumber(0.85)),
		mcp.WithString("backup_dir", mcp.Description("Override backup directory (must be outside the campaign tree; default: .consolidation-backups/<campaign>/<timestamp> under the campaigns root)")),
	), consolidationHandlers.HandleConsolidateCampaign())

	s.AddTool(mcp.NewTool("detect_inconsistencies",
		mcp.WithDescription("Read-only drift detection across all campaign markdown files. Returns a ConsolidationReport without mutating files."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
	), consolidationHandlers.HandleDetectInconsistencies())

	s.AddTool(mcp.NewTool("resolve_ambiguity",
		mcp.WithDescription("Resolve a specific AmbiguityQuestion by ID with a user/agent decision."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
		mcp.WithString("question_id", mcp.Required(), mcp.Description("AmbiguityQuestion.ID from a prior detect_inconsistencies or consolidate_campaign report")),
		mcp.WithString("decision", mcp.Required(), mcp.Description("Resolution: one of the question's Options")),
	), consolidationHandlers.HandleResolveAmbiguity())

	s.AddTool(mcp.NewTool("regenerate_index",
		mcp.WithDescription("Generate or refresh INDEX.md with breadcrumbs and verified links to every source file in the campaign."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
	), consolidationHandlers.HandleRegenerateIndex())

	s.AddTool(mcp.NewTool("verify_campaign_freshness",
		mcp.WithDescription("Compare campaign.md and INDEX.md against source files and report whether they are stale."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign name (kebab-case)")),
	), consolidationHandlers.HandleVerifyCampaignFreshness())

	// TTS tools
	s.AddTool(mcp.NewTool("set_dm_mode",
		mcp.WithDescription("Set the DM output mode to written or TTS"),
		mcp.WithString("mode", mcp.Required(), mcp.Description("Mode: written or tts")),
	), ttsHandlers.HandleSetDMMode())

	s.AddTool(mcp.NewTool("assign_npc_voice",
		mcp.WithDescription("Assign a voice prompt to an NPC for consistent TTS dialogue"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name")),
		mcp.WithString("npc_name", mcp.Required(), mcp.Description("NPC name")),
		mcp.WithString("voice_prompt", mcp.Required(), mcp.Description("Voice description prompt")),
	), ttsHandlers.HandleAssignNPCVoice())

	s.AddTool(mcp.NewTool("tts_control",
		mcp.WithDescription("Control TTS playback (skip, stop, pause, resume)"),
		mcp.WithString("action", mcp.Required(), mcp.Description("Action: skip, stop, pause, resume")),
	), ttsHandlers.HandleTTSControl())

	s.AddTool(mcp.NewTool("list_tts_voices",
		mcp.WithDescription("List assigned NPC voices for a campaign"),
		mcp.WithString("campaign_id", mcp.Required(), mcp.Description("Campaign name")),
	), ttsHandlers.HandleListTTSVoices())

	s.AddTool(mcp.NewTool("get_tts_status",
		mcp.WithDescription("Get current TTS system status"),
	), ttsHandlers.HandleGetTTSStatus())

	s.AddTool(mcp.NewTool("tts_speak",
		mcp.WithDescription("Speak text aloud using Piper TTS. Displays the text on screen AND narrates it via voice. Use after generating narrative text to have it spoken."),
		mcp.WithString("text", mcp.Required(), mcp.Description("Text to speak aloud (e.g., narrative description, NPC dialogue)")),
	), ttsHandlers.HandleTTSSpeak())

	// ------------------------------------------------------------------
	// Lore-aware character creation
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("create_character_lore",
		mcp.WithDescription("Create a full player character with lore (hooks, secrets, goals, backstory), NPC relationships and integrate it into the campaign canon and journal."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("class", mcp.Required(), mcp.Description("Class (guerrero, mago, clerigo, ...)")),
		mcp.WithString("race", mcp.Description("Race")),
		mcp.WithNumber("level", mcp.Description("Starting level (default 1)")),
		mcp.WithString("background", mcp.Description("Background")),
		mcp.WithString("background_id", mcp.Description("Campaign background ID (from list_backgrounds); applies its skills, feature, equipment, hook, secret and NPC tie")),
		mcp.WithString("alignment", mcp.Description("Alignment")),
		mcp.WithString("player_name", mcp.Description("Player name")),
		mcp.WithString("concept", mcp.Description("One-line character concept")),
		mcp.WithString("backstory", mcp.Description("Backstory text woven into the sheet and canon")),
		mcp.WithString("hook", mcp.Description("Extra plot hook (prepended to generated hooks)")),
		mcp.WithString("secret", mcp.Description("Extra secret (DM-only, prepended to generated secrets)")),
		mcp.WithString("goal", mcp.Description("Extra goal (prepended to generated goals)")),
		mcp.WithString("subclass", mcp.Description("Optional subclass (SRD archetype, e.g. School of Evocation)")),
		mcp.WithArray("relationships", mcp.Description("Optional NPC relationships: [{npc, type, strength, notes}]")),
	), charLoreHandlers.HandleCreateCharacterLore())

	// ------------------------------------------------------------------
	// Campaign backgrounds & playable prologue
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("generate_backgrounds",
		mcp.WithDescription("Deterministically generate light campaign-specific backgrounds bound to canon (NPC contact, location, threat) with a prologue kit. Replaces the stored backgrounds.json unless regenerate is false and backgrounds already exist."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("language", mcp.Description("Language: en (default) or es")),
		mcp.WithNumber("count", mcp.Description("How many backgrounds to generate (default 6, max 6)")),
		mcp.WithBoolean("regenerate", mcp.Description("Rebuild even when backgrounds already exist")),
	), backgroundHandlers.HandleGenerateBackgrounds())

	s.AddTool(mcp.NewTool("save_backgrounds",
		mcp.WithDescription("Save or merge DM-authored light campaign backgrounds (id, name, pitch, description, skills, tools, languages, equipment, equipment_pack with weight/container, feature, trait/ideal/bond/flaw, hook, secret, npc, location, art_prompt, handout, prologue). Validation failures return the issue."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithArray("backgrounds", mcp.Required(), mcp.Description("Array of background objects")),
		mcp.WithBoolean("replace", mcp.Description("Replace the whole collection instead of merging by ID")),
		mcp.WithBoolean("dry_run", mcp.Description("Validate and preview without writing backgrounds.json")),
	), backgroundHandlers.HandleSaveBackgrounds())

	s.AddTool(mcp.NewTool("background_handout",
		mcp.WithDescription("Return (and by default write) the player-facing handout for a campaign background under handouts/background-<id>.md, plus its artwork prompt."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("background_id", mcp.Required(), mcp.Description("Background ID")),
		mcp.WithBoolean("write", mcp.Description("Write the handout file (default true); false previews only")),
	), backgroundHandlers.HandleBackgroundHandout())

	s.AddTool(mcp.NewTool("export_character_sheet",
		mcp.WithDescription("Export a character sheet markdown (and optionally a standalone PDF) including the selected campaign background details, weight/container inventory and prologue traits. Markdown is written under characters/ so the campaign PDF includes it."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("format", mcp.Description("md (default), pdf or both")),
	), characterSheetHandlers.HandleExportCharacterSheet())

	s.AddTool(mcp.NewTool("list_backgrounds",
		mcp.WithDescription("List the campaign's light backgrounds as a compact pick list (id, name, pitch, skills, npc, location) for character creation."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithBoolean("brief", mcp.Description("Return compact pick-list entries (default true); false returns full objects")),
	), backgroundHandlers.HandleListBackgrounds())

	s.AddTool(mcp.NewTool("get_background",
		mcp.WithDescription("Get one campaign background with its full prologue kit and mechanics."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("background_id", mcp.Required(), mcp.Description("Background ID")),
		mcp.WithBoolean("player", mcp.Description("Strip DM-only secret when true")),
	), backgroundHandlers.HandleGetBackground())

	s.AddTool(mcp.NewTool("prologue_start",
		mcp.WithDescription("Start (or resume) a playable, roleplayable prologue run for one or more characters (shared table timeline), derived from the selected campaign backgrounds. Idempotent while active; pass restart=true to rebuild."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("character", mcp.Description("Character name (single-character run)")),
		mcp.WithArray("characters", mcp.Description("Character names for a shared multi-character prologue run")),
		mcp.WithString("background_id", mcp.Description("Campaign background ID (single-character run; defaults to the character's background_id)")),
		mcp.WithBoolean("restart", mcp.Description("Discard and rebuild an existing run")),
	), playablePrologueHandlers.HandlePrologueStart())

	s.AddTool(mcp.NewTool("prologue_get",
		mcp.WithDescription("Read the current playable prologue run and its active beat kit (scene, prompt, NPC, stakes, suggested check, DM notes)."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), playablePrologueHandlers.HandlePrologueGet())

	s.AddTool(mcp.NewTool("prologue_respond",
		mcp.WithDescription("Record the player's in-character action for the active prologue beat and journal it (does not advance the beat)."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("player_text", mcp.Required(), mcp.Description("What the player said or did, in character")),
		mcp.WithString("outcome", mcp.Description("Optional mechanical or narrative outcome for this action")),
		mcp.WithString("character", mcp.Description("Optional character who acted (multi-character prologue)")),
	), playablePrologueHandlers.HandlePrologueRespond())

	s.AddTool(mcp.NewTool("prologue_advance",
		mcp.WithDescription("Close the active prologue beat and return the next one. When all beats are done the run becomes ready for prologue_finish."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("notes", mcp.Description("Optional outcome notes appended to the beat")),
	), playablePrologueHandlers.HandlePrologueAdvance())

	s.AddTool(mcp.NewTool("prologue_finish",
		mcp.WithDescription("Finish the playable prologue: record player decisions, set the handoff location, and open session 1 at chapter 1."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("summary", mcp.Description("Short recap of what happened in the prologue")),
		mcp.WithArray("decisions", mcp.Description("Key decisions made during the prologue (strings)")),
		mcp.WithString("location", mcp.Description("Handoff location for chapter 1 (defaults to the last beat location)")),
		mcp.WithBoolean("force", mcp.Description("Finish even with pending beats")),
	), playablePrologueHandlers.HandlePrologueFinish())

	// ------------------------------------------------------------------
	// Live-play tools: dice & resolution
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("dice_roll",
		mcp.WithDescription("Roll dice with the server RNG (e.g. 2d6+3, 4d6kh3, 1d20 with advantage). Returns an auditable breakdown and journals the roll when campaign is provided."),
		mcp.WithString("expression", mcp.Required(), mcp.Description("Dice expression, e.g. 1d20+5, 2d6+3, 4d6kh3")),
		mcp.WithBoolean("advantage", mcp.Description("Roll 2d20 and keep the highest (single d20 terms)")),
		mcp.WithBoolean("disadvantage", mcp.Description("Roll 2d20 and keep the lowest (single d20 terms)")),
		mcp.WithString("campaign", mcp.Description("Campaign id to journal the roll under")),
		mcp.WithString("reason", mcp.Description("Why the roll is made (e.g. stealth, attack)")),
		mcp.WithString("actor", mcp.Description("Who rolled")),
		mcp.WithString("visibility", mcp.Description("dm or player")),
		mcp.WithNumber("seed", mcp.Description("Optional deterministic seed (tests/replay only)")),
	), playHandlers.HandleDiceRoll())

	s.AddTool(mcp.NewTool("roll_history",
		mcp.WithDescription("List journaled dice rolls and their results"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("actor", mcp.Description("Filter by actor")),
		mcp.WithString("visibility", mcp.Description("dm, player or all")),
		mcp.WithString("contains", mcp.Description("Free-text filter")),
		mcp.WithNumber("since_seq", mcp.Description("Only events after this journal sequence")),
		mcp.WithNumber("session_num", mcp.Description("Filter by session")),
		mcp.WithNumber("limit", mcp.Description("Max events (last N)")),
	), playHandlers.HandleRollHistory())

	s.AddTool(mcp.NewTool("check_resolve",
		mcp.WithDescription("Resolve an ability or skill check against a DC using the character sheet modifiers and server dice"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("actor", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("skill", mcp.Description("Skill key, e.g. stealth, perception, athletics")),
		mcp.WithString("ability", mcp.Description("Ability key (str, dex, con, int, wis, cha) when not using a skill")),
		mcp.WithBoolean("proficient", mcp.Description("Add proficiency bonus (ability checks)")),
		mcp.WithNumber("dc", mcp.Required(), mcp.Description("Difficulty class")),
		mcp.WithBoolean("advantage", mcp.Description("Roll with advantage")),
		mcp.WithBoolean("disadvantage", mcp.Description("Roll with disadvantage")),
		mcp.WithBoolean("inspiration", mcp.Description("Spend the character's inspiration for advantage (SRD 5e)")),
		mcp.WithString("visibility", mcp.Description("dm or player")),
		mcp.WithNumber("seed", mcp.Description("Optional deterministic seed")),
	), playHandlers.HandleCheckResolve())

	s.AddTool(mcp.NewTool("attack_resolve",
		mcp.WithDescription("Resolve an attack roll against target AC and roll damage on a hit (crit doubles dice). Optionally applies damage to the active combat."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("attacker", mcp.Required(), mcp.Description("Attacker character name")),
		mcp.WithString("target", mcp.Required(), mcp.Description("Target name (combatant or character)")),
		mcp.WithNumber("ac", mcp.Description("Target AC (auto-detected from combat/character when omitted)")),
		mcp.WithString("ability", mcp.Description("Attack ability: str or dex (defaults to the higher)")),
		mcp.WithString("damage_expr", mcp.Description("Damage dice expression, e.g. 1d8+3 (default 1d8 + ability mod)")),
		mcp.WithString("damage_type", mcp.Description("Damage type for resistance/notes")),
		mcp.WithBoolean("advantage", mcp.Description("Roll with advantage")),
		mcp.WithBoolean("disadvantage", mcp.Description("Roll with disadvantage")),
		mcp.WithBoolean("apply", mcp.Description("Apply damage to the active combat target")),
		mcp.WithBoolean("resolve_concentration", mcp.Description("Roll concentration save for a damaged PC")),
		mcp.WithBoolean("inspiration", mcp.Description("Spend the attacker's inspiration for advantage (SRD 5e)")),
		mcp.WithBoolean("melee", mcp.Description("Melee attack (enables auto-crit vs paralyzed/unconscious)")),
		mcp.WithString("cover", mcp.Description("Target cover: none, half (+2 AC), three_quarters (+5 AC) or total (no hit)")),
		mcp.WithBoolean("flanking", mcp.Description("Attacker has flanking advantage")),
		mcp.WithString("visibility", mcp.Description("dm or player")),
		mcp.WithNumber("seed", mcp.Description("Optional deterministic seed")),
	), playHandlers.HandleAttackResolve())

	s.AddTool(mcp.NewTool("save_resolve",
		mcp.WithDescription("Roll a saving throw for one or more targets against a DC"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("ability", mcp.Required(), mcp.Description("Saving throw ability: str, dex, con, int, wis, cha")),
		mcp.WithNumber("dc", mcp.Required(), mcp.Description("Difficulty class")),
		mcp.WithArray("targets", mcp.Required(), mcp.Description("Character names making the save")),
		mcp.WithBoolean("advantage", mcp.Description("Roll with advantage")),
		mcp.WithBoolean("disadvantage", mcp.Description("Roll with disadvantage")),
		mcp.WithBoolean("inspiration", mcp.Description("Each target with inspiration spends it for advantage on this save (SRD 5e)")),
		mcp.WithString("visibility", mcp.Description("dm or player")),
		mcp.WithNumber("seed", mcp.Description("Optional deterministic seed")),
	), playHandlers.HandleSaveResolve())

	// ------------------------------------------------------------------
	// Live state & journal
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("live_state_get",
		mcp.WithDescription("Get the live session state (scene, clocks, combat, revision)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), playHandlers.HandleLiveStateGet())

	s.AddTool(mcp.NewTool("live_state_patch",
		mcp.WithDescription("Update live session state fields (session number, scene, focus, clocks, game_mode)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithNumber("session_num", mcp.Description("Current session number")),
		mcp.WithString("scene_id", mcp.Description("Scene identifier")),
		mcp.WithString("location", mcp.Description("Current location")),
		mcp.WithString("time", mcp.Description("In-world time")),
		mcp.WithString("lighting", mcp.Description("Lighting description")),
		mcp.WithString("goal", mcp.Description("Current scene goal")),
		mcp.WithString("focus", mcp.Description("Who/what the scene is about")),
		mcp.WithString("game_mode", mcp.Description("Session game mode: tactical (3-5 combats) or narrative (1-2 combats)")),
		mcp.WithString("clock_name", mcp.Description("Clock to upsert")),
		mcp.WithNumber("clock_value", mcp.Description("Clock value")),
		mcp.WithNumber("clock_max", mcp.Description("Clock maximum")),
	), playHandlers.HandleLiveStatePatch())

	s.AddTool(mcp.NewTool("journal_append",
		mcp.WithDescription("Append an event to the campaign journal. For kind=scene/narration/scene_narration runs scene_check before saving (blocks on canon/dead/quest drift); for kind=dialogue/npc_dialogue/roleplay with npc runs npc_dialogue_check; rumor/public_event/clue_revealed diffuse to matching NPC knowledge when configured."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("kind", mcp.Required(), mcp.Description("Event kind, e.g. scene, note, decision, dialogue, npc_dialogue, rumor, public_event")),
		mcp.WithString("text", mcp.Description("Event text")),
		mcp.WithString("actor", mcp.Description("Actor")),
		mcp.WithString("npc", mcp.Description("Optional NPC id/name; enables NPC dialogue validation for dialogue kinds")),
		mcp.WithString("visibility", mcp.Description("dm or player")),
		mcp.WithNumber("session_num", mcp.Description("Session number")),
		mcp.WithArray("refs", mcp.Description("Referenced entity/clue ids")),
	), playHandlers.HandleJournalAppend())

	s.AddTool(mcp.NewTool("journal_query",
		mcp.WithDescription("Query journal events by kind, actor, visibility, session or free text"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("kind", mcp.Description("Event kind")),
		mcp.WithString("actor", mcp.Description("Actor")),
		mcp.WithString("visibility", mcp.Description("dm, player or all")),
		mcp.WithString("contains", mcp.Description("Free-text filter")),
		mcp.WithNumber("since_seq", mcp.Description("Only events after this sequence")),
		mcp.WithNumber("session_num", mcp.Description("Session number")),
		mcp.WithNumber("limit", mcp.Description("Max events")),
	), playHandlers.HandleJournalQuery())

	// ------------------------------------------------------------------
	// Character sheet maintenance
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("sheet_get",
		mcp.WithDescription("Get a character's full living sheet and validation issues"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
	), playHandlers.HandleSheetGet())

	s.AddTool(mcp.NewTool("sheet_list",
		mcp.WithDescription("List party members with HP, AC, conditions and XP"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), playHandlers.HandleSheetList())

	s.AddTool(mcp.NewTool("sheet_validate",
		mcp.WithDescription("Validate a character sheet against 5e rules"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
	), playHandlers.HandleSheetValidate())

	s.AddTool(mcp.NewTool("sheet_update",
		mcp.WithDescription("Update character sheet fields (identity, HP, AC, stats, XP, status)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("race", mcp.Description("Race")),
		mcp.WithString("class", mcp.Description("Class")),
		mcp.WithNumber("level", mcp.Description("Level 1-20")),
		mcp.WithString("background", mcp.Description("Background")),
		mcp.WithString("alignment", mcp.Description("Alignment")),
		mcp.WithNumber("ac", mcp.Description("Armor class")),
		mcp.WithString("status", mcp.Description("alive, dead, missing, retired")),
		mcp.WithNumber("xp", mcp.Description("XP total")),
		mcp.WithString("concentration", mcp.Description("Spell currently concentrated on")),
		mcp.WithObject("stats", mcp.Description("Ability scores object {str,dex,con,int,wis,cha}")),
		mcp.WithObject("hp", mcp.Description("HP object {current,maximum,temporary}")),
	), playHandlers.HandleSheetUpdate())

	s.AddTool(mcp.NewTool("sheet_damage",
		mcp.WithDescription("Apply damage to a character (temp HP, unconscious at 0, concentration checks)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithNumber("amount", mcp.Required(), mcp.Description("Damage amount")),
		mcp.WithString("damage_type", mcp.Description("Damage type")),
		mcp.WithBoolean("resolve_concentration", mcp.Description("Roll the concentration save automatically")),
	), playHandlers.HandleSheetDamage())

	s.AddTool(mcp.NewTool("sheet_heal",
		mcp.WithDescription("Heal a character up to max HP"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithNumber("amount", mcp.Required(), mcp.Description("Heal amount")),
	), playHandlers.HandleSheetHeal())

	s.AddTool(mcp.NewTool("sheet_condition_add",
		mcp.WithDescription("Add a condition to a character (optional duration in rounds)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("condition", mcp.Required(), mcp.Description("Condition name")),
		mcp.WithString("source", mcp.Description("Condition source")),
		mcp.WithNumber("rounds", mcp.Description("Duration in rounds (0 = until removed)")),
	), playHandlers.HandleSheetCondition(false))

	s.AddTool(mcp.NewTool("sheet_condition_remove",
		mcp.WithDescription("Remove a condition from a character"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("condition", mcp.Required(), mcp.Description("Condition name")),
	), playHandlers.HandleSheetCondition(true))

	s.AddTool(mcp.NewTool("sheet_exhaustion_set",
		mcp.WithDescription("Set or adjust exhaustion level (0-6)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithNumber("level", mcp.Description("Absolute exhaustion level 0-6")),
		mcp.WithNumber("delta", mcp.Description("Adjust exhaustion by delta")),
	), playHandlers.HandleSheetExhaustion())

	s.AddTool(mcp.NewTool("sheet_rest",
		mcp.WithDescription("Take a short or long rest (hit dice, slots, features, exhaustion)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("kind", mcp.Required(), mcp.Description("short or long")),
		mcp.WithNumber("hit_dice_spent", mcp.Description("Hit dice to spend on a short rest")),
	), playHandlers.HandleSheetRest())

	s.AddTool(mcp.NewTool("sheet_level_up",
		mcp.WithDescription("Level up a character: grants HP, class features, spell slots, cantrips, spells and ASI tracking"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithNumber("target_level", mcp.Description("Target level (defaults to current + 1)")),
		mcp.WithObject("ability_improvements", mcp.Description("ASI allocation, e.g. {str:2} (up to 2 points)")),
	), playHandlers.HandleSheetLevelUp())

	s.AddTool(mcp.NewTool("xp_award",
		mcp.WithDescription("Award XP to one character or the whole party; optionally auto-level"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Description("Character name (omit for whole party)")),
		mcp.WithArray("names", mcp.Description("Optional subset of character names")),
		mcp.WithNumber("amount", mcp.Required(), mcp.Description("XP amount")),
		mcp.WithBoolean("auto_level", mcp.Description("Automatically level up when thresholds are crossed (default true)")),
	), playHandlers.HandleXPAward())

	s.AddTool(mcp.NewTool("inventory_add",
		mcp.WithDescription("Add an item to a character inventory"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("item", mcp.Required(), mcp.Description("Item name")),
		mcp.WithNumber("quantity", mcp.Description("Quantity (default 1)")),
		mcp.WithString("type", mcp.Description("weapon, armor, consumable, misc")),
		mcp.WithString("description", mcp.Description("Item description")),
	), playHandlers.HandleInventory("add"))

	s.AddTool(mcp.NewTool("inventory_remove",
		mcp.WithDescription("Remove an item (or quantity) from a character inventory"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("item", mcp.Required(), mcp.Description("Item name")),
		mcp.WithNumber("quantity", mcp.Description("Quantity (default 1)")),
	), playHandlers.HandleInventory("remove"))

	s.AddTool(mcp.NewTool("inventory_transfer",
		mcp.WithDescription("Transfer items between characters"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("From character")),
		mcp.WithString("to", mcp.Required(), mcp.Description("To character")),
		mcp.WithString("item", mcp.Required(), mcp.Description("Item name")),
		mcp.WithNumber("quantity", mcp.Description("Quantity (default 1)")),
	), playHandlers.HandleInventory("transfer"))

	s.AddTool(mcp.NewTool("inventory_equip",
		mcp.WithDescription("Equip or unequip an inventory item"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("item", mcp.Required(), mcp.Description("Item name")),
		mcp.WithBoolean("equipped", mcp.Description("Equipped state (default true)")),
	), playHandlers.HandleInventory("equip"))

	s.AddTool(mcp.NewTool("inventory_attune",
		mcp.WithDescription("Attune or break attunement with an item (max 3 attuned)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("item", mcp.Required(), mcp.Description("Item name")),
		mcp.WithBoolean("attuned", mcp.Description("Attuned state (default true)")),
	), playHandlers.HandleInventory("attune"))

	s.AddTool(mcp.NewTool("currency_apply",
		mcp.WithDescription("Apply a coin delta (cp/sp/ep/gp/pp) to a character"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithNumber("cp", mcp.Description("Copper delta")),
		mcp.WithNumber("sp", mcp.Description("Silver delta")),
		mcp.WithNumber("ep", mcp.Description("Electrum delta")),
		mcp.WithNumber("gp", mcp.Description("Gold delta")),
		mcp.WithNumber("pp", mcp.Description("Platinum delta")),
	), playHandlers.HandleCurrencyApply())

	s.AddTool(mcp.NewTool("spell_slot_use",
		mcp.WithDescription("Consume a spell slot at a given spell level"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithNumber("spell_level", mcp.Required(), mcp.Description("Spell level 1-9")),
		mcp.WithBoolean("pact", mcp.Description("Use pact magic slots (warlock)")),
	), playHandlers.HandleSpellSlot(false))

	s.AddTool(mcp.NewTool("spell_slot_restore",
		mcp.WithDescription("Restore a used spell slot at a given spell level"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithNumber("spell_level", mcp.Required(), mcp.Description("Spell level 1-9")),
		mcp.WithBoolean("pact", mcp.Description("Pact magic slots")),
	), playHandlers.HandleSpellSlot(true))

	s.AddTool(mcp.NewTool("feature_use",
		mcp.WithDescription("Spend one use of a limited-use character feature (Rage, Second Wind, etc.)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("feature", mcp.Required(), mcp.Description("Feature name")),
	), playHandlers.HandleFeatureUse())

	// ------------------------------------------------------------------
	// Combat runtime
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("combat_start",
		mcp.WithDescription("Start a combat encounter: rolls initiative and tracks round/turn order. PCs are loaded from their sheets."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithArray("combatants", mcp.Required(), mcp.Description("Array of {name, kind: pc|npc|monster, ref?, hp?, hp_max?, ac?, init_mod?, initiative?, conditions?, resistances?, vulnerabilities?, immunities?, surprised?, notes?}")),
		mcp.WithArray("surprised", mcp.Description("Combatant names that are surprised on round 1 (skip their first turn)")),
		mcp.WithBoolean("overwrite", mcp.Description("Replace an active combat")),
	), playHandlers.HandleCombatStart())

	s.AddTool(mcp.NewTool("combat_turn_next",
		mcp.WithDescription("Advance to the next combatant (rolls the round over at the end)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), playHandlers.HandleCombatTurnNext())

	s.AddTool(mcp.NewTool("combat_damage",
		mcp.WithDescription("Apply damage to a combatant; PC sheets are synced automatically"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("target", mcp.Required(), mcp.Description("Combatant name or id")),
		mcp.WithNumber("amount", mcp.Required(), mcp.Description("Damage amount")),
		mcp.WithString("damage_type", mcp.Description("Damage type")),
		mcp.WithBoolean("resolve_concentration", mcp.Description("Roll concentration save for PCs")),
	), playHandlers.HandleCombatDamage())

	s.AddTool(mcp.NewTool("combat_heal",
		mcp.WithDescription("Heal a combatant"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("target", mcp.Required(), mcp.Description("Combatant name or id")),
		mcp.WithNumber("amount", mcp.Required(), mcp.Description("Heal amount")),
	), playHandlers.HandleCombatHeal())

	s.AddTool(mcp.NewTool("combat_condition_add",
		mcp.WithDescription("Add a condition to a combatant (optional duration in rounds; expires on round rollover)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("target", mcp.Required(), mcp.Description("Combatant name or id")),
		mcp.WithString("condition", mcp.Required(), mcp.Description("Condition name")),
		mcp.WithNumber("rounds", mcp.Description("Duration in rounds (0 = until removed)")),
	), playHandlers.HandleCombatCondition(false))

	s.AddTool(mcp.NewTool("combat_condition_remove",
		mcp.WithDescription("Remove a condition from a combatant"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("target", mcp.Required(), mcp.Description("Combatant name or id")),
		mcp.WithString("condition", mcp.Required(), mcp.Description("Condition name")),
	), playHandlers.HandleCombatCondition(true))

	s.AddTool(mcp.NewTool("combat_status",
		mcp.WithDescription("Get combat status with initiative order, difficulty/balance and combatant details. Use player=true to hide exact enemy HP/AC (qualitative bands)."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithBoolean("player", mcp.Description("Player-facing view: hide exact enemy HP/AC")),
	), playHandlers.HandleCombatStatus())

	s.AddTool(mcp.NewTool("combat_brief",
		mcp.WithDescription("Full combat briefing: initiative order, all combatants, current turn options (PC weapon attacks, spell slots, features; monster actions/traits), reminders and recent events. player=true hides exact enemy HP/AC and internal notes."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithBoolean("player", mcp.Description("Player-facing view (default false: DM view)")),
	), playHandlers.HandleCombatBrief())

	s.AddTool(mcp.NewTool("combat_multiattack",
		mcp.WithDescription("Resolve multiple attacks (Extra Attack / monster Multiattack) with conditions, crits and damage application"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("attacker", mcp.Required(), mcp.Description("Attacker name")),
		mcp.WithString("target", mcp.Required(), mcp.Description("Target name")),
		mcp.WithNumber("attacks", mcp.Description("Number of attacks (default 2)")),
		mcp.WithNumber("attack_bonus", mcp.Description("Override attack bonus (monsters)")),
		mcp.WithString("damage_expr", mcp.Description("Damage dice expression")),
		mcp.WithString("damage_type", mcp.Description("Damage type")),
		mcp.WithNumber("ac", mcp.Description("Target AC override")),
		mcp.WithBoolean("advantage", mcp.Description("Advantage")),
		mcp.WithBoolean("disadvantage", mcp.Description("Disadvantage")),
		mcp.WithBoolean("apply", mcp.Description("Apply damage (default true)")),
		mcp.WithBoolean("melee", mcp.Description("Melee attacks (default true)")),
	), playHandlers.HandleCombatMultiattack())

	s.AddTool(mcp.NewTool("combat_opportunity_attack",
		mcp.WithDescription("Resolve an opportunity attack reaction (melee) and mark the attacker's reaction as used until its next turn"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("attacker", mcp.Required(), mcp.Description("Attacker name (must have its reaction available)")),
		mcp.WithString("target", mcp.Required(), mcp.Description("Target name")),
		mcp.WithString("damage_expr", mcp.Description("Damage dice expression")),
		mcp.WithString("damage_type", mcp.Description("Damage type")),
		mcp.WithNumber("ac", mcp.Description("Target AC override")),
		mcp.WithBoolean("apply", mcp.Description("Apply damage (default true)")),
		mcp.WithBoolean("melee", mcp.Description("Melee attack (default true)")),
	), playHandlers.HandleCombatOpportunityAttack())

	s.AddTool(mcp.NewTool("combat_end",
		mcp.WithDescription("End combat: awards XP (optionally auto-levels), reports loot and clears combat state"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("outcome", mcp.Description("victory, defeat, retreat, other")),
		mcp.WithNumber("xp", mcp.Description("XP to award to PCs")),
		mcp.WithBoolean("auto_level", mcp.Description("Auto-level PCs when thresholds are reached (default true)")),
		mcp.WithArray("loot", mcp.Description("Loot found (string list)")),
	), playHandlers.HandleCombatEnd())

	// ------------------------------------------------------------------
	// Lore, decisions, NPC state & relationships
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("lore_lookup",
		mcp.WithDescription("Search canon facts/entities, clues, quests, dead NPCs and the journal"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("query", mcp.Required(), mcp.Description("What to look up")),
		mcp.WithNumber("limit", mcp.Description("Max results (default 10)")),
	), playHandlers.HandleLoreLookup())

	s.AddTool(mcp.NewTool("lore_reindex",
		mcp.WithDescription("Rebuild the local lore index over campaign markdown (chapters, NPCs, quests, bestiary, lore...) for lore_lookup"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), playHandlers.HandleLoreReindex())

	s.AddTool(mcp.NewTool("reveal_clue",
		mcp.WithDescription("Record that a clue has been revealed to the party"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("clue_id", mcp.Required(), mcp.Description("Clue id")),
		mcp.WithString("description", mcp.Description("Clue description")),
		mcp.WithString("source_act", mcp.Description("Source act")),
		mcp.WithBoolean("critical", mcp.Description("Critical clue")),
	), playHandlers.HandleRevealClue())

	s.AddTool(mcp.NewTool("record_decision",
		mcp.WithDescription("Append a key decision to the current session ledger immediately"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("description", mcp.Required(), mcp.Description("What was decided")),
		mcp.WithString("choice", mcp.Description("Choice made")),
		mcp.WithString("decision_id", mcp.Description("Stable decision id")),
		mcp.WithString("scope", mcp.Description("Impact scope: session, chapter, campaign")),
		mcp.WithString("visibility", mcp.Description("dm or player")),
	), playHandlers.HandleRecordDecision())

	s.AddTool(mcp.NewTool("record_entity_change",
		mcp.WithDescription("Record an entity state change (dead, missing, transformed, alive) in narrative state and canon"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("entity_id", mcp.Required(), mcp.Description("Canon entity id")),
		mcp.WithString("name", mcp.Description("Entity display name")),
		mcp.WithString("change", mcp.Required(), mcp.Description("dead | missing | transformed | alive")),
		mcp.WithString("details", mcp.Description("Cause/context")),
		mcp.WithNumber("session", mcp.Description("Session number")),
	), playHandlers.HandleRecordEntityChange())

	s.AddTool(mcp.NewTool("canon_check",
		mcp.WithDescription("Check a claim against dead entities and canon to catch contradictions before narrating"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("claim", mcp.Required(), mcp.Description("Claim or narration excerpt to verify")),
	), playHandlers.HandleCanonCheck())

	s.AddTool(mcp.NewTool("recap",
		mcp.WithDescription("Build a previously-on recap from session log and decisions"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithNumber("sessions", mcp.Description("How many recent sessions (default 1)")),
	), playHandlers.HandleRecap())

	s.AddTool(mcp.NewTool("npc_get",
		mcp.WithDescription("Get an NPC profile, canonical state, permanent death record and PC relationships"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("npc", mcp.Required(), mcp.Description("NPC id or name")),
	), playHandlers.HandleNpcGet())

	s.AddTool(mcp.NewTool("npc_list",
		mcp.WithDescription("List NPCs with canonical state and permanent death flag"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("filter", mcp.Description("Optional name/role filter")),
	), playHandlers.HandleNpcList())

	s.AddTool(mcp.NewTool("npc_set_state",
		mcp.WithDescription("Set an NPC's canonical state. Death is permanent: reviving requires force=true."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("npc", mcp.Required(), mcp.Description("NPC id or name")),
		mcp.WithString("status", mcp.Required(), mcp.Description("alive | dead | missing | transformed")),
		mcp.WithString("reason", mcp.Description("Cause/context")),
		mcp.WithBoolean("force", mcp.Description("Override permanent death")),
	), playHandlers.HandleNpcSetState())

	s.AddTool(mcp.NewTool("relationship_update",
		mcp.WithDescription("Create or update a PC↔NPC relationship (friend, romance, rival, ally, enemy, mentor, family...). Strength is clamped -10..10."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("character", mcp.Required(), mcp.Description("PC name")),
		mcp.WithString("npc", mcp.Required(), mcp.Description("NPC id or name")),
		mcp.WithString("type", mcp.Description("ally | friend | romance | rival | enemy | mentor | student | family | neutral | complicated")),
		mcp.WithNumber("delta", mcp.Description("Strength delta (-10..10)")),
		mcp.WithString("notes", mcp.Description("Relationship notes")),
	), playHandlers.HandleRelationshipUpdate())

	s.AddTool(mcp.NewTool("relationship_list",
		mcp.WithDescription("List PC↔NPC relationships"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("character", mcp.Description("Filter by PC name")),
		mcp.WithString("npc", mcp.Description("Filter by NPC id or name")),
	), playHandlers.HandleRelationshipList())

	// ------------------------------------------------------------------
	// DM expression profile
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("dm_profile_get",
		mcp.WithDescription("Get the DM narrative profile (tone, language, register, safety tools)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), playHandlers.HandleProfileGet())

	s.AddTool(mcp.NewTool("dm_profile_set",
		mcp.WithDescription("Update the DM narrative profile (tone, language, register, POV, safety lines/veils, safety pause)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("language", mcp.Description("Session language")),
		mcp.WithString("register", mcp.Description("Narrative register")),
		mcp.WithString("tone", mcp.Description("grim | heroic | whimsical | mystery | horror | kids-educational")),
		mcp.WithString("pov", mcp.Description("second or third")),
		mcp.WithString("humor_level", mcp.Description("none, light, moderate, heavy")),
		mcp.WithString("violence_detail", mcp.Description("low, moderate, high")),
		mcp.WithString("recap_voice", mcp.Description("Recap tone")),
		mcp.WithArray("safety_lines", mcp.Description("Lines not crossed in this campaign")),
		mcp.WithArray("veils", mcp.Description("Topics kept off-screen")),
		mcp.WithArray("banned_phrases", mcp.Description("Phrases to avoid")),
		mcp.WithBoolean("paused", mcp.Description("Safety pause active")),
		mcp.WithString("pause_reason", mcp.Description("Why the safety pause was triggered")),
	), playHandlers.HandleProfileSet())

	// ------------------------------------------------------------------
	// Checkpoints, audit & rollback (D3: tools the DM prompt referenced)
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("list_checkpoints",
		mcp.WithDescription("List session/chapter checkpoints available for rollback"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), sessionToolsHandlers.HandleListCheckpoints())

	s.AddTool(mcp.NewTool("get_audit_log",
		mcp.WithDescription("Get the campaign audit log"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithNumber("days_back", mcp.Description("Days to look back (default 7)")),
	), sessionToolsHandlers.HandleGetAuditLog())

	s.AddTool(mcp.NewTool("rollback_to_session",
		mcp.WithDescription("Rollback canon and narrative state to the checkpoint of a session (emergency only)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithNumber("session_num", mcp.Required(), mcp.Description("Session checkpoint to restore")),
	), sessionToolsHandlers.HandleRollbackToSession())

	// ------------------------------------------------------------------
	// Narrative expression
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("scene_frame",
		mcp.WithDescription("Build a sensory scene frame (lighting, sounds, smells, details, exits) from the live scene and canon"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("location", mcp.Description("Override location")),
		mcp.WithString("time", mcp.Description("Override time of day")),
		mcp.WithString("lighting", mcp.Description("Override lighting")),
		mcp.WithString("goal", mcp.Description("Override scene goal")),
		mcp.WithArray("tags", mcp.Description("Optional scene tags")),
	), expressionHandlers.HandleSceneFrame())

	s.AddTool(mcp.NewTool("npc_brief",
		mcp.WithDescription("Get a compact NPC roleplay brief (voice, tells, attitude, secret). Use player=true to omit DM-only info."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("npc", mcp.Required(), mcp.Description("NPC id or name")),
		mcp.WithBoolean("player", mcp.Description("Player-facing view: omit secret and DM-only notes")),
	), expressionHandlers.HandleNpcBrief())

	s.AddTool(mcp.NewTool("party_voice",
		mcp.WithDescription("Voice cards and in-character proposal seeds for the DM-run companions (party characters except the focused player PC), tied to goals, hooks and the current scene; optional allied NPC briefs."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("focus", mcp.Description("Player PC to exclude (defaults to live state focus)")),
		mcp.WithArray("names", mcp.Description("Optional explicit companion names (overrides the active-party XP heuristic)")),
		mcp.WithArray("npcs", mcp.Description("Optional allied NPC names/ids to include via npc_brief")),
		mcp.WithString("npc", mcp.Description("Single allied NPC name/id (alias for npcs)")),
		mcp.WithBoolean("player", mcp.Description("Player-facing view: hide DM-only secrets")),
	), expressionHandlers.HandlePartyVoice())

	s.AddTool(mcp.NewTool("npc_knowledge_get",
		mcp.WithDescription("Get what an NPC knows/believes, optionally filtered by topic. include_secret=false hides secret/dm_only entries."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("npc", mcp.Required(), mcp.Description("NPC id or name")),
		mcp.WithString("topic", mcp.Description("Optional topic/keyword filter")),
		mcp.WithBoolean("include_secret", mcp.Description("Include secret/dm_only items (default true)")),
	), knowledgeHandlers.HandleNpcKnowledgeGet())

	s.AddTool(mcp.NewTool("npc_knowledge_add",
		mcp.WithDescription("Add a belief/knowledge item for an NPC (claim, truth_status, certainty, source, topics, secret_level, reveal condition)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("npc", mcp.Required(), mcp.Description("NPC id or name")),
		mcp.WithString("claim", mcp.Required(), mcp.Description("Natural-language claim/belief")),
		mcp.WithString("subject_id", mcp.Description("Optional canonical entity/fact/rumor id")),
		mcp.WithArray("topics", mcp.Description("Optional topics/keywords")),
		mcp.WithString("truth_status", mcp.Description("true | false | uncertain | partial")),
		mcp.WithString("certainty", mcp.Description("confirmed | believed | rumor | suspicion | hearsay")),
		mcp.WithString("source", mcp.Description("witnessed | told_by:<npc> | read | faction | legend | ...")),
		mcp.WithNumber("learned_session", mcp.Description("Session number when learned")),
		mcp.WithNumber("learned_day", mcp.Description("In-world day when learned")),
		mcp.WithString("secret_level", mcp.Description("public | private | secret | dm_only")),
		mcp.WithObject("reveal_condition", mcp.Description("Optional {min_trust, faction, session, flag}")),
		mcp.WithString("notes", mcp.Description("Optional DM notes")),
	), knowledgeHandlers.HandleNpcKnowledgeAdd())

	s.AddTool(mcp.NewTool("npc_knowledge_update",
		mcp.WithDescription("Update an existing NPC knowledge item by id (non-empty fields overwrite)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("id", mcp.Required(), mcp.Description("Knowledge item id")),
		mcp.WithString("claim", mcp.Description("New claim")),
		mcp.WithString("subject_id", mcp.Description("Subject id")),
		mcp.WithArray("topics", mcp.Description("Topics")),
		mcp.WithString("truth_status", mcp.Description("true | false | uncertain | partial")),
		mcp.WithString("certainty", mcp.Description("confirmed | believed | rumor | suspicion | hearsay")),
		mcp.WithString("source", mcp.Description("Source")),
		mcp.WithNumber("learned_session", mcp.Description("Session when learned")),
		mcp.WithNumber("learned_day", mcp.Description("Day when learned")),
		mcp.WithString("secret_level", mcp.Description("public | private | secret | dm_only")),
		mcp.WithObject("reveal_condition", mcp.Description("{min_trust, faction, session, flag}")),
		mcp.WithString("notes", mcp.Description("DM notes")),
	), knowledgeHandlers.HandleNpcKnowledgeUpdate())

	s.AddTool(mcp.NewTool("npc_knowledge_remove",
		mcp.WithDescription("Remove an NPC knowledge item by id"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("id", mcp.Required(), mcp.Description("Knowledge item id")),
	), knowledgeHandlers.HandleNpcKnowledgeRemove())

	s.AddTool(mcp.NewTool("npc_knowledge_seed",
		mcp.WithDescription("Deterministically seed baseline NPC knowledge from canon facts/non-secret entities and/or NPC markdown 'what knows' blocks"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("npc", mcp.Description("Optional NPC id/name (default all canon NPCs)")),
		mcp.WithString("mode", mcp.Description("canon | markdown | auto (default auto)"), mcp.DefaultString("auto")),
		mcp.WithBoolean("force", mcp.Description("Seed even if NPC already has knowledge entries")),
	), knowledgeHandlers.HandleNpcKnowledgeSeed())

	s.AddTool(mcp.NewTool("npc_dialogue_brief",
		mcp.WithDescription("Build the dialogue context for an NPC: voice/attitude + known facts, rumors, withheld secrets, hard unknowns and phrasing constraints. Use before roleplaying."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("npc", mcp.Required(), mcp.Description("NPC id or name")),
		mcp.WithString("topic", mcp.Description("Optional topic filter")),
		mcp.WithNumber("trust", mcp.Description("Listener trust level (defaults to best PC relationship strength)")),
		mcp.WithString("listener_faction", mcp.Description("Optional listener faction for reveal conditions")),
		mcp.WithBoolean("player_safe", mcp.Description("Hide DM-only/secret contents from the brief")),
		mcp.WithNumber("max_items", mcp.Description("Max items per category (default 8)")),
	), knowledgeHandlers.HandleNpcDialogueBrief())

	s.AddTool(mcp.NewTool("npc_dialogue_check",
		mcp.WithDescription("Validate a proposed NPC line against their knowledge: flags npc_does_not_know/secret_leak/rumor_asserted_as_fact with structured fixes"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("npc", mcp.Required(), mcp.Description("NPC id or name")),
		mcp.WithString("text", mcp.Required(), mcp.Description("Proposed NPC dialogue/narration")),
	), knowledgeHandlers.HandleNpcDialogueCheck())

	s.AddTool(mcp.NewTool("npc_knowledge_share",
		mcp.WithDescription("Share a belief from one NPC to another (direct or rumor mode degrades certainty and records source chain)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("from_npc", mcp.Required(), mcp.Description("Source NPC")),
		mcp.WithString("to_npc", mcp.Required(), mcp.Description("Target NPC")),
		mcp.WithString("item_id", mcp.Description("Existing knowledge item id to share")),
		mcp.WithString("claim", mcp.Description("Claim to share when no item_id is provided")),
		mcp.WithString("topic", mcp.Description("Optional topic")),
		mcp.WithString("mode", mcp.Description("direct | rumor (default direct)")),
		mcp.WithString("secret_level", mcp.Description("Override secret level on target item")),
	), knowledgeHandlers.HandleNpcKnowledgeShare())

	s.AddTool(mcp.NewTool("npc_rumor_generate",
		mcp.WithDescription("Generate rumor variants about a topic/subject; optionally save them to an NPC"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("topic", mcp.Description("Topic/subject text")),
		mcp.WithString("subject_id", mcp.Description("Canonical entity/fact id")),
		mcp.WithString("npc", mcp.Description("Optional NPC to assign rumors to")),
		mcp.WithNumber("count", mcp.Description("Number of variants (default 3)")),
		mcp.WithBoolean("save", mcp.Description("Persist generated rumors to npc when provided")),
	), knowledgeHandlers.HandleNpcRumorGenerate())

	s.AddTool(mcp.NewTool("npc_knowledge_health",
		mcp.WithDescription("Audit NPC knowledge coverage: total items, rumors, secrets and canon NPCs without knowledge entries"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), knowledgeHandlers.HandleKnowledgeHealth())

	s.AddTool(mcp.NewTool("scene_brief",
		mcp.WithDescription("Mandatory compact scene anchor: current chapter/location/time/goal, active threads/quests, known clues, key NPCs, forbidden spoilers, canon revision and recent events"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("scene_id", mcp.Description("Optional scene identifier")),
	), continuityHandlers.HandleSceneBrief())

	s.AddTool(mcp.NewTool("scene_check",
		mcp.WithDescription("Validate proposed scene narration against canon/state/threads: flags ungrounded entities, dead NPCs, resolved quests, secret reveals, location mismatch and off-thread drift"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("text", mcp.Required(), mcp.Description("Proposed narration/scene text")),
	), continuityHandlers.HandleSceneCheck())

	s.AddTool(mcp.NewTool("narration_check",
		mcp.WithDescription("Alias of scene_check: validate proposed narration for canon/state/thread drift"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("text", mcp.Required(), mcp.Description("Proposed narration text")),
	), continuityHandlers.HandleSceneCheck())

	s.AddTool(mcp.NewTool("thread_create",
		mcp.WithDescription("Create an explicit campaign thread/front (main, side, faction_front, mystery) that scenes and sessions anchor to"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("title", mcp.Required(), mcp.Description("Thread title")),
		mcp.WithString("kind", mcp.Description("main | side | faction_front | mystery")),
		mcp.WithString("status", mcp.Description("open | ticking | resolved | abandoned")),
		mcp.WithString("stakes", mcp.Description("What happens if ignored")),
		mcp.WithString("next_pressure", mcp.Description("Next pressure/clock text")),
		mcp.WithArray("topics", mcp.Description("Optional keywords")),
		mcp.WithArray("related_quests", mcp.Description("Related quest ids")),
		mcp.WithArray("related_npcs", mcp.Description("Related NPC ids/names")),
		mcp.WithString("faction", mcp.Description("Related faction")),
		mcp.WithBoolean("active", mcp.Description("Whether active (default true)")),
	), continuityHandlers.HandleThreadCreate())

	s.AddTool(mcp.NewTool("thread_list",
		mcp.WithDescription("List campaign threads (optional status filter or active_only)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("status", mcp.Description("open | ticking | resolved | abandoned")),
		mcp.WithBoolean("active_only", mcp.Description("Only active threads")),
	), continuityHandlers.HandleThreadList())

	s.AddTool(mcp.NewTool("thread_update",
		mcp.WithDescription("Update a campaign thread (status, stakes, next_pressure, topics, related quests/NPCs, active)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("thread_id", mcp.Required(), mcp.Description("Thread id")),
		mcp.WithString("title", mcp.Description("Title")),
		mcp.WithString("kind", mcp.Description("main | side | faction_front | mystery")),
		mcp.WithString("status", mcp.Description("open | ticking | resolved | abandoned")),
		mcp.WithString("stakes", mcp.Description("Stakes")),
		mcp.WithString("next_pressure", mcp.Description("Next pressure")),
		mcp.WithArray("topics", mcp.Description("Topics")),
		mcp.WithArray("related_quests", mcp.Description("Related quest ids")),
		mcp.WithArray("related_npcs", mcp.Description("Related NPC ids/names")),
		mcp.WithString("faction", mcp.Description("Faction")),
		mcp.WithBoolean("active", mcp.Description("Active flag")),
	), continuityHandlers.HandleThreadUpdate())

	s.AddTool(mcp.NewTool("thread_tick",
		mcp.WithDescription("Advance a campaign thread: increments tick count, marks it ticking and optionally sets next pressure/note"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("thread_id", mcp.Required(), mcp.Description("Thread id")),
		mcp.WithString("note", mcp.Description("Pressure/note for this tick")),
	), continuityHandlers.HandleThreadTick())

	s.AddTool(mcp.NewTool("npc_knowledge_export",
		mcp.WithDescription("Export the campaign NPC knowledge state as JSON (schema_version, revision, items)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), knowledgeHandlers.HandleNpcKnowledgeExport())

	s.AddTool(mcp.NewTool("npc_knowledge_import",
		mcp.WithDescription("Import NPC knowledge items from JSON (items array or exported state object); resolves NPC names/ids and skips duplicates unless replace=true"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithArray("items", mcp.Description("Array of knowledge item objects")),
		mcp.WithObject("state", mcp.Description("Exported state object containing an items array")),
		mcp.WithBoolean("replace", mcp.Description("Replace all existing knowledge instead of merging")),
	), knowledgeHandlers.HandleNpcKnowledgeImport())

	s.AddTool(mcp.NewTool("repetition_check",
		mcp.WithDescription("Compare narration text against recent narration and banned phrases to avoid repeating phrasing"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("text", mcp.Required(), mcp.Description("Narration text to check")),
		mcp.WithBoolean("record", mcp.Description("Store this text as the latest narration event (default false)")),
	), expressionHandlers.HandleRepetitionCheck())

	s.AddTool(mcp.NewTool("spotlight_next",
		mcp.WithDescription("Suggest which PC should get the next spotlight (least recently spotlighted in the journal)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithArray("names", mcp.Description("Optional party member names (defaults to campaign characters)")),
		mcp.WithBoolean("record", mcp.Description("Record the spotlight event (default true)")),
	), expressionHandlers.HandleSpotlightNext())

	s.AddTool(mcp.NewTool("session_beat_plan",
		mcp.WithDescription("Return (and optionally persist) a session beat plan skeleton or custom beats"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithArray("beats", mcp.Description("Optional custom beats")),
		mcp.WithBoolean("record", mcp.Description("Persist the beat plan in the journal (default true)")),
	), expressionHandlers.HandleSessionBeatPlan())

	// ------------------------------------------------------------------
	// Combat extras
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("combat_death_save",
		mcp.WithDescription("Roll a death saving throw for a 0 HP PC combatant (nat 20 regains 1 HP, nat 1 counts as two failures, 3 successes stabilize, 3 failures kill)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("target", mcp.Required(), mcp.Description("PC combatant name")),
	), playHandlers.HandleCombatDeathSave())

	s.AddTool(mcp.NewTool("combat_stabilize",
		mcp.WithDescription("Stabilize a 0 HP combatant (stops death saves, remains unconscious)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("target", mcp.Required(), mcp.Description("Combatant name or id")),
	), playHandlers.HandleCombatStabilize())

	s.AddTool(mcp.NewTool("monster_lookup",
		mcp.WithDescription("Look up monsters in the campaign bestiary (SRD 5.2.1 markdown), monsters/*.json and optional external library (GRIMORIO_MONSTER_LIBRARY). Returns stats plus parsed actions (attack bonus, damage, type) and traits; exact matches include full detail."),
		mcp.WithString("campaign", mcp.Description("Campaign id")),
		mcp.WithString("query", mcp.Description("Name or substring (accent/case-insensitive); empty lists all monsters")),
		mcp.WithString("name", mcp.Description("Exact monster name (alternative to query)")),
		mcp.WithNumber("limit", mcp.Description("Max matches (default 20)")),
	), playHandlers.HandleMonsterLookup())

	s.AddTool(mcp.NewTool("encounter_build",
		mcp.WithDescription("Build balanced encounter options from the monster library using Grimorio encounter XP budgets and party size. Returns compositions for easy/medium/hard/deadly."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithArray("party_levels", mcp.Description("Party levels (defaults to campaign PC sheets)")),
		mcp.WithString("target", mcp.Description("Target difficulty: easy, medium (default), hard or deadly")),
		mcp.WithString("theme", mcp.Description("Optional substring filter on monster name/type")),
		mcp.WithNumber("max_cr", mcp.Description("Maximum CR to consider (default max party level + 1)")),
		mcp.WithArray("candidates", mcp.Description("Optional explicit monster names from the library")),
		mcp.WithNumber("options", mcp.Description("Number of options to return (default 3, max 5)")),
	), playHandlers.HandleEncounterBuild())

	s.AddTool(mcp.NewTool("session_pacing",
		mcp.WithDescription("Report session combat pacing for the persisted game mode (tactical 3-5 combats, narrative 1-2), based on this session's journal combat_start/combat_end events."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("game_mode", mcp.Description("Optionally set and persist game mode: tactical or narrative")),
	), playHandlers.HandleSessionPacing())

	s.AddTool(mcp.NewTool("encounter_check",
		mcp.WithDescription("Estimate encounter difficulty (easy/medium/hard/deadly) against Grimorio encounter XP budgets for the party"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithArray("party_levels", mcp.Description("Optional party levels (defaults to campaign characters)")),
		mcp.WithArray("monsters", mcp.Required(), mcp.Description("Monsters: [{name?, cr, xp?, count?}]")),
	), playHandlers.HandleEncounterCheck())

	// ------------------------------------------------------------------
	// State health, journal export, live checkpoints & player-facing views
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("session_summarize",
		mcp.WithDescription("Build a deterministic session summary from decisions/clues/journal events; optionally store it in the session log"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithNumber("session_num", mcp.Description("Session number (defaults to current)")),
		mcp.WithBoolean("apply", mcp.Description("Store the summary in narrative_state (default true)")),
	), stateHandlers.HandleSessionSummarize())

	s.AddTool(mcp.NewTool("state_health",
		mcp.WithDescription("Check campaign state integrity: live state, journal, sheets, narrative state and dead-NPC/canon mismatches"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), stateHandlers.HandleStateHealth())

	s.AddTool(mcp.NewTool("session_briefing",
		mcp.WithDescription("Compact hot-context digest for session start/resume (scene, party, combat, quests, pending effects, recap, recent events) without the full campaign payload"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), stateHandlers.HandleSessionBriefing())

	s.AddTool(mcp.NewTool("journal_export",
		mcp.WithDescription("Export the campaign journal as markdown or JSON"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("format", mcp.Description("md (default) or json")),
		mcp.WithString("visibility", mcp.Description("dm, player or all (default)")),
		mcp.WithNumber("limit", mcp.Description("Max events (last N)")),
	), stateHandlers.HandleJournalExport())

	s.AddTool(mcp.NewTool("live_checkpoint_save",
		mcp.WithDescription("Save a checkpoint of the live state and journal cursor (state/checkpoints/)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("label", mcp.Description("Optional label")),
	), stateHandlers.HandleLiveCheckpointSave())

	s.AddTool(mcp.NewTool("live_checkpoint_list",
		mcp.WithDescription("List live-state checkpoints"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), stateHandlers.HandleLiveCheckpointList())

	s.AddTool(mcp.NewTool("live_checkpoint_restore",
		mcp.WithDescription("Restore the live state to a checkpoint and truncate the journal to its cursor"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("id", mcp.Required(), mcp.Description("Checkpoint id (e.g. snap-...)")),
	), stateHandlers.HandleLiveCheckpointRestore())

	s.AddTool(mcp.NewTool("player_sheet_get",
		mcp.WithDescription("Player-safe character sheet view (secrets and DM-only hooks stripped)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
	), stateHandlers.HandlePlayerSheetGet())

	s.AddTool(mcp.NewTool("player_party_status",
		mcp.WithDescription("Player-facing party summary (HP, AC, conditions, level, status)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), stateHandlers.HandlePlayerPartyStatus())

	s.AddTool(mcp.NewTool("live_handout",
		mcp.WithDescription("Create or update a player-facing handout mid-session and journal it"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("title", mcp.Required(), mcp.Description("Handout title")),
		mcp.WithString("content", mcp.Required(), mcp.Description("Handout markdown content")),
		mcp.WithString("type", mcp.Description("Handout type (letter, map, prop, notice...)")),
	), stateHandlers.HandleLiveHandout())

	s.AddTool(mcp.NewTool("session_artifacts",
		mcp.WithDescription("Generate a player-facing session artifact markdown (recap, decisions, clues, log, party status, loot)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithNumber("session_num", mcp.Description("Session number (defaults to current)")),
	), stateHandlers.HandleSessionArtifacts())

	// ------------------------------------------------------------------
	// World time, travel, downtime, chases and random encounters
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("renown_update",
		mcp.WithDescription("Adjust a character's renown with a faction/organization"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("faction", mcp.Required(), mcp.Description("Faction or organization name")),
		mcp.WithNumber("delta", mcp.Description("Renown change (may be negative)")),
	), playHandlers.HandleRenownUpdate())

	s.AddTool(mcp.NewTool("time_advance",
		mcp.WithDescription("Advance the in-world clock (days/hours/minutes) and update the scene time label"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithNumber("days", mcp.Description("Days to advance")),
		mcp.WithNumber("hours", mcp.Description("Hours to advance")),
		mcp.WithNumber("minutes", mcp.Description("Minutes to advance")),
		mcp.WithString("reason", mcp.Description("Why time passed")),
	), optionalHandlers.HandleTimeAdvance())

	s.AddTool(mcp.NewTool("travel_day",
		mcp.WithDescription("Resolve overland travel: weather, pace distance, terrain factor, navigation checks and optional extreme-temperature exhaustion"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("terrain", mcp.Description("forest, grassland, hills, mountain, swamp, desert, arctic, water...")),
		mcp.WithString("pace", mcp.Description("slow, normal or fast (default normal)")),
		mcp.WithNumber("days", mcp.Description("Number of travel days (default 1)")),
		mcp.WithNumber("navigator_modifier", mcp.Description("Navigator Wisdom (Survival) modifier")),
		mcp.WithBoolean("apply_exhaustion", mcp.Description("Apply DC 10 CON saves for extreme temperatures")),
	), optionalHandlers.HandleTravelDay())

	s.AddTool(mcp.NewTool("downtime",
		mcp.WithDescription("Resolve a downtime activity (carousing, crafting, research, training, recuperating, working) and advance time"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Description("Character name")),
		mcp.WithString("activity", mcp.Required(), mcp.Description("carousing, crafting, research, training, recuperating or working")),
		mcp.WithNumber("days", mcp.Description("Days spent (default 1)")),
	), optionalHandlers.HandleDowntime())

	s.AddTool(mcp.NewTool("chase_start",
		mcp.WithDescription("Start a chase tracking quarry, pursuers, distance and environment"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithArray("quarry", mcp.Required(), mcp.Description("Quarry names")),
		mcp.WithArray("pursuers", mcp.Required(), mcp.Description("Pursuer names")),
		mcp.WithNumber("distance_feet", mcp.Description("Starting distance in feet (default 60)")),
		mcp.WithString("environment", mcp.Description("urban or wilderness")),
	), optionalHandlers.HandleChaseStart())

	s.AddTool(mcp.NewTool("chase_round",
		mcp.WithDescription("Advance the active chase: rolls a complication, reduces distance, checks escape/catch"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithNumber("quarry_modifier", mcp.Description("Quarry Stealth/escape modifier")),
		mcp.WithNumber("pursuer_passive", mcp.Description("Pursuer passive Perception (default 12)")),
	), optionalHandlers.HandleChaseRound())

	s.AddTool(mcp.NewTool("chase_end",
		mcp.WithDescription("End the active chase and report its outcome"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("reason", mcp.Description("Why the chase ended")),
	), optionalHandlers.HandleChaseEnd())

	s.AddTool(mcp.NewTool("random_encounter",
		mcp.WithDescription("Roll an environment encounter (forest, dungeon, urban, wilderness, swamp, mountain) and evaluate it with encounter_check"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("environment", mcp.Description("forest, dungeon, urban, wilderness, swamp or mountain")),
		mcp.WithArray("party_levels", mcp.Description("Party levels (defaults to campaign characters)")),
	), playHandlers.HandleRandomEncounter())

	s.AddTool(mcp.NewTool("homebrew_validate",
		mcp.WithDescription("Validate campaign homebrew spells, classes, creatures, weapons, backgrounds, armor, magic items and feats against balance/completeness and SRD 5.2.1 legal compliance rules"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), homebrewHandlers.HandleHomebrewValidate())

	s.AddTool(mcp.NewTool("compliance_check",
		mcp.WithDescription("Check a campaign or path against the SRD 5.2.1 (CC-BY-4.0) content policy: protected terms, original-homebrew provenance and required attribution"),
		mcp.WithString("campaign", mcp.Description("Campaign id to scan")),
		mcp.WithString("path", mcp.Description("Arbitrary file or directory to scan (used when campaign is empty)")),
	), complianceHandlers.HandleComplianceCheck())

	// ------------------------------------------------------------------
	// Optional table mechanics & SRD rules reference
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("inspiration_award",
		mcp.WithDescription("Award inspiration to a character (SRD/optional rules: max 1 at a time; spend via inspiration=true on a check, attack or save)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("reason", mcp.Description("Why inspiration was awarded (roleplaying, heroic act)")),
	), playHandlers.HandleInspirationAward())

	s.AddTool(mcp.NewTool("combat_morale_check",
		mcp.WithDescription("Optional morale rule (Grimorio design table): DC 10 Wisdom save; on failure the combatant flees or surrenders"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("target", mcp.Required(), mcp.Description("Combatant name or id")),
		mcp.WithNumber("dc", mcp.Description("DC (default 10)")),
		mcp.WithNumber("modifier", mcp.Description("Wisdom save modifier")),
		mcp.WithBoolean("advantage", mcp.Description("Roll with advantage")),
		mcp.WithBoolean("disadvantage", mcp.Description("Roll with disadvantage")),
		mcp.WithString("on_fail", mcp.Description("fleeing (default) or surrendered")),
		mcp.WithBoolean("apply", mcp.Description("Add the condition to the combatant on failure")),
	), playHandlers.HandleCombatMoraleCheck())

	s.AddTool(mcp.NewTool("madness_roll",
		mcp.WithDescription("Roll on the optional rules madness tables (short, long or indefinite); optionally applies a madness condition to a target"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("kind", mcp.Description("short (default), long or indefinite")),
		mcp.WithString("target", mcp.Description("Optional character name to mark with a madness condition")),
	), optionalHandlers.HandleMadnessRoll())

	s.AddTool(mcp.NewTool("weather_roll",
		mcp.WithDescription("Roll weather with the optional rules tables (temperature, wind, precipitation)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("season", mcp.Description("Season or climate description")),
	), optionalHandlers.HandleWeatherRoll())

	s.AddTool(mcp.NewTool("chase_complication",
		mcp.WithDescription("Roll on the optional rules urban or wilderness chase complications table (d20)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("environment", mcp.Description("urban (default) or wilderness")),
	), optionalHandlers.HandleChaseComplication())

	s.AddTool(mcp.NewTool("rule_lookup",
		mcp.WithDescription("Quick reference for SRD 5e conditions, combat actions and core rules (advantage, concentration, death saves, cover, rests...)"),
		mcp.WithString("query", mcp.Description("Topic, condition or action; empty returns the index")),
		mcp.WithNumber("limit", mcp.Description("Max results (default 10)")),
	), optionalHandlers.HandleRuleLookup())

	// ------------------------------------------------------------------
	// Complete SRD classes & spells + homebrew generation
	// ------------------------------------------------------------------
	s.AddTool(mcp.NewTool("cast_spell",
		mcp.WithDescription("Cast a known SRD/homebrew spell end-to-end: spends slot or pact slot, sets concentration, resolves attack/save vs target AC/DC, rolls and applies damage/healing, journals the cast"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("caster", mcp.Required(), mcp.Description("Caster character name")),
		mcp.WithString("spell", mcp.Required(), mcp.Description("Spell name (known by the caster)")),
		mcp.WithNumber("slot_level", mcp.Description("Slot level to use (defaults to spell level; 0 for cantrips)")),
		mcp.WithString("target", mcp.Description("Single target name")),
		mcp.WithArray("targets", mcp.Description("Target names")),
		mcp.WithNumber("ac", mcp.Description("Override target AC")),
		mcp.WithBoolean("pact", mcp.Description("Use pact magic slots (warlock)")),
		mcp.WithBoolean("advantage", mcp.Description("Attack roll with advantage")),
		mcp.WithBoolean("disadvantage", mcp.Description("Attack roll with disadvantage")),
		mcp.WithBoolean("inspiration", mcp.Description("Spend caster inspiration for advantage on the attack")),
		mcp.WithBoolean("apply", mcp.Description("Apply damage/healing to targets (default true)")),
		mcp.WithNumber("save_modifier", mcp.Description("Default save modifier for non-character targets")),
		mcp.WithObject("target_save_modifiers", mcp.Description("Per-target save modifiers object {name: modifier}")),
		mcp.WithBoolean("ritual", mcp.Description("Cast as a ritual (no slot, +10 minutes; spell must have the ritual tag)")),
		mcp.WithBoolean("has_material", mcp.Description("Override the material/focus check")),
		mcp.WithString("visibility", mcp.Description("dm or player")),
	), spellHandlers.HandleCastSpell())

	s.AddTool(mcp.NewTool("class_info",
		mcp.WithDescription("Complete class reference: SRD class description, hit die, proficiencies, level table and subclass (empty class lists all SRD + homebrew classes)"),
		mcp.WithString("campaign", mcp.Description("Campaign id (to include/lookup homebrew classes)")),
		mcp.WithString("class", mcp.Description("Class name; omit for the class index")),
	), homebrewHandlers.HandleClassInfo())

	s.AddTool(mcp.NewTool("spell_lookup",
		mcp.WithDescription("Search the complete SRD spell list (319 spells, levels 0-9) plus campaign homebrew spells"),
		mcp.WithString("query", mcp.Description("Spell name or text")),
		mcp.WithString("class", mcp.Description("Filter by class")),
		mcp.WithNumber("level", mcp.Description("Filter by spell level 0-9 (omit for any)")),
		mcp.WithString("campaign", mcp.Description("Campaign id (include homebrew spells)")),
		mcp.WithNumber("limit", mcp.Description("Max results (default 10)")),
	), homebrewHandlers.HandleSpellLookup())

	s.AddTool(mcp.NewTool("generate_spell",
		mcp.WithDescription("Generate a balance-checked homebrew spell, persist it for the campaign and return the full spell"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Description("Optional explicit spell name")),
		mcp.WithNumber("level", mcp.Description("Spell level 0-9 (default 1)")),
		mcp.WithString("school", mcp.Description("School of magic (optional, inferred from theme)")),
		mcp.WithString("theme", mcp.Description("Theme, e.g. fire, shadow, storm, divine")),
		mcp.WithString("damage_type", mcp.Description("Damage type (optional)")),
		mcp.WithBoolean("multiple_targets", mcp.Description("Area/multiple targets (uses the multiple-target damage column)")),
		mcp.WithArray("classes", mcp.Description("Spell list classes, e.g. [mago, hechicero]")),
	), homebrewHandlers.HandleGenerateSpell())

	s.AddTool(mcp.NewTool("generate_class",
		mcp.WithDescription("Generate a complete level 1-20 homebrew class (features, subclass, table), persist it and register it for create_character_lore/sheet_level_up"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Description("Optional explicit class name")),
		mcp.WithString("concept", mcp.Description("Concept, e.g. storm shaman, shadow blade, rune smith")),
		mcp.WithString("role", mcp.Description("martial, skirmisher, caster or support (inferred from concept if omitted)")),
		mcp.WithString("magic", mcp.Description("none, half, full or pact")),
		mcp.WithString("theme", mcp.Description("fire, frost, storm, shadow, nature, divine, arcane, blood, psionic")),
		mcp.WithString("subclass", mcp.Description("Optional subclass name")),
		mcp.WithString("template_class", mcp.Description("Optional base class for spell list and slot/known progression")),
		mcp.WithNumber("hit_die", mcp.Description("Optional hit die override (6-12)")),
	), homebrewHandlers.HandleGenerateClass())

	s.AddTool(mcp.NewTool("generate_creature",
		mcp.WithDescription("Generate an original, SRD 5.2.1-balanced homebrew creature for a challenge rating, persist it in homebrew/creatures.json and return the stat block"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Description("Optional explicit creature name (must be original, not a protected/SRD name)")),
		mcp.WithNumber("cr", mcp.Description("Challenge rating 0-30 (default 1)")),
		mcp.WithString("type", mcp.Description("aberration, beast, celestial, construct, dragon, elemental, fey, fiend, giant, humanoid, monstrosity, ooze, plant or undead")),
		mcp.WithString("size", mcp.Description("Tiny, Small, Medium, Large, Huge or Gargantuan (default Medium)")),
		mcp.WithString("theme", mcp.Description("Theme, e.g. fire, frost, shadow, storm, divine")),
		mcp.WithString("concept", mcp.Description("Short concept, e.g. lava hound, clockwork sentinel")),
		mcp.WithString("damage_type", mcp.Description("Damage type override (fire, cold, lightning, poison, necrotic, psychic, radiant, force, acid, thunder, bludgeoning, piercing, slashing)")),
	), homebrewHandlers.HandleGenerateCreature())

	s.AddTool(mcp.NewTool("generate_weapon",
		mcp.WithDescription("Generate an original, SRD 5.2.1-balanced homebrew weapon, persist it in homebrew/weapons.json and return the weapon"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Description("Optional explicit weapon name (original, not an SRD weapon/armor/magic item name)")),
		mcp.WithString("category", mcp.Description("simple or martial (default martial)")),
		mcp.WithString("kind", mcp.Description("melee or ranged (default melee)")),
		mcp.WithString("damage_dice", mcp.Description("Damage dice within category/kind bounds (e.g. 1d8, 2d6)")),
		mcp.WithString("damage_type", mcp.Description("bludgeoning, piercing or slashing")),
		mcp.WithString("theme", mcp.Description("Theme used for name and description")),
		mcp.WithArray("properties", mcp.Description("Weapon properties (ammunition, finesse, heavy, light, loading, range, reach, thrown, two-handed, versatile)")),
		mcp.WithString("mastery", mcp.Description("Mastery property: cleave, graze, nick, push, sap, slow, topple or vex")),
	), homebrewHandlers.HandleGenerateWeapon())

	s.AddTool(mcp.NewTool("generate_background",
		mcp.WithDescription("Generate an original SRD 5.2.1-compatible homebrew background, persist it in homebrew/backgrounds.json and return it"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Description("Optional explicit background name (original)")),
		mcp.WithString("concept", mcp.Description("Concept, e.g. lighthouse keeper, caravan guard")),
		mcp.WithString("theme", mcp.Description("Theme, e.g. sea, road, forge, court")),
		mcp.WithArray("skills", mcp.Description("Two skill keys (e.g. [insight, survival])")),
		mcp.WithString("tool", mcp.Description("Tool proficiency (optional)")),
	), homebrewHandlers.HandleGenerateBackground())

	s.AddTool(mcp.NewTool("generate_armor",
		mcp.WithDescription("Generate an original balanced armor or shield (light, medium, heavy or shield), persist it in homebrew/armor.json and return it"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Description("Optional explicit armor name (original)")),
		mcp.WithString("category", mcp.Description("light, medium, heavy or shield (default medium)")),
		mcp.WithNumber("base_ac", mcp.Description("Optional base AC within the category range (shield uses 2)")),
		mcp.WithString("theme", mcp.Description("Theme used for name and description")),
		mcp.WithString("concept", mcp.Description("Optional concept")),
	), homebrewHandlers.HandleGenerateArmor())

	s.AddTool(mcp.NewTool("generate_item",
		mcp.WithDescription("Generate an original balanced magic item (wondrous, weapon, armor, ring, wand, staff, rod, potion or scroll), persist it in homebrew/items.json and return it"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Description("Optional explicit magic item name (original)")),
		mcp.WithString("kind", mcp.Description("wondrous, weapon, armor, ring, wand, staff, rod, potion or scroll (default wondrous)")),
		mcp.WithString("rarity", mcp.Description("common, uncommon, rare, very rare or legendary (default uncommon)")),
		mcp.WithString("theme", mcp.Description("Theme used for name and description")),
		mcp.WithString("concept", mcp.Description("Optional concept")),
		mcp.WithString("effect", mcp.Description("Optional original magical effect text")),
		mcp.WithBoolean("requires_attunement", mcp.Description("Override whether the item requires attunement")),
	), homebrewHandlers.HandleGenerateMagicItem())

	s.AddTool(mcp.NewTool("generate_feat",
		mcp.WithDescription("Generate an original balanced feat/ability (origin, general, fighting_style or epic_boon), persist it in homebrew/feats.json and return it"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Description("Optional explicit feat name (original)")),
		mcp.WithString("category", mcp.Description("origin, general, fighting_style or epic_boon (default general)")),
		mcp.WithString("theme", mcp.Description("Theme used for name and description")),
		mcp.WithString("concept", mcp.Description("Optional concept")),
		mcp.WithString("prerequisite", mcp.Description("Optional prerequisite (defaults by category)")),
		mcp.WithString("ability_increase", mcp.Description("Optional ability score increase text")),
	), homebrewHandlers.HandleGenerateFeat())

	s.AddTool(mcp.NewTool("generate_homebrew_pack",
		mcp.WithDescription("Automatically generate an original SRD-legal homebrew pack for a campaign (backgrounds, magic items, armor, weapons, feats, spells and creatures scaled by level and tone), persist it and validate it with homebrew_validate rules. Idempotent: existing entries count toward requested totals."),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithNumber("level", mcp.Description("Campaign level 1-20 (default 1; scales rarities, feats, spells and creature CR)")),
		mcp.WithString("tone", mcp.Description("Campaign tone, e.g. heroic, dark, horror, mystery, political, storm, frost")),
		mcp.WithString("theme", mcp.Description("Optional explicit theme override (fire, frost, storm, shadow, nature, divine, arcane, blood, psionic)")),
		mcp.WithNumber("backgrounds", mcp.Description("Target background count (default 4; 0 disables)")),
		mcp.WithNumber("items", mcp.Description("Target magic item count (default 3)")),
		mcp.WithNumber("armor", mcp.Description("Target armor count (default 2)")),
		mcp.WithNumber("weapons", mcp.Description("Target weapon count (default 2)")),
		mcp.WithNumber("feats", mcp.Description("Target feat count (default 3)")),
		mcp.WithNumber("spells", mcp.Description("Target spell count (default 3)")),
		mcp.WithNumber("creatures", mcp.Description("Target creature count (default 2)")),
	), homebrewHandlers.HandleGenerateHomebrewPack())

	s.AddTool(mcp.NewTool("homebrew_list",
		mcp.WithDescription("List homebrew spells, classes, creatures, weapons, backgrounds, armor, magic items and feats persisted for a campaign"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
	), homebrewHandlers.HandleHomebrewList())

	s.AddTool(mcp.NewTool("item_lookup",
		mcp.WithDescription("Search the SRD item catalog (237 magic items, weapons and armor) with prices"),
		mcp.WithString("query", mcp.Description("Name or text")),
		mcp.WithString("kind", mcp.Description("magic_item, weapon or armor")),
		mcp.WithString("rarity", mcp.Description("Rarity filter for magic items (common, uncommon, rare, very rare, legendary)")),
		mcp.WithNumber("limit", mcp.Description("Max results (default 10)")),
	), itemHandlers.HandleItemLookup())

	s.AddTool(mcp.NewTool("shop_buy",
		mcp.WithDescription("Buy an item from the SRD catalog: deducts gold (with coin conversion) and adds it to the inventory"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("item", mcp.Required(), mcp.Description("Item name from the SRD catalog")),
		mcp.WithNumber("quantity", mcp.Description("Quantity (default 1)")),
	), itemHandlers.HandleShopBuy())

	s.AddTool(mcp.NewTool("shop_sell",
		mcp.WithDescription("Sell an inventory item for half the catalog price (or unit_price)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("item", mcp.Required(), mcp.Description("Item name")),
		mcp.WithNumber("quantity", mcp.Description("Quantity (default 1)")),
		mcp.WithNumber("unit_price", mcp.Description("Override unit price in gp")),
	), itemHandlers.HandleShopSell())

	s.AddTool(mcp.NewTool("loot_distribute",
		mcp.WithDescription("Split coins and items among the party (or recipients), adding them to inventories and currency"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithNumber("cp", mcp.Description("Copper pieces")),
		mcp.WithNumber("sp", mcp.Description("Silver pieces")),
		mcp.WithNumber("ep", mcp.Description("Electrum pieces")),
		mcp.WithNumber("gp", mcp.Description("Gold pieces")),
		mcp.WithNumber("pp", mcp.Description("Platinum pieces")),
		mcp.WithArray("items", mcp.Description("Items: strings or objects {name, quantity, type, description}")),
		mcp.WithArray("recipients", mcp.Description("Recipient names (default whole party)")),
	), itemHandlers.HandleLootDistribute())

	s.AddTool(mcp.NewTool("feat_lookup",
		mcp.WithDescription("Search the feat catalog"),
		mcp.WithString("query", mcp.Description("Feat name or text")),
		mcp.WithNumber("limit", mcp.Description("Max results (default 20)")),
	), itemHandlers.HandleFeatLookup())

	s.AddTool(mcp.NewTool("subclass_select",
		mcp.WithDescription("Select a character's subclass (SRD archetype or homebrew); empty subclass returns available options. Grants the subclass feature at level 3+"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("subclass", mcp.Description("Subclass/archetype name; omit to list available options")),
	), playHandlers.HandleSubclassSelect())

	s.AddTool(mcp.NewTool("prepare_spells",
		mcp.WithDescription("Set the character's prepared spell list (validates prepared limit and known spells)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithArray("spells", mcp.Required(), mcp.Description("Spell names to prepare")),
	), playHandlers.HandlePrepareSpells())

	s.AddTool(mcp.NewTool("feat_select",
		mcp.WithDescription("Spend a pending Ability Score Improvement to take a feat from the catalog"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("feat", mcp.Required(), mcp.Description("Feat name")),
	), playHandlers.HandleFeatSelect())

	s.AddTool(mcp.NewTool("multiclass_add",
		mcp.WithDescription("Add levels in another class (simplified multiclass: HP, features, spells, combined spell slots, pact magic separately)"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("class", mcp.Required(), mcp.Description("Class to advance")),
		mcp.WithNumber("levels", mcp.Description("Levels to add (default 1)")),
	), playHandlers.HandleMulticlassAdd())

	s.AddTool(mcp.NewTool("milestone_level_up",
		mcp.WithDescription("Milestone advancement: grant one level to a character or the whole party without XP"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Description("Character name (omit for whole party)")),
		mcp.WithString("reason", mcp.Description("Milestone reason")),
	), playHandlers.HandleMilestoneLevelUp())

	s.AddTool(mcp.NewTool("spell_add",
		mcp.WithDescription("Add a spell (SRD or homebrew) to a character's spell list"),
		mcp.WithString("campaign", mcp.Required(), mcp.Description("Campaign id")),
		mcp.WithString("name", mcp.Required(), mcp.Description("Character name")),
		mcp.WithString("spell", mcp.Required(), mcp.Description("Spell name")),
		mcp.WithNumber("level", mcp.Description("Spell level 0-9")),
		mcp.WithString("school", mcp.Description("School of magic")),
		mcp.WithBoolean("prepared", mcp.Description("Prepared (default true)")),
	), playHandlers.HandleSpellAdd())

	shutdown := func() error {
		if ttsService != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			return ttsService.Shutdown(ctx)
		}
		return nil
	}

	return s, shutdown
}

// monsterRepoWrapper adapts fs.FilesystemMonsterRepository to repository.MonsterRepository
type monsterRepoWrapper struct {
	fs *fsrepo.FilesystemMonsterRepository
}

func (w *monsterRepoWrapper) Save(monster *domain.Monster) error {
	return w.fs.Save(context.Background(), monster.CampaignID, monster)
}

func (w *monsterRepoWrapper) Read(campaignID, name string) (*domain.Monster, error) {
	return w.fs.Read(context.Background(), campaignID, name)
}

func (w *monsterRepoWrapper) List(campaignID string) ([]domain.Monster, error) {
	ptrs, err := w.fs.List(context.Background(), campaignID)
	if err != nil {
		return nil, err
	}
	result := make([]domain.Monster, len(ptrs))
	for i, p := range ptrs {
		result[i] = *p
	}
	return result, nil
}

func (w *monsterRepoWrapper) Delete(campaignID, name string) error {
	return w.fs.Delete(context.Background(), campaignID, name)
}
