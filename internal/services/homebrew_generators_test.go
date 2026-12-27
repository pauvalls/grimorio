package services

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/pauvalls/grimorio/internal/compliance"
	"github.com/pauvalls/grimorio/internal/dice"
	"github.com/pauvalls/grimorio/internal/monster/rules"
	"github.com/pauvalls/grimorio/internal/rules5e"
)

var testProtectedTerms = compliance.ProtectedTerms()

func assertNoComplianceViolations(t *testing.T, label, text string) {
	t.Helper()
	for _, v := range compliance.ScanText(text) {
		if v.Severity == "error" {
			t.Fatalf("%s failed compliance: term %q: %s", label, v.Term, v.Message)
		}
	}
}

func dieSidesFromExpression(t *testing.T, expr string) int {
	t.Helper()
	m := regexp.MustCompile(`(\d+)d(\d+)`).FindStringSubmatch(expr)
	if m == nil {
		t.Fatalf("could not parse dice expression %q", expr)
	}
	sides, err := strconv.Atoi(m[2])
	if err != nil {
		t.Fatalf("parse die sides %q: %v", expr, err)
	}
	return sides
}

func damageAverageFromString(t *testing.T, damage string) (float64, string) {
	t.Helper()
	m := regexp.MustCompile(`^(\d+)d(\d+)(?:\s*\+\s*(\d+))?\s+(\w+)$`).FindStringSubmatch(strings.TrimSpace(damage))
	if m == nil {
		t.Fatalf("unexpected damage format %q", damage)
	}
	count, _ := strconv.Atoi(m[1])
	sides, _ := strconv.Atoi(m[2])
	mod := 0
	if m[3] != "" {
		mod, _ = strconv.Atoi(m[3])
	}
	avg := float64(count)*(float64(sides)+1)/2 + float64(mod)
	return avg, m[4]
}

