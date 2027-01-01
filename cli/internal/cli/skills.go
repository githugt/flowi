// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	"github.com/githugt/flowi/lib/skills"
)

// defaultSkillsDir is where Claude Code reads a project's skills; with --user it is the same folder under the home folder.
func defaultSkillsDir() string { return filepath.Join(".claude", "skills") }

func newSkillsCommand(i do.Injector) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skills",
		Short: "List, show and install the skills that teach an AI assistant to use flowi's MCP tools",
		Long: "Skills are short instructions, one per job (explore a collection, run and debug, author, spec sync, notebooks), that say\n" +
			"which MCP tool to call in which order and what to do when one fails. They are built into this binary. `flowi mcp` also\n" +
			"offers the same text as prompts and as resources (flowi://skills/NAME), for a client that does not read skill folders.",
	}
	cmd.AddCommand(newSkillsListCommand(i), newSkillsShowCommand(i), newSkillsInstallCommand(i))
	return cmd
}

// jsonSkill is the stable JSON shape of a skill.
type jsonSkill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Text        string `json:"text,omitempty"`
}

func newSkillsListCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the skills with what each is for",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			all, err := skills.All()
			if err != nil {
				return err
			}
			if do.MustInvoke[*GlobalOptions](i).Output == OutputJSON {
				rows := make([]jsonSkill, len(all))
				for n, s := range all {
					rows[n] = jsonSkill{Name: s.Name, Description: s.Description}
				}
				return writeJSONLines(cmd.OutOrStdout(), rows)
			}
			return writeSkillList(cmd.OutOrStdout(), all)
		},
	}
}

func writeSkillList(w io.Writer, all []skills.Skill) error {
	width := 0
	for _, s := range all {
		width = max(width, len(s.Name))
	}
	for _, s := range all {
		if _, err := fmt.Fprintf(w, "%-*s  %s\n", width, s.Name, s.Description); err != nil {
			return fmt.Errorf("writing the list: %w", err)
		}
	}
	return nil
}

func newSkillsShowCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:   "show NAME",
		Short: "Print a skill's SKILL.md",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			found, err := skills.Select(args[0])
			if err != nil {
				return &UsageError{Err: err}
			}
			s := found[0]
			if do.MustInvoke[*GlobalOptions](i).Output == OutputJSON {
				return writeJSONLines(cmd.OutOrStdout(), []jsonSkill{{Name: s.Name, Description: s.Description, Text: s.Text}})
			}
			_, err = io.WriteString(cmd.OutOrStdout(), s.Text)
			return err
		},
	}
}

func newSkillsInstallCommand(i do.Injector) *cobra.Command {
	var (
		dir   string
		user  bool
		force bool
	)
	cmd := &cobra.Command{
		Use:   "install [--dir DIR | --user] [NAME...]",
		Short: "Write the skills where an assistant reads them (<dir>/<name>/SKILL.md)",
		Long: "Writes <dir>/<name>/SKILL.md for each skill named, or for all of them. The default folder is .claude/skills in the\n" +
			"current directory, which Claude Code reads for the project; --user uses .claude/skills in your home folder, for every\n" +
			"project; --dir DIR is any other skills folder. A file that already holds the same text is left alone, so running it again\n" +
			"changes nothing. A file with other content (your own edit, or an older flowi) is never replaced unless you pass --force,\n" +
			"and then nothing at all is written.",
		Example: "  flowi skills install\n  flowi skills install --user flowi-explore flowi-run-and-debug\n  flowi skills install --dir ~/skills --force",
		RunE: func(cmd *cobra.Command, names []string) error {
			if dir != "" && user {
				return &UsageError{Err: errors.New("--dir and --user both say where to write: use one of them")}
			}
			target, err := skillsTarget(do.MustInvoke[Env](i), dir, user)
			if err != nil {
				return err
			}
			done, err := skills.Install(target, force, names...)
			var conflict *skills.ConflictError
			switch {
			case errors.As(err, &conflict):
				return &UsageError{Err: fmt.Errorf("%w; run again with --force to replace them", err)}
			case errors.Is(err, skills.ErrUnknown):
				return &UsageError{Err: err}
			case err != nil:
				return err
			}
			if do.MustInvoke[*GlobalOptions](i).Output == OutputJSON {
				return writeJSONLines(cmd.OutOrStdout(), done)
			}
			return writeInstalled(cmd.OutOrStdout(), done)
		},
	}
	f := cmd.Flags()
	f.StringVar(&dir, "dir", "", "skills folder to write into (default: .claude/skills in the current directory)")
	f.BoolVar(&user, "user", false, "write into .claude/skills in your home folder, for every project")
	f.BoolVar(&force, "force", false, "replace files whose content differs")
	return cmd
}

// skillsTarget is the folder to install into: --user is under the home folder the process was given, --dir and the default
// are taken from the current directory when they are relative.
func skillsTarget(env Env, dir string, user bool) (string, error) {
	switch {
	case user:
		if env.Home == "" {
			return "", &UsageError{Err: errors.New("the home folder is not known, so --user cannot say where to write; use --dir")}
		}
		return filepath.Join(env.Home, defaultSkillsDir()), nil
	case dir == "":
		dir = defaultSkillsDir()
	}
	if filepath.IsAbs(dir) || env.Cwd == "" {
		return dir, nil
	}
	return filepath.Join(env.Cwd, dir), nil
}

func writeInstalled(w io.Writer, done []skills.Installed) error {
	for _, d := range done {
		if _, err := fmt.Fprintf(w, "%s %s\n", d.Action, d.Path); err != nil {
			return fmt.Errorf("writing the result: %w", err)
		}
	}
	changed := 0
	for _, d := range done {
		if d.Action != skills.Unchanged {
			changed++
		}
	}
	_, err := fmt.Fprintf(w, "%d of %d skills written\n", changed, len(done))
	return err
}
