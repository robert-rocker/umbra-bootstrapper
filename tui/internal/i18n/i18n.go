// Package i18n provides English and Spanish copy for the localized Umbra TUI (ADR 0033, ADR 0050).
package i18n

import "strings"

// Lang identifies the UI language ("en" or "es").
type Lang string

const (
	EN Lang = "en"
	ES Lang = "es"
)

// Detect resolves the language from UM_LANG, LC_ALL, LC_MESSAGES, or LANG.
func Detect(getenv func(string) string) Lang {
	for _, k := range []string{"UM_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		v := strings.ToLower(strings.TrimSpace(getenv(k)))
		if v == "" {
			continue
		}
		if strings.HasPrefix(v, "es") {
			return ES
		}
		return EN
	}
	return EN
}

// Strings holds all TUI copy in one language.
type Strings struct {
	Tagline        string
	StepMode       string
	StepTheme      string
	StepReview     string
	StepDone       string
	ModeTitle      string
	ModeLocked     string
	PersonalLabel  string
	PersonalDesc   string
	WorkLabel      string
	WorkDesc       string
	ThemeTitle     string
	UmbraDesc      string
	VoidDesc       string
	LuxDesc        string
	ReviewTitle    string
	PendingSummary string
	ApplyPrompt    string
	Applying       string
	DoneTitle      string
	DoctorOK       string
	DoctorWarn     string
	HelpNav        string
	HelpReview     string
	HelpDone       string
}

// For returns the localized copy table for lang.
func For(lang Lang) Strings {
	if lang == ES {
		return Strings{
			Tagline:        "Oscuro por defecto. Preciso por diseño.",
			StepMode:       "1. Modo",
			StepTheme:      "2. Tema",
			StepReview:     "3. Plan",
			StepDone:       "4. Listo",
			ModeTitle:      "Elige el Modo de este entorno",
			ModeLocked:     "Este entorno ya está en Modo %s. Para cambiarlo: umbra mode set personal|work",
			PersonalLabel:  "personal",
			PersonalDesc:   "Entorno completo: todas las herramientas, cuentas personales y modelos locales.",
			WorkLabel:      "work",
			WorkDesc:       "Frontera estricta de trabajo: solo herramientas seguras, sin cuentas personales ni MCP externo.",
			ThemeTitle:     "Elige una variante de tema (vista previa en vivo)",
			UmbraDesc:      "Violeta profundo por defecto (#0E0B1A).",
			VoidDesc:       "Fondo más oscuro para terminales OLED (#07060D).",
			LuxDesc:        "Variante clara de alto contraste (#F7F5FE).",
			ReviewTitle:    "Revisión del plan determinista",
			PendingSummary: "Acciones: %d pendientes · %d satisfechas/omitidas · %d total",
			ApplyPrompt:    "Pulsa Enter para aplicar · Esc para volver · q para salir",
			Applying:       "Aplicando plan y verificando entorno...",
			DoneTitle:      "Umbra aplicado",
			DoctorOK:       "Doctor: todos los chequeos pasaron",
			DoctorWarn:     "Doctor: revisa los avisos anteriores",
			HelpNav:        "↑/↓ mover · Enter continuar · Esc atrás · q salir",
			HelpReview:     "Enter aplicar · d modo dry-run · Esc atrás · q salir",
			HelpDone:       "Enter o q para salir",
		}
	}
	return Strings{
		Tagline:        "Dark by default. Sharp by design.",
		StepMode:       "1. Mode",
		StepTheme:      "2. Theme",
		StepReview:     "3. Plan",
		StepDone:       "4. Done",
		ModeTitle:      "Choose this environment's Mode",
		ModeLocked:     "This environment is in %s Mode. To change it: umbra mode set personal|work",
		PersonalLabel:  "personal",
		PersonalDesc:   "Full environment: all tools, personal accounts, and local models.",
		WorkLabel:      "work",
		WorkDesc:       "Strict work boundary: work-safe tools only, no personal accounts or external MCP.",
		ThemeTitle:     "Choose a theme variant (live preview)",
		UmbraDesc:      "Deep violet dark default (#0E0B1A).",
		VoidDesc:       "Darkest background for OLED terminals (#07060D).",
		LuxDesc:        "High-contrast light variant (#F7F5FE).",
		ReviewTitle:    "Deterministic plan review",
		PendingSummary: "Actions: %d pending · %d satisfied/skipped · %d total",
		ApplyPrompt:    "Press Enter to apply · Esc to go back · q to quit",
		Applying:       "Applying plan and running doctor...",
		DoneTitle:      "Umbra applied",
		DoctorOK:       "Doctor: all checks passed",
		DoctorWarn:     "Doctor: inspect warnings above",
		HelpNav:        "↑/↓ move · Enter continue · Esc back · q quit",
		HelpReview:     "Enter apply · d toggle dry-run · Esc back · q quit",
		HelpDone:       "Enter or q to exit",
	}
}