func TestHomebrewCreatureGeneration(t *testing.T) {
	dir := t.TempDir()
	campaign := "creature-campaign"
	hb := NewHomebrewService(dir, dice.NewSeeded(42))

	crs := []float64{0.25, 1, 5, 13}
	var first *HomebrewCreature
	for i, cr := range crs {
		opts := CreatureGenOptions{
			Type:  "aberration",
			Size:  "Medium",
			Theme: "fire",
			CR:    cr,
		}
		if i > 0 {
			opts.Name = "Ashen Prober " + strconv.FormatFloat(cr, 'f', -1, 64)
		}
		c, err := hb.GenerateCreature(campaign, opts)
		if err != nil {
			t.Fatalf("GenerateCreature CR %.2f: %v", cr, err)
		}
		if first == nil {
			first = c
		}
		stats, err := rules.GetStatsForCR(cr)
		if err != nil {
			t.Fatalf("GetStatsForCR(%.2f): %v", cr, err)
		}
		if c.CR != cr {
			t.Fatalf("CR = %v, want %v", c.CR, cr)
		}
		if c.XP != rules.XPForCR(cr) {
			t.Fatalf("CR %.2f XP = %d, want %d", cr, c.XP, rules.XPForCR(cr))
		}
		if c.PB != rules.PBForCR(cr) {
			t.Fatalf("CR %.2f PB = %d, want %d", cr, c.PB, rules.PBForCR(cr))
		}
		if c.HP < stats.HPMin || c.HP > stats.HPMax {
			t.Fatalf("CR %.2f HP %d outside [%d,%d]", cr, c.HP, stats.HPMin, stats.HPMax)
		}
		if math.Abs(float64(c.AC-stats.AC)) > 2 {
			t.Fatalf("CR %.2f AC %d too far from expected %d", cr, c.AC, stats.AC)
		}
		if c.AttackBonus != stats.AttackBonus {
			t.Fatalf("CR %.2f attack bonus %d, want %d", cr, c.AttackBonus, stats.AttackBonus)
		}
		if c.SaveDC != stats.SaveDC {
			t.Fatalf("CR %.2f save DC %d, want %d", cr, c.SaveDC, stats.SaveDC)
		}
		if got, want := dieSidesFromExpression(t, c.HitDice), rules.HitDieForSize(rules.SizeMedium); got != want {
			t.Fatalf("CR %.2f hit die sides = %d, want %d (%q)", cr, got, want, c.HitDice)
		}
		avg, dtype := damageAverageFromString(t, c.Damage)
		if dtype != "fire" {
			t.Fatalf("CR %.2f damage type = %q, want fire", cr, dtype)
		}
		if avg < stats.DPRMin || avg > stats.DPRMax {
			t.Fatalf("CR %.2f damage average %.1f outside DPR range [%.1f,%.1f] (%q)", cr, avg, stats.DPRMin, stats.DPRMax, c.Damage)
		}
		if len(c.Traits) < 1 || len(c.Traits) > 2 {
			t.Fatalf("CR %.2f traits count = %d", cr, len(c.Traits))
		}
		if len(c.Actions) < 1 || !strings.Contains(c.Actions[0], c.Damage) || !strings.Contains(c.Actions[0], strconv.Itoa(c.AttackBonus)+" to hit") {
			t.Fatalf("CR %.2f actions malformed: %+v", cr, c.Actions)
		}
		if c.Name == "" || c.Description == "" {
			t.Fatalf("CR %.2f missing name/description: %+v", cr, c)
		}
		if c.Source != compliance.HomebrewSource || c.License != compliance.HomebrewLicense {
			t.Fatalf("CR %.2f source/license wrong: %q / %q", cr, c.Source, c.License)
		}
		if c.CreatedAt.IsZero() || c.CreatedAt.Location().String() != "UTC" {
			t.Fatalf("CR %.2f createdAt not UTC: %v", cr, c.CreatedAt)
		}
		if c.ID != "creature-"+homebrewSlug(c.Name) {
			t.Fatalf("CR %.2f ID = %q", cr, c.ID)
		}
		for _, score := range []int{c.STR, c.DEX, c.CON, c.INT, c.WIS, c.CHA} {
			if score < 1 || score > 30 {
				t.Fatalf("CR %.2f ability score %d out of range", cr, score)
			}
		}
		data, err := json.Marshal(c)
		if err != nil {
			t.Fatalf("marshal creature: %v", err)
		}
		assertNoComplianceViolations(t, "creature JSON", string(data))
		assertNoComplianceViolations(t, "creature name", c.Name)
		assertNoComplianceViolations(t, "creature description", c.Description)
	}

	// Duplicate explicit name must be rejected.
	if _, err := hb.GenerateCreature(campaign, CreatureGenOptions{Name: first.Name, CR: 1}); err == nil {
		t.Fatalf("expected duplicate creature error for %q", first.Name)
	}
	if _, err := hb.GenerateCreature(campaign, CreatureGenOptions{Name: testProtectedTerms[0].Term, CR: 1}); err == nil || !strings.Contains(err.Error(), "invalid homebrew name") {
		t.Fatalf("expected compliance name error, got %v", err)
	}
	if _, err := hb.GenerateCreature(campaign, CreatureGenOptions{Type: "monster", CR: 1}); err == nil {
		t.Fatal("expected invalid creature type error")
	}
	if _, err := hb.GenerateCreature(campaign, CreatureGenOptions{Size: "colossal", CR: 1}); err == nil {
		t.Fatal("expected invalid creature size error")
	}
	if _, err := hb.GenerateCreature(campaign, CreatureGenOptions{CR: 99}); err == nil {
		t.Fatal("expected invalid CR error")
	}
	if _, err := hb.GenerateCreature(campaign, CreatureGenOptions{DamageType: "sonic", CR: 1}); err == nil {
		t.Fatal("expected invalid damage type error")
	}

	// Default CR and type should normalize.
	def, err := hb.GenerateCreature(campaign, CreatureGenOptions{Size: "tiny", Theme: "frost"})
	if err != nil {
		t.Fatalf("default creature: %v", err)
	}
	if def.CR != 1 || def.Type != "aberration" || def.Size != "Tiny" {
		t.Fatalf("defaults wrong: CR=%v type=%q size=%q", def.CR, def.Type, def.Size)
	}
	if got := dieSidesFromExpression(t, def.HitDice); got != rules.HitDieForSize(rules.SizeTiny) {
		t.Fatalf("tiny hit die = %d", got)
	}

	// Persistence reload through a fresh service instance.
	fresh := NewHomebrewService(dir, dice.NewSeeded(1))
	listed, err := fresh.ListHomebrew(campaign)
	if err != nil {
		t.Fatalf("ListHomebrew: %v", err)
	}
	if listed["creature_count"] != len(crs)+1 {
		t.Fatalf("creature_count = %v, want %d", listed["creature_count"], len(crs)+1)
	}
	creatures, ok := listed["creatures"].([]HomebrewCreature)
	if !ok || len(creatures) != len(crs)+1 {
		t.Fatalf("persisted creatures wrong: %+v", listed["creatures"])
	}
}

