package services

import (
	"fmt"
	"strings"

	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/play"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

// OptionalRulesService implements original Grimorio optional table rules for play:
// afflictions, weather, travel, downtime and chase complications. The tables
// are original SRD-compatible content written for this project.
type OptionalRulesService struct {
	roller    *dice.Roller
	store     *play.Store
	sheets    *SheetService
	knowledge *KnowledgeService
}

// SetKnowledgeService wires optional time-based rumor propagation.
func (s *OptionalRulesService) SetKnowledgeService(k *KnowledgeService) { s.knowledge = k }

// NewOptionalRulesService creates the optional table-rules service.
func NewOptionalRulesService(roller *dice.Roller, store *play.Store, sheets *SheetService) *OptionalRulesService {
	if roller == nil {
		roller = dice.NewRoller()
	}
	return &OptionalRulesService{roller: roller, store: store, sheets: sheets}
}

type rollRange struct {
	lo, hi int
	text   string
}

func buildD100(entries []rollRange) []string {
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

var shortTermMadness = buildD100([]rollRange{
	{1, 15, "The character's balance fails for a moment: it falls prone and cannot stand until the end of its next turn."},
	{16, 30, "A fit of uncontrollable laughter seizes the character; it cannot speak or cast spells with verbal components for the duration."},
	{31, 45, "The character hallucinates a nearby threat and has disadvantage on ability checks while it lasts."},
	{46, 60, "The character becomes seized by dread; it has disadvantage on attack rolls while the source of its fear is in sight."},
	{61, 70, "The character repeats one word or gesture obsessively and must use its action to keep still."},
	{71, 80, "The character mistakes friends for foes and must succeed on a DC 12 Wisdom save to target anyone but the nearest creature with an attack."},
	{81, 90, "The character's senses swim; it is blinded for the duration."},
	{91, 100, "The character's body shuts down and it falls unconscious."},
})

var longTermMadness = buildD100([]rollRange{
	{1, 10, "The character develops a compulsive ritual and must spend 1 minute each hour performing it or gain one level of exhaustion."},
	{11, 25, "Ongoing hallucinations impose disadvantage on Wisdom (Perception) checks and on attack rolls."},
	{26, 35, "The character grows suspicious of everyone and has disadvantage on Charisma checks made to persuade or negotiate."},
	{36, 45, "The character fixates on a place or object associated with its ordeal and grows distressed when separated from it."},
	{46, 55, "The character finds a small token it treats as a protective charm; it has disadvantage on rolls while more than 30 feet from it."},
	{56, 65, "The character loses one sense: blinded (50%) or deafened (50%)."},
	{66, 75, "A persistent tremor gives the character disadvantage on Strength and Dexterity checks."},
	{76, 85, "The character cannot recall recent events and fails to recognize acquaintances unless prompted with a DC 15 Intelligence check."},
	{86, 90, "When the character takes damage it must succeed on a DC 15 Wisdom save or be confused for 1 minute."},
	{91, 95, "The character loses the ability to speak."},
	{96, 100, "The character falls into a deep sleep and cannot be woken by noise or pain for the duration."},
})

var indefiniteMadness = buildD100([]rollRange{
	{1, 15, "I keep a tally of every favor I owe and every favor owed to me."},
	{16, 25, "I collect small keepsakes from every place I visit."},
	{26, 35, "I mimic the mannerisms of someone I admire to feel safe."},
	{36, 45, "I embellish every story I tell, even when the truth would serve."},
	{46, 55, "I find it hard to stay interested in anything that does not advance my own goal."},
	{56, 65, "I assume strangers are judging me and answer insults they have not spoken."},
	{66, 75, "I am certain I am the cleverest person in any room and hate being corrected."},
	{76, 85, "I believe hidden rivals are watching my every move."},
	{86, 95, "I cannot take anything seriously and laugh at the worst possible moments."},
	{96, 100, "I feel a quiet thrill whenever danger finds someone else."},
})

// RollMadness rolls on Grimorio's original short-term, long-term or indefinite
// affliction tables and optionally marks the target with an affliction condition.
func (s *OptionalRulesService) RollMadness(campaign, kind, target string) (map[string]any, error) {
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
		"effect": effect, "source": "Grimorio optional rules — Afflictions",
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

// RollWeather rolls Grimorio's original weather table (temperature, wind, precipitation).
func (s *OptionalRulesService) RollWeather(campaign, season string) (map[string]any, error) {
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
		"summary": summary, "source": "Grimorio optional rules — Weather",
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
	"A market cart overturns across the street. DC 12 Dexterity (Acrobatics) check; failure turns the wreckage into 10 feet of difficult terrain.",
	"Townsfolk fill the lane. DC 10 Strength (Athletics) or Dexterity (Acrobatics) check; failure slows the runner by 10 feet of movement.",
	"A locked shop gate stands in the way. DC 12 Strength saving throw to shoulder through; failure costs 10 feet of movement.",
	"A stack of barrels and crates blocks the alley. DC 10 Dexterity (Acrobatics) or Intelligence check; failure leaves 10 feet of difficult terrain.",
	"Spilled oil makes the cobbles slick. DC 10 Dexterity saving throw; failure knocks the runner prone.",
	"A pack of stray hounds snaps at heels. DC 10 Dexterity (Acrobatics) check; failure deals 1d4 piercing damage and costs 5 feet of movement.",
	"A tavern brawl spills into the street. DC 13 Strength (Athletics), Dexterity (Acrobatics) or Charisma (Intimidation) check; failure deals 2d4 bludgeoning damage and costs 10 feet of movement.",
	"A street vendor's stall blocks half the lane. DC 10 Strength (Athletics) or Charisma (Persuasion) check; success clears a path, failure costs 5 feet of movement.",
	"A watch patrol blocks the street. DC 12 Charisma (Deception) or Dexterity (Stealth) check; failure draws an opportunity attack (+3 to hit, 1d6+1 piercing).",
	"The street bends sharply around a fountain. DC 10 Dexterity saving throw; failure collides with stone for 1d4 bludgeoning damage.",
	"Loosed chickens scatter across the road. DC 10 Wisdom (Animal Handling) or Dexterity (Acrobatics) check; failure costs 5 feet of movement.",
	"A clothesline stretches across the alley. DC 10 Dexterity (Acrobatics) check; failure entangles the runner and costs 10 feet of movement.",
	"A fruit cart spills its load. DC 10 Dexterity saving throw; failure knocks the runner prone.",
	"Steep stairs lead down to the next street. DC 10 Dexterity (Acrobatics) check; failure costs 10 feet of movement.",
	"A rain gutter overflows across the path. DC 10 Strength (Athletics) check; failure costs 5 feet of movement.",
	"A locked courtyard gate blocks a shortcut. DC 12 Dexterity (Thieves' Tools) or Strength (Athletics) check; failure costs a full turn.",
	"A startled horse rears in the lane. DC 12 Wisdom (Animal Handling) check; failure forces the runner to stop and costs 10 feet of movement.",
	"Loose cobblestones trip the unwary. DC 10 Dexterity saving throw; failure knocks the runner prone.",
	"A sewer grate stands open in the road. DC 12 Dexterity saving throw; failure drops the runner 10 feet (1d6 bludgeoning) and ends the round.",
	"Narrow scaffolding funnels the chase. DC 10 Dexterity (Acrobatics) check; failure costs 10 feet of movement.",
}

var wildernessChaseComplications = []string{
	"Thick brambles cross the trail. DC 10 Strength (Athletics) or Dexterity (Acrobatics) check; failure costs 5 feet of movement.",
	"Loose scree slopes underfoot. DC 10 Dexterity (Acrobatics) check; failure costs 10 feet of movement.",
	"A cloud of stinging insects rises from the brush. The runner takes an attack (+3 to hit, 4d4 piercing damage) or spends an action avoiding the swarm.",
	"A shallow stream cuts across the path. DC 10 Strength (Athletics) or Dexterity (Acrobatics) check; failure costs 10 feet of movement.",
	"Driving grit fills the air. DC 10 Constitution saving throw; failure leaves the runner blinded until the end of its turn.",
	"The ground drops away into a gully. DC 10 Dexterity saving throw; failure falls 1d4 x 5 feet (1d6 bludgeoning per 10 feet) and lands prone.",
	"A hidden rope snare waits in the grass. DC 13 Dexterity saving throw; failure restrains the runner in a net.",
	"Frightened animals stampede across the trail. DC 10 Dexterity saving throw; failure deals 1d4 bludgeoning and 1d4 piercing damage.",
	"Thorny vines cover the shortcut. DC 13 Dexterity saving throw or spend 10 feet of movement; failure deals 1d10 slashing damage.",
	"A territorial beast begins to pursue the runner.",
	"Dense fog rolls in. DC 10 Wisdom (Perception) check; failure means the runner loses the trail and marks no progress this round.",
	"A fallen log blocks the trail. DC 10 Strength (Athletics) or Dexterity (Acrobatics) check; failure costs 10 feet of movement.",
	"Pollen from tall flowers overpowers the senses. DC 10 Constitution saving throw; failure poisons the runner until the end of its next turn.",
	"Loose rocks roll downhill toward the runner. DC 10 Dexterity saving throw; failure deals 1d6 bludgeoning damage.",
	"A rotten footbridge spans a ravine. DC 12 Dexterity saving throw; failure breaks through and falls 10 feet.",
	"A hunter's pit lies covered with leaves. DC 13 Wisdom (Perception) or Dexterity (Acrobatics) check; failure costs 10 feet of movement and deals 1d4 falling damage.",
	"Briar patches hide roots along the path. DC 10 Dexterity saving throw; failure knocks the runner prone.",
	"A sudden gust bends the trees. DC 10 Strength saving throw; failure knocks the runner prone.",
	"A crumbling cliff edge forces a detour. DC 12 Dexterity (Acrobatics) check; failure costs 10 feet of movement.",
	"A dark burrow opens underfoot. DC 13 Dexterity saving throw; failure drops the runner 5 feet and ends its movement.",
}

// ChaseComplication rolls on Grimorio's original urban or wilderness chase
// complication table.
func (s *OptionalRulesService) ChaseComplication(campaign, environment string) (map[string]any, error) {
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
		"source": "Grimorio optional rules — Chase Complications",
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
func (s *OptionalRulesService) AdvanceTime(campaign string, days, hours, minutes int, reason string) (map[string]any, error) {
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
// distance, navigation checks, and optional exposure exhaustion.
func (s *OptionalRulesService) TravelDay(campaign, terrain, pace string, days, navigatorMod int, applyExhaustion bool) (map[string]any, error) {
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

// Downtime resolves a downtime activity between adventures (original outcomes +
// time advancement).
func (s *OptionalRulesService) Downtime(campaign, name, activity string, days int) (map[string]any, error) {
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

// StartChase starts a chase tracking quarry, pursuers, distance and environment.
func (s *OptionalRulesService) StartChase(campaign string, quarry, pursuers []string, distanceFeet int, environment string) (map[string]any, error) {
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

// ChaseRound advances a chase by one round: rolls a chase complication,
// reduces distance (dash), checks quarry escape and catch conditions.
func (s *OptionalRulesService) ChaseRound(campaign string, quarryMod, pursuerPassive int) (map[string]any, error) {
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
func (s *OptionalRulesService) EndChase(campaign, reason string) (map[string]any, error) {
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
