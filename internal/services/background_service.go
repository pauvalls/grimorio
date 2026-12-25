package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pauvalls/grimorio/internal/domain"
	"github.com/pauvalls/grimorio/internal/repository"
)

// bgText is a short bilingual string (English default, Spanish optional).
type bgText struct {
	EN string
	ES string
}

func (t bgText) pick(lang string) string {
	if lang == "es" {
		return t.ES
	}
	return t.EN
}

// bgArchetype is the deterministic seed for one light campaign background.
// Templates may reference {contact}, {place} and {threat}, which are replaced
// with canon entities (or neutral fallbacks) at generation time.
type bgArchetype struct {
	ID                  string
	Name                bgText
	Pitch               bgText
	Description         bgText
	Skills              []string
	Tools               []string
	Languages           []string
	Equipment           []string
	FeatureName         bgText
	FeatureDescription  bgText
	Trait               bgText
	Ideal               bgText
	Bond                bgText
	Flaw                bgText
	Hook                bgText
	Secret              bgText
	PrologueTitle       bgText
	PrologueScene       bgText
	PrologueSituation   bgText
	ProloguePrompt      bgText
	PrologueStakes      bgText
	CheckSkill          string
	CheckDC             int
	LocationFromContact bool
}

// backgroundArchetypes is the deterministic bank. It is intentionally small and
// light: each background is pickable in seconds.
var backgroundArchetypes = []bgArchetype{
	{
		ID:   "broken-oath",
		Name: bgText{EN: "The Broken Oath", ES: "El Juramento Roto"},
		Pitch: bgText{
			EN: "You once guarded {place}. You failed once; you carry the badge to prove it.",
			ES: "Alguna vez cuidaste {place}. Fallaste una vez; llevás la placa como prueba.",
		},
		Description: bgText{
			EN: "A dismissed watchman from {place}, haunted by the night you looked away. {contact} remembers what you did — and what you were ordered not to see.",
			ES: "Un guardia expulsado de {place}, perseguido por la noche en que miraste hacia otro lado. {contact} recuerda lo que hiciste — y lo que te ordenaron no ver.",
		},
		Skills:      []string{"athletics", "insight"},
		Tools:       []string{"gaming_set"},
		Languages:   []string{"Common"},
		Equipment:   []string{"Rusted badge of office", "Worn traveling clothes", "Keepsake from {place}"},
		FeatureName: bgText{EN: "Old Watchman's Eye", ES: "Ojo del Viejo Guardia"},
		FeatureDescription: bgText{
			EN: "You know how settlements keep watch, and you can spot a lie in an official's story once per scene.",
			ES: "Conocés cómo los asentamientos montan guardia y podés detectar una mentira en el relato de una autoridad una vez por escena.",
		},
		Trait:         bgText{EN: "I check the exits before I sit down.", ES: "Reviso las salidas antes de sentarme."},
		Ideal:         bgText{EN: "A promise kept is the only law that matters.", ES: "Una promesa cumplida es la única ley que importa."},
		Bond:          bgText{EN: "{contact} gave me a second chance I did not deserve.", ES: "{contact} me dio una segunda oportunidad que no merecía."},
		Flaw:          bgText{EN: "I trust orders less than I trust my own guilt.", ES: "Confío menos en las órdenes que en mi propia culpa."},
		Hook:          bgText{EN: "{contact} in {place} has proof that your dismissal was a cover-up.", ES: "{contact} en {place} tiene pruebas de que tu expulsión fue un encubrimiento."},
		Secret:        bgText{EN: "You saw who was really at {place} that night, and you never told anyone.", ES: "Viste quién estaba realmente en {place} esa noche y nunca se lo dijiste a nadie."},
		PrologueTitle: bgText{EN: "The Night Watch", ES: "La Guardia Nocturna"},
		PrologueScene: bgText{
			EN: "The lanterns of {place} sway in a cold wind as {contact} steps from the shadows, holding up a scrap of cloth you recognize.",
			ES: "Los faroles de {place} se mecen con un viento frío cuando {contact} sale de las sombras con un retazo de tela que reconocés.",
		},
		PrologueSituation: bgText{
			EN: "{contact} wants to know why you abandoned your post that night — and insists the truth will surface with or without you.",
			ES: "{contact} quiere saber por qué abandonaste tu puesto esa noche — e insiste en que la verdad saldrá a la luz con vos o sin vos.",
		},
		ProloguePrompt: bgText{
			EN: "What do you do when {contact} holds up the evidence in front of you?",
			ES: "¿Qué hacés cuando {contact} te pone la evidencia delante?",
		},
		PrologueStakes: bgText{
			EN: "If you deny it, {contact} walks away trusting you less — and {threat} learns you are back.",
			ES: "Si lo negás, {contact} se va confiando menos en vos — y {threat} se entera de que volviste.",
		},
		CheckSkill: "insight", CheckDC: 10,
	},
	{
		ID:   "old-debt",
		Name: bgText{EN: "The Old Debt", ES: "La Vieja Deuda"},
		Pitch: bgText{
			EN: "You owe {contact} a favor you can never repay with coin.",
			ES: "Le debés a {contact} un favor que nunca vas a poder pagar con monedas.",
		},
		Description: bgText{
			EN: "You ran with the wrong crew in {place} and got out alive. Now {contact} keeps a ledger of everything you still owe.",
			ES: "Te moviste con la banda equivocada de {place} y saliste con vida. Ahora {contact} lleva la cuenta de todo lo que todavía debés.",
		},
		Skills:      []string{"deception", "stealth"},
		Tools:       []string{"thieves_tools"},
		Languages:   []string{"Common"},
		Equipment:   []string{"Lockpicks wrapped in oilcloth", "A debt marker from {contact}", "Hooded cloak"},
		FeatureName: bgText{EN: "Street Ledger", ES: "Libro de la Calle"},
		FeatureDescription: bgText{
			EN: "You can find a fence, a safehouse or a bribable clerk in any settlement (DC 10, once per session).",
			ES: "Podés encontrar un reducidor, una casa segura o un funcionario sobornable en cualquier asentamiento (CD 10, una vez por sesión).",
		},
		Trait:         bgText{EN: "I always know where the nearest door is.", ES: "Siempre sé dónde está la puerta más cercana."},
		Ideal:         bgText{EN: "Debts are chains — mine, and everyone else's.", ES: "Las deudas son cadenas — las mías y las de todos."},
		Bond:          bgText{EN: "I owe {contact} a life, and I hate owing anyone.", ES: "Le debo una vida a {contact}, y odio deberle a cualquiera."},
		Flaw:          bgText{EN: "I cannot walk away from a bet or a locked box.", ES: "No puedo darle la espalda a una apuesta ni a una caja cerrada."},
		Hook:          bgText{EN: "{contact} calls in your debt: one job in {place}, against {threat}.", ES: "{contact} cobra tu deuda: un trabajo en {place}, contra {threat}."},
		Secret:        bgText{EN: "You kept a share of the last job that was meant for {contact}.", ES: "Te quedaste con una parte del último trabajo que era para {contact}."},
		PrologueTitle: bgText{EN: "The Marker", ES: "El Pagaré"},
		PrologueScene: bgText{
			EN: "A narrow room above a {place} tavern. {contact} slides a marked bone token across the table — your calling card.",
			ES: "Un cuarto angosto sobre una taberna de {place}. {contact} desliza sobre la mesa una ficha de hueso marcada — tu carta de presentación.",
		},
		PrologueSituation: bgText{
			EN: "{contact} will forgive the debt for one night's work, and {threat} is the reason the job exists.",
			ES: "{contact} perdonará la deuda por una noche de trabajo, y {threat} es la razón por la que el trabajo existe.",
		},
		ProloguePrompt: bgText{
			EN: "Do you take the token, refuse it, or try to bargain?",
			ES: "¿Tomás la ficha, la rechazás o intentás negociar?",
		},
		PrologueStakes: bgText{
			EN: "Refuse and {contact} sells your debt to someone worse.",
			ES: "Si rechazás, {contact} vende tu deuda a alguien peor.",
		},
		CheckSkill: "deception", CheckDC: 10,
	},
	{
		ID:   "tower-dropout",
		Name: bgText{EN: "The Tower Dropout", ES: "El Desertor de la Torre"},
		Pitch: bgText{
			EN: "You left the scholars of {place} after reading a page you were forbidden to read.",
			ES: "Dejaste a los eruditos de {place} después de leer una página que estaba prohibida.",
		},
		Description: bgText{
			EN: "A former student of {place}, expelled for asking the wrong question about {threat}. {contact} still writes to you in cipher.",
			ES: "Ex estudiante de {place}, expulsado por hacer la pregunta equivocada sobre {threat}. {contact} todavía te escribe en clave.",
		},
		Skills:      []string{"arcana", "history"},
		Tools:       []string{"calligrapher_supplies"},
		Languages:   []string{"Common", "Draconic"},
		Equipment:   []string{"Half-finished codex", "Ink-stained robes", "A cipher key from {contact}"},
		FeatureName: bgText{EN: "Forbidden Margin", ES: "Margen Prohibido"},
		FeatureDescription: bgText{
			EN: "When you recall lore about {threat} or a forbidden subject, you know one extra rumor or warning.",
			ES: "Cuando recordás saber sobre {threat} o un tema prohibido, conocés un rumor o advertencia adicional.",
		},
		Trait:         bgText{EN: "I quote books people did not know I had read.", ES: "Cito libros que la gente no sabía que había leído."},
		Ideal:         bgText{EN: "Knowledge that is locked away is a confession.", ES: "El conocimiento encerrado es una confesión."},
		Bond:          bgText{EN: "{contact} helped me copy the page that got me expelled.", ES: "{contact} me ayudó a copiar la página que me expulsó."},
		Flaw:          bgText{EN: "I cannot leave an unanswered question alone.", ES: "No puedo dejar en paz una pregunta sin responder."},
		Hook:          bgText{EN: "{contact} warns that {threat} is hunting copies of the forbidden page in {place}.", ES: "{contact} advierte que {threat} busca copias de la página prohibida en {place}."},
		Secret:        bgText{EN: "You still have the forbidden page memorized, word for word.", ES: "Todavía tenés memorizada la página prohibida, palabra por palabra."},
		PrologueTitle: bgText{EN: "The Forbidden Page", ES: "La Página Prohibida"},
		PrologueScene: bgText{
			EN: "Candlelight in a rented room in {place}. {contact} presses a folded page into your hands, eyes darting to the door.",
			ES: "Luz de vela en un cuarto alquilado de {place}. {contact} te pone en las manos una página doblada, con los ojos yendo a la puerta.",
		},
		PrologueSituation: bgText{
			EN: "{contact} asks you to finish the translation before {threat} comes looking for it.",
			ES: "{contact} te pide que termines la traducción antes de que {threat} venga a buscarla.",
		},
		ProloguePrompt: bgText{
			EN: "What do you ask {contact}, and do you read the page right now?",
			ES: "¿Qué le preguntás a {contact}, y leés la página ahora mismo?",
		},
		PrologueStakes: bgText{
			EN: "Wait too long and {threat}'s agents reach the room first.",
			ES: "Si esperás demasiado, los agentes de {threat} llegan primero al cuarto.",
		},
		CheckSkill: "arcana", CheckDC: 11,
	},
	{
		ID:   "village-voice",
		Name: bgText{EN: "The Village Voice", ES: "La Voz del Pueblo"},
		Pitch: bgText{
			EN: "The people of {place} trusted you with their secrets and their anger.",
			ES: "La gente de {place} te confió sus secretos y su enojo.",
		},
		Description: bgText{
			EN: "You spoke for the common folk of {place} until {threat} made speaking dangerous. {contact} is the reason you left.",
			ES: "Fuiste la voz del pueblo de {place} hasta que {threat} volvió peligroso hablar. {contact} es la razón por la que te fuiste.",
		},
		Skills:      []string{"persuasion", "animal_handling"},
		Tools:       []string{"brewing_supplies"},
		Languages:   []string{"Common"},
		Equipment:   []string{"Patchwork cape", "Wooden memento from {place}", "A letter written by {contact}"},
		FeatureName: bgText{EN: "Common Folk Trust", ES: "Confianza del Pueblo"},
		FeatureDescription: bgText{
			EN: "Commoners and laborers will share a rumor or offer a meal and a roof when you ask plainly.",
			ES: "La gente común y los trabajadores te comparten un rumor o te ofrecen comida y techo si preguntás sin vueltas.",
		},
		Trait:         bgText{EN: "I remember the names of everyone I meet.", ES: "Recuerdo el nombre de todos los que conozco."},
		Ideal:         bgText{EN: "Power exists to protect the people who feed it.", ES: "El poder existe para proteger a quienes lo alimentan."},
		Bond:          bgText{EN: "{contact} stood beside me when I faced {threat}.", ES: "{contact} estuvo a mi lado cuando enfrenté a {threat}."},
		Flaw:          bgText{EN: "I take insults to the common folk personally.", ES: "Me tomo personal cualquier insulto al pueblo."},
		Hook:          bgText{EN: "{contact} sends word that {place} needs a voice against {threat}.", ES: "{contact} manda aviso de que {place} necesita una voz contra {threat}."},
		Secret:        bgText{EN: "You started the rumor that made {place} fear {threat} in the first place.", ES: "Vos iniciaste el rumor que hizo que {place} temiera a {threat}."},
		PrologueTitle: bgText{EN: "A Knock at the Door", ES: "Un Golpe en la Puerta"},
		PrologueScene: bgText{
			EN: "Rain drums on the shutters of {place}. {contact} knocks, soaked and breathless, with frightened villagers behind them.",
			ES: "La lluvia golpea las persianas de {place}. {contact} toca la puerta, empapado y sin aire, con aldeanos asustados detrás.",
		},
		PrologueSituation: bgText{
			EN: "{contact} says {threat} took something from the village and the elders will only listen to you.",
			ES: "{contact} dice que {threat} se llevó algo del pueblo y los ancianos solo te escucharán a vos.",
		},
		ProloguePrompt: bgText{
			EN: "How do you respond to {contact}, and who do you ask to come with you?",
			ES: "¿Cómo le respondés a {contact} y a quién le pedís que te acompañe?",
		},
		PrologueStakes: bgText{
			EN: "If you turn them away, {place} will face {threat} alone.",
			ES: "Si les cerrás la puerta, {place} enfrentará a {threat} solo.",
		},
		CheckSkill: "persuasion", CheckDC: 10,
	},
	{
		ID:   "smuggler-guild",
		Name: bgText{EN: "The Smuggler's Guild", ES: "El Gremio de Contrabandistas"},
		Pitch: bgText{
			EN: "You know every hidden road into {place} — and who paid to keep them quiet.",
			ES: "Conocés todos los caminos ocultos hacia {place} — y quién pagó para que sigan callados.",
		},
		Description: bgText{
			EN: "A runner for the smuggling crews of {place} who got greedy once. {contact} kept your name out of the ledger, for a price.",
			ES: "Un corredor de las bandas de contrabando de {place} que una vez se tentó. {contact} mantuvo tu nombre fuera del libro, por un precio.",
		},
		Skills:      []string{"sleight_of_hand", "perception"},
		Tools:       []string{"navigator_tools"},
		Languages:   []string{"Common"},
		Equipment:   []string{"Oilskin packet", "False-bottomed crate key", "A map scrap of {place}"},
		FeatureName: bgText{EN: "Backroads", ES: "Caminos Ocultos"},
		FeatureDescription: bgText{
			EN: "You can find a hidden route in or out of any settlement and avoid one toll or checkpoint per journey.",
			ES: "Podés encontrar una ruta oculta para entrar o salir de cualquier asentamiento y evitar un peaje o control por viaje.",
		},
		Trait:         bgText{EN: "I count crates, doors and guards out of habit.", ES: "Cuento cajas, puertas y guardias por costumbre."},
		Ideal:         bgText{EN: "Every wall has a loose stone somewhere.", ES: "Toda pared tiene una piedra floja en algún lado."},
		Bond:          bgText{EN: "{contact} saved my neck and still holds the note.", ES: "{contact} me salvó el cuello y todavía tiene el pagaré."},
		Flaw:          bgText{EN: "I take any job that smells profitable.", ES: "Acepto cualquier trabajo que huela a ganancia."},
		Hook:          bgText{EN: "{contact} needs one last shipment moved past {threat} into {place}.", ES: "{contact} necesita pasar un último cargamento más allá de {threat} hacia {place}."},
		Secret:        bgText{EN: "You have been skimming from the guild for {contact} without reporting it.", ES: "Le estuviste escamoteando cosas al gremio para {contact} sin declararlo."},
		PrologueTitle: bgText{EN: "The Last Crate", ES: "La Última Caja"},
		PrologueScene: bgText{
			EN: "A dockside warehouse in {place}, dark except for one lantern. {contact} taps a crate marked with the wrong sigil.",
			ES: "Un galpón del puerto de {place}, oscuro salvo por un farol. {contact} golpea una caja marcada con el sello equivocado.",
		},
		PrologueSituation: bgText{
			EN: "{contact} says the crate belongs to {threat}, and the guild wants it delivered anyway.",
			ES: "{contact} dice que la caja es de {threat} y que el gremio quiere que se entregue igual.",
		},
		ProloguePrompt: bgText{
			EN: "Do you open the crate, guard it, or walk away?",
			ES: "¿Abrís la caja, la vigilás o te vas?",
		},
		PrologueStakes: bgText{
			EN: "Whatever is inside, {threat} will come looking for it before dawn.",
			ES: "Lo que sea que haya adentro, {threat} vendrá a buscarla antes del amanecer.",
		},
		CheckSkill: "perception", CheckDC: 10,
	},
	{
		ID:   "wandering-seer",
		Name: bgText{EN: "The Wandering Seer", ES: "El Vidente Errante"},
		Pitch: bgText{
			EN: "You saw a vision of {place} falling — and {contact} was standing in it.",
			ES: "Tuviste una visión de {place} cayendo — y {contact} estaba ahí parado.",
		},
		Description: bgText{
			EN: "A quiet mystic who left the shrine of {place} after a dream about {threat} came true once. {contact} believes your visions.",
			ES: "Un místico silencioso que dejó el santuario de {place} después de que un sueño sobre {threat} se cumpliera una vez. {contact} cree en tus visiones.",
		},
		Skills:      []string{"religion", "medicine"},
		Tools:       []string{"herbalism_kit"},
		Languages:   []string{"Common"},
		Equipment:   []string{"Cracked scrying bowl", "Bundle of dried herbs", "Prayer beads given by {contact}"},
		FeatureName: bgText{EN: "Fleeting Visions", ES: "Visiones Fugaces"},
		FeatureDescription: bgText{
			EN: "Once per session, ask the DM one yes/no question about a place or person you touched; the answer comes as a cryptic image.",
			ES: "Una vez por sesión, preguntale al DM una pregunta de sí/no sobre un lugar o una persona que tocaste; la respuesta llega como imagen críptica.",
		},
		Trait:         bgText{EN: "I stare at people a moment too long.", ES: "Miro a la gente un instante de más."},
		Ideal:         bgText{EN: "Visions are warnings, not fate.", ES: "Las visiones son advertencias, no destino."},
		Bond:          bgText{EN: "I saw {contact} die in a vision and I will not let it happen.", ES: "Vi morir a {contact} en una visión y no voy a permitirlo."},
		Flaw:          bgText{EN: "I confuse what I have seen with what has already happened.", ES: "Confundo lo que vi con lo que ya pasó."},
		Hook:          bgText{EN: "Your vision of {place} keeps returning; {contact} thinks it is already starting.", ES: "Tu visión de {place} vuelve una y otra vez; {contact} cree que ya está empezando."},
		Secret:        bgText{EN: "In the vision, the hand that destroys {place} wears your ring.", ES: "En la visión, la mano que destruye {place} lleva tu anillo."},
		PrologueTitle: bgText{EN: "Smoke and Water", ES: "Humo y Agua"},
		PrologueScene: bgText{
			EN: "You wake at the edge of {place} with cold water on your wrists. {contact} is crouched beside you, watching your face.",
			ES: "Despertás al borde de {place} con agua fría en las muñecas. {contact} está agachado a tu lado, mirándote la cara.",
		},
		PrologueSituation: bgText{
			EN: "{contact} asks what you saw this time — and whether it involves {threat}.",
			ES: "{contact} pregunta qué viste esta vez — y si tiene que ver con {threat}.",
		},
		ProloguePrompt: bgText{
			EN: "What do you tell {contact} about the vision?",
			ES: "¿Qué le contás a {contact} sobre la visión?",
		},
		PrologueStakes: bgText{
			EN: "The truth may frighten {contact} away — or pull them into {threat}'s path.",
			ES: "La verdad puede espantar a {contact} — o llevarlo al camino de {threat}.",
		},
		CheckSkill: "religion", CheckDC: 10,
	},
}