func TestHomebrewWeaponGeneration(t *testing.T) {
	dir := t.TempDir()
	campaign := "weapon-campaign"
	hb := NewHomebrewService(dir, dice.NewSeeded(7))

	checkWeaponCommon := func(w *HomebrewWeapon, label string) {
		t.Helper()
		if w.Name == "" || w.Description == "" {
			t.Fatalf("%s missing name/description: %+v", label, w)
		}
		if !homebrewWeaponCategories[w.Category] || !homebrewWeaponKinds[w.Kind] {
			t.Fatalf("%s category/kind invalid: %q/%q", label, w.Category, w.Kind)
		}
		if !weaponDiceAllowed(w.Category, w.Kind, w.DamageDice) {
			t.Fatalf("%s damage dice %q invalid for %s %s", label, w.DamageDice, w.Category, w.Kind)
		}
		if !homebrewWeaponDamageTypes[w.DamageType] {
			t.Fatalf("%s damage type %q invalid", label, w.DamageType)
		}
		if len(w.Properties) == 0 {
			t.Fatalf("%s has no properties", label)
		}
		for _, p := range w.Properties {
			if !homebrewWeaponProperties[p] {
				t.Fatalf("%s invalid property %q", label, p)
			}
		}
		if !homebrewWeaponMasteries[w.Mastery] {
			t.Fatalf("%s invalid mastery %q", label, w.Mastery)
		}
		if !strings.HasSuffix(w.Weight, "lb.") || !strings.HasSuffix(w.Cost, "gp") {
			t.Fatalf("%s weight/cost malformed: %q / %q", label, w.Weight, w.Cost)
		}
		if w.Source != compliance.HomebrewSource || w.License != compliance.HomebrewLicense {
			t.Fatalf("%s source/license wrong: %q / %q", label, w.Source, w.License)
		}
		if w.CreatedAt.IsZero() {
			t.Fatalf("%s missing createdAt", label)
		}
		if w.ID != "weapon-"+homebrewSlug(w.Name) {
			t.Fatalf("%s ID = %q", label, w.ID)
		}
		data, _ := json.Marshal(w)
		assertNoComplianceViolations(t, label+" JSON", string(data))
	}

	// Defaults: martial melee.
	w1, err := hb.GenerateWeapon(campaign, WeaponGenOptions{Name: "Cinder Cleaver", Theme: "fire"})
	if err != nil {
		t.Fatalf("GenerateWeapon defaults: %v", err)
	}
	if w1.Category != "martial" || w1.Kind != "melee" || w1.DamageType != "slashing" {
		t.Fatalf("weapon defaults wrong: %+v", w1)
	}
	checkWeaponCommon(w1, "default weapon")

	// Generated name, simple ranged.
	w2, err := hb.GenerateWeapon(campaign, WeaponGenOptions{Category: "simple", Kind: "ranged", Theme: "storm"})
	if err != nil {
		t.Fatalf("GenerateWeapon generated name: %v", err)
	}
	if w2.Category != "simple" || w2.Kind != "ranged" || w2.DamageType != "piercing" {
		t.Fatalf("ranged defaults wrong: %+v", w2)
	}
	checkWeaponCommon(w2, "generated weapon")

	// Explicit options with normalization/dedupe.
	w3, err := hb.GenerateWeapon(campaign, WeaponGenOptions{
		Name:       "Frostfang Glaive",
		Category:   "martial",
		Kind:       "melee",
		DamageDice: "2d6",
		DamageType: "bludgeoning",
		Theme:      "frost",
		Properties: []string{"Heavy", "reach", "heavy"},
		Mastery:    "Topple",
	})
	if err != nil {
		t.Fatalf("GenerateWeapon explicit: %v", err)
	}
	if w3.DamageDice != "2d6" || w3.DamageType != "bludgeoning" || w3.Mastery != "topple" {
		t.Fatalf("explicit weapon wrong: %+v", w3)
	}
	if len(w3.Properties) != 2 || w3.Properties[0] != "heavy" || w3.Properties[1] != "reach" {
		t.Fatalf("properties not normalized/deduped: %+v", w3.Properties)
	}
	checkWeaponCommon(w3, "explicit weapon")

	invalid := []WeaponGenOptions{
		{Name: "Bad Die", Category: "simple", Kind: "melee", DamageDice: "1d12"},
		{Name: "Bad Category", Category: "exotic"},
		{Name: "Bad Kind", Kind: "siege"},
		{Name: "Bad Damage Type", DamageType: "fire"},
		{Name: "Bad Property", Properties: []string{"explosive"}},
		{Name: "Bad Mastery", Mastery: "annihilate"},
		{Name: "Longsword"},
	}
	for _, opts := range invalid {
		if _, err := hb.GenerateWeapon(campaign, opts); err == nil {
			t.Fatalf("expected error for %+v", opts)
		}
	}
	if _, err := hb.GenerateWeapon(campaign, WeaponGenOptions{Name: testProtectedTerms[0].Term + " Blade"}); err == nil || !strings.Contains(err.Error(), "invalid homebrew name") {
		t.Fatalf("expected compliance rejection for protected weapon name, got %v", err)
	}
	if _, err := hb.GenerateWeapon(campaign, WeaponGenOptions{Name: w1.Name}); err == nil {
		t.Fatalf("expected duplicate weapon error for %q", w1.Name)
	}

	fresh := NewHomebrewService(dir, dice.NewSeeded(1))
	listed, err := fresh.ListHomebrew(campaign)
	if err != nil {
		t.Fatalf("ListHomebrew: %v", err)
	}
	if listed["weapon_count"] != 3 {
		t.Fatalf("weapon_count = %v, want 3", listed["weapon_count"])
	}
	weapons, ok := listed["weapons"].([]HomebrewWeapon)
	if !ok || len(weapons) != 3 {
		t.Fatalf("persisted weapons wrong: %+v", listed["weapons"])
	}
}

