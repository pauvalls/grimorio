package services

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

// CombatService runs server-side combat encounters backed by the live state.
type CombatService struct {
	store    *play.Store
	sheets   *SheetService
	roller   *dice.Roller
	monsters *MonsterLibrary
}

// NewCombatService creates a combat service.
func NewCombatService(store *play.Store, sheets *SheetService, roller *dice.Roller) *CombatService {
	if roller == nil {
		roller = dice.NewRoller()
	}
	return &CombatService{store: store, sheets: sheets, roller: roller}
}

// SetMonsterLibrary wires the bestiary/monster library used to autocomplete
// monster combatants and build encounters.
func (s *CombatService) SetMonsterLibrary(lib *MonsterLibrary) { s.monsters = lib }

// CombatantSpec describes one combatant to add at combat start.
type CombatantSpec struct {
	Name            string
	Kind            string // pc, npc, monster (default npc)
	Ref             string
	HP              int
	HPMax           int
	AC              int
	InitMod         int
	Initiative      int // explicit override when non-zero
	Conditions      []string
	Resistances     []string
	Vulnerabilities []string
	Immunities      []string
	Surprised       bool
	Notes           string
	CR              float64
	XP              int
	Actions         []play.CombatAction
	Traits          []play.CombatTrait
}

// CombatDamageOptions configures combat damage.
type CombatDamageOptions struct {
	DamageType           string
	ResolveConcentration bool
}

// Start creates a new combat state and rolls initiative.
func (s *CombatService) Start(campaign string, specs []CombatantSpec, overwrite bool) (*play.CombatState, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	if len(specs) == 0 {
		return nil, fmt.Errorf("at least one combatant is required")
	}
	var result *play.CombatState
	var startDifficulty string
	var startAdjustedXP, startMonsterCount int
	var startGameMode string
	_, err := s.store.UpdateState(campaign, func(st *play.LiveState) error {
		if st.Combat != nil && st.Combat.Active && !overwrite {
			return fmt.Errorf("combat already active; end it first with combat_end")
		}
		startGameMode = st.GameMode
		combatants := make([]play.Combatant, 0, len(specs))
		for i, spec := range specs {
			if spec.Name == "" {
				return fmt.Errorf("combatant %d has empty name", i)
			}
			kind := strings.ToLower(strings.TrimSpace(spec.Kind))
			if kind == "character" || kind == "" {
				if kind == "character" {
					kind = "pc"
				} else {
					kind = "npc"
				}
			}
			initMod := spec.InitMod
			c := play.Combatant{
				ID:              fmt.Sprintf("c%d-%s", i+1, slug(spec.Name)),
				Name:            spec.Name,
				Kind:            kind,
				Ref:             spec.Ref,
				HPMax:           spec.HPMax,
				HPCurrent:       spec.HP,
				AC:              spec.AC,
				Alive:           true,
				Conditions:      append([]string(nil), spec.Conditions...),
				Resistances:     append([]string(nil), spec.Resistances...),
				Vulnerabilities: append([]string(nil), spec.Vulnerabilities...),
				Immunities:      append([]string(nil), spec.Immunities...),
				Surprised:       spec.Surprised,
				Notes:           spec.Notes,
				CR:              spec.CR,
				XP:              spec.XP,
				Actions:         append([]play.CombatAction(nil), spec.Actions...),
				Traits:          append([]play.CombatTrait(nil), spec.Traits...),
			}
			if c.CR > 0 && c.XP <= 0 {
				c.XP = crXP(c.CR)
			}
			if kind == "pc" {
				ch, err := s.sheets.Get(campaign, spec.Name)
				if err != nil {
					return fmt.Errorf("pc %q not found: %w", spec.Name, err)
				}
				c.HPCurrent = ch.HP.Current
				c.HPMax = ch.HP.Maximum
				c.TempHP = ch.HP.Temporary
				c.AC = ch.AC
				c.Alive = ch.HP.Current > 0 && !strings.EqualFold(ch.Status, "dead")
				c.Conditions = conditionsOf(ch)
				initMod = rules5e.Modifier(ch.Stats.DEX)
			} else {
				if s.monsters != nil {
					key := strings.TrimSpace(spec.Ref)
					if key == "" {
						key = spec.Name
					}
					entry, found := s.monsters.Find(campaign, key)
					if !found && key != spec.Name {
						entry, found = s.monsters.Find(campaign, spec.Name)
					}
					if found {
						if c.AC <= 0 {
							c.AC = entry.AC
						}
						if c.HPMax <= 0 {
							c.HPMax = entry.HP
						}
						if c.HPCurrent <= 0 {
							c.HPCurrent = c.HPMax
						}
						if spec.InitMod == 0 && spec.Initiative == 0 && entry.Monster != nil {
							initMod = entry.Monster.Initiative
						}
						if len(c.Actions) == 0 && entry.Monster != nil {
							c.Actions = ParseMonsterActions(entry.Monster.Actions)
						}
						if len(c.Traits) == 0 && entry.Monster != nil {
							c.Traits = ParseMonsterTraits(entry.Monster.Traits)
						}
						if c.CR <= 0 {
							c.CR = entry.CR
						}
						if c.XP <= 0 {
							c.XP = entry.XP
						}
						if c.XP <= 0 && c.CR > 0 {
							c.XP = crXP(c.CR)
						}
						c.Source = entry.Source
						if entry.Monster != nil {
							c.Speed = SpeedString(entry.Monster)
							if len(c.Resistances) == 0 {
								c.Resistances = damageTypesToStrings(entry.Monster.DamageResistances)
							}
							if len(c.Vulnerabilities) == 0 {
								c.Vulnerabilities = damageTypesToStrings(entry.Monster.DamageVulnerabilities)
							}
							if len(c.Immunities) == 0 {
								c.Immunities = damageTypesToStrings(entry.Monster.DamageImmunities)
							}
						}
					}
				}
				if c.HPMax <= 0 {
					c.HPMax = c.HPCurrent
				}
				if c.HPCurrent <= 0 {
					c.HPCurrent = c.HPMax
				}
				if c.HPMax <= 0 {
					return fmt.Errorf("combatant %q requires hp", spec.Name)
				}
			}
			if spec.Initiative != 0 {
				c.Initiative = spec.Initiative
			} else {
				expr := "1d20"
				if initMod > 0 {
					expr = fmt.Sprintf("1d20+%d", initMod)
				} else if initMod < 0 {
					expr = fmt.Sprintf("1d20%d", initMod)
				}
				res, err := s.roller.Roll(expr, dice.Options{})
				if err != nil {
					return err
				}
				c.Initiative = res.Total
			}
			combatants = append(combatants, c)
		}
		sort.SliceStable(combatants, func(i, j int) bool {
			if combatants[i].Initiative != combatants[j].Initiative {
				return combatants[i].Initiative > combatants[j].Initiative
			}
			return combatants[i].Name < combatants[j].Name
		})
		combat := &play.CombatState{
			Active: true, Round: 1, TurnIndex: 0,
			Combatants: combatants, StartedAt: time.Now().UTC(),
		}
		// Encounter balance is best-effort; never block combat start on it.
		if s.sheets != nil {
			partyLevels := []int{}
			for _, c := range combatants {
				if c.Kind != "pc" {
					continue
				}
				if ch, cerr := s.sheets.Get(campaign, c.Name); cerr == nil && ch != nil && ch.Level > 0 {
					partyLevels = append(partyLevels, ch.Level)
				}
			}
			if len(partyLevels) == 0 {
				if chars, lerr := s.sheets.List(campaign); lerr == nil {
					for _, ch := range chars {
						if ch.Level > 0 {
							partyLevels = append(partyLevels, ch.Level)
						}
					}
				}
			}
			monsters := []EncounterMonster{}
			for _, c := range combatants {
				if c.Kind == "pc" {
					continue
				}
				if c.CR > 0 || c.XP > 0 {
					monsters = append(monsters, EncounterMonster{Name: c.Name, CR: c.CR, XP: c.XP})
				}
			}
			if len(partyLevels) > 0 && len(monsters) > 0 {
				if eval, eerr := evaluateEncounter(partyLevels, monsters); eerr == nil {
					balance := encounterResultMap(campaign, eval)
					partySize := len(partyLevels)
					warn := eval.difficulty == "trivial" || eval.difficulty == "easy" ||
						(partySize >= 3 && len(monsters) == 1 && eval.difficulty != "deadly")
					if warn {
						target := "medium"
						if eval.difficulty != "trivial" && eval.difficulty != "easy" {
							target = "hard"
						}
						balance["advice"] = fmt.Sprintf(
							"Encounter is %s: %d adjusted XP (base %d x%.1f) vs thresholds easy %d / medium %d / hard %d / deadly %d for %d PCs (levels %v). A single low-CR monster is not a full fight; use encounter_build(campaign=%q, target=%q) to pick a balanced composition.",
							eval.difficulty, eval.adjusted, eval.baseXP, eval.mult,
							eval.thresholds[0], eval.thresholds[1], eval.thresholds[2], eval.thresholds[3],
							partySize, partyLevels, campaign, target,
						)
						if res, berr := s.BuildEncounter(campaign, EncounterBuildOptions{
							PartyLevels: partyLevels, Target: target, Options: 2,
						}); berr == nil {
							if options, ok := res["options"]; ok {
								balance["suggestions"] = options
							}
						}
					}
					combat.Difficulty = eval.difficulty
					combat.Balance = balance
					startDifficulty = eval.difficulty
					startAdjustedXP = eval.adjusted
					startMonsterCount = len(monsters)
				}
			}
		}
		st.Combat = combat
		result = st.Combat
		return nil
	})
	if err != nil {
		return nil, err
	}
	order := make([]string, 0, len(result.Combatants))
	for _, c := range result.Combatants {
		order = append(order, fmt.Sprintf("%s (%d)", c.Name, c.Initiative))
	}
	_ = s.store.AppendEvent(&play.Event{
		CampaignID: campaign, Kind: "combat_start",
		Text: "Combat started: " + strings.Join(order, ", "),
		Data: map[string]any{
			"order": order, "round": 1, "difficulty": startDifficulty,
			"adjusted_xp": startAdjustedXP, "monster_count": startMonsterCount,
			"game_mode": startGameMode,
		},
	})
	return result, nil
}