// BackgroundService stores and generates campaign-specific light backgrounds.
type BackgroundService struct {
	baseDir   string
	canonRepo repository.CanonRepository
}

// NewBackgroundService creates a background service rooted at the campaigns dir.
func NewBackgroundService(baseDir string, canonRepo repository.CanonRepository) *BackgroundService {
	return &BackgroundService{baseDir: baseDir, canonRepo: canonRepo}
}

func (s *BackgroundService) path(campaign string) string {
	return filepath.Join(s.baseDir, campaign, "backgrounds.json")
}

// List returns the campaign's backgrounds, or an empty collection when unset.
func (s *BackgroundService) List(campaign string) (*domain.BackgroundCollection, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	data, err := os.ReadFile(s.path(campaign))
	if err != nil {
		if os.IsNotExist(err) {
			return &domain.BackgroundCollection{
				SchemaVersion: domain.BackgroundsSchemaVersion,
				CampaignID:    campaign,
				Backgrounds:   []domain.CampaignBackground{},
			}, nil
		}
		return nil, fmt.Errorf("read backgrounds: %w", err)
	}
	var col domain.BackgroundCollection
	if err := json.Unmarshal(data, &col); err != nil {
		return nil, fmt.Errorf("corrupt backgrounds file: %w", err)
	}
	if col.SchemaVersion == "" {
		col.SchemaVersion = domain.BackgroundsSchemaVersion
	}
	if col.CampaignID == "" {
		col.CampaignID = campaign
	}
	if col.Backgrounds == nil {
		col.Backgrounds = []domain.CampaignBackground{}
	}
	return &col, nil
}

