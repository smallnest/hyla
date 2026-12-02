package window

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hyla/internal/settings"
)

// hyla carries JetBrains Mono, with Nerd Fonts' icons (resources/fonts,
// SIL Open Font License, see OFL.txt there): the terminals' font unless
// the user picks another, and the icons of prompts and of agents' TUIs.
// Its weights from thin to extra bold, each file one, are all it draws.

// bundledFont is the family the fonts register as.
const bundledFont = "JetBrainsMono Nerd Font"

// fontsLoaded tells that the fonts registered, so that a terminal asks
// for them only where they are.
var fontsLoaded bool

// LoadFonts registers the fonts hyla carries: from the app's resources,
// where `mygo build` and `mygo dev` put them, else from the source tree,
// as under `go run`.
func LoadFonts() {
	var dirs []string
	if res, err := mygo.App.Path(mygo.PathResources); err == nil {
		dirs = append(dirs, filepath.Join(res, "fonts"))
	}
	// The source tree's: the package's directory is two levels below the
	// module's.
	dirs = append(dirs, filepath.Join("resources", "fonts"), filepath.Join("..", "..", "..", "resources", "fonts"))
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.ttf"))
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			if ui.RegisterFont(data, bundledFont) == nil {
				fontsLoaded = true
			}
		}
		if fontsLoaded {
			return
		}
	}
}

// termFamily returns the family terminals draw with: the user's, else
// the font hyla carries, else the system's monospaced one, then the
// fonts of font-fallback, which draw what it lacks.
func (a *App) termFamily() string {
	f := "monospace" // the system's
	switch {
	case a.settingsIn.FontFamily != "":
		f = a.settingsIn.FontFamily
	case fontsLoaded:
		f = bundledFont
	}
	return a.settingsIn.FallbackFamilies(f)
}

// fallbackFonts are the families of font-fallback, less those the
// terminal's font has already.
func (a *App) fallbackFonts() []string {
	return normalizeFallbacks(a.settingsIn.FontFallback, a.termFamily())
}

// removeFallback removes the i'th of font-fallback.
func (a *App) removeFallback(i int) {
	a.settingsIn.FontFallback = removeFallbackFrom(a.fallbackFonts(), i)
}

// addFallback adds family to font-fallback: in place, as the i'th of
// them, else at the end.
func (a *App) addFallback(family string, i int) {
	a.settingsIn.FontFallback = addFallbackTo(a.fallbackFonts(), family, i, false)
}

// appFallbackFonts are the ordered fallback families tried after the app's primary font.
func (a *App) appFallbackFonts() []string {
	return normalizeFallbacks(a.settingsIn.AppFontFallback, strings.TrimSpace(a.settingsIn.AppFontFamily))
}

// removeAppFallback removes the i'th entry from app-font-fallback.
func (a *App) removeAppFallback(i int) {
	a.settingsIn.AppFontFallback = removeFallbackFrom(a.appFallbackFonts(), i)
}

// addAppFallback adds family to app-font-fallback if non-empty and not already present.
func (a *App) addAppFallback(family string, i int) {
	a.settingsIn.AppFontFallback = addFallbackTo(a.appFallbackFonts(), family, i, true)
}

func normalizeFallbacks(raw, exclude string) []string {
	var out []string
	seen := make(map[string]bool)
	if ex := strings.ToLower(strings.TrimSpace(exclude)); ex != "" {
		seen[ex] = true
	}
	for _, f := range settings.ParseFontFallback(raw) {
		key := strings.ToLower(f)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, f)
	}
	return out
}

func removeFallbackFrom(cur []string, i int) string {
	if i < 0 || i >= len(cur) {
		return strings.Join(cur, ", ")
	}
	return strings.Join(slices.Delete(cur, i, i+1), ", ")
}

func addFallbackTo(cur []string, family string, i int, dedupe bool) string {
	family = strings.TrimSpace(family)
	if family == "" {
		return strings.Join(cur, ", ")
	}
	if dedupe {
		for _, existing := range cur {
			if strings.EqualFold(existing, family) {
				return strings.Join(cur, ", ")
			}
		}
	}
	if i < 0 || i > len(cur) {
		cur = append(cur, family)
	} else {
		cur = slices.Insert(cur, i, family)
	}
	return strings.Join(cur, ", ")
}
