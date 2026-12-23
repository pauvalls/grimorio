package services

import (
	"fmt"
	"strings"

	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

// DMGService implements optional Dungeon Master's Guide mechanics adapted for
// table play: madness, weather and chase complications (DMG 2014, open-source
// adapted reference).
type DMGService struct {
	roller    *dice.Roller
	store     *play.Store
	sheets    *SheetService
	knowledge *KnowledgeService
}

// SetKnowledgeService wires optional time-based rumor propagation.
func (s *DMGService) SetKnowledgeService(k *KnowledgeService) { s.knowledge = k }

// NewDMGService creates the DMG mechanics service.
func NewDMGService(roller *dice.Roller, store *play.Store, sheets *SheetService) *DMGService {
	if roller == nil {
		roller = dice.NewRoller()
	}
	return &DMGService{roller: roller, store: store, sheets: sheets}
}

type dmgRange struct {
	lo, hi int
	text   string
}

func buildD100(entries []dmgRange) []string {
	out := make([]string, 100)
	for _, e := range entries {
		for r := e.lo; r <= e.hi && r <= 100; r++ {
			if r >= 1 {
				out[r-1] = e.text
			}
		}
	}
	return out
}

var shortTermMadness = buildD100([]dmgRange{
	{1, 20, "The character retreats into his or her mind and becomes paralyzed. The effect ends if the character takes any damage."},
	{21, 30, "The character becomes incapacitated and spends the duration screaming, laughing, or weeping."},
	{31, 40, "The character becomes frightened and must use its action and movement each round to flee from the source of the fear."},
	{41, 50, "The character begins babbling and is incapable of normal speech or spellcasting."},
	{51, 60, "The character must use its action each round to attack the nearest creature."},
	{61, 70, "The character experiences vivid hallucinations and has disadvantage on ability checks."},
	{71, 75, "The character does whatever anyone tells it to do that isn't obviously self-destructive."},
	{76, 80, "The character experiences an overpowering urge to eat something strange such as dirt, slime, or offal."},
	{81, 90, "The character is stunned."},
	{91, 100, "The character falls unconscious."},
})

var longTermMadness = buildD100([]dmgRange{
	{1, 10, "The character feels compelled to repeat a specific activity over and over, such as washing hands, touching things, praying, or counting coins."},
	{11, 20, "The character experiences vivid hallucinations and has disadvantage on ability checks."},
	{21, 30, "The character suffers extreme paranoia and has disadvantage on Wisdom and Charisma checks."},
	{31, 40, "The character regards something (usually the source of madness) with intense revulsion."},
	{41, 45, "The character experiences a powerful delusion (the DM chooses a potion whose effects the character imagines are active)."},
	{46, 55, "The character becomes attached to a lucky charm and has disadvantage on rolls while more than 30 feet from it."},
	{56, 65, "The character is blinded (25%) or deafened (75%)."},
	{66, 75, "The character experiences uncontrollable tremors or tics, imposing disadvantage on Strength and Dexterity checks."},
	{76, 85, "The character suffers partial amnesia: it retains traits and class features but doesn't recognize people or recall events before the madness."},
	{86, 90, "When the character takes damage it must succeed on a DC 15 Wisdom save or be affected as if by confusion for 1 minute."},
	{91, 95, "The character loses the ability to speak."},
	{96, 100, "The character falls unconscious and cannot be woken by jostling or damage."},
})

var indefiniteMadness = buildD100([]dmgRange{
	{1, 15, "Being drunk keeps me sane."},
	{16, 25, "I keep whatever I find."},
	{26, 30, "I try to become more like someone else I know, adopting his or her style of dress, mannerisms, and name."},
	{31, 35, "I must bend the truth, exaggerate, or outright lie to be interesting to other people."},
	{36, 45, "Achieving my goal is the only thing of interest to me, and I'll ignore everything else to pursue it."},
	{46, 50, "I find it hard to care about anything that goes on around me."},
	{51, 55, "I don't like the way people judge me all the time."},
	{56, 70, "I am the smartest, wisest, strongest, fastest, and most beautiful person I know."},
	{71, 80, "I am convinced that powerful enemies are hunting me, and their agents are everywhere I go."},
	{81, 85, "There's only one person I can trust, and only I can see this special friend."},
	{86, 95, "I can't take anything seriously. The more serious the situation, the funnier I find it."},
	{96, 100, "I've discovered that I really like killing people."},
})

// RollMadness rolls on the DMG madness tables (short-term, long-term or
// indefinite) and optionally marks the target with a madness condition.
func (s *DMGService) RollMadness(campaign, kind, target string) (map[string]any, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "short"
	}
	var table []string
	duration := "1d10 minutes"
	switch kind {
	case "short", "short-term":
		table = shortTermMadness
		kind = "short"
	case "long", "long-term":
		table = longTermMadness
		duration = "1d10 x 10 hours"
		kind = "long"
	case "indefinite":
		table = indefiniteMadness
		duration = "until cured"
	default:
		return nil, fmt.Errorf("kind must be short, long or indefinite")
	}
	res, err := s.roller.Roll("1d100", dice.Options{})
	if err != nil {
		return nil, err
	}
	roll := res.Total
	if roll < 1 {
		roll = 1
	}
	if roll > 100 {
		roll = 100
	}
	effect := table[roll-1]
	out := map[string]any{
		"campaign": campaign, "kind": kind, "roll": roll, "duration": duration,
		"effect": effect, "source": "DMG 2014 — Madness",
	}
	applied := false
	if target != "" && kind != "indefinite" && s.sheets != nil && campaign != "" {
		condition := "madness-" + kind
		if _, err := s.sheets.AddCondition(campaign, target, condition, effect); err == nil {
			applied = true
		}
	}
	out["target"] = target
	out["applied"] = applied
	if s.store != nil && campaign != "" {
		text := fmt.Sprintf("Madness (%s) roll %d", kind, roll)
		if target != "" {
			text += " for " + target
		}
		_ = s.store.AppendEvent(&play.Event{
			CampaignID: campaign, Kind: "madness", Actor: target, Text: text,
			Data:       map[string]any{"kind": kind, "roll": roll, "effect": effect, "duration": duration},
			Visibility: play.VisibilityDM, Refs: []string{target},
		})
	}
	return out, nil
}

