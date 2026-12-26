package services

import (
	"os"
	"path/filepath"
	"testing"
)

const testLoboBlock = `## Lobo flaco

*Mediano bestia, sin alineamiento*

**Armor Class** 12 (armadura natural)
**Hit Points** 36 (8d8)
**Speed** 40 ft.

**Initiative** +2 (+12)

| STR | DEX | CON | INT | WIS | CHA |
|:---:|:---:|:---:|:---:|:---:|:---:|
| 12 (+1) | 15 (+2) | 11 (+0) | 3 (-4) | 12 (+1) | 6 (-2) |

**Skills** Percepción +3, Sigilo +4
**Senses** passive Perception 13
**Languages** —
**Challenge** 1/4 (50 XP) · **Proficiency Bonus** +2

### Traits

**Olfato agudo.** El lobo tiene ventaja en las pruebas de Sabiduría (Percepción) que se basen en el olfato.

**Manada.** El lobo tiene ventaja en las tiradas de ataque contra una criatura si al menos uno de sus aliados está a 5 ft de esa criatura y no está incapacitado.

**Flaco de invierno.** El lobo no pelea a muerte: huye a la primera herida seria (por debajo de 18 pg).

### Actions

**Mordisco.** *Melee Weapon Attack:* +4 to hit, reach 5 ft., one target. *Hit:* 5 (1d6 + 2) piercing damage. Si el objetivo es una mula o un animal de tiro, debe superar una tirada de Sabiduría CD 12 o se espanta.
`

const testAguilaBlock = `## Águila de la Sierra

*Mediano bestia, sin alineamiento*

**Armor Class** 12
**Hit Points** 13 (2d8 + 4)
**Speed** 10 ft., fly 60 ft.

**Initiative** +2 (+12)

**Challenge** 1/8 (25 XP)

### Actions

**Picado.** *Melee Weapon Attack:* +4 to hit, reach 5 ft., one target. *Hit:* 4 (1d4 + 2) slashing damage.
`

const testPeajeroBlock = `## Peajero de la Hermandad

*Mediano humanoide, neutral malvado*

**Armor Class** 13 (armadura de cuero y escudo)
**Hit Points** 55 (10d8 + 10)
**Speed** 30 ft.

**Initiative** +1 (+11)

| STR | DEX | CON | INT | WIS | CHA |
|:---:|:---:|:---:|:---:|:---:|:---:|
| 14 (+2) | 12 (+1) | 12 (+1) | 10 (+0) | 11 (+0) | 10 (+0) |

**Senses** passive Perception 12
**Challenge** 1/2 (100 XP) · **Proficiency Bonus** +2

### Traits

**Cobrar no es pelear.** El peajero prefiere una cuota a un combate.

### Actions

**Lanza.** *Melee Weapon Attack:* +4 to hit, reach 5 ft., one target. *Hit:* 6 (1d8 + 2) piercing damage.
`

const testPerroBlock = `## Perro de garita

*Mediano bestia, sin alineamiento*

**Armor Class** 13 (armadura natural)
**Hit Points** 36 (8d8)
**Speed** 40 ft.

**Initiative** +2 (+12)

**Challenge** 1/4 (50 XP) · **Proficiency Bonus** +2

### Actions

**Mordisco.** *Melee Weapon Attack:* +3 to hit, reach 5 ft., one target. *Hit:* 4 (1d6 + 1) piercing damage.
`

func writeBestiaryFile(t *testing.T, dir, campaign, content string) {
	t.Helper()
	path := filepath.Join(dir, campaign, "bestiary", "bestiary.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir bestiary: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write bestiary: %v", err)
	}
}

func writeQualityBestiary(t *testing.T, dir string) {
	t.Helper()
	writeBestiaryFile(t, dir, testCampaign, testLoboBlock+"\n"+testPeajeroBlock+"\n"+testPerroBlock)
}