func conditionsOf(c *domain.Character) []string {
	out := make([]string, 0, len(c.Conditions))
	for _, cond := range c.Conditions {
		out = append(out, cond.Name)
	}
	if c.Exhaustion > 0 {
		out = append(out, fmt.Sprintf("exhaustion-%d", c.Exhaustion))
	}
	return out
}

func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '_' || r == '-':
			b.WriteRune('-')
		}
	}
	if b.Len() == 0 {
		return "x"
	}
	return b.String()
}

func (s *CombatService) activeCombat(campaign string) (*play.LiveState, *play.CombatState, error) {
	st, err := s.store.LoadState(campaign)
	if err != nil {
		return nil, nil, err
	}
	if st.Combat == nil || !st.Combat.Active {
		return nil, nil, fmt.Errorf("no active combat")
	}
	return st, st.Combat, nil
}

func findCombatant(combat *play.CombatState, target string) *play.Combatant {
	for i := range combat.Combatants {
		if strings.EqualFold(combat.Combatants[i].Name, target) || strings.EqualFold(combat.Combatants[i].ID, target) {
			return &combat.Combatants[i]
		}
	}
	return nil
}

// Next advances to the next combatant, rolling the round over at the end.
// It resets the current combatant's reaction, skips surprised combatants in
// round 1, and expires timed conditions when a round rolls over.
func (s *CombatService) Next(campaign string) (*play.CombatState, error) {
	var result *play.CombatState
	type expiredCond struct{ name, cond string }
	var expired []expiredCond
	var skipped []string
	_, err := s.store.UpdateState(campaign, func(st *play.LiveState) error {
		if st.Combat == nil || !st.Combat.Active {
			return fmt.Errorf("no active combat")
		}
		c := st.Combat
		if len(c.Combatants) == 0 {
			result = c
			return nil
		}
		attempts := 0
		for {
			c.TurnIndex++
			if c.TurnIndex >= len(c.Combatants) {
				c.TurnIndex = 0
				c.Round++
				for i := range c.Combatants {
					cb := &c.Combatants[i]
					if len(cb.ConditionRounds) == 0 {
						continue
					}
					for cond, rounds := range cb.ConditionRounds {
						rounds--
						if rounds <= 0 {
							delete(cb.ConditionRounds, cond)
							out := cb.Conditions[:0]
							for _, existing := range cb.Conditions {
								if !strings.EqualFold(existing, cond) {
									out = append(out, existing)
								}
							}
							cb.Conditions = out
							if cb.Kind == "pc" {
								expired = append(expired, expiredCond{cb.Name, cond})
							}
						} else {
							cb.ConditionRounds[cond] = rounds
						}
					}
				}
			}
			cur := c.Current()
			if cur != nil {
				cur.ReactionsUsed = false
			}
			if cur != nil && cur.Surprised && c.Round == 1 && attempts < len(c.Combatants) {
				cur.Surprised = false
				skipped = append(skipped, cur.Name)
				attempts++
				continue
			}
			break
		}
		result = c
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, ex := range expired {
		_, _ = s.sheets.RemoveCondition(campaign, ex.name, ex.cond)
		_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "condition_expired", Actor: ex.name, Text: fmt.Sprintf("%s's condition %s expired", ex.name, ex.cond), Refs: []string{ex.name, ex.cond}})
	}
	if cur := result.Current(); cur != nil {
		_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "combat_turn", Text: fmt.Sprintf("Round %d: %s's turn", result.Round, cur.Name), SessionNum: 0, Data: map[string]any{"skipped_surprised": skipped}})
	}
	return result, nil
}

