package cli

import (
	"io"

	"github.com/spf13/cobra"
)

// elvishScript asks "qcrew __complete" as the scripts of Cobra do, which has
// none for elvish. Nothing it reads is ever evaluated: a value becomes one
// argument, a description is only shown.
const elvishScript = `# elvish completion for qcrew

# A function, because only one of those can return early.
fn qcrew-complete {|@words|
    use math
    use str
    var lines = []
    try {
        set lines = [((external $words[0]) __complete (all $words[1..]) 2>/dev/null)]
    } catch _ {
        return
    }
    if (== (count $lines) 0) {
        return
    }
    var directive = (num (str:trim-prefix $lines[-1] ':'))
    fn has {|bit| == 1 (% (math:trunc (/ $directive $bit)) 2) }
    if (has 1) {
        return
    }
    var suffix = ' '
    if (has 2) {
        set suffix = ''
    }
    var found = $false
    for line $lines[..-1] {
        var parts = [(str:split "\t" $line)]
        var shown = $parts[0]
        if (> (count $parts) 1) {
            set shown = $parts[0]'  ('$parts[1]')'
        }
        edit:complex-candidate $parts[0] &display=$shown &code-suffix=$suffix
        set found = $true
    }
    if (and (not $found) (not (has 4))) {
        edit:complete-filename $@words
    }
}

set edit:completion:arg-completer[qcrew] = $qcrew-complete~
`

func (c *control) elvishCommand() *cobra.Command {
	return &cobra.Command{
		Use: "elvish", Short: "Generate the autocompletion script for elvish", Args: cobra.NoArgs,
		Long: "Generate the autocompletion script for the elvish shell.\n\n" +
			"To load completions for every new session, add to ~/.config/elvish/rc.elv:\n\n" +
			"\teval (qcrew completion elvish | slurp)",
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(*cobra.Command, []string) error {
			_, err := io.WriteString(c.stdout, elvishScript)
			return err
		},
	}
}