func TestHomebrewBackgroundGeneration(t *testing.T) {
	dir := t.TempDir()
	campaign := "background-campaign"
	hb := NewHomebrewService(dir, dice.NewSeeded(21))

	checkBackgroundCommon := func(b *HomebrewBackground, label string) {
		t.Helper()
		if b.Name == "" || b.Description == "" || b.FeatureName == "" || b.FeatureDescription == "" {
			t.Fatalf("%s missing required text: %+v", label, b)
		}
		if len(b.Skills) != 2 {
			t.Fatalf("%s skills count = %d", label, len(b.Skills))
		}
		seen := map[string]bool{}
		for _, sk := range b.Skills {
			if _, ok := rules5e.Skills[sk]; !ok {
				t.Fatalf("%s invalid skill %q", label, sk)
			}
			if seen[sk] {
				t.Fatalf("%s duplicate skill %q", label, sk)
			}
			seen[sk] = true
		}
		if len(b.Tools) == 0 || len(b.Languages) == 0 {
			t.Fatalf("%s missing tools/languages: %+v", label, b)
		}
		if len(b.Equipment) < 3 || len(b.Equipment) > 5 {
			t.Fatalf("%s equipment count = %d, want 3-5", label, len(b.Equipment))
		}
		if b.PersonalityTrait == "" || b.Ideal == "" || b.Bond == "" || b.Flaw == "" {
			t.Fatalf("%s missing personality fields: %+v", label, b)
		}
		if b.Source != compliance.HomebrewSource || b.License != compliance.HomebrewLicense {
			t.Fatalf("%s source/license wrong: %q / %q", label, b.Source, b.License)
		}
		if b.CreatedAt.IsZero() || b.CreatedAt.Location().String() != "UTC" {
			t.Fatalf("%s createdAt not UTC: %v", label, b.CreatedAt)
		}
		if b.ID != "background-"+homebrewSlug(b.Name) {
			t.Fatalf("%s ID = %q", label, b.ID)
		}
		data, _ := json.Marshal(b)
		assertNoComplianceViolations(t, label+" JSON", string(data))
	}

	// Default skills and generated name.
	b1, err := hb.GenerateBackground(campaign, BackgroundGenOptions{Theme: "shadow", Concept: "city spy"})
	if err != nil {
		t.Fatalf("GenerateBackground defaults: %v", err)
	}
	checkBackgroundCommon(b1, "default background")

	// Custom skills normalize lowercase and validate against rules5e.Skills.
	b2, err := hb.GenerateBackground(campaign, BackgroundGenOptions{
		Name:    "Roadwarden Chronicler",
		Theme:   "frost",
		Skills:  []string{"Arcana", "Animal Handling"},
		Tool:    "Cartographer's tools",
		Concept: "wandering mapmaker",
	})
	if err != nil {
		t.Fatalf("GenerateBackground explicit: %v", err)
	}
	if b2.Skills[0] != "arcana" || b2.Skills[1] != "animal_handling" {
		t.Fatalf("custom skills not normalized: %+v", b2.Skills)
	}
	if len(b2.Tools) != 1 || b2.Tools[0] != "Cartographer's tools" {
		t.Fatalf("custom tool wrong: %+v", b2.Tools)
	}
	checkBackgroundCommon(b2, "custom background")

	invalid := []BackgroundGenOptions{
		{Name: "One Skill", Skills: []string{"arcana"}},
		{Name: "Three Skills", Skills: []string{"arcana", "history", "insight"}},
		{Name: "Bad Skill", Skills: []string{"arcana", "bogus"}},
		{Name: "Dup Skill", Skills: []string{"arcana", "Arcana"}},
		{Name: "Acolyte"},
		{Name: b2.Name},
	}
	for _, opts := range invalid {
		if opts.Name == "Acolyte" {
			// Acolyte is valid compliance-wise but reserved as an SRD background.
			if _, err := hb.GenerateBackground(campaign, opts); err == nil {
				t.Fatalf("expected SRD background collision error for %q", opts.Name)
			}
			continue
		}
		if _, err := hb.GenerateBackground(campaign, opts); err == nil {
			t.Fatalf("expected error for %+v", opts)
		}
	}
	if _, err := hb.GenerateBackground(campaign, BackgroundGenOptions{Name: testProtectedTerms[0].Term}); err == nil || !strings.Contains(err.Error(), "invalid homebrew name") {
		t.Fatalf("expected compliance rejection for protected background name, got %v", err)
	}

	fresh := NewHomebrewService(dir, dice.NewSeeded(1))
	listed, err := fresh.ListHomebrew(campaign)
	if err != nil {
		t.Fatalf("ListHomebrew: %v", err)
	}
	if listed["background_count"] != 2 {
		t.Fatalf("background_count = %v, want 2", listed["background_count"])
	}
	backgrounds, ok := listed["backgrounds"].([]HomebrewBackground)
	if !ok || len(backgrounds) != 2 {
		t.Fatalf("persisted backgrounds wrong: %+v", listed["backgrounds"])
	}
	if listed["spell_count"] != 0 || listed["class_count"] != 0 || listed["creature_count"] != 0 || listed["weapon_count"] != 0 {
		t.Fatalf("unexpected extra counts: %+v", listed)
	}
}