// RollWeather rolls the DMG weather tables (temperature, wind, precipitation).
func (s *DMGService) RollWeather(campaign, season string) (map[string]any, error) {
	rollD20 := func() (int, error) {
		r, err := s.roller.Roll("1d20", dice.Options{})
		if err != nil {
			return 0, err
		}
		return r.Total, nil
	}
	tempRoll, err := rollD20()
	if err != nil {
		return nil, err
	}
	windRoll, err := rollD20()
	if err != nil {
		return nil, err
	}
	precipRoll, err := rollD20()
	if err != nil {
		return nil, err
	}
	temperature := "normal for the season"
	if tempRoll >= 15 && tempRoll <= 17 {
		delta, derr := s.roller.Roll("1d4", dice.Options{})
		if derr != nil {
			return nil, derr
		}
		temperature = fmt.Sprintf("%d degrees F colder than normal", delta.Total*10)
	} else if tempRoll >= 18 {
		delta, derr := s.roller.Roll("1d4", dice.Options{})
		if derr != nil {
			return nil, derr
		}
		temperature = fmt.Sprintf("%d degrees F hotter than normal", delta.Total*10)
	}
	wind := "no wind"
	if windRoll >= 13 && windRoll <= 17 {
		wind = "light wind"
	} else if windRoll >= 18 {
		wind = "strong wind"
	}
	precipitation := "no precipitation"
	if precipRoll >= 13 && precipRoll <= 17 {
		precipitation = "light rain or light snowfall"
	} else if precipRoll >= 18 {
		precipitation = "heavy rain or heavy snowfall"
	}
	seasonText := strings.TrimSpace(season)
	if seasonText == "" {
		seasonText = "temperate season"
	}
	summary := fmt.Sprintf("%s: %s; %s; %s.", titleCase(seasonText), temperature, wind, precipitation)
	out := map[string]any{
		"campaign": campaign, "season": seasonText,
		"temperature": temperature, "wind": wind, "precipitation": precipitation,
		"summary": summary, "source": "DMG 2014 — Weather",
	}
	if s.store != nil && campaign != "" {
		_ = s.store.AppendEvent(&play.Event{
			CampaignID: campaign, Kind: "weather", Text: summary,
			Data:       map[string]any{"temperature": temperature, "wind": wind, "precipitation": precipitation},
			Visibility: play.VisibilityDM,
		})
	}
	return out, nil
}

