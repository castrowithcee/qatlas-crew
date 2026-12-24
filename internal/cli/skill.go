package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-crew/skills"
)

func (c *control) skillCommand() *cobra.Command {
	return &cobra.Command{
		Use: "skill", Short: "Print the instructions for agents that control qcrew", Args: cobra.NoArgs,
		Long: "Print the skill with which an agent in a pane opens panes, starts other agents and gives them work.\n" +
			"Save it as SKILL.md in the folder qcrew of the skills of your agent, or add it to its instructions.",
		Example: "  qcrew skill > ~/.claude/skills/qcrew/SKILL.md",
		RunE: func(*cobra.Command, []string) error {
			if err := c.hereOnly(); err != nil {
				return err
			}
			_, err := io.WriteString(c.stdout, skills.Qcrew)
			return err
		},
	}
}