// Get returns one background by ID (or name, case-insensitive).
func (s *BackgroundService) Get(campaign, id string) (*domain.CampaignBackground, error) {
	col, err := s.List(campaign)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return nil, fmt.Errorf("background_id is required")
	}
	for i := range col.Backgrounds {
		if strings.EqualFold(col.Backgrounds[i].ID, id) || strings.EqualFold(col.Backgrounds[i].Name, id) {
			return &col.Backgrounds[i], nil
		}
	}
	return nil, fmt.Errorf("background %q not found in campaign %s", id, campaign)
}

// Save merges (or replaces) campaign backgrounds and persists the collection.
func (s *BackgroundService) Save(campaign string, items []domain.CampaignBackground, replace bool) (*domain.BackgroundCollection, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("at least one background is required")
	}
	normalized := make([]domain.CampaignBackground, 0, len(items))
	for i := range items {
		bg := items[i]
		bg.ID = normalizeBackgroundID(bg.ID)
		bg.Name = strings.TrimSpace(bg.Name)
		bg.Pitch = strings.TrimSpace(bg.Pitch)
		bg.Description = strings.TrimSpace(bg.Description)
		if err := bg.Validate(); err != nil {
			return nil, err
		}
		normalized = append(normalized, bg)
	}

	col, err := s.List(campaign)
	if err != nil {
		return nil, err
	}
	if replace {
		col.Backgrounds = normalized
	} else {
		for _, bg := range normalized {
			found := false
			for i := range col.Backgrounds {
				if col.Backgrounds[i].ID == bg.ID {
					col.Backgrounds[i] = bg
					found = true
					break
				}
			}
			if !found {
				col.Backgrounds = append(col.Backgrounds, bg)
			}
		}
	}
	col.SchemaVersion = domain.BackgroundsSchemaVersion
	col.CampaignID = campaign
	col.Source = "saved"
	col.UpdatedAt = time.Now().UTC()
	if err := col.Validate(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(s.path(campaign)), 0755); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(s.path(campaign), mustJSONIndent(col)); err != nil {
		return nil, err
	}
	return col, nil
}