// Damage applies damage to a combatant, syncing PC sheets. Sheet operations
// run outside the live-state lock to avoid re-entrant journal deadlocks.
func (s *CombatService) Damage(campaign, target string, amount int, opts CombatDamageOptions) (*play.CombatState, []string, error) {
	if amount < 0 {
		return nil, nil, fmt.Errorf("damage amount cannot be negative")
	}
	st, err := s.store.LoadState(campaign)
	if err != nil {
		return nil, nil, err
	}
	if st.Combat == nil || !st.Combat.Active {
		return nil, nil, fmt.Errorf("no active combat")
	}
	pre := findCombatant(st.Combat, target)
	if pre == nil {
		return nil, nil, fmt.Errorf("combatant %q not found", target)
	}
	notes := []string{}
	amount, modNotes := adjustCombatDamage(amount, opts.DamageType, pre.Resistances, pre.Vulnerabilities, pre.Immunities)
	notes = append(notes, modNotes...)
	var sheetChar *domain.Character
	if pre.Kind == "pc" {
		ch, n, err := s.sheets.Damage(campaign, pre.Name, amount, DamageOptions{DamageType: opts.DamageType, ResolveConcentration: true})
		if err != nil {
			return nil, nil, err
		}
		notes = append(notes, n...)
		sheetChar = ch
	}
	var result *play.CombatState
	_, err = s.store.UpdateState(campaign, func(state *play.LiveState) error {
		if state.Combat == nil || !state.Combat.Active {
			return fmt.Errorf("no active combat")
		}
		c := findCombatant(state.Combat, pre.Name)
		if c == nil {
			return fmt.Errorf("combatant %q not found", target)
		}
		if sheetChar != nil {
			c.HPCurrent = sheetChar.HP.Current
			c.HPMax = sheetChar.HP.Maximum
			c.TempHP = sheetChar.HP.Temporary
			c.Conditions = conditionsOf(sheetChar)
			c.Alive = sheetChar.HP.Current > 0 && !strings.EqualFold(sheetChar.Status, "dead")
		} else {
			remaining := amount
			if c.TempHP > 0 {
				absorbed := min(remaining, c.TempHP)
				c.TempHP -= absorbed
				remaining -= absorbed
			}
			c.HPCurrent -= remaining
			if c.HPCurrent <= 0 {
				c.HPCurrent = 0
				c.Alive = false
				if !combatContains(c.Conditions, "dead") {
					c.Conditions = append(c.Conditions, "dead")
				}
				notes = append(notes, fmt.Sprintf("%s drops to 0 HP", c.Name))
			}
			if opts.DamageType != "" {
				notes = append(notes, fmt.Sprintf("%s takes %d %s damage", c.Name, amount, opts.DamageType))
			} else {
				notes = append(notes, fmt.Sprintf("%s takes %d damage", c.Name, amount))
			}
		}
		result = state.Combat
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return result, notes, nil
}

func combatContains(list []string, want string) bool {
	for _, v := range list {
		if strings.EqualFold(v, want) {
			return true
		}
	}
	return false
}

// Heal restores combatant HP.
func (s *CombatService) Heal(campaign, target string, amount int) (*play.CombatState, []string, error) {
	if amount < 0 {
		return nil, nil, fmt.Errorf("heal amount cannot be negative")
	}
	st, err := s.store.LoadState(campaign)
	if err != nil {
		return nil, nil, err
	}
	if st.Combat == nil || !st.Combat.Active {
		return nil, nil, fmt.Errorf("no active combat")
	}
	pre := findCombatant(st.Combat, target)
	if pre == nil {
		return nil, nil, fmt.Errorf("combatant %q not found", target)
	}
	notes := []string{}
	var sheetChar *domain.Character
	if pre.Kind == "pc" {
		ch, n, err := s.sheets.Heal(campaign, pre.Name, amount)
		if err != nil {
			return nil, nil, err
		}
		notes = append(notes, n...)
		sheetChar = ch
	}
	var result *play.CombatState
	_, err = s.store.UpdateState(campaign, func(state *play.LiveState) error {
		if state.Combat == nil || !state.Combat.Active {
			return fmt.Errorf("no active combat")
		}
		c := findCombatant(state.Combat, pre.Name)
		if c == nil {
			return fmt.Errorf("combatant %q not found", target)
		}
		if sheetChar != nil {
			c.HPCurrent = sheetChar.HP.Current
			c.HPMax = sheetChar.HP.Maximum
			c.Conditions = conditionsOf(sheetChar)
			c.Alive = sheetChar.HP.Current > 0 && !strings.EqualFold(sheetChar.Status, "dead")
		} else if !c.Alive {
			notes = append(notes, fmt.Sprintf("%s is dead and cannot be healed", c.Name))
		} else {
			before := c.HPCurrent
			c.HPCurrent += amount
			if c.HPCurrent > c.HPMax {
				c.HPCurrent = c.HPMax
			}
			notes = append(notes, fmt.Sprintf("%s healed %d HP (%d -> %d)", c.Name, c.HPCurrent-before, before, c.HPCurrent))
		}
		result = state.Combat
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return result, notes, nil
}

// AddCondition adds a condition to a combatant.
func (s *CombatService) AddCondition(campaign, target, condition string) (*play.CombatState, error) {
	return s.AddConditionRounds(campaign, target, condition, 0)
}

// AddConditionRounds adds a condition with an optional duration in rounds.
// Timed conditions expire automatically when the round rolls over.
func (s *CombatService) AddConditionRounds(campaign, target, condition string, rounds int) (*play.CombatState, error) {
	if condition == "" {
		return nil, fmt.Errorf("condition is required")
	}
	st, err := s.store.LoadState(campaign)
	if err != nil {
		return nil, err
	}
	if st.Combat == nil || !st.Combat.Active {
		return nil, fmt.Errorf("no active combat")
	}
	pre := findCombatant(st.Combat, target)
	if pre == nil {
		return nil, fmt.Errorf("combatant %q not found", target)
	}
	var conds []string
	if pre.Kind == "pc" {
		if _, err := s.sheets.AddConditionRounds(campaign, pre.Name, condition, "combat", rounds); err != nil {
			return nil, err
		}
		if ch, err := s.sheets.Get(campaign, pre.Name); err == nil {
			conds = conditionsOf(ch)
		}
	}
	var result *play.CombatState
	_, err = s.store.UpdateState(campaign, func(state *play.LiveState) error {
		if state.Combat == nil || !state.Combat.Active {
			return fmt.Errorf("no active combat")
		}
		c := findCombatant(state.Combat, pre.Name)
		if c == nil {
			return fmt.Errorf("combatant %q not found", target)
		}
		if pre.Kind == "pc" {
			c.Conditions = conds
		} else if !combatContains(c.Conditions, condition) {
			c.Conditions = append(c.Conditions, condition)
		}
		if rounds > 0 {
			if c.ConditionRounds == nil {
				c.ConditionRounds = map[string]int{}
			}
			c.ConditionRounds[strings.ToLower(condition)] = rounds
		}
		result = state.Combat
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// RemoveCondition removes a condition from a combatant.
func (s *CombatService) RemoveCondition(campaign, target, condition string) (*play.CombatState, error) {
	st, err := s.store.LoadState(campaign)
	if err != nil {
		return nil, err
	}
	if st.Combat == nil || !st.Combat.Active {
		return nil, fmt.Errorf("no active combat")
	}
	pre := findCombatant(st.Combat, target)
	if pre == nil {
		return nil, fmt.Errorf("combatant %q not found", target)
	}
	var conds []string
	if pre.Kind == "pc" {
		if _, err := s.sheets.RemoveCondition(campaign, pre.Name, condition); err != nil {
			return nil, err
		}
		if ch, err := s.sheets.Get(campaign, pre.Name); err == nil {
			conds = conditionsOf(ch)
		}
	}
	var result *play.CombatState
	_, err = s.store.UpdateState(campaign, func(state *play.LiveState) error {
		if state.Combat == nil || !state.Combat.Active {
			return fmt.Errorf("no active combat")
		}
		c := findCombatant(state.Combat, pre.Name)
		if c == nil {
			return fmt.Errorf("combatant %q not found", target)
		}
		if pre.Kind == "pc" {
			c.Conditions = conds
		} else {
			out := c.Conditions[:0]
			for _, cond := range c.Conditions {
				if !strings.EqualFold(cond, condition) {
					out = append(out, cond)
				}
			}
			c.Conditions = out
		}
		if c.ConditionRounds != nil {
			delete(c.ConditionRounds, strings.ToLower(condition))
		}
		result = state.Combat
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// adjustCombatDamage applies immunity, resistance and vulnerability to a
// damage amount based on the damage type.
func adjustCombatDamage(amount int, dtype string, resistances, vulnerabilities, immunities []string) (int, []string) {
	notes := []string{}
	dt := strings.ToLower(strings.TrimSpace(dtype))
	if dt == "" || amount <= 0 {
		return amount, notes
	}
	match := func(list []string) bool {
		for _, item := range list {
			if strings.EqualFold(strings.TrimSpace(item), dt) || strings.Contains(strings.ToLower(item), dt) {
				return true
			}
		}
		return false
	}
	if match(immunities) {
		notes = append(notes, fmt.Sprintf("immune to %s damage (0)", dt))
		return 0, notes
	}
	isRes := match(resistances)
	isVuln := match(vulnerabilities)
	if isRes && isVuln {
		return amount, notes
	}
	if isRes {
		notes = append(notes, fmt.Sprintf("resistant to %s damage (halved)", dt))
		return amount / 2, notes
	}
	if isVuln {
		notes = append(notes, fmt.Sprintf("vulnerable to %s damage (doubled)", dt))
		return amount * 2, notes
	}
	return amount, notes
}

// Status returns combat state; when playerView is true, non-PC HP and AC are
// reduced to qualitative bands.
func (s *CombatService) Status(campaign string, playerView bool) (map[string]any, error) {
	st, err := s.store.LoadState(campaign)
	if err != nil {
		return nil, err
	}
	if st.Combat == nil || !st.Combat.Active {
		return map[string]any{"active": false}, nil
	}
	c := st.Combat
	rows := make([]map[string]any, 0, len(c.Combatants))
	order := make([]string, 0, len(c.Combatants))
	for i, cb := range c.Combatants {
		order = append(order, initiativeOrderLabel(cb, i == c.TurnIndex))
		row := map[string]any{
			"id": cb.ID, "name": cb.Name, "kind": cb.Kind, "initiative": cb.Initiative,
			"conditions": cb.Conditions, "alive": cb.Alive, "current": i == c.TurnIndex,
			"surprised": cb.Surprised, "reactions_used": cb.ReactionsUsed,
		}
		if playerView && cb.Kind != "pc" {
			row["hp"] = hpBand(cb.HPCurrent, cb.HPMax)
			row["dead"] = !cb.Alive
		} else {
			row["hp_current"] = cb.HPCurrent
			row["hp_max"] = cb.HPMax
			row["temp_hp"] = cb.TempHP
			row["ac"] = cb.AC
			row["notes"] = cb.Notes
			if cb.Kind != "pc" {
				row["actions"] = combatActionsToMaps(cb.Actions)
				row["traits"] = combatTraitsToMaps(cb.Traits)
				row["cr"] = cb.CR
				row["xp"] = cb.XP
				row["speed"] = cb.Speed
				row["source"] = cb.Source
				row["condition_rounds"] = cb.ConditionRounds
			}
		}
		if cb.Kind == "pc" && s.sheets != nil {
			if ch, err := s.sheets.Get(campaign, cb.Name); err == nil && ch != nil {
				row["death_saves"] = map[string]int{"successes": ch.DeathSaves.Successes, "failures": ch.DeathSaves.Failures}
				if ch.Concentration != "" {
					row["concentration"] = ch.Concentration
				}
			}
		}
		rows = append(rows, row)
	}
	res := map[string]any{
		"active": true, "round": c.Round, "turn_index": c.TurnIndex,
		"combatants": rows, "order": order,
		"difficulty": c.Difficulty, "balance": c.Balance,
	}
	if cur := c.Current(); cur != nil {
		res["current_combatant"] = cur.Name
	}
	return res, nil
}

func initiativeOrderLabel(cb play.Combatant, current bool) string {
	label := fmt.Sprintf("%s (%d)", cb.Name, cb.Initiative)
	if current {
		return "▶ " + label
	}
	return label
}

func hpBand(current, max int) string {
	if current <= 0 {
		return "down"
	}
	if max <= 0 {
		return "unknown"
	}
	ratio := float64(current) / float64(max)
	switch {
	case ratio >= 1:
		return "unhurt"
	case ratio > 0.5:
		return "hurt"
	default:
		return "bloodied"
	}
}

// End finishes the active combat, optionally awarding XP and reporting loot.
func (s *CombatService) End(campaign, outcome string, xp int, autoLevel bool, loot []string) (map[string]any, error) {
	_, combat, err := s.activeCombat(campaign)
	if err != nil {
		return nil, err
	}
	pcNames := []string{}
	survivors := []string{}
	for _, c := range combat.Combatants {
		if c.Kind == "pc" {
			pcNames = append(pcNames, c.Name)
		}
		if c.Alive {
			survivors = append(survivors, c.Name)
		}
	}
	summary := map[string]any{
		"outcome": outcome, "rounds": combat.Round, "survivors": survivors,
		"loot": loot, "xp_awarded": xp,
	}
	if xp > 0 {
		xpResults, xerr := s.sheets.AwardPartyXP(campaign, pcNames, xp, autoLevel)
		if xerr != nil {
			summary["xp_error"] = xerr.Error()
		} else {
			summary["xp_results"] = xpResults
		}
	}
	rounds := combat.Round
	_, err = s.store.UpdateState(campaign, func(state *play.LiveState) error {
		state.Combat = nil
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = s.store.AppendEvent(&play.Event{
		CampaignID: campaign, Kind: "combat_end",
		Text: fmt.Sprintf("Combat ended (%s) after %d rounds", outcome, rounds),
		Data: summary, Visibility: play.VisibilityPlayer,
	})
	return summary, nil
}

// DeathSave rolls a death saving throw for a PC combatant and syncs the sheet.
func (s *CombatService) DeathSave(campaign, target string) (*play.CombatState, *DeathSaveOutcome, error) {
	st, err := s.store.LoadState(campaign)
	if err != nil {
		return nil, nil, err
	}
	if st.Combat == nil || !st.Combat.Active {
		return nil, nil, fmt.Errorf("no active combat")
	}
	pre := findCombatant(st.Combat, target)
	if pre == nil {
		return nil, nil, fmt.Errorf("combatant %q not found", target)
	}
	if pre.Kind != "pc" {
		return nil, nil, fmt.Errorf("death saves apply to PCs only")
	}
	ch, outcome, err := s.sheets.DeathSave(campaign, pre.Name)
	if err != nil {
		return nil, nil, err
	}
	var result *play.CombatState
	_, err = s.store.UpdateState(campaign, func(state *play.LiveState) error {
		if state.Combat == nil || !state.Combat.Active {
			return fmt.Errorf("no active combat")
		}
		c := findCombatant(state.Combat, pre.Name)
		if c == nil {
			return fmt.Errorf("combatant %q not found", target)
		}
		c.HPCurrent = ch.HP.Current
		c.HPMax = ch.HP.Maximum
		c.Conditions = conditionsOf(ch)
		c.Alive = ch.HP.Current > 0 && !strings.EqualFold(ch.Status, "dead")
		result = state.Combat
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return result, outcome, nil
}

// Stabilize stabilizes a 0 HP combatant (PC sheet synced when applicable).
func (s *CombatService) Stabilize(campaign, target string) (*play.CombatState, []string, error) {
	st, err := s.store.LoadState(campaign)
	if err != nil {
		return nil, nil, err
	}
	if st.Combat == nil || !st.Combat.Active {
		return nil, nil, fmt.Errorf("no active combat")
	}
	pre := findCombatant(st.Combat, target)
	if pre == nil {
		return nil, nil, fmt.Errorf("combatant %q not found", target)
	}
	notes := []string{}
	var sheetChar *domain.Character
	if pre.Kind == "pc" {
		ch, n, err := s.sheets.Stabilize(campaign, pre.Name)
		if err != nil {
			return nil, nil, err
		}
		sheetChar = ch
		notes = append(notes, n...)
	}
	var result *play.CombatState
	_, err = s.store.UpdateState(campaign, func(state *play.LiveState) error {
		if state.Combat == nil || !state.Combat.Active {
			return fmt.Errorf("no active combat")
		}
		c := findCombatant(state.Combat, pre.Name)
		if c == nil {
			return fmt.Errorf("combatant %q not found", target)
		}
		if sheetChar != nil {
			c.HPCurrent = sheetChar.HP.Current
			c.Conditions = conditionsOf(sheetChar)
			c.Alive = sheetChar.HP.Current > 0 && !strings.EqualFold(sheetChar.Status, "dead")
		} else if !combatContains(c.Conditions, "stable") {
			c.Conditions = append(c.Conditions, "stable")
			notes = append(notes, c.Name+" is stable")
		}
		result = state.Combat
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return result, notes, nil
}

// EncounterMonster describes a monster for encounter budgeting.
type EncounterMonster struct {
	Name string  `json:"name,omitempty"`
	CR   float64 `json:"cr"`
	XP   int     `json:"xp,omitempty"`
}

// encounterThresholds is the optional rules XP budget per character level:
// easy, medium, hard, deadly.
var encounterThresholds = [21][4]int{
	{}, {25, 50, 75, 100}, {50, 100, 150, 200}, {75, 150, 225, 400}, {125, 250, 375, 500},
	{250, 500, 750, 1100}, {300, 600, 900, 1400}, {350, 750, 1100, 1700}, {450, 900, 1400, 2100},
	{550, 1100, 1600, 2400}, {600, 1200, 1900, 2800}, {800, 1600, 2400, 3600},
	{1000, 2000, 3000, 4500}, {1100, 2200, 3400, 5100}, {1250, 2500, 3800, 5700},
	{1400, 2800, 4300, 6400}, {1600, 3200, 4800, 7200}, {2000, 3900, 5900, 8800},
	{2100, 4200, 6300, 9500}, {2200, 4900, 7300, 10900}, {2500, 5700, 8500, 12700},
}

func crXP(cr float64) int {
	switch {
	case cr <= 0:
		return 10
	case cr <= 0.125:
		return 25
	case cr <= 0.25:
		return 50
	case cr <= 0.5:
		return 100
	case cr <= 1:
		return 200
	case cr <= 2:
		return 450
	case cr <= 3:
		return 700
	case cr <= 4:
		return 1100
	case cr <= 5:
		return 1800
	case cr <= 6:
		return 2300
	case cr <= 7:
		return 2900
	case cr <= 8:
		return 3900
	case cr <= 9:
		return 5000
	case cr <= 10:
		return 5900
	case cr <= 11:
		return 7200
	case cr <= 12:
		return 8400
	case cr <= 13:
		return 10000
	case cr <= 14:
		return 11500
	case cr <= 15:
		return 13000
	case cr <= 16:
		return 15000
	case cr <= 17:
		return 18000
	case cr <= 18:
		return 20000
	case cr <= 19:
		return 22000
	case cr <= 20:
		return 25000
	case cr <= 21:
		return 33000
	case cr <= 22:
		return 41000
	case cr <= 23:
		return 50000
	case cr <= 24:
		return 62000
	case cr <= 25:
		return 75000
	case cr <= 26:
		return 90000
	case cr <= 27:
		return 105000
	case cr <= 28:
		return 120000
	case cr <= 29:
		return 135000
	default:
		return 155000
	}
}

func encounterMultiplier(count int) float64 {
	switch {
	case count <= 1:
		return 1
	case count == 2:
		return 1.5
	case count <= 6:
		return 2
	case count <= 10:
		return 2.5
	case count <= 14:
		return 3
	default:
		return 4
	}
}

type encounterEvaluation struct {
	partyLevels    []int
	partySize      int
	monsters       []EncounterMonster
	rows           []map[string]any
	baseXP         int
	baseMult       float64
	mult           float64
	adjusted       int
	thresholds     [4]int
	difficulty     string
	adventuringDay int
}

func evaluateEncounter(partyLevels []int, monsters []EncounterMonster) (encounterEvaluation, error) {
	if len(monsters) == 0 {
		return encounterEvaluation{}, fmt.Errorf("at least one monster is required")
	}
	if len(partyLevels) == 0 {
		return encounterEvaluation{}, fmt.Errorf("no party members found; pass party_levels")
	}
	eval := encounterEvaluation{
		partyLevels: append([]int(nil), partyLevels...),
		partySize:   len(partyLevels),
		monsters:    append([]EncounterMonster(nil), monsters...),
	}
	for _, lvl := range partyLevels {
		lvl = clampPartyLevel(lvl)
		for i := 0; i < 4; i++ {
			eval.thresholds[i] += encounterThresholds[lvl][i]
		}
		eval.adventuringDay += adventuringDayXPPerCharacter[lvl]
	}
	eval.rows = make([]map[string]any, 0, len(monsters))
	for _, m := range monsters {
		xp := m.XP
		if xp <= 0 {
			xp = crXP(m.CR)
		}
		eval.baseXP += xp
		eval.rows = append(eval.rows, map[string]any{"name": m.Name, "cr": m.CR, "xp": xp})
	}
	eval.baseMult = encounterMultiplier(len(monsters))
	eval.mult = eval.baseMult
	if eval.partySize < 3 {
		eval.mult = nextHigherMultiplier(eval.baseMult)
	} else if eval.partySize >= 6 {
		eval.mult = nextLowerMultiplier(eval.baseMult)
	}
	eval.adjusted = int(float64(eval.baseXP) * eval.mult)
	eval.difficulty = "trivial"
	switch {
	case eval.adjusted >= eval.thresholds[3]:
		eval.difficulty = "deadly"
	case eval.adjusted >= eval.thresholds[2]:
		eval.difficulty = "hard"
	case eval.adjusted >= eval.thresholds[1]:
		eval.difficulty = "medium"
	case eval.adjusted >= eval.thresholds[0]:
		eval.difficulty = "easy"
	}
	return eval, nil
}

func clampPartyLevel(lvl int) int {
	if lvl < 1 {
		return 1
	}
	if lvl > 20 {
		return 20
	}
	return lvl
}

func encounterThresholdsMap(thresholds [4]int) map[string]int {
	return map[string]int{
		"easy": thresholds[0], "medium": thresholds[1],
		"hard": thresholds[2], "deadly": thresholds[3],
	}
}

func encounterResultMap(campaign string, eval encounterEvaluation) map[string]any {
	return map[string]any{
		"campaign": campaign, "party_levels": eval.partyLevels, "party_size": eval.partySize,
		"monsters": eval.rows, "monster_count": len(eval.monsters), "base_xp": eval.baseXP,
		"base_multiplier": eval.baseMult, "multiplier": eval.mult, "adjusted_xp": eval.adjusted,
		"thresholds":             encounterThresholdsMap(eval.thresholds),
		"difficulty":             eval.difficulty,
		"adventuring_day_budget": eval.adventuringDay,
	}
}

// CheckEncounter estimates encounter difficulty against the party thresholds.
func (s *CombatService) CheckEncounter(campaign string, partyLevels []int, monsters []EncounterMonster) (map[string]any, error) {
	if len(monsters) == 0 {
		return nil, fmt.Errorf("at least one monster is required")
	}
	if len(partyLevels) == 0 && s.sheets != nil {
		chars, err := s.sheets.List(campaign)
		if err == nil {
			for _, ch := range chars {
				if ch.Level > 0 {
					partyLevels = append(partyLevels, ch.Level)
				}
			}
		}
	}
	if len(partyLevels) == 0 {
		return nil, fmt.Errorf("no party members found; pass party_levels")
	}
	eval, err := evaluateEncounter(partyLevels, monsters)
	if err != nil {
		return nil, err
	}
	return encounterResultMap(campaign, eval), nil
}

// nextHigherMultiplier returns the next encounter multiplier up ( Grimorio design table:
// parties with fewer than three adventurers use the next highest multiplier).
func nextHigherMultiplier(m float64) float64 {
	switch m {
	case 1:
		return 1.5
	case 1.5:
		return 2
	case 2:
		return 2.5
	case 2.5:
		return 3
	case 3:
		return 4
	default:
		return 5
	}
}

// nextLowerMultiplier returns the next encounter multiplier down ( Grimorio design table:
// parties with six or more adventurers use the next lowest multiplier).
func nextLowerMultiplier(m float64) float64 {
	switch m {
	case 1:
		return 0.5
	case 1.5:
		return 1
	case 2:
		return 1.5
	case 2.5:
		return 2
	case 3:
		return 2.5
	default:
		return 3
	}
}

// adventuringDayXPPerCharacter is the Grimorio adventuring day XP table.
var adventuringDayXPPerCharacter = [21]int{
	0, 300, 600, 1200, 1700, 3500, 4000, 5000, 6000, 7500, 9000,
	10500, 11500, 13500, 15000, 18000, 20000, 25000, 27000, 30000, 40000,
}

// MoraleCheck resolves the optional morale rule (Grimorio design table): a DC 10 Wisdom
// saving throw for a creature or group. On a failure the target flees or
// surrenders (applied as a condition when apply is true).
func (s *CombatService) MoraleCheck(campaign, target string, dc, modifier int, advantage, disadvantage bool, onFail string, apply bool) (map[string]any, error) {
	if target == "" {
		return nil, fmt.Errorf("target is required")
	}
	if dc <= 0 {
		dc = 10
	}
	if onFail == "" {
		onFail = "fleeing"
	}
	if onFail != "fleeing" && onFail != "surrendered" {
		return nil, fmt.Errorf("on_fail must be fleeing or surrendered")
	}
	expr := "1d20"
	if modifier > 0 {
		expr = fmt.Sprintf("1d20+%d", modifier)
	} else if modifier < 0 {
		expr = fmt.Sprintf("1d20%d", modifier)
	}
	res, err := s.roller.Roll(expr, dice.Options{Advantage: advantage, Disadvantage: disadvantage})
	if err != nil {
		return nil, err
	}
	passed := res.Total >= dc
	out := map[string]any{
		"campaign": campaign, "target": target, "dc": dc, "modifier": modifier,
		"roll": res.Total, "passed": passed, "outcome": "holds",
		"crit": res.Crit, "fumble": res.Fumble,
	}
	if !passed {
		out["outcome"] = onFail
		out["applied"] = false
		if apply {
			var updated *play.CombatState
			_, uerr := s.store.UpdateState(campaign, func(state *play.LiveState) error {
				if state.Combat == nil || !state.Combat.Active {
					return fmt.Errorf("no active combat")
				}
				c := findCombatant(state.Combat, target)
				if c == nil {
					return fmt.Errorf("combatant %q not found", target)
				}
				if !combatContains(c.Conditions, onFail) {
					c.Conditions = append(c.Conditions, onFail)
				}
				updated = state.Combat
				return nil
			})
			if uerr != nil {
				out["apply_error"] = uerr.Error()
			} else {
				out["applied"] = true
				out["combat"] = updated
			}
		}
	}
	_ = s.store.AppendEvent(&play.Event{
		CampaignID: campaign, Kind: "morale",
		Text: fmt.Sprintf("Morale check %s: %d vs DC %d (%s)", target, res.Total, dc, out["outcome"]),
		Data: map[string]any{"target": target, "roll": res.Total, "dc": dc, "passed": passed, "outcome": out["outcome"]},
	})
	return out, nil
}

// AttackOptions configures one or more attacks (multiattack, reaction).
type AttackOptions struct {
	Campaign     string
	Attacker     string
	Target       string
	AC           int
	AttackBonus  int // optional override (e.g. monster attack bonus)
	Ability      string
	DamageExpr   string
	DamageType   string
	Advantage    bool
	Disadvantage bool
	Apply        bool
	Melee        bool
	MaxAttacks   int
}

func (s *CombatService) effectsFor(campaign, name string) ConditionEffects {
	if ch, err := s.sheets.Get(campaign, name); err == nil {
		return EffectsFromCharacter(ch)
	}
	if st, err := s.store.LoadState(campaign); err == nil && st.Combat != nil {
		for _, cb := range st.Combat.Combatants {
			if strings.EqualFold(cb.Name, name) || strings.EqualFold(cb.ID, name) {
				return EffectsFromNames(cb.Conditions, 0)
			}
		}
	}
	return ConditionEffects{}
}

// PerformAttacks resolves one or more attacks from attacker against target.
func (s *CombatService) PerformAttacks(opts AttackOptions) (map[string]any, error) {
	if opts.Campaign == "" || opts.Attacker == "" || opts.Target == "" {
		return nil, fmt.Errorf("campaign, attacker and target are required")
	}
	if opts.MaxAttacks <= 0 {
		opts.MaxAttacks = 1
	}
	if opts.MaxAttacks > 20 {
		opts.MaxAttacks = 20
	}
	st, err := s.store.LoadState(opts.Campaign)
	if err != nil {
		return nil, err
	}
	attackerEff := s.effectsFor(opts.Campaign, opts.Attacker)
	targetEff := s.effectsFor(opts.Campaign, opts.Target)
	if len(attackerEff.CannotAct) > 0 {
		return nil, fmt.Errorf("%s cannot act (%s)", opts.Attacker, strings.Join(attackerEff.CannotAct, "; "))
	}
	attackBonus := opts.AttackBonus
	abilityMod := 0
	var attackerChar *domain.Character
	if ch, cerr := s.sheets.Get(opts.Campaign, opts.Attacker); cerr == nil {
		attackerChar = ch
		scores := spellScores(ch.Stats)
		ability := strings.ToLower(opts.Ability)
		if ability == "" {
			ability = "str"
			if scores["dex"] > scores["str"] {
				ability = "dex"
			}
		}
		if _, ok := scores[ability]; !ok {
			return nil, fmt.Errorf("unknown ability %q", opts.Ability)
		}
		abilityMod = rules5e.Modifier(scores[ability])
		if attackBonus <= 0 {
			attackBonus = abilityMod + rules5e.ProficiencyBonus(ch.Level)
		}
	}
	if attackBonus <= 0 {
		return nil, fmt.Errorf("attacker %q has no character sheet; pass attack_bonus", opts.Attacker)
	}
	damageExpr := opts.DamageExpr
	if damageExpr == "" {
		if attackerChar != nil {
			if abilityMod >= 0 {
				damageExpr = fmt.Sprintf("1d8+%d", abilityMod)
			} else {
				damageExpr = fmt.Sprintf("1d8%d", abilityMod)
			}
		} else {
			damageExpr = "1d6"
		}
	}
	damageType := opts.DamageType
	ac := opts.AC
	if ac <= 0 {
		if st.Combat != nil && st.Combat.Active {
			for _, cb := range st.Combat.Combatants {
				if strings.EqualFold(cb.Name, opts.Target) || strings.EqualFold(cb.ID, opts.Target) {
					ac = cb.AC
					break
				}
			}
		}
	}
	if ac <= 0 {
		if tch, terr := s.sheets.Get(opts.Campaign, opts.Target); terr == nil {
			ac = tch.AC
		}
	}
	if ac <= 0 {
		return nil, fmt.Errorf("target AC unknown: pass ac")
	}
	adv, dis := opts.Advantage, opts.Disadvantage
	if len(attackerEff.AttackAdv) > 0 || len(targetEff.IncomingAttackAdv) > 0 {
		adv = true
	}
	if len(attackerEff.AttackDis) > 0 || len(targetEff.IncomingAttackDis) > 0 {
		dis = true
	}
	if adv && dis {
		adv, dis = false, false
	}
	expr := "1d20"
	if attackBonus > 0 {
		expr = fmt.Sprintf("1d20+%d", attackBonus)
	}
	rows := make([]map[string]any, 0, opts.MaxAttacks)
	notes := []string{}
	hits := 0
	totalDamage := 0
	for i := 0; i < opts.MaxAttacks; i++ {
		roll, rerr := s.roller.Roll(expr, dice.Options{Advantage: adv, Disadvantage: dis})
		if rerr != nil {
			return nil, rerr
		}
		hit := roll.Crit || (!roll.Fumble && roll.Total >= ac)
		crit := roll.Crit
		if hit && opts.Melee && len(targetEff.AutoCritMelee) > 0 {
			crit = true
		}
		row := map[string]any{
			"attack": i + 1, "total": roll.Total, "hit": hit, "crit": crit, "fumble": roll.Fumble,
		}
		if hit {
			hits++
			dExpr := damageExpr
			if crit {
				dExpr = doubleDiceForSpell(dExpr)
			}
			dmg, derr := s.roller.Roll(dExpr, dice.Options{})
			if derr != nil {
				return nil, derr
			}
			row["damage"] = dmg.Total
			row["damage_type"] = damageType
			totalDamage += dmg.Total
			if opts.Apply {
				if _, n, aerr := s.Damage(opts.Campaign, opts.Target, dmg.Total, CombatDamageOptions{DamageType: damageType}); aerr == nil {
					row["applied"] = true
					notes = append(notes, n...)
				} else {
					row["apply_error"] = aerr.Error()
				}
			}
		}
		rows = append(rows, row)
	}
	out := map[string]any{
		"campaign": opts.Campaign, "attacker": opts.Attacker, "target": opts.Target,
		"ac": ac, "attack_bonus": attackBonus, "attack_count": opts.MaxAttacks, "hits": hits,
		"damage_total": totalDamage, "attacks": rows, "notes": notes,
		"advantage": adv, "disadvantage": dis,
		"condition_effects": append(attackerEff.Notes(), targetEff.Notes()...),
	}
	if s.store != nil {
		_ = s.store.AppendEvent(&play.Event{
			CampaignID: opts.Campaign, Kind: "attack", Actor: opts.Attacker,
			Text: fmt.Sprintf("%s attacks %s %d time(s): %d hit(s), %d damage", opts.Attacker, opts.Target, opts.MaxAttacks, hits, totalDamage),
			Data: map[string]any{"target": opts.Target, "hits": hits, "attacks": opts.MaxAttacks, "damage": totalDamage},
		})
	}
	return out, nil
}

func doubleDiceForSpell(expr string) string {
	// local duplicate to avoid cross-file coupling
	if len(expr) == 0 {
		return expr
	}
	idx := strings.Index(expr, "d")
	if idx < 0 {
		return expr
	}
	prefix := expr[:idx]
	count := 1
	if prefix != "" {
		if n, err := strconv.Atoi(prefix); err == nil && n > 0 {
			count = n
		}
	}
	return fmt.Sprintf("%dd%s", count*2, expr[idx+1:])
}

// Multiattack resolves repeated attacks (Extra Attack, monster Multiattack).
func (s *CombatService) Multiattack(campaign, attacker, target string, attacks, attackBonus int, damageExpr, damageType string, apply, advantage, disadvantage bool, ac int, melee bool) (map[string]any, error) {
	if attacks <= 0 {
		attacks = 2
	}
	return s.PerformAttacks(AttackOptions{
		Campaign: campaign, Attacker: attacker, Target: target, AC: ac,
		AttackBonus: attackBonus, DamageExpr: damageExpr, DamageType: damageType,
		Apply: apply, Advantage: advantage, Disadvantage: disadvantage, MaxAttacks: attacks, Melee: melee,
	})
}

// OpportunityAttack resolves a reaction melee attack and marks the attacker's
// reaction as used for this round.
func (s *CombatService) OpportunityAttack(campaign, attacker, target string, ac int, damageExpr, damageType string, apply bool, melee bool) (map[string]any, error) {
	if campaign == "" || attacker == "" || target == "" {
		return nil, fmt.Errorf("campaign, attacker and target are required")
	}
	st, err := s.store.LoadState(campaign)
	if err != nil {
		return nil, err
	}
	if st.Combat == nil || !st.Combat.Active {
		return nil, fmt.Errorf("no active combat")
	}
	pre := findCombatant(st.Combat, attacker)
	if pre == nil {
		return nil, fmt.Errorf("combatant %q not found", attacker)
	}
	if pre.ReactionsUsed {
		return nil, fmt.Errorf("%s has already used its reaction this round", pre.Name)
	}
	eff := s.effectsFor(campaign, pre.Name)
	if len(eff.CannotAct) > 0 {
		return nil, fmt.Errorf("%s cannot take reactions (%s)", pre.Name, strings.Join(eff.CannotAct, "; "))
	}
	// Mark reaction used before resolving (avoids re-entrancy deadlock by
	// updating state before PerformAttacks reads it).
	_, err = s.store.UpdateState(campaign, func(state *play.LiveState) error {
		if state.Combat == nil || !state.Combat.Active {
			return fmt.Errorf("no active combat")
		}
		c := findCombatant(state.Combat, pre.Name)
		if c == nil {
			return fmt.Errorf("combatant %q not found", attacker)
		}
		c.ReactionsUsed = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	res, err := s.PerformAttacks(AttackOptions{
		Campaign: campaign, Attacker: pre.Name, Target: target, AC: ac,
		DamageExpr: damageExpr, DamageType: damageType, Apply: apply, MaxAttacks: 1, Melee: melee,
	})
	if err != nil {
		return nil, err
	}
	res["reaction_used"] = true
	return res, nil
}

var randomEncounterTables = map[string][]EncounterMonster{
	"forest":     {{Name: "Wolf", CR: 0.25}, {Name: "Goblin", CR: 0.25}, {Name: "Bandit", CR: 0.125}, {Name: "Owlbear", CR: 3}, {Name: "Giant Spider", CR: 1}},
	"dungeon":    {{Name: "Goblin", CR: 0.25}, {Name: "Skeleton", CR: 0.25}, {Name: "Orc", CR: 0.5}, {Name: "Ogre", CR: 2}, {Name: "Gelatinous Cube", CR: 2}},
	"urban":      {{Name: "Bandit", CR: 0.125}, {Name: "Thug", CR: 0.25}, {Name: "Guard", CR: 0.125}, {Name: "Cultist", CR: 0.125}, {Name: "Assassin", CR: 8}},
	"wilderness": {{Name: "Wolf", CR: 0.25}, {Name: "Bandit", CR: 0.125}, {Name: "Goblin", CR: 0.25}, {Name: "Ogre", CR: 2}, {Name: "Giant Eagle", CR: 1}},
	"swamp":      {{Name: "Giant Lizard", CR: 0.25}, {Name: "Bullywug", CR: 0.25}, {Name: "Ghoul", CR: 1}, {Name: "Hag", CR: 3}, {Name: "Crocodile", CR: 0.5}},
	"mountain":   {{Name: "Wolf", CR: 0.25}, {Name: "Orc", CR: 0.5}, {Name: "Ogre", CR: 2}, {Name: "Giant Eagle", CR: 1}, {Name: "Troll", CR: 5}},
}

// RandomEncounter rolls a small environment encounter and evaluates it with
// the optional rules encounter budget (CheckEncounter).
func (s *CombatService) RandomEncounter(campaign, environment string, partyLevels []int) (map[string]any, error) {
	env := strings.ToLower(strings.TrimSpace(environment))
	if env == "" {
		env = "wilderness"
	}
	table, ok := randomEncounterTables[env]
	if !ok {
		return nil, fmt.Errorf("unknown environment %q (forest, dungeon, urban, wilderness, swamp, mountain)", environment)
	}
	pick, err := s.roller.Roll("1d6", dice.Options{})
	if err != nil {
		return nil, err
	}
	monster := table[(pick.Total-1)%len(table)]
	countRoll, err := s.roller.Roll("1d3", dice.Options{})
	if err != nil {
		return nil, err
	}
	count := countRoll.Total
	monsters := make([]EncounterMonster, 0, count)
	for i := 0; i < count; i++ {
		monsters = append(monsters, monster)
	}
	res, err := s.CheckEncounter(campaign, partyLevels, monsters)
	if err != nil {
		return nil, err
	}
	res["environment"] = env
	res["rolled_monster"] = monster.Name
	res["count"] = count
	res["monsters"] = monsters
	return res, nil
}
