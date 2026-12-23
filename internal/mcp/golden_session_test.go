package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// goldenClient talks JSON-RPC over stdio to a real grimorio MCP server process.
type goldenClient struct {
	t      *testing.T
	cmd    *exec.Cmd
	inPipe io.WriteCloser
	stdin  *bufio.Writer
	stdout *bufio.Reader
	stderr *bytes.Buffer
	nextID int
}

func newGoldenClient(t *testing.T, bin, home string) *goldenClient {
	t.Helper()
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "HOME="+home)
	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start mcp server: %v", err)
	}
	gc := &goldenClient{t: t, cmd: cmd, inPipe: stdinPipe, stdin: bufio.NewWriter(stdinPipe), stdout: bufio.NewReaderSize(stdoutPipe, 1024*1024), stderr: stderr, nextID: 1}
	t.Cleanup(func() {
		_ = gc.inPipe.Close()
		done := make(chan error, 1)
		go func() { done <- gc.cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			_ = gc.cmd.Process.Kill()
		}
	})
	return gc
}

func (g *goldenClient) send(method string, params any) map[string]any {
	g.t.Helper()
	req := map[string]any{"jsonrpc": "2.0", "id": g.nextID, "method": method}
	if params != nil {
		req["params"] = params
	}
	id := g.nextID
	g.nextID++
	line, err := json.Marshal(req)
	if err != nil {
		g.t.Fatal(err)
	}
	if _, err := g.stdin.Write(append(line, '\n')); err != nil {
		g.t.Fatalf("write %s: %v (stderr: %s)", method, err, g.stderr.String())
	}
	if err := g.stdin.Flush(); err != nil {
		g.t.Fatalf("flush %s: %v", method, err)
	}
	for {
		respLine, err := g.stdout.ReadString('\n')
		if err != nil {
			g.t.Fatalf("read response for %s: %v (stderr: %s)", method, err, g.stderr.String())
		}
		respLine = strings.TrimSpace(respLine)
		if respLine == "" {
			continue
		}
		var resp map[string]any
		if err := json.Unmarshal([]byte(respLine), &resp); err != nil {
			continue // skip non-JSON noise
		}
		if respID, ok := resp["id"].(float64); !ok || int(respID) != id {
			continue // notification or unrelated message
		}
		if errObj, ok := resp["error"]; ok && errObj != nil {
			g.t.Fatalf("%s returned JSON-RPC error: %v", method, errObj)
		}
		return resp
	}
}

func (g *goldenClient) notify(method string) {
	g.t.Helper()
	line, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method})
	_, _ = g.stdin.Write(append(line, '\n'))
	_ = g.stdin.Flush()
}

// call invokes a tool and returns its text content (failing the test on
// isError or JSON-RPC errors).
func (g *goldenClient) call(name string, args map[string]any) string {
	g.t.Helper()
	resp := g.send("tools/call", map[string]any{"name": name, "arguments": args})
	result, ok := resp["result"].(map[string]any)
	if !ok {
		g.t.Fatalf("%s: missing result: %v", name, resp)
	}
	if isErr, _ := result["isError"].(bool); isErr {
		g.t.Fatalf("%s returned tool error: %v", name, result["content"])
	}
	content, _ := result["content"].([]any)
	if len(content) == 0 {
		return ""
	}
	first, _ := content[0].(map[string]any)
	text, _ := first["text"].(string)
	return text
}

func (g *goldenClient) callMap(name string, args map[string]any) map[string]any {
	g.t.Helper()
	text := g.call(name, args)
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		g.t.Fatalf("%s: response is not JSON: %v\n%s", name, err, text)
	}
	return out
}

