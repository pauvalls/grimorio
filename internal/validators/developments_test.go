package validators

import (
	"strings"
	"testing"
)

func TestValidateDevelopments_EnglishDefaults(t *testing.T) {
	input := `# Act 1

### Development

**If the PCs enter the cave:**
- **Immediate consequence:** The goblins raise an alarm.
- **Future consequence:** Reinforcements arrive in area 3.
- **Recovery:** The PCs can barricade the entrance to buy time.

**If the PCs sneak around:**
- **Immediate consequence:** They avoid the guards.
- **Future consequence:** They miss a clue about the boss.
- **Recovery:** A captured scout can be interrogated.

**If the PCs attack:**
- **Immediate consequence:** Combat begins.
- **Future consequence:** The boss is warned.
- **Recovery:** Surrendering goblins offer to negotiate.
`

	result := ValidateDevelopments(input)
	if !result.Valid {
		t.Errorf("expected valid English developments, got errors: %v", result.Errors)
	}
}

func TestValidateDevelopments_MissingSection(t *testing.T) {
	input := `# Act 1

No development section here.
`
	result := ValidateDevelopments(input)
	if result.Valid {
		t.Error("expected failure when Development section is missing")
	}
	found := false
	for _, err := range result.Errors {
		if err.Field == "developments" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected missing developments error, got: %v", result.Errors)
	}
}

func TestValidateDevelopments_TooFewBranches(t *testing.T) {
	input := `# Act 1

### Development

**If the PCs enter:**
- **Immediate consequence:** A
- **Future consequence:** B
- **Recovery:** C
`
	result := ValidateDevelopments(input)
	if result.Valid {
		t.Error("expected failure with fewer than 3 branches")
	}
	found := false
	for _, err := range result.Errors {
		if err.Field == "branch_count" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected branch_count error, got: %v", result.Errors)
	}
}

func TestValidateDevelopments_MixedLanguage(t *testing.T) {
	input := `# Act 1

### Development

**If the PCs enter:**
- **Immediate consequence:** A
- **Future consequence:** B
- **Recovery:** C

**Si los PJs atacan:**
- **Consecuencia inmediata:** D
- **Recuperación:** E
`
	result := ValidateDevelopments(input)
	if result.Valid {
		t.Error("expected failure for mixed English/Spanish markers")
	}
	found := false
	for _, err := range result.Errors {
		if err.Field == "mixed_language" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected mixed_language error, got: %v", result.Errors)
	}
}

func TestValidateDevelopments_MissingRecovery(t *testing.T) {
	input := `# Act 1

### Development

**If the PCs enter:**
- **Immediate consequence:** A
- **Future consequence:** B

**If the PCs sneak:**
- **Immediate consequence:** C
- **Future consequence:** D

**If the PCs talk:**
- **Immediate consequence:** E
- **Future consequence:** F
`
	result := ValidateDevelopments(input)
	if result.Valid {
		t.Error("expected failure when no recovery paths are present")
	}
	found := false
	for _, err := range result.Errors {
		if err.Field == "recovery" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected recovery error, got: %v", result.Errors)
	}
}

func TestValidateBoxedText_EnglishDefaults(t *testing.T) {
	filler := strings.Repeat("You see a long corridor stretching before you. ", 10)
	input := `### Area 1

>> **Read-Aloud Text:** *` + filler + `*
`
	result := ValidateBoxedText(input)
	if !result.Valid {
		t.Errorf("expected valid English boxed text, got errors: %v", result.Errors)
	}
}

func TestValidateBoxedText_Missing(t *testing.T) {
	input := `### Area 1

No boxed text here.
`
	result := ValidateBoxedText(input)
	if result.Valid {
		t.Error("expected failure when boxed text is missing")
	}
}

func TestValidateBoxedText_MixedLanguage(t *testing.T) {
	filler := strings.Repeat("You see a long corridor. ", 10)
	input := `### Area 1

>> **Read-Aloud Text:** *` + filler + `*

>> **Texto para Leer:** *Texto en español.*
`
	result := ValidateBoxedText(input)
	if result.Valid {
		t.Error("expected failure for mixed English/Spanish boxed text labels")
	}
	found := false
	for _, err := range result.Errors {
		if err.Field == "mixed_language" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected mixed_language error, got: %v", result.Errors)
	}
}

func TestValidateBoxedText_FollowingProseWithMechanicsIsNotFlagged(t *testing.T) {
	input := `### Area 1

>> **Texto para Leer:** *Ves una sala amplia. Las antorchas iluminan las paredes y el aire huele a humedad. Escuchas un ruido lejano que resuena en la oscuridad mientras observas las sombras que se mueven lentamente. Sientes el frío del suelo bajo tus pies y notas que el silencio pesa en la habitación. Un arco de piedra se alza frente a ti y una luz tenue aparece detrás de las columnas.*

El guardia tiene CD 15 para detectar la trampa y el pasadizo secreto.
`
	result := ValidateBoxedText(input)
	if !result.Valid {
		t.Errorf("expected boxed text to be valid without following prose mechanics, got errors: %v", result.Errors)
	}
}

func TestValidateBoxedText_NarrativeSpanishWordsAreNotMechanics(t *testing.T) {
	input := `### Area 1

>> **Texto para Leer:** *Ves un pasillo antiguo que hace mucho tiempo fue un templo. Las paredes muestran grietas y creo que el aire se vuelve más frío mientras avanzas. Una cruz de piedra aparece tallada en el muro y la luz de tu antorcha tiembla suavemente frente a ti. Escuchas pasos lejanos que se pierden en la oscuridad.*
`
	result := ValidateBoxedText(input)
	if !result.Valid {
		t.Errorf("expected narrative Spanish boxed text to be valid, got errors: %v", result.Errors)
	}
}

