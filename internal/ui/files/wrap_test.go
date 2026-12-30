package files

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

const germanSentence = "Bitte überprüfe anschließend sämtliche Konfigurationsdateien, bevor wir " +
	"gemeinsam die Änderungen veröffentlichen und allen Beteiligten ausführlich Bescheid geben."

func TestFileWrapsBetweenWords(t *testing.T) {
	for _, width := range []int{80, 97, 113, 130} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			d := demo()
			d.files[key(d.root, "main.go")] = text(germanSentence + "\n")
			f := opened(t, width, 30, d)
			f.open("main.go")
			whole := func(what string) {
				t.Helper()
				screen := strings.Join(f.screen(), "\n")
				for _, word := range strings.Fields(germanSentence) {
					if !strings.Contains(screen, word) {
						t.Errorf("%s: %q is split\n%s", what, word, screen)
					}
				}
			}
			f.click("Wrap lines")
			whole("text view")
			f.press(tea.Key{Code: 'e', Text: "e"})
			if f.editor() == nil {
				t.Fatal("no editor")
			}
			f.press(tea.Key{Code: 'w', Mod: tea.ModAlt})
			whole("editor")
		})
	}
}