// TestGoldenSessionEndToEnd drives a real grimorio MCP server process through
// a scripted session: campaign, character with lore, subclass, spell learning,
// conditions, combat with cast_spell, XP/level-up, decisions, clues, briefing,
// health, checkpoints and artifacts.
func TestGoldenSessionEndToEnd(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "grimorio-test-bin")
	build := exec.Command("go", "build", "-o", bin, "./cmd/grimorio")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build mcp binary: %v\n%s", err, out)
	}
	home := filepath.Join(tmp, "home")
	campaigns := filepath.Join(home, "campaigns")
	if err := os.MkdirAll(filepath.Join(home, ".config", "grimorio"), 0755); err != nil {
		t.Fatal(err)
	}
	cfgData, _ := json.Marshal(map[string]any{"output_dir": campaigns, "compiler_version": 2})
	if err := os.WriteFile(filepath.Join(home, ".config", "grimorio", "config.json"), cfgData, 0644); err != nil {
		t.Fatal(err)
	}

	client := newGoldenClient(t, bin, home)
	initResp := client.send("initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "golden-session", "version": "1.0"},
	})
	if initResp["result"] == nil {
		t.Fatalf("initialize failed: %v", initResp)
	}
	client.notify("notifications/initialized")

	campaign := "golden-session"
	// 1. Campaign + character with lore.
	client.call("create_campaign", map[string]any{
		"name": campaign, "title": "Golden Session", "setting": "A test academy of technomagic",
	})
	created := client.callMap("create_character_lore", map[string]any{
		"campaign": campaign, "name": "Aria", "race": "humano", "class": "mago", "level": float64(5),
		"background": "sabio", "alignment": "NG", "concept": "Aspiring rune-smith",
		"secret": "Hidden heir of House Vane", "goal": "Restore the Arkanum core",
	})
	if _, ok := created["character"]; !ok {
		t.Fatalf("create_character_lore missing character: %v", created)
	}

	// 2. Subclass selection (SRD archetype).
	sub := client.callMap("subclass_select", map[string]any{
		"campaign": campaign, "name": "Aria", "subclass": "School of Evocation",
	})
	if sub["subclass"] != "School of Evocation" {
		t.Fatalf("subclass_select failed: %v", sub)
	}

	// 3. Complete SRD spell lookup and adding Fireball to the sheet.
	lookup := client.callMap("spell_lookup", map[string]any{"campaign": campaign, "query": "Fireball"})
	if lookup["count"].(float64) == 0 {
		t.Fatalf("spell_lookup Fireball empty: %v", lookup)
	}
	client.call("spell_add", map[string]any{
		"campaign": campaign, "name": "Aria", "spell": "Fireball", "level": float64(3), "school": "Evocation",
	})

	// 4. Live state + conditions affecting checks.
	client.call("live_state_patch", map[string]any{
		"campaign": campaign, "session_num": float64(1), "location": "The Sunken Gate",
		"time": "dusk", "goal": "Recover the Arkanum key", "clock_name": "Doom", "clock_value": float64(1), "clock_max": float64(6),
	})
	client.call("sheet_condition_add", map[string]any{"campaign": campaign, "name": "Aria", "condition": "poisoned"})
	check := client.callMap("check_resolve", map[string]any{
		"campaign": campaign, "actor": "Aria", "skill": "arcana", "dc": float64(12), "seed": float64(7),
	})
	if check["disadvantage"] != true {
		t.Fatalf("poisoned character check should have disadvantage: %v", check)
	}
	client.call("sheet_condition_remove", map[string]any{"campaign": campaign, "name": "Aria", "condition": "poisoned"})

	// 5. Combat + cast_spell (Fireball save damage, applied to combatant).
	client.call("combat_start", map[string]any{
		"campaign": campaign,
		"combatants": []any{
			map[string]any{"name": "Aria", "kind": "pc"},
			map[string]any{"name": "Goblin", "kind": "monster", "hp": float64(7), "hp_max": float64(7), "ac": float64(13), "initiative": float64(1)},
			map[string]any{"name": "Goblin Boss", "kind": "monster", "hp": float64(21), "hp_max": float64(21), "ac": float64(15), "initiative": float64(2)},
		},
	})
	client.call("inventory_add", map[string]any{
		"campaign": campaign, "name": "Aria", "item": "Component Pouch", "quantity": float64(1), "type": "misc",
	})
	cast := client.callMap("cast_spell", map[string]any{
		"campaign": campaign, "caster": "Aria", "spell": "Fireball", "slot_level": float64(3),
		"targets": []any{"Goblin", "Goblin Boss"}, "save_modifier": float64(2),
	})
	if cast["slot_used"] != true || cast["save_dc"] == nil {
		t.Fatalf("cast_spell should spend slot and report save DC: %v", cast)
	}
	targetsRes, _ := cast["targets"].([]any)
	if len(targetsRes) != 2 {
		t.Fatalf("cast_spell should resolve 2 targets: %v", cast)
	}
	status := client.callMap("combat_status", map[string]any{"campaign": campaign, "player": true})
	if status["active"] != true {
		t.Fatalf("combat_status should be active: %v", status)
	}
	client.call("combat_turn_next", map[string]any{"campaign": campaign})
	// 6. End combat with XP and auto-level.
	end := client.callMap("combat_end", map[string]any{
		"campaign": campaign, "outcome": "victory", "xp": float64(8000), "auto_level": true, "loot": []any{"ember staff"},
	})
	if end["xp_awarded"].(float64) != 8000 {
		t.Fatalf("combat_end summary wrong: %v", end)
	}
	sheet := client.callMap("sheet_get", map[string]any{"campaign": campaign, "name": "Aria"})
	ch := sheet["character"].(map[string]any)
	if ch["level"].(float64) < 6 {
		t.Fatalf("expected auto level-up after 8000 XP, got level %v", ch["level"])
	}

	// 7. Decisions, clues, recap, briefing and artifacts.
	client.call("record_decision", map[string]any{
		"campaign": campaign, "description": "Spare the goblin prisoner", "choice": "Spared", "scope": "chapter",
	})
	client.call("reveal_clue", map[string]any{
		"campaign": campaign, "clue_id": "clue-gate", "description": "The rune opens the west gate", "source_act": "act-1", "critical": true,
	})
	briefing := client.callMap("session_briefing", map[string]any{"campaign": campaign})
	briefText, _ := briefing["briefing"].(string)
	if !strings.Contains(briefText, "Session 1") || !strings.Contains(briefText, "Aria") {
		t.Fatalf("session_briefing incomplete: %s", briefText)
	}
	if strings.Contains(briefText, "Hidden heir of House Vane") {
		t.Fatalf("session_briefing leaked secret: %s", briefText)
	}
	if briefing["briefing_bytes"].(float64) <= 0 || briefing["briefing_bytes"].(float64) > 4096 {
		t.Fatalf("session_briefing size out of range: %v", briefing["briefing_bytes"])
	}
	health := client.callMap("state_health", map[string]any{"campaign": campaign})
	if health["healthy"] != true {
		t.Fatalf("state_health should be healthy: %v", health)
	}
	client.call("live_checkpoint_save", map[string]any{"campaign": campaign, "label": "after-session-1"})
	art := client.callMap("session_artifacts", map[string]any{"campaign": campaign, "session_num": float64(1)})
	content, _ := art["content"].(string)
	if !strings.Contains(content, "Spare the goblin prisoner") && !strings.Contains(content, "The rune opens the west gate") {
		t.Fatalf("session_artifacts missing decisions/clues: %s", content)
	}
	journal := client.call("journal_export", map[string]any{"campaign": campaign, "format": "md"})
	if !strings.Contains(journal, "# Session journal") || !strings.Contains(journal, "spell_cast") {
		t.Fatalf("journal_export missing spell cast: %s", journal[:minInt(len(journal), 400)])
	}
	if _, err := os.Stat(filepath.Join(campaigns, campaign, "artifacts", "session-1.md")); err != nil {
		t.Fatalf("artifact file missing: %v", err)
	}
	_ = fmt.Sprintf("golden session completed")
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
