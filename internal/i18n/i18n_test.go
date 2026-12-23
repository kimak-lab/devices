package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestSystem(t *testing.T) {
	for _, tt := range []struct {
		all, messages, lang string
		want                Language
	}{
		{"", "", "", English},
		{"", "", "id_ID.UTF-8", Indonesian},
		{"", "", "id", Indonesian},
		{"", "", "id.UTF-8", Indonesian},
		{"", "", "de_DE.UTF-8", English},
		{"", "", "C.UTF-8", English},
		{"", "en_US.UTF-8", "id_ID.UTF-8", English},
		{"id_ID.UTF-8", "en_US.UTF-8", "en_US.UTF-8", Indonesian},
	} {
		t.Setenv("LC_ALL", tt.all)
		t.Setenv("LC_MESSAGES", tt.messages)
		t.Setenv("LANG", tt.lang)
		if got := System(); got != tt.want {
			t.Errorf("%+v: System = %s", tt, got)
		}
	}
}

func TestTranslate(t *testing.T) {
	for _, tt := range []struct{ got, want string }{
		{English.T("%d%% remaining", 15), "15% remaining"},
		{Indonesian.T("%d%% remaining", 15), "Sisa 15%"},
		{Indonesian.T("Unknown text"), "Unknown text"},
		{English.Message("Pairing canceled."), "Pairing canceled."},
		{Indonesian.Message("Pairing canceled."), "Pairing dibatalkan."},
		{Indonesian.Message("Cannot connect to D-Bus: dial: 100%"), "Tidak dapat terhubung ke D-Bus: dial: 100%"},
		{Indonesian.Message("br-connection-refused (Failed)"), "br-connection-refused (Failed)"},
	} {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}

var (
	// Messages for the user are sentences. Those for the log start in lower case.
	sentence = regexp.MustCompile(`^[A-Z].* .*\.$`)
	// A sentence that ends in the text of an error, or in a name.
	withDetail = regexp.MustCompile(`^([A-Z].* .*: )(%v)?$`)
	verb       = regexp.MustCompile(`%.`)
)

// Finds the texts for the user in the source code, and checks that the
// translations have exactly those.
func TestNothingIsMissing(t *testing.T) {
	used := map[string]bool{
		// These do not look like a sentence.
		"Laptop battery": true,
		"Unknown app":    true,
		"pactl not found. Install the pulseaudio-utils package.": true,
	}
	files := []string{"../../desktop.go"}
	err := filepath.WalkDir("..", func(path string, _ fs.DirEntry, err error) error {
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if f, ok := n.Fun.(*ast.SelectorExpr); ok && f.Sel.Name == "T" && len(n.Args) > 0 {
					if text, ok := literal(n.Args[0]); ok {
						used[text] = true
					}
				}
			case *ast.BasicLit:
				text, _ := literal(n)
				if m := withDetail.FindStringSubmatch(text); m != nil {
					used[m[1]+detail] = true
				} else if sentence.MatchString(text) {
					used[text] = true
				}
			}
			return true
		})
	}
	for text := range used {
		if indonesian[text] == "" {
			t.Errorf("not translated: %q", text)
		}
	}
	for text, translated := range indonesian {
		if !used[text] {
			t.Errorf("not used anymore: %q", text)
		}
		if !slices.Equal(verb.FindAllString(text, -1), verb.FindAllString(translated, -1)) ||
			strings.Contains(text, detail) != strings.Contains(translated, detail) {
			t.Errorf("%q has other values than %q", translated, text)
		}
	}
}

func literal(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	text, err := strconv.Unquote(lit.Value)
	return text, err == nil
}