// Generate deterministically builds light campaign backgrounds bound to canon.
// It replaces the stored collection and returns it.
func (s *BackgroundService) Generate(campaign, language string, count int) (*domain.BackgroundCollection, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	if !domain.IsValidKebabCase(campaign) {
		return nil, fmt.Errorf("campaign must be kebab-case")
	}
	lang := normalizeBackgroundLang(language)
	if count <= 0 || count > len(backgroundArchetypes) {
		count = len(backgroundArchetypes)
	}

	contacts, places, threats := s.canonRefs(campaign)
	fallback := backgroundFallbacks(lang)
	if len(contacts) == 0 {
		contacts = []string{fallback.contact}
	}
	if len(places) == 0 {
		places = []string{fallback.place}
	}
	if len(threats) == 0 {
		threats = []string{fallback.threat}
	}

	now := time.Now().UTC()
	items := make([]domain.CampaignBackground, 0, count)
	for i := 0; i < count; i++ {
		arch := backgroundArchetypes[i]
		repl := strings.NewReplacer(
			"{contact}", contacts[i%len(contacts)],
			"{place}", places[i%len(places)],
			"{threat}", threats[i%len(threats)],
		)
		tx := func(t bgText) string { return strings.TrimSpace(repl.Replace(t.pick(lang))) }
		equipment := make([]string, 0, len(arch.Equipment))
		for _, e := range arch.Equipment {
			equipment = append(equipment, strings.TrimSpace(repl.Replace(e)))
		}
		bg := domain.CampaignBackground{
			ID:          arch.ID,
			Name:        tx(arch.Name),
			Pitch:       tx(arch.Pitch),
			Description: tx(arch.Description),
			Skills:      append([]string{}, arch.Skills...),
			Tools:       append([]string{}, arch.Tools...),
			Languages:   append([]string{}, arch.Languages...),
			Equipment:   equipment,
			Feature: domain.BackgroundFeature{
				Name:        tx(arch.FeatureName),
				Description: tx(arch.FeatureDescription),
			},
			Trait:    tx(arch.Trait),
			Ideal:    tx(arch.Ideal),
			Bond:     tx(arch.Bond),
			Flaw:     tx(arch.Flaw),
			Hook:     tx(arch.Hook),
			Secret:   tx(arch.Secret),
			NPC:      contacts[i%len(contacts)],
			Location: places[i%len(places)],
			Prologue: domain.BackgroundPrologue{
				Title:      tx(arch.PrologueTitle),
				Scene:      tx(arch.PrologueScene),
				Situation:  tx(arch.PrologueSituation),
				Prompt:     tx(arch.ProloguePrompt),
				Stakes:     tx(arch.PrologueStakes),
				NPC:        contacts[i%len(contacts)],
				Location:   places[i%len(places)],
				CheckSkill: arch.CheckSkill,
				CheckDC:    arch.CheckDC,
			},
		}
		if arch.LocationFromContact {
			bg.Location = bg.NPC
		}
		items = append(items, bg)
	}

	col := &domain.BackgroundCollection{
		SchemaVersion: domain.BackgroundsSchemaVersion,
		CampaignID:    campaign,
		Source:        "generated",
		Language:      lang,
		GeneratedAt:   now,
		UpdatedAt:     now,
		Backgrounds:   items,
	}
	if err := col.Validate(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(s.path(campaign)), 0755); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(s.path(campaign), mustJSONIndent(col)); err != nil {
		return nil, err
	}
	return col, nil
}