var urbanChaseComplications = []string{
	"A large obstacle such as a horse or cart blocks the way. DC 15 Dexterity (Acrobatics) check; on a failure it counts as 10 feet of difficult terrain.",
	"A crowd blocks the way. DC 10 Strength (Athletics) or Dexterity (Acrobatics) check; on a failure the crowd counts as 10 feet of difficult terrain.",
	"A large stained-glass window or similar barrier blocks the path. DC 10 Strength saving throw to smash through; on a failure you fall prone.",
	"A maze of barrels, crates or similar obstacles. DC 10 Dexterity (Acrobatics) or Intelligence check; on a failure it counts as 10 feet of difficult terrain.",
	"The ground is slippery with rain, oil or another liquid. DC 10 Dexterity saving throw; on a failure you fall prone.",
	"A pack of dogs fights over food. DC 10 Dexterity (Acrobatics) check; on a failure you take 1d4 piercing damage and the dogs count as 5 feet of difficult terrain.",
	"A brawl is in progress. DC 15 Strength (Athletics), Dexterity (Acrobatics) or Charisma (Intimidation) check; on a failure you take 2d4 bludgeoning damage and the brawlers count as 10 feet of difficult terrain.",
	"A beggar blocks the way. DC 10 Strength (Athletics), Dexterity (Acrobatics) or Charisma (Intimidation) check; automatic success if you toss a coin.",
	"An overzealous guard mistakes you for someone else. If you move 20+ feet, the guard makes an opportunity attack (+3 to hit, 1d6+1 piercing).",
	"You must make a sharp turn. DC 10 Dexterity saving throw; on a failure you collide with something hard and take 1d4 bludgeoning damage.",
	"No complication.", "No complication.", "No complication.", "No complication.", "No complication.",
	"No complication.", "No complication.", "No complication.", "No complication.", "No complication.",
}

var wildernessChaseComplications = []string{
	"Rough patch of brush. DC 10 Strength (Athletics) or Dexterity (Acrobatics) check; on a failure it counts as 5 feet of difficult terrain.",
	"Uneven ground. DC 10 Dexterity (Acrobatics) check; on a failure it counts as 10 feet of difficult terrain.",
	"You run through a swarm of insects. The swarm makes an opportunity attack (+3 to hit, 4d4 piercing damage).",
	"A stream, ravine or rock bed blocks the path. DC 10 Strength (Athletics) or Dexterity (Acrobatics) check; on a failure it counts as 10 feet of difficult terrain.",
	"Blowing sand, dirt, ash, snow or pollen. DC 10 Constitution saving throw; on a failure you are blinded until the end of your turn.",
	"A sudden drop. DC 10 Dexterity saving throw; on a failure you fall 1d4 x 5 feet (1d6 bludgeoning per 10 feet) and land prone.",
	"A hunter's snare. DC 15 Dexterity saving throw; on a failure you are restrained in a net.",
	"A stampede of spooked animals. DC 10 Dexterity saving throw; on a failure you take 1d4 bludgeoning and 1d4 piercing damage.",
	"Razorvine. DC 15 Dexterity saving throw or use 10 feet of movement; on a failure you take 1d10 slashing damage.",
	"A creature indigenous to the area chases you.",
	"No complication.", "No complication.", "No complication.", "No complication.", "No complication.",
	"No complication.", "No complication.", "No complication.", "No complication.", "No complication.",
}

// ChaseComplication rolls on the DMG urban or wilderness chase complications
// table (DMG 2014 — Chases).
func (s *DMGService) ChaseComplication(campaign, environment string) (map[string]any, error) {
	env := strings.ToLower(strings.TrimSpace(environment))
	if env == "" {
		env = "urban"
	}
	var table []string
	switch env {
	case "urban", "city":
		table = urbanChaseComplications
		env = "urban"
	case "wilderness", "wild":
		table = wildernessChaseComplications
		env = "wilderness"
	default:
		return nil, fmt.Errorf("environment must be urban or wilderness")
	}
	res, err := s.roller.Roll("1d20", dice.Options{})
	if err != nil {
		return nil, err
	}
	roll := res.Total
	if roll < 1 {
		roll = 1
	}
	if roll > 20 {
		roll = 20
	}
	complication := table[roll-1]
	has := !strings.HasPrefix(complication, "No complication")
	out := map[string]any{
		"campaign": campaign, "environment": env, "roll": roll,
		"complication": complication, "has_complication": has,
		"source": "DMG 2014 — Chase Complications",
	}
	if s.store != nil && campaign != "" {
		_ = s.store.AppendEvent(&play.Event{
			CampaignID: campaign, Kind: "chase", Text: fmt.Sprintf("Chase complication (%s) %d: %s", env, roll, complication),
			Data:       map[string]any{"environment": env, "roll": roll, "has_complication": has},
			Visibility: play.VisibilityDM,
		})
	}
	return out, nil
}