func TestHomebrewValidationComplianceAndProvenance(t *testing.T) {
	dir := t.TempDir()
	campaign := "clean-set"
	hb := NewHomebrewService(dir, dice.NewSeeded(99))

	if _, err := hb.GenerateCreature(campaign, CreatureGenOptions{Name: "Ashen Prober", CR: 3, Type: "monstrosity", Theme: "fire"}); err != nil {
		t.Fatalf("GenerateCreature: %v", err)
	}
	if _, err := hb.GenerateWeapon(campaign, WeaponGenOptions{Name: "Cinder Cleaver", Theme: "fire"}); err != nil {
		t.Fatalf("GenerateWeapon: %v", err)
	}
	if _, err := hb.GenerateBackground(campaign, BackgroundGenOptions{Name: "Roadwarden Chronicler", Theme: "frost"}); err != nil {
		t.Fatalf("GenerateBackground: %v", err)
	}
	if _, err := hb.GenerateSpell(campaign, SpellGenOptions{Name: "Ember Lance", Level: 2, School: "Evocation", Theme: "fire", DamageType: "fire"}); err != nil {
		t.Fatalf("GenerateSpell: %v", err)
	}
	class, err := hb.GenerateClass(campaign, ClassGenOptions{Name: "Glimmer Warden", Concept: "nature healer", SubclassName: "Circle of Thorns"})
	if err != nil {
		t.Fatalf("GenerateClass: %v", err)
	}
	t.Cleanup(func() { rules5e.UnregisterCustomClass(class.Name) })

	res, err := hb.Validate(campaign)
	if err != nil {
		t.Fatalf("Validate clean set: %v", err)
	}
	if res["valid"] != true {
		t.Fatalf("clean generated set should be valid, issues: %+v", res)
	}
	issues, _ := res["issues"].([]string)
	if len(issues) != 0 {
		t.Fatalf("clean generated set has issues: %+v", issues)
	}
	for _, key := range []string{"spells_checked", "classes_checked", "creatures_checked", "weapons_checked", "backgrounds_checked"} {
		if res[key] != 1 {
			t.Fatalf("%s = %v, want 1", key, res[key])
		}
	}

	// Plant protected terms from the compliance blocklist and ensure Validate flags them.
	terms := compliance.ProtectedTerms()
	if len(terms) < 3 {
		t.Fatal("compliance blocklist too small for test")
	}
	creatures, err := hb.loadCreatures(campaign)
	if err != nil || len(creatures) != 1 {
		t.Fatalf("load creatures: %v (%d)", err, len(creatures))
	}
	creatures[0].Description += " It guards the lair of a " + terms[0].Term + "."
	if err := hb.saveCreatures(campaign, creatures); err != nil {
		t.Fatal(err)
	}
	weapons, err := hb.loadWeapons(campaign)
	if err != nil || len(weapons) != 1 {
		t.Fatalf("load weapons: %v (%d)", err, len(weapons))
	}
	weapons[0].Description += " Forged from a " + terms[1].Term + "'s old gear."
	if err := hb.saveWeapons(campaign, weapons); err != nil {
		t.Fatal(err)
	}
	backgrounds, err := hb.loadBackgrounds(campaign)
	if err != nil || len(backgrounds) != 1 {
		t.Fatalf("load backgrounds: %v (%d)", err, len(backgrounds))
	}
	backgrounds[0].Description += " Once trained in " + terms[2].Term + "."
	if err := hb.saveBackgrounds(campaign, backgrounds); err != nil {
		t.Fatal(err)
	}
	res, err = hb.Validate(campaign)
	if err != nil {
		t.Fatalf("Validate planted terms: %v", err)
	}
	if res["valid"] != false {
		t.Fatalf("expected invalid set after planting protected terms: %+v", res)
	}
	issues, _ = res["issues"].([]string)
	joined := strings.ToLower(strings.Join(issues, "\n"))
	for _, want := range []string{terms[0].Term, terms[1].Term, terms[2].Term, "compliance", "creature", "weapon", "background"} {
		if !strings.Contains(joined, strings.ToLower(want)) {
			t.Fatalf("validation issues missing %q: %s", want, joined)
		}
	}
}

