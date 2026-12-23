// Package i18n translates the text that comes from the Go code. The text of the
// interface itself is translated in frontend/src/lib/locales.
package i18n

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Language is a language that the app can be shown in.
type Language string

const (
	English    Language = "en"
	Indonesian Language = "id"
)

// detail stands for the changing part at the end of a message.
const detail = "{detail}"

//go:embed id.json
var indonesianJSON []byte

// indonesian maps English texts to their translation. The frontend uses the same
// file for the messages of the services.
var indonesian = func() map[string]string {
	var m map[string]string
	if err := json.Unmarshal(indonesianJSON, &m); err != nil {
		panic(err) // A test loads this file, so it cannot be damaged in a release.
	}
	return m
}()

// Supported reports whether the app is translated to a language.
func Supported(l Language) bool { return l == English || l == Indonesian }

// System returns the language of the desktop, or English if the app is not
// translated to it.
func System() Language {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(name); value != "" {
			language, _, _ := strings.Cut(value, "_") // Such as id_ID.UTF-8.
			language, _, _ = strings.Cut(language, ".")
			if Language(language) == Indonesian {
				return Indonesian
			}
			return English
		}
	}
	return English
}

// T translates a text and fills in its values as fmt.Sprintf does.
func (l Language) T(text string, values ...any) string {
	if l == Indonesian {
		if translated, ok := indonesian[text]; ok {
			text = translated
		}
	}
	return fmt.Sprintf(text, values...)
}

// Message translates a message of a service, or returns it as is if it is
// unknown. Keep in sync with tr in frontend/src/lib/i18n.svelte.ts.
func (l Language) Message(text string) string {
	if l != Indonesian {
		return text
	}
	if translated, ok := indonesian[text]; ok {
		return translated
	}
	if start, rest, ok := strings.Cut(text, ": "); ok {
		if translated, ok := indonesian[start+": "+detail]; ok {
			return strings.Replace(translated, detail, rest, 1)
		}
	}
	return text
}