type backgroundFallbackRefs struct {
	contact string
	place   string
	threat  string
}

func backgroundFallbacks(lang string) backgroundFallbackRefs {
	if lang == "es" {
		return backgroundFallbackRefs{
			contact: "un viejo conocido",
			place:   "el asentamiento fronterizo",
			threat:  "la amenaza que despierta en la región",
		}
	}
	return backgroundFallbackRefs{
		contact: "an old acquaintance",
		place:   "the border settlement",
		threat:  "the danger stirring in the region",
	}
}

// canonRefs extracts readable names for contacts, places and threats.
func (s *BackgroundService) canonRefs(campaign string) (contacts, places, threats []string) {
	if s.canonRepo == nil || !s.canonRepo.Exists(campaign) {
		return nil, nil, nil
	}
	doc, err := s.canonRepo.Load(campaign)
	if err != nil || doc == nil {
		return nil, nil, nil
	}
	for _, e := range doc.Entities {
		if strings.TrimSpace(e.Name) == "" {
			continue
		}
		role := strings.ToLower(e.Role)
		isThreat := role == "villain" || role == "mcguffin" || role == "threat" || e.Type == domain.EntityTypeMonster
		isPlace := e.Type == domain.EntityTypeLocation || e.Type == domain.EntityTypeFaction
		switch {
		case isThreat:
			threats = append(threats, e.Name)
		case isPlace:
			places = append(places, e.Name)
		case e.Type == domain.EntityTypeNPC:
			contacts = append(contacts, e.Name)
		}
	}
	if len(contacts) == 0 && len(doc.Entities) > 0 {
		for _, e := range doc.Entities {
			if !strings.EqualFold(e.Role, "villain") && !strings.EqualFold(e.Role, "mcguffin") && strings.TrimSpace(e.Name) != "" {
				contacts = append(contacts, e.Name)
				break
			}
		}
	}
	if len(places) == 0 && len(doc.Entities) > 0 {
		for _, e := range doc.Entities {
			if e.Type == domain.EntityTypeLocation || e.Type == domain.EntityTypeFaction {
				places = append(places, e.Name)
				break
			}
		}
	}
	if len(threats) == 0 && len(doc.Entities) > 0 {
		for _, e := range doc.Entities {
			if e.Type == domain.EntityTypeMonster || strings.EqualFold(e.Role, "villain") {
				threats = append(threats, e.Name)
				break
			}
		}
	}
	return contacts, places, threats
}

func normalizeBackgroundLang(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if strings.HasPrefix(lang, "es") {
		return "es"
	}
	return "en"
}

func normalizeBackgroundID(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	id = strings.ReplaceAll(id, " ", "-")
	id = strings.ReplaceAll(id, "_", "-")
	// Drop characters outside [a-z0-9-] to stay kebab-case.
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	return strings.Trim(b.String(), "-")
}

func mustJSONIndent(v any) []byte {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return []byte("{}")
	}
	return append(data, '\n')
}
