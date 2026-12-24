package cli

import (
	"bytes"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"github.com/castrowithcee/qatlas-crew/skills"
)

var (
	skillBlock = regexp.MustCompile("(?s)```sh\n(.*?)```")
	skillSpan  = regexp.MustCompile("`([^`\n]+)`")
	skillWord  = regexp.MustCompile(`'[^']*'|"[^"]*"|\S+`)
)

// skillCommands returns the lines of a skill that run qcrew, those that only
// name options as if they followed it.
func skillCommands(text string) (commands []string) {
	for _, block := range skillBlock.FindAllStringSubmatch(text, -1) {
		commands = append(commands, strings.Split(block[1], "\n")...)
	}
	for _, span := range skillSpan.FindAllStringSubmatch(skillBlock.ReplaceAllString(text, ""), -1) {
		if strings.HasPrefix(span[1], "--") {
			span[1] = "qcrew " + span[1]
		}
		commands = append(commands, span[1])
	}
	return slices.DeleteFunc(commands, func(l string) bool { return !strings.HasPrefix(l, "qcrew ") })
}

// checkSkillCommand reports why qcrew would not take the command.
func checkSkillCommand(t *testing.T, line string) error {
	t.Helper()
	root, err := (&control{stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}).tree()
	if err != nil {
		t.Fatal(err)
	}
	words := skillWord.FindAllString(line, -1)[1:]
	for i, w := range words {
		words[i] = strings.Trim(w, `'"`)
	}
	if words[0] == "help" {
		words = append(words[1:], "--help")
	}
	cmd, rest, err := root.Find(words)
	if err != nil {
		return err
	}
	cmd.InitDefaultHelpFlag()
	if err := cmd.ParseFlags(rest); errors.Is(err, pflag.ErrHelp) || err == nil && slices.Contains(rest, "--help") {
		if args := cmd.Flags().Args(); len(args) > 0 {
			return errors.New("no command " + args[0])
		}
		return nil
	} else if err != nil {
		return err
	}
	if cmd == root && len(cmd.Flags().Args()) == 0 {
		return nil // options for every command
	}
	if !cmd.Runnable() || cmd.HasSubCommands() {
		return errors.New("this is a group of commands")
	}
	if err := cmd.ValidateRequiredFlags(); err != nil {
		return err
	}
	return cmd.ValidateArgs(cmd.Flags().Args())
}

func TestSkillNamesOnlyWhatExists(t *testing.T) {
	commands := skillCommands(skills.Qcrew)
	if len(commands) < 15 {
		t.Errorf("found only %q", commands)
	}
	for _, line := range commands {
		if err := checkSkillCommand(t, line); err != nil {
			t.Errorf("%s: %v", line, err)
		}
	}
	for _, line := range []string{
		"qcrew pane explode PANE", "qcrew nothing", "qcrew pane read PANE --colour", "qcrew pane split", "qcrew agent wait",
		"qcrew pane explode --help", "qcrew help nothing", "qcrew agent", "qcrew agent start reviewer --kind claude", "qcrew --lines 5",
	} {
		if checkSkillCommand(t, line) == nil {
			t.Errorf("%s counts as a command", line)
		}
	}
}

func TestSkillIsPrintedWithoutServer(t *testing.T) {
	emptyHome(t)
	var out, errs bytes.Buffer
	if code := RunControl([]string{"skill"}, nil, &out, &errs); code != 0 || out.String() != skills.Qcrew || errs.Len() > 0 {
		t.Errorf("exit code %d, %d bytes, %s", code, out.Len(), errs.String())
	}
	if !strings.HasPrefix(skills.Qcrew, "---\nname: qcrew\ndescription: ") {
		t.Error("the skill has no front matter")
	}
}
