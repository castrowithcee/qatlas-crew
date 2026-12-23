package overview

import (
	"path"
	"strings"
)

// quote is one form of string literal. A string that does not span lines ends at the end of its line unless an escape
// continues it.
type quote struct {
	open, close string
	escape      bool
	multiline   bool
	// double lets a doubled close stand for the close character inside the string.
	double bool
	// doc marks a literal that counts as a comment when it starts its line (a Python docstring).
	doc bool
}

// syntax is what the scanner needs to tell comments from code in one language.
type syntax struct {
	name string
	// exts are lower-case file extensions with the dot, names are exact file names.
	exts, names  []string
	lineComments []string
	block        [2]string
	// nested lets block comments contain block comments.
	nested bool
	// blockAtLineStart lets the block start and end only in the first column, as Ruby "=begin" and "=end".
	blockAtLineStart bool
	quotes           []quote
	// literals are character literals that hold a quote character, taken as code (Rust '"').
	literals []string
	// wordStart limits the line comment to the start of a word, as in shell, where "$#" is no comment.
	wordStart bool
	// codeEscape lets a backslash outside of strings protect the next character, as in shell.
	codeEscape bool
	// shebang counts a first line "#!" as code.
	shebang bool
}

var (
	slashes = []string{"//"}
	hashes  = []string{"#"}
	cBlock  = [2]string{"/*", "*/"}
	xBlock  = [2]string{"<!--", "-->"}

	dq = quote{open: `"`, close: `"`, escape: true}
	sq = quote{open: `'`, close: `'`, escape: true}
	// dqm, sqm and bq are the quotes of languages whose strings may span lines.
	dqm      = quote{open: `"`, close: `"`, escape: true, multiline: true}
	sqm      = quote{open: `'`, close: `'`, escape: true, multiline: true}
	bq       = quote{open: "`", close: "`", escape: true, multiline: true}
	raw3     = quote{open: `"""`, close: `"""`, multiline: true}
	tripleDQ = quote{open: `"""`, close: `"""`, escape: true, multiline: true}

	scriptQuotes = []quote{dq, sq, bq}
)