func TestHomebrewSpellAndClassCompliance(t *testing.T) {
	dir := t.TempDir()
	campaign := "spell-class-compliance"
	hb := NewHomebrewService(dir, dice.NewSeeded(11))

	sp, err := hb.GenerateSpell(campaign, SpellGenOptions{Name: "Ember Lance", Level: 2, School: "Evocation", Theme: "fire", DamageType: "fire"})
	if err != nil {
		t.Fatalf("GenerateSpell: %v", err)
	}
	if sp.Source != compliance.HomebrewSource || sp.License != compliance.HomebrewLicense {
		t.Fatalf("spell source/license wrong: %q / %q", sp.Source, sp.License)
	}
	spData, _ := json.Marshal(sp)
	assertNoComplianceViolations(t, "spell JSON", string(spData))
	if _, err := hb.GenerateSpell(campaign, SpellGenOptions{Name: "Fireball", Level: 3, School: "Evocation"}); err == nil {
		t.Fatal("expected SRD spell collision error")
	}
	if _, err := hb.GenerateSpell(campaign, SpellGenOptions{Name: compliance.ProtectedTerms()[0].Term + " Bolt", Level: 1, School: "Evocation"}); err == nil || !strings.Contains(err.Error(), "invalid homebrew name") {
		t.Fatalf("expected spell name compliance error, got %v", err)
	}
	if _, err := hb.GenerateSpell(campaign, SpellGenOptions{Name: "Ember Lance", Level: 1, School: "Evocation"}); err == nil {
		t.Fatal("expected duplicate spell error")
	}

	class, err := hb.GenerateClass(campaign, ClassGenOptions{Name: "Glimmer Warden", Concept: "nature healer", SubclassName: "Circle of Thorns"})
	if err != nil {
		t.Fatalf("GenerateClass: %v", err)
	}
	t.Cleanup(func() { rules5e.UnregisterCustomClass(class.Name) })
	if class.Source != compliance.HomebrewSource || class.License != compliance.HomebrewLicense {
		t.Fatalf("class source/license wrong: %q / %q", class.Source, class.License)
	}
	classData, _ := json.Marshal(class)
	assertNoComplianceViolations(t, "class JSON", string(classData))

	res, err := hb.Validate(campaign)
	if err != nil {
		t.Fatalf("Validate spell/class: %v", err)
	}
	if res["valid"] != true {
		t.Fatalf("generated spell/class should validate, issues: %+v", res)
	}
	issues, _ := res["issues"].([]string)
	if len(issues) != 0 {
		t.Fatalf("generated spell/class has issues: %+v", issues)
	}
}
