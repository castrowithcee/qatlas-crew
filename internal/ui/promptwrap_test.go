package ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-crew/internal/api"
	"github.com/castrowithcee/qatlas-crew/internal/config"
)

const germanSentence = "Bitte überprüfe anschließend sämtliche Konfigurationsdateien, bevor wir " +
	"gemeinsam die Änderungen veröffentlichen und allen Beteiligten ausführlich Bescheid geben."

func TestPromptWrapsBetweenWords(t *testing.T) {
	for _, as := range []string{"", config.PromptBelow, config.PromptBeside} { // "" is the factory layout, Line
		for _, width := range []int{wide, 97, 113, 150} {
			t.Run(fmt.Sprintf("%q %d", as, width), func(t *testing.T) {
				f, _ := writing(t, width, 40, 0, onePane)
				f.server.Answer(api.MethodPromptOpen, func(json.RawMessage) (any, string) {
					return api.PromptOpened{Text: germanSentence, State: "s"}, ""
				})
				f.opensAs(as)
				f.press("ctrl+e")
				screen := f.screen()
				for _, word := range strings.Fields(germanSentence) {
					if !strings.Contains(screen, word) {
						t.Errorf("%q is split\n%s", word, screen)
					}
				}
			})
		}
	}
}