// formatWorldTime formats a day/hour/minute clock label.
func formatWorldTime(day, hour, minute int) string {
	return fmt.Sprintf("Day %d, %02d:%02d", day, hour, minute)
}

// AdvanceTime advances the in-world clock by the given duration and updates
// the live scene time label.
func (s *DMGService) AdvanceTime(campaign string, days, hours, minutes int, reason string) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	totalDelta := days*24*60 + hours*60 + minutes
	if totalDelta == 0 {
		return nil, fmt.Errorf("add at least one minute, hour or day")
	}
	var out map[string]any
	_, err := s.store.UpdateState(campaign, func(st *play.LiveState) error {
		day := st.WorldDay
		hour := st.WorldHour
		minute := st.WorldMinute
		if day == 0 && hour == 0 && minute == 0 {
			day, hour, minute = 1, 8, 0
		}
		oldLabel := formatWorldTime(day, hour, minute)
		total := day*24*60 + hour*60 + minute + totalDelta
		if total < 0 {
			total = 0
		}
		day = total / (24 * 60)
		rem := total % (24 * 60)
		hour = rem / 60
		minute = rem % 60
		if day < 1 {
			day = 1
		}
		st.WorldDay, st.WorldHour, st.WorldMinute = day, hour, minute
		st.Scene.Time = formatWorldTime(day, hour, minute)
		out = map[string]any{
			"campaign": campaign, "from": oldLabel, "to": st.Scene.Time,
			"world_day": day, "world_hour": hour, "world_minute": minute,
			"days_added": days, "hours_added": hours, "minutes_added": minutes, "reason": reason,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "time_passed", Text: fmt.Sprintf("Time advanced to %s", out["to"]), Data: out})
	if s.knowledge != nil && totalDelta >= 24*60 {
		_, _ = s.knowledge.OnTimeAdvanced(campaign, totalDelta/(24*60))
	}
	return out, nil
}

var travelNavigationDC = map[string]int{
	"forest": 15, "jungle": 15, "swamp": 15, "mountain": 15, "mountains": 15, "arctic": 10, "desert": 10, "hills": 10, "water": 10, "sea": 10,
	"grassland": 5, "meadow": 5, "farmland": 5, "plains": 5,
}

var travelTerrainFactor = map[string]float64{
	"forest": 0.5, "jungle": 0.5, "swamp": 0.5, "mountain": 0.5, "mountains": 0.5, "hills": 0.75, "arctic": 0.75, "desert": 0.75,
}

