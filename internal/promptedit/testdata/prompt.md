# Größe prüfen: äöüß ÄÖÜ é ñ

Dies ist ein langer Absatz, der über mehrere Zeilen des Feldes läuft, damit der Umbruch am Rand vorkommt und gelesen wird.

- Emojis: 👍 👍🏽 👩‍👩‍👧 🇩🇪 ❤️ und 1️⃣ in einer Zeile
- Breite Zeichen: 日本語のテキストは空白なしで書かれるのでどこでも umbrochen wird

```go
func main() {
	if x := "a\tb"; x != "" {
        fmt.Println("[201~", x)   // with blanks
	}
}
```

einslangeswortohneleerzeichendasdeutlichbreiteristalseinezeileimfeldundgeteiltwerdenmuss


    vier Leerzeichen
!kein Befehl /auch/keiner
letzte Zeile