func TestMonsterLibraryParseFindSearchAndActions(t *testing.T) {
	dir := t.TempDir()
	writeBestiaryFile(t, dir, "lib-campaign", "# Bestiario\n\n## Índice de Criaturas\n\n- Lobo flaco\n\n"+testLoboBlock+"\n"+testAguilaBlock)
	lib := NewMonsterLibrary(dir)

	cases := []struct {
		name  string
		query string
	}{
		{name: "exact lowercase", query: "lobo flaco"},
		{name: "slug form", query: "lobo-flaco"},
		{name: "uppercase and spaces", query: "  LOBO   FLACO "},
		{name: "accent and case", query: "AGUILA DE LA SIERRA"},
		{name: "accent literal", query: "Águila de la Sierra"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry, ok := lib.Find("lib-campaign", tc.query)
			if !ok {
				t.Fatalf("Find(%q) not found", tc.query)
			}
			if entry.Name == "" || entry.AC <= 0 || entry.HP <= 0 {
				t.Fatalf("entry incomplete: %+v", entry)
			}
		})
	}

	lobo, ok := lib.Find("lib-campaign", "lobo flaco")
	if !ok {
		t.Fatal("Lobo flaco missing")
	}
	if lobo.AC != 12 || lobo.HP != 36 || lobo.CR != 0.25 || lobo.XP != 50 {
		t.Fatalf("Lobo stats wrong: %+v", lobo)
	}
	if lobo.Source != "bestiary" {
		t.Fatalf("Lobo source = %q", lobo.Source)
	}
	if got := SpeedString(lobo.Monster); got != "40 ft." {
		t.Fatalf("Lobo speed = %q", got)
	}
	actions := ParseMonsterActions(lobo.Monster.Actions)
	if len(actions) != 1 {
		t.Fatalf("Lobo actions = %+v", actions)
	}
	if actions[0].Name != "Mordisco" || actions[0].AttackBonus != 4 || actions[0].Damage != "1d6+2" || actions[0].DamageType != "piercing" {
		t.Fatalf("Mordisco parse wrong: %+v", actions[0])
	}
	if len(lobo.Monster.Traits) == 0 {
		t.Fatal("Lobo traits missing")
	}
	if _, ok := lib.Find("lib-campaign", "perro de garita"); ok {
		t.Fatal("Perro de garita should not exist in this bestiary")
	}

	search := lib.Search("lib-campaign", "sierra", 10)
	if len(search) != 1 || search[0].Name != "Águila de la Sierra" {
		t.Fatalf("Search substring wrong: %+v", search)
	}
	all := lib.Search("lib-campaign", "", 10)
	if len(all) != 2 {
		t.Fatalf("Search empty query returned %d entries", len(all))
	}
}

func TestMonsterLibraryExternalLibraryAndJSONFallback(t *testing.T) {
	dir := t.TempDir()
	writeBestiaryFile(t, dir, "ext-campaign", testLoboBlock)

	extDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(extDir, "monster-manual.md"), []byte(testAguilaBlock), 0o644); err != nil {
		t.Fatalf("write external library: %v", err)
	}
	t.Setenv("GRIMORIO_MONSTER_LIBRARY", filepath.Join(extDir, "monster-manual.md"))

	jsonDir := filepath.Join(dir, "ext-campaign", "monsters")
	if err := os.MkdirAll(jsonDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(jsonDir, "rata-gigante.json"), []byte(`{"name":"Rata gigante","cr":"1/8","ac":12,"hp":7}`), 0o644); err != nil {
		t.Fatalf("write monster json: %v", err)
	}

	lib := NewMonsterLibrary(dir)
	aguila, ok := lib.Find("ext-campaign", "aguila de la sierra")
	if !ok {
		t.Fatal("external library monster not found")
	}
	if aguila.Source != "monster-manual" || aguila.CR != 0.125 || aguila.XP != 25 {
		t.Fatalf("external monster wrong: %+v", aguila)
	}
	rata, ok := lib.Find("ext-campaign", "Rata Gigante")
	if !ok {
		t.Fatal("JSON fallback monster not found")
	}
	if rata.AC != 12 || rata.HP != 7 || rata.CR != 0.125 {
		t.Fatalf("JSON fallback wrong: %+v", rata)
	}
	results := lib.Search("ext-campaign", "gigante", 5)
	if len(results) != 1 || results[0].Name != "Rata gigante" {
		t.Fatalf("Search giant rat wrong: %+v", results)
	}

	// WithExtraPaths also works without the environment variable.
	t.Setenv("GRIMORIO_MONSTER_LIBRARY", "")
	dir2 := t.TempDir()
	writeBestiaryFile(t, dir2, "ext-campaign", testLoboBlock)
	lib2 := NewMonsterLibrary(dir2).WithExtraPaths(extDir)
	if _, ok := lib2.Find("ext-campaign", "Aguila de la Sierra"); !ok {
		t.Fatal("WithExtraPaths directory scan did not find monster")
	}
}
