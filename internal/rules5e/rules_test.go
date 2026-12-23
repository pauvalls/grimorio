package rules5e

import (
	"strings"
	"testing"
)

func TestNormalizeClass(t *testing.T) {
	cases := map[string]string{
		"mago": "mago", "Wizard": "mago", "guerrero": "guerrero", "fighter": "guerrero",
		"clérigo": "clerigo", "cleric": "clerigo", "rogue": "picaro", "warlock": "brujo",
		"artificer": "artifice", "nope": "",
	}
	for in, want := range cases {
		if got := NormalizeClass(in); got != want {
			t.Errorf("NormalizeClass(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestProficiencyBonus(t *testing.T) {
	for level, want := range map[int]int{1: 2, 4: 2, 5: 3, 9: 4, 13: 5, 17: 6, 20: 6} {
		if got := ProficiencyBonus(level); got != want {
			t.Errorf("ProficiencyBonus(%d) = %d, want %d", level, got, want)
		}
	}
}

func TestSpellSlots(t *testing.T) {
	slots := SpellSlots("mago", 5)
	if slots[1] != 4 || slots[2] != 3 || slots[3] != 2 || slots[4] != 0 {
		t.Errorf("wizard 5 slots = %v", slots)
	}
	if s := SpellSlots("mago", 1); s[1] != 2 {
		t.Errorf("wizard 1 slots = %v", s)
	}
	if s := SpellSlots("paladin", 1); len(s) != 0 {
		t.Errorf("paladin 1 should have no slots, got %v", s)
	}
	if s := SpellSlots("paladin", 5); s[1] != 4 || s[2] != 2 {
		t.Errorf("paladin 5 slots = %v", s)
	}
	if s := SpellSlots("artifice", 1); s[1] != 2 {
		t.Errorf("artificer 1 slots = %v", s)
	}
	if s := SpellSlots("guerrero", 5); len(s) != 0 {
		t.Errorf("fighter should have no slots, got %v", s)
	}
}

func TestPactMagic(t *testing.T) {
	count, lvl := PactMagic("brujo", 1)
	if count != 1 || lvl != 1 {
		t.Errorf("warlock 1 = %d slots level %d", count, lvl)
	}
	count, lvl = PactMagic("brujo", 5)
	if count != 2 || lvl != 3 {
		t.Errorf("warlock 5 = %d slots level %d", count, lvl)
	}
	count, lvl = PactMagic("brujo", 17)
	if count != 4 || lvl != 5 {
		t.Errorf("warlock 17 = %d slots level %d", count, lvl)
	}
}

func TestMaxSpellLevel(t *testing.T) {
	cases := map[string]int{"mago": 3, "brujo": 3, "paladin": 2, "guerrero": 0, "clerigo": 3}
	// level 5
	// wizard 5 -> level 3; warlock 5 -> 3; paladin 5 -> 2; fighter 0; cleric 5 -> 3
	for class, want := range cases {
		if got := MaxSpellLevel(class, 5); got != want {
			t.Errorf("MaxSpellLevel(%s,5) = %d, want %d", class, got, want)
		}
	}
}

func TestCantripsAndSpellsKnown(t *testing.T) {
	if got := CantripsKnown("mago", 1); got != 3 {
		t.Errorf("wizard 1 cantrips = %d", got)
	}
	if got := SpellsKnownLimit("bardo", 3, 3); got != 6 {
		t.Errorf("bard 3 known = %d", got)
	}
	if got := SpellsKnownLimit("mago", 1, 3); got != 4 {
		t.Errorf("wizard 1 prepared = %d", got)
	}
	if got := SpellsKnownLimit("paladin", 1, 2); got != 0 {
		t.Errorf("paladin 1 known = %d", got)
	}
	if got := SpellsKnownLimit("paladin", 2, 2); got != 3 {
		t.Errorf("paladin 2 known = %d", got)
	}
}

func TestDesiredSpells(t *testing.T) {
	cantrips, spells := DesiredSpells("mago", 1, 3)
	if len(cantrips) != 3 {
		t.Errorf("wizard 1 cantrips = %d, want 3", len(cantrips))
	}
	if len(spells) != 4 {
		t.Errorf("wizard 1 spells = %d, want 4", len(spells))
	}
	for _, sp := range spells {
		if sp.Level > 1 {
			t.Errorf("wizard 1 should not get level %d spell", sp.Level)
		}
	}
	// Cleric has no level 3 spells until level 5.
	_, spells = DesiredSpells("clerigo", 3, 2)
	for _, sp := range spells {
		if sp.Level > 2 {
			t.Errorf("cleric 3 got level %d spell", sp.Level)
		}
	}
}

func TestFeaturesForLevel(t *testing.T) {
	feats := FeaturesForLevel("guerrero", 1)
	if len(feats) < 2 {
		t.Fatalf("fighter 1 features = %v", feats)
	}
	// Rage uses scale with level.
	rage := FeaturesForLevel("barbaro", 1)[0]
	if rage.Name != "Rage" || rage.UsesMax != 2 {
		t.Errorf("barbarian 1 rage = %+v", rage)
	}
	if scaled := RefreshUses(rage, 17); scaled.UsesMax != 6 {
		t.Errorf("barbarian 17 rage uses = %d, want 6", scaled.UsesMax)
	}
	if IsASILevel("guerrero", 6) != true || IsASILevel("mago", 6) != false {
		t.Error("ASI levels wrong")
	}
}

func TestLevelForXP(t *testing.T) {
	if got := LevelForXP(0); got != 1 {
		t.Errorf("LevelForXP(0) = %d", got)
	}
	if got := LevelForXP(300); got != 2 {
		t.Errorf("LevelForXP(300) = %d", got)
	}
	if got := LevelForXP(6500); got != 5 {
		t.Errorf("LevelForXP(6500) = %d", got)
	}
	if got := LevelForXP(355000); got != 20 {
		t.Errorf("LevelForXP(355000) = %d", got)
	}
}

func TestHighLevelSpells(t *testing.T) {
	// Level 5 wizard reaches 3rd level spells; level 9 reaches 5th; level 17 reaches 9th.
	_, spells := DesiredSpells("mago", 5, 4)
	has := func(list []SpellDef, lvl int) bool {
		for _, sp := range list {
			if sp.Level == lvl {
				return true
			}
		}
		return false
	}
	if !has(spells, 3) {
		t.Errorf("level 5 wizard should prepare level 3 spells: %+v", spells)
	}
	if list := SpellList("mago"); len(list) < 40 {
		t.Errorf("wizard spell list too small: %d", len(list))
	}
	all := SpellList("clerigo")
	maxLvl := 0
	for _, sp := range all {
		if sp.Level > maxLvl {
			maxLvl = sp.Level
		}
	}
	if maxLvl != 9 {
		t.Errorf("cleric spell list max level = %d, want 9", maxLvl)
	}
	// Half casters (paladin/ranger/artificer) cap at 5th level spell lists;
	// the warlock list includes Mystic Arcanum spells up to 9th, while its
	// pact slots remain capped at 5th by MaxSpellLevel.
	for _, class := range []string{"paladin", "ranger", "artifice"} {
		list := SpellList(class)
		max := 0
		for _, sp := range list {
			if sp.Level > max {
				max = sp.Level
			}
		}
		if max > 5 || max < 5 {
			t.Errorf("%s spell list max level = %d, want 5", class, max)
		}
	}
	if got := MaxSpellLevel("brujo", 17); got != 5 {
		t.Errorf("warlock MaxSpellLevel(17) = %d, want 5 (pact magic)", got)
	}
	if len(SpellList("brujo")) < 50 {
		t.Errorf("warlock SRD spell list too small: %d", len(SpellList("brujo")))
	}
	// Level 17 wizard should get a 9th level spell.
	_, spells = DesiredSpells("mago", 17, 5)
	found9 := false
	for _, sp := range spells {
		if sp.Level == 9 {
			found9 = true
		}
	}
	if !found9 {
		t.Errorf("level 17 wizard should have level 9 spells")
	}
}

func TestCompleteSRDSpellsAndClasses(t *testing.T) {
	all := SRDSpells()
	if len(all) != 319 {
		t.Fatalf("expected 319 SRD spells, got %d", len(all))
	}
	levels := map[int]int{}
	for _, sp := range all {
		levels[sp.Level]++
		if sp.Name == "" || sp.School == "" {
			t.Fatalf("incomplete spell entry: %+v", sp)
		}
	}
	for lvl := 0; lvl <= 9; lvl++ {
		if levels[lvl] == 0 {
			t.Errorf("no SRD spells at level %d", lvl)
		}
	}
	fireball, ok := SpellByName("Fireball")
	if !ok || fireball.Level != 3 || fireball.School != "Evocation" || fireball.Description == "" || fireball.HigherLevel == "" {
		t.Fatalf("Fireball lookup wrong: %+v ok=%v", fireball, ok)
	}
	if !HasSRDSpellList("mago") || !HasSRDSpellList("clerigo") {
		t.Fatal("expected SRD spell lists for wizard and cleric")
	}
	// Full wizard list includes all 200+ wizard spells.
	wizardSpells := SpellList("mago")
	if len(wizardSpells) < 150 {
		t.Fatalf("wizard SRD spell list too small: %d", len(wizardSpells))
	}
	foundShield, foundWish := false, false
	for _, sp := range wizardSpells {
		if sp.Name == "Shield" {
			foundShield = true
		}
		if sp.Name == "Wish" {
			foundWish = true
		}
	}
	if !foundShield || !foundWish {
		t.Fatalf("wizard list missing Shield/Wish: shield=%v wish=%v", foundShield, foundWish)
	}
	hits := SearchSpells("fire", "", -1, 20)
	if len(hits) == 0 {
		t.Fatal("SearchSpells(fire) found nothing")
	}
	heal := SearchSpells("cure wounds", "clerigo", 1, 5)
	if len(heal) == 0 || heal[0].Name != "Cure Wounds" {
		t.Fatalf("SearchSpells cure wounds wrong: %+v", heal)
	}

	// Complete classes: 12 SRD classes with description, table and subclass.
	classes := AllClasses()
	if len(classes) != 12 {
		t.Fatalf("expected 12 SRD classes, got %d", len(classes))
	}
	wiz, err := ClassDetails("Wizard")
	if err != nil {
		t.Fatal(err)
	}
	if wiz.Name != "mago" || wiz.Description == "" || wiz.Table == "" || wiz.HitDie != "1d6" || wiz.SpellcastingAbility == "" {
		t.Fatalf("class details incomplete: %+v", wiz)
	}
	if len(wiz.Archetypes) == 0 || wiz.Archetypes[0].Name != "School of Evocation" || wiz.Archetypes[0].Description == "" {
		t.Fatalf("wizard archetype missing: %+v", wiz.Archetypes)
	}
	if _, err := ClassDetails("not-a-class"); err == nil {
		t.Fatal("expected error for unknown class details")
	}
}

func TestRegisterCustomClass(t *testing.T) {
	template := Class("mago")
	if template == nil {
		t.Fatal("wizard template missing")
	}
	ci := *template
	ci.Name = "runasmithe"
	ci.Aliases = []string{"rune smith"}
	ci.HitDie = 8
	ci.Saves = []string{"con", "int"}
	ci.Caster = CasterHalf
	ci.Features = map[int][]FeatureDef{
		1: {f("Rune Carving", "Inscribe a rune on a weapon or armor.", "long", 2)},
		3: {f("Rune Smith Specialty", "Choose a specialty.", "", 0)},
	}
	if err := RegisterCustomClass(&ci); err != nil {
		t.Fatalf("RegisterCustomClass: %v", err)
	}
	defer UnregisterCustomClass("runasmithe")
	if got := NormalizeClass("Rune Smith"); got != "runasmithe" {
		t.Fatalf("NormalizeClass alias = %q", got)
	}
	c := Class("runasmithe")
	if c == nil || c.HitDie != 8 || c.Caster != CasterHalf || !IsCustomClass("runasmithe") {
		t.Fatalf("custom class lookup wrong: %+v", c)
	}
	if slots := SpellSlots("runasmithe", 3); slots[1] != 3 {
		t.Fatalf("custom half-caster slots at 3 = %+v", slots)
	}
	if feats := FeaturesForLevel("runasmithe", 1); len(feats) != 1 || feats[0].Name != "Rune Carving" {
		t.Fatalf("custom features wrong: %+v", feats)
	}
}

func TestAnalyzeSpellResolution(t *testing.T) {
	fireball, ok := SpellByName("Fireball")
	if !ok {
		t.Fatal("Fireball missing")
	}
	res := AnalyzeSpell(fireball, 3, 5)
	if res.Attack || res.SaveAbility != "dex" || !res.SaveHalf || res.DamageExpr != "8d6" || res.DamageType != "fire" || !res.Area {
		t.Fatalf("Fireball analysis wrong: %+v", res)
	}
	up := AnalyzeSpell(fireball, 5, 5)
	if up.DamageExpr != "10d6" {
		t.Fatalf("Fireball upcast at slot 5 = %q, want 10d6", up.DamageExpr)
	}

	cure, _ := SpellByName("Cure Wounds")
	cres := AnalyzeSpell(cure, 1, 3)
	if cres.HealExpr != "1d8+yourspellcastingabilitymodifier" {
		t.Fatalf("Cure Wounds heal expr = %q", cres.HealExpr)
	}
	cres2 := AnalyzeSpell(cure, 2, 3)
	if !strings.Contains(cres2.HealExpr, "2d8") && !strings.Contains(cres2.HealExpr, "1d8+yourspellcastingabilitymodifier+1d8") {
		t.Fatalf("Cure Wounds upcast heal expr = %q", cres2.HealExpr)
	}

	mm, _ := SpellByName("Magic Missile")
	mres := AnalyzeSpell(mm, 1, 3)
	if mres.DamageExpr != "1d4+1" || mres.DamageType != "force" {
		t.Fatalf("Magic Missile analysis wrong: %+v", mres)
	}

	bolt, _ := SpellByName("Fire Bolt")
	r1 := AnalyzeSpell(bolt, 0, 1)
	if !r1.Attack || r1.AttackType != "ranged" || r1.DamageExpr != "1d10" || r1.DamageType != "fire" {
		t.Fatalf("Fire Bolt level 1 analysis wrong: %+v", r1)
	}
	if r5 := AnalyzeSpell(bolt, 0, 5); r5.DamageExpr != "2d10" {
		t.Fatalf("Fire Bolt level 5 = %q, want 2d10", r5.DamageExpr)
	}
	if r17 := AnalyzeSpell(bolt, 0, 17); r17.DamageExpr != "4d10" {
		t.Fatalf("Fire Bolt level 17 = %q, want 4d10", r17.DamageExpr)
	}

	lb, _ := SpellByName("Lightning Bolt")
	lres := AnalyzeSpell(lb, 3, 5)
	if lres.SaveAbility != "dex" || lres.DamageExpr != "8d6" || lres.DamageType != "lightning" || !lres.Area {
		t.Fatalf("Lightning Bolt analysis wrong: %+v", lres)
	}

	shield, _ := SpellByName("Shield")
	sres := AnalyzeSpell(shield, 1, 1)
	if sres.Attack || sres.DamageExpr != "" || sres.HealExpr != "" || len(sres.Notes) == 0 {
		t.Fatalf("utility spell should be narrative: %+v", sres)
	}
}