// TravelDay resolves one or more days of overland travel: weather, pace
// distance, navigation checks, and optional exposure exhaustion (DMG/PHB).
func (s *DMGService) TravelDay(campaign, terrain, pace string, days, navigatorMod int, applyExhaustion bool) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	if days <= 0 {
		days = 1
	}
	if days > 30 {
		return nil, fmt.Errorf("days must be 30 or fewer")
	}
	terrain = strings.ToLower(strings.TrimSpace(terrain))
	if terrain == "" {
		terrain = "grassland"
	}
	pace = strings.ToLower(strings.TrimSpace(pace))
	if pace == "" {
		pace = "normal"
	}
	var baseMiles int
	switch pace {
	case "slow":
		baseMiles = 18
	case "normal":
		baseMiles = 24
	case "fast":
		baseMiles = 30
	default:
		return nil, fmt.Errorf("pace must be slow, normal or fast")
	}
	factor := 1.0
	if f, ok := travelTerrainFactor[terrain]; ok {
		factor = f
	}
	miles := int(float64(baseMiles) * factor)
	navDC := 10
	if dc, ok := travelNavigationDC[terrain]; ok {
		navDC = dc
	}
	results := []map[string]any{}
	lostDays := 0
	exhausted := []string{}
	for d := 1; d <= days; d++ {
		weather, werr := s.RollWeather(campaign, terrain)
		if werr != nil {
			return nil, werr
		}
		navRoll, rerr := s.roller.Roll("1d20", dice.Options{})
		if rerr != nil {
			return nil, rerr
		}
		navTotal := navRoll.Total + navigatorMod
		lost := navTotal < navDC
		if lost {
			lostDays++
		}
		row := map[string]any{
			"day": d, "weather": weather["summary"], "navigation_total": navTotal,
			"navigation_dc": navDC, "lost": lost, "miles": miles,
		}
		if applyExhaustion {
			temp, _ := weather["temperature"].(string)
			if strings.Contains(temp, "colder") || strings.Contains(temp, "hotter") {
				chars, _ := s.sheets.List(campaign)
				for _, ch := range chars {
					scores := spellScores(ch.Stats)
					mod := rules5e.SaveModifier("con", scores, ch.SavingThrows, rules5e.ProficiencyBonus(ch.Level))
					saveRoll, _ := s.roller.Roll("1d20", dice.Options{})
					if saveRoll.Total+mod < 10 {
						if _, aerr := s.sheets.AdjustExhaustion(campaign, ch.Name, 1); aerr == nil {
							exhausted = append(exhausted, ch.Name)
						}
					}
				}
				row["extreme_temperature"] = true
			}
		}
		results = append(results, row)
	}
	if _, err := s.AdvanceTime(campaign, days, 0, 0, "overland travel"); err != nil {
		return nil, err
	}
	out := map[string]any{
		"campaign": campaign, "terrain": terrain, "pace": pace, "days": days,
		"miles_per_day": miles, "miles_total": miles * days, "navigation_dc": navDC,
		"lost_days": lostDays, "results": results, "exhausted_characters": exhausted,
	}
	_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "travel", Text: fmt.Sprintf("%d day(s) of %s travel in %s (%d miles, %d lost day(s))", days, pace, terrain, miles*days, lostDays), Data: out})
	return out, nil
}

// Downtime resolves a downtime activity between adventures (simple DMG-style
// outcomes + time advancement).
func (s *DMGService) Downtime(campaign, name, activity string, days int) (map[string]any, error) {
	if campaign == "" || strings.TrimSpace(activity) == "" {
		return nil, fmt.Errorf("campaign and activity are required")
	}
	if days <= 0 {
		days = 1
	}
	if days > 365 {
		days = 365
	}
	activity = strings.ToLower(strings.TrimSpace(activity))
	switch activity {
	case "carousing", "crafting", "research", "training", "recuperating", "working":
	default:
		return nil, fmt.Errorf("activity must be carousing, crafting, research, training, recuperating or working")
	}
	if name != "" {
		if _, err := s.sheets.Get(campaign, name); err != nil {
			return nil, err
		}
	}
	roll, err := s.roller.Roll("1d20", dice.Options{})
	if err != nil {
		return nil, err
	}
	outcome := ""
	switch activity {
	case "carousing":
		switch {
		case roll.Total >= 16:
			outcome = "You make a useful contact and hear a valuable rumor."
		case roll.Total >= 10:
			outcome = "A pleasant week: minor gossip, a few new acquaintances."
		default:
			outcome = "The revelry gets out of hand: you wake with a debt or a bruised reputation."
		}
	case "crafting":
		outcome = fmt.Sprintf("You make steady progress on a crafted item (%d day(s) of work).", days)
	case "research":
		switch {
		case roll.Total >= 15:
			outcome = "You uncover a specific, reliable piece of lore."
		case roll.Total >= 10:
			outcome = "You gather partial information and a promising lead."
		default:
			outcome = "The archives yield little; you waste time on dead ends."
		}
	case "training":
		outcome = "You practise a tool, language or weapon skill with a tutor."
	case "recuperating":
		outcome = "You rest and recover from lingering harm (exhaustion or recoverable conditions)."
	case "working":
		outcome = fmt.Sprintf("You earn modest wages (%d gp).", days*2)
	}
	if _, err := s.AdvanceTime(campaign, days, 0, 0, "downtime: "+activity); err != nil {
		return nil, err
	}
	res := map[string]any{"campaign": campaign, "character": name, "activity": activity, "days": days, "roll": roll.Total, "outcome": outcome}
	if activity == "working" && name != "" {
		if _, gerr := s.sheets.ReceiveGold(campaign, name, float64(days*2)); gerr == nil {
			res["gold_earned"] = days * 2
		}
	}
	_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "downtime", Actor: name, Text: fmt.Sprintf("%s: %d day(s) of %s — %s", name, days, activity, outcome), Data: res, Visibility: play.VisibilityPlayer})
	return res, nil
}