// syntaxes are the languages that count. Prose and data such as Markdown, JSON and text are none of them.
var syntaxes = []*syntax{
	{name: "Go", exts: []string{".go"}, lineComments: slashes, block: cBlock,
		quotes: []quote{dq, {open: "`", close: "`", multiline: true}, sq}},
	{name: "JavaScript", exts: []string{".js", ".jsx", ".mjs", ".cjs"}, lineComments: slashes, block: cBlock,
		quotes: scriptQuotes},
	{name: "TypeScript", exts: []string{".ts", ".tsx", ".mts", ".cts"}, lineComments: slashes, block: cBlock,
		quotes: scriptQuotes},
	{name: "Python", exts: []string{".py", ".pyi"}, lineComments: hashes, shebang: true, quotes: []quote{
		{open: `"""`, close: `"""`, escape: true, multiline: true, doc: true},
		{open: `'''`, close: `'''`, escape: true, multiline: true, doc: true}, dq, sq}},
	{name: "PHP", exts: []string{".php"}, lineComments: []string{"//", "#"}, block: cBlock,
		quotes: []quote{dqm, sqm, bq}},
	{name: "Java", exts: []string{".java"}, lineComments: slashes, block: cBlock, quotes: []quote{tripleDQ, dq, sq}},
	{name: "Kotlin", exts: []string{".kt", ".kts"}, lineComments: slashes, block: cBlock, nested: true,
		quotes: []quote{raw3, dq, sq}},
	{name: "C", exts: []string{".c", ".h"}, lineComments: slashes, block: cBlock, quotes: []quote{dq, sq}},
	{name: "C++", exts: []string{".cc", ".cpp", ".cxx", ".hpp", ".hh", ".hxx"}, lineComments: slashes, block: cBlock,
		quotes: []quote{dq, sq}},
	{name: "C#", exts: []string{".cs"}, lineComments: slashes, block: cBlock,
		quotes: []quote{{open: `@"`, close: `"`, multiline: true, double: true}, raw3, dq, sq}},
	{name: "Rust", exts: []string{".rs"}, lineComments: slashes, block: cBlock, nested: true,
		literals: []string{`'"'`, `'\"'`, `'\''`, `'\\'`},
		quotes: []quote{{open: `r###"`, close: `"###`, multiline: true}, {open: `r##"`, close: `"##`, multiline: true},
			{open: `r#"`, close: `"#`, multiline: true}, {open: `r"`, close: `"`, multiline: true}, dqm}},
	{name: "Zig", exts: []string{".zig"}, lineComments: slashes, quotes: []quote{dq, sq}},
	{name: "Ruby", exts: []string{".rb", ".rake"}, lineComments: hashes, block: [2]string{"=begin", "=end"},
		blockAtLineStart: true, shebang: true, quotes: []quote{dqm, sqm, bq}},
	{name: "Swift", exts: []string{".swift"}, lineComments: slashes, block: cBlock, nested: true,
		quotes: []quote{tripleDQ, dq}},
	{name: "Lua", exts: []string{".lua"}, lineComments: []string{"--"}, block: [2]string{"--[[", "]]"},
		quotes: []quote{dq, sq}},
	{name: "Shell", exts: []string{".sh", ".bash", ".zsh", ".bats"}, lineComments: hashes, wordStart: true,
		codeEscape: true, shebang: true, quotes: []quote{dqm, {open: `'`, close: `'`, multiline: true}}},
	{name: "PowerShell", exts: []string{".ps1", ".psm1"}, lineComments: hashes, block: [2]string{"<#", "#>"},
		quotes: []quote{dq, {open: `'`, close: `'`}}},
	{name: "SQL", exts: []string{".sql"}, lineComments: []string{"--"}, block: cBlock,
		quotes: []quote{{open: `'`, close: `'`, multiline: true, double: true},
			{open: `"`, close: `"`, multiline: true, double: true}, {open: "`", close: "`", multiline: true}}},
	{name: "HTML", exts: []string{".html", ".htm"}, block: xBlock},
	{name: "Vue", exts: []string{".vue"}, lineComments: slashes, block: xBlock},
	{name: "Svelte", exts: []string{".svelte"}, lineComments: slashes, block: xBlock},
	{name: "CSS", exts: []string{".css"}, block: cBlock, quotes: []quote{dq, sq}},
	{name: "SCSS", exts: []string{".scss"}, lineComments: slashes, block: cBlock, quotes: []quote{dq, sq}},
	{name: "YAML", exts: []string{".yaml", ".yml"}, lineComments: hashes, wordStart: true,
		quotes: []quote{dq, {open: `'`, close: `'`, double: true}}},
	{name: "TOML", exts: []string{".toml"}, lineComments: hashes, quotes: []quote{
		tripleDQ, {open: `'''`, close: `'''`, multiline: true}, dq, {open: `'`, close: `'`}}},
	{name: "Dockerfile", exts: []string{".dockerfile"}, names: []string{"Dockerfile"}, lineComments: hashes,
		quotes: []quote{dq, sq}},
	{name: "Makefile", exts: []string{".mk"}, names: []string{"Makefile", "GNUmakefile", "makefile"},
		lineComments: hashes, codeEscape: true, quotes: []quote{dq, {open: `'`, close: `'`}}},
}

var byExt, byName, byLanguage = func() (ext, name, language map[string]*syntax) {
	ext, name, language = map[string]*syntax{}, map[string]*syntax{}, map[string]*syntax{}
	for _, s := range syntaxes {
		language[s.name] = s
		for _, e := range s.exts {
			ext[e] = s
		}
		for _, n := range s.names {
			name[n] = s
		}
	}
	return ext, name, language
}()

// syntaxFor finds the syntax by the file name, then by its extension. It is nil for a file that does not count:
// an unknown one and one that is generated by its name.
func syntaxFor(name string) *syntax {
	base := path.Base(name)
	lower := strings.ToLower(base)
	if lower == "pnpm-lock.yaml" || strings.HasSuffix(lower, ".min.js") || strings.HasSuffix(lower, ".min.css") {
		return nil
	}
	if s := byName[base]; s != nil {
		return s
	}
	return byExt[path.Ext(lower)]
}