func TestValidateBoxedText_DescriptiveThirdPersonIsAccepted(t *testing.T) {
	input := `### Area 1

>> **Texto para Leer:** *La calle es un pasillo de piedra entre casas de madera. Huele a salazón y a brea. Al norte, una bodega nueva anuncia sal negra; al sur, un pregonero lee una lista con voz de sueño mientras un carro de sacos cubiertos arranca hacia el puerto antes de que oscurezca.*
`
	result := ValidateBoxedText(input)
	if !result.Valid {
		t.Errorf("expected descriptive third-person boxed text to be valid, got errors: %v", result.Errors)
	}
}

func TestValidateBoxedText_SpanishVosotrosAndPresentTense(t *testing.T) {
	input := `### Area 1

>> **Texto para Leer:** *Salís de la niebla y veis la puerta de la capilla. La piedra está húmeda y el aire huele a sal; una lámpara ilumina el umbral mientras vosotros escucháis el agua. La campana toca una vez y la calle queda en silencio. Una figura encapuchada os espera junto al muro y señala la escalera que baja bajo la torre.*
`
	result := ValidateBoxedText(input)
	if !result.Valid {
		t.Errorf("expected Spanish vosotros boxed text to be valid, got errors: %v", result.Errors)
	}
}

func TestValidateBoxedText_MechanicsInsideBoxedTextIsFlagged(t *testing.T) {
	tests := []struct {
		name string
		mech string
	}{
		{name: "difficulty class", mech: "CD 15"},
		{name: "armor class", mech: "AC 14"},
		{name: "hit points", mech: "HP 30"},
		{name: "challenge rating", mech: "CR 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := `### Area 1

>> **Texto para Leer:** *Ves una sala amplia. Las antorchas iluminan las paredes y el aire huele a humedad. Escuchas un ruido lejano que resuena en la oscuridad mientras observas las sombras que se mueven lentamente. Sientes el frío del suelo bajo tus pies y notas que el silencio pesa en la habitación. Un arco de piedra se alza frente a ti y una luz tenue aparece detrás de las columnas. Una inscripción muestra ` + tt.mech + ` junto al umbral.*
`
			result := ValidateBoxedText(input)
			if result.Valid {
				t.Fatalf("expected boxed text with %q to be flagged", tt.mech)
			}
			found := false
			for _, err := range result.Errors {
				if err.Field == "boxed_text_spoilers" {
					found = true
				}
			}
			if !found {
				t.Errorf("expected boxed_text_spoilers error for %q, got: %v", tt.mech, result.Errors)
			}
		})
	}
}

func TestExtractBoxedText_StopsAtNonBlockquoteProse(t *testing.T) {
	input := `### Area 1

>> **Texto para Leer:** *Ves la puerta.*
> La madera cruje.

El guardia tiene CD 15.
Texto normal.
`
	got := extractBoxedText(input)
	if len(got) != 1 {
		t.Fatalf("extractBoxedText() returned %d blocks, want 1", len(got))
	}
	if strings.Contains(got[0], "CD 15") || strings.Contains(got[0], "Texto normal") {
		t.Errorf("extracted boxed text included following prose: %q", got[0])
	}
	if !strings.Contains(got[0], "La madera cruje") {
		t.Errorf("extracted boxed text lost contiguous blockquote line: %q", got[0])
	}
}

func TestContainsMechanics(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{name: "CD numeric", text: "La trampa tiene CD 15", want: true},
		{name: "DC numeric", text: "DC 12 to climb", want: true},
		{name: "AC standalone", text: "AC 14", want: true},
		{name: "HP standalone", text: "HP 30", want: true},
		{name: "narrative hace", text: "Hace muchos años", want: false},
		{name: "narrative creo", text: "Creo que es seguro", want: false},
		{name: "narrative cruz", text: "Una cruz de piedra", want: false},
		{name: "narrative caña", text: "La caña del timón cruje", want: false},
		{name: "narrative Spanish", text: "Observas la sala y escuchas un ruido", want: false},
		{name: "proficiency phrase", text: "add your proficiency bonus", want: true},
		{name: "saving throw phrase", text: "make a saving throw", want: true},
		{name: "skill bonus phrase", text: "a +2 skill bonus", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := containsMechanics(tt.text); got != tt.want {
				t.Errorf("containsMechanics(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestValidateMultipleSolutions_SpanishDCOrders(t *testing.T) {
	tests := []struct {
		name string
		md   string
	}{
		{
			name: "DC before skill",
			md:   "Puedes usar CD 14 Sigilo, CD 13 Persuasión o resolverlo con combate.",
		},
		{
			name: "skill before DC",
			md:   "Puedes usar Sigilo CD 14, Persuasión CD 13 o resolverlo con combate.",
		},
		{
			name: "social negotiation term and parentheses",
			md:   "Usa Sigilo (CD 14), Negociación CD 13 o combate.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ValidateMultipleSolutions(tt.md)
			if !result.Valid {
				t.Errorf("expected valid solutions, got errors: %v", result.Errors)
			}
		})
	}
}

func TestValidateMultipleSolutions_MissingNumericDC(t *testing.T) {
	md := "Usa Sigilo para pasar, Persuasión para convencer o combate directo."
	result := ValidateMultipleSolutions(md)
	if result.Valid {
		t.Fatal("expected failure when numeric DCs are missing")
	}
	fields := map[string]bool{}
	for _, err := range result.Errors {
		fields[err.Field] = true
	}
	for _, field := range []string{"stealth_dc", "social_dc"} {
		if !fields[field] {
			t.Errorf("expected %s error, got: %v", field, result.Errors)
		}
	}
}