// StartChase starts a chase (DMG Chases rules) tracking quarry, pursuers,
// distance and environment.
func (s *DMGService) StartChase(campaign string, quarry, pursuers []string, distanceFeet int, environment string) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	if len(quarry) == 0 || len(pursuers) == 0 {
		return nil, fmt.Errorf("quarry and pursuers are required")
	}
	if distanceFeet <= 0 {
		distanceFeet = 60
	}
	env := strings.ToLower(strings.TrimSpace(environment))
	if env != "urban" && env != "wilderness" {
		env = "urban"
	}
	var chase *play.ChaseState
	_, err := s.store.UpdateState(campaign, func(st *play.LiveState) error {
		if st.Chase != nil && st.Chase.Active {
			return fmt.Errorf("a chase is already active; end it first with chase_end")
		}
		chase = &play.ChaseState{Active: true, Environment: env, Round: 1, DistanceFeet: distanceFeet, Quarry: quarry, Pursuers: pursuers}
		st.Chase = chase
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "chase_start", Text: fmt.Sprintf("Chase started (%s): %s pursued by %s at %d ft", env, strings.Join(quarry, ", "), strings.Join(pursuers, ", "), distanceFeet)})
	return map[string]any{"campaign": campaign, "chase": chase}, nil
}

// ChaseRound advances a chase by one round: rolls a DMG chase complication,
// reduces distance (dash), checks quarry escape and catch conditions.
func (s *DMGService) ChaseRound(campaign string, quarryMod, pursuerPassive int) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	if pursuerPassive <= 0 {
		pursuerPassive = 12
	}
	st, err := s.store.LoadState(campaign)
	if err != nil {
		return nil, err
	}
	if st.Chase == nil || !st.Chase.Active {
		return nil, fmt.Errorf("no active chase")
	}
	env := st.Chase.Environment
	comp, err := s.ChaseComplication(campaign, env)
	if err != nil {
		return nil, err
	}
	escapeRoll, err := s.roller.Roll("1d20", dice.Options{})
	if err != nil {
		return nil, err
	}
	escapeTotal := escapeRoll.Total + quarryMod
	escape := escapeTotal >= pursuerPassive
	var out map[string]any
	_, err = s.store.UpdateState(campaign, func(state *play.LiveState) error {
		ch := state.Chase
		if ch == nil || !ch.Active {
			return fmt.Errorf("no active chase")
		}
		ch.Round++
		ch.DistanceFeet -= 30
		if ch.DistanceFeet < 0 {
			ch.DistanceFeet = 0
		}
		if escape {
			ch.Escaped = true
			ch.Active = false
		} else if ch.DistanceFeet <= 0 {
			ch.Caught = true
			ch.Active = false
		}
		out = map[string]any{
			"campaign": campaign, "round": ch.Round, "distance_feet": ch.DistanceFeet,
			"complication": comp["complication"], "complication_roll": comp["roll"],
			"escape_total": escapeTotal, "pursuer_passive": pursuerPassive,
			"escaped": ch.Escaped, "caught": ch.Caught, "active": ch.Active,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "chase_round", Text: fmt.Sprintf("Chase round %v: %v", out["round"], comp["complication"]), Data: out})
	return out, nil
}

// EndChase ends the active chase and clears its state.
func (s *DMGService) EndChase(campaign, reason string) (map[string]any, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	var summary map[string]any
	_, err := s.store.UpdateState(campaign, func(st *play.LiveState) error {
		if st.Chase == nil || !st.Chase.Active {
			return fmt.Errorf("no active chase")
		}
		summary = map[string]any{"round": st.Chase.Round, "distance_feet": st.Chase.DistanceFeet, "escaped": st.Chase.Escaped, "caught": st.Chase.Caught, "reason": reason}
		st.Chase = nil
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = s.store.AppendEvent(&play.Event{CampaignID: campaign, Kind: "chase_end", Text: "Chase ended: " + reason, Data: summary})
	return map[string]any{"campaign": campaign, "ended": true, "summary": summary}, nil
}
