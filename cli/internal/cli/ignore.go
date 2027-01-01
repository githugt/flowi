// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func newIgnoreCommand(i do.Injector) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ignore",
		Short: "Choose which problems a collection is not told about",
		Long: "A warning that is fine for a collection can be ignored: every problem with its code, or only in one file, or\n" +
			"only about one host. The choice is written to " + flowi.IgnoredProblemsFile + " in the collection, so\n" +
			"flowi validate, the app and the people who pull it agree. An error cannot be ignored.\n\n" +
			"  flowi ignore add FLW-LINT-005 --host staging.example.com\n" +
			"  flowi ignore add FLW-SPEC-005 --file descriptions/shop.openapi.yaml\n" +
			"  flowi ignore ls\n" +
			"  flowi ignore rm FLW-SPEC-005 --file descriptions/shop.openapi.yaml",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newIgnoreAddCommand(i), newIgnoreLsCommand(i), newIgnoreRmCommand(i))
	return cmd
}

// jsonIgnore is the stable JSON shape of an ignored problem.
type jsonIgnore struct {
	Collection string `json:"collection"`
	Code       string `json:"code"`
	File       string `json:"file,omitempty"`
	Host       string `json:"host,omitempty"`
}

// ignoreFileOf is the file a person named, as the collection at root writes it: relative to the collection, with /.
// A path that is absolute, or that is there relative to the current folder and inside the collection, is made
// relative to the collection; any other is taken as already relative to it.
func ignoreFileOf(root, cwd, given string) string {
	if given == "" {
		return ""
	}
	candidates := []string{given}
	if !filepath.IsAbs(given) {
		candidates = []string{filepath.Join(cwd, given), given}
	}
	for _, c := range candidates {
		if !filepath.IsAbs(c) {
			continue
		}
		if rel, err := filepath.Rel(root, c); err == nil && !strings.HasPrefix(rel, "..") {
			if _, statErr := os.Stat(c); statErr == nil || filepath.IsAbs(given) {
				return filepath.ToSlash(rel)
			}
		}
	}
	return filepath.ToSlash(filepath.Clean(given))
}

type ignoreFlags struct{ collection, file, host string }

func (f *ignoreFlags) add(cmd *cobra.Command, withNarrowing bool) {
	cmd.Flags().StringVar(&f.collection, "collection", "", "the collection (name or id)")
	if withNarrowing {
		cmd.Flags().StringVar(&f.file, "file", "", "only in this file (relative to the collection)")
		cmd.Flags().StringVar(&f.host, "host", "", "only for problems about this host")
	}
}

// rule is the rule the arguments and flags describe, and the collection it is for.
func (f *ignoreFlags) rule(s *Session, code string) (flowi.IgnoreRule, model.Manifest, error) {
	c, err := s.Workspace.Collections().Resolve(f.collection)
	if err != nil {
		return flowi.IgnoreRule{}, model.Manifest{}, err
	}
	root := ""
	for _, col := range s.Workspace.Collections().List() {
		if col.Manifest.ID == c.ID {
			root = col.Root
		}
	}
	cwd, _ := os.Getwd()
	return flowi.IgnoreRule{Code: diag.Code(strings.ToUpper(strings.TrimSpace(code))), File: ignoreFileOf(root, cwd, f.file), Host: strings.TrimSpace(f.host)}, c, nil
}

func describeIgnore(r flowi.IgnoreRule) string {
	where := "everywhere in the collection"
	switch {
	case r.File != "" && r.Host != "":
		where = "in " + r.File + " for " + r.Host
	case r.File != "":
		where = "in " + r.File
	case r.Host != "":
		where = "for " + r.Host
	}
	return fmt.Sprintf("%s %s", r.Code, where)
}

func newIgnoreAddCommand(i do.Injector) *cobra.Command {
	var f ignoreFlags
	cmd := &cobra.Command{
		Use:   "add <code>",
		Short: "Stop being told about a problem (a code such as FLW-SPEC-005, as validate prints it)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			rule, c, err := f.rule(s, args[0])
			if err != nil {
				return err
			}
			if err := s.Workspace.Analysis().IgnoreProblem(c.ID, rule); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Ignoring %s (%s).\n", describeIgnore(rule), c.Name)
			return nil
		},
	}
	f.add(cmd, true)
	return cmd
}

func newIgnoreRmCommand(i do.Injector) *cobra.Command {
	var f ignoreFlags
	cmd := &cobra.Command{
		Use:   "rm <code>",
		Short: "Be told about a problem again (give the same --file and --host it was ignored with)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			rule, c, err := f.rule(s, args[0])
			if err != nil {
				return err
			}
			list, err := s.Workspace.Analysis().IgnoredProblems(c.ID)
			if err != nil {
				return err
			}
			found := false
			for _, r := range list {
				found = found || r == rule
			}
			if !found {
				return &UsageError{Err: fmt.Errorf("%s is not ignored (%s; flowi ignore ls lists what is)", describeIgnore(rule), c.Name)}
			}
			if err := s.Workspace.Analysis().StopIgnoringProblem(c.ID, rule); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "No longer ignoring %s (%s).\n", describeIgnore(rule), c.Name)
			return nil
		},
	}
	f.add(cmd, true)
	return cmd
}

func newIgnoreLsCommand(i do.Injector) *cobra.Command {
	var f ignoreFlags
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List the problems collections are not told about",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			if f.collection != "" {
				if _, err := s.Workspace.Collections().Find(f.collection); err != nil {
					return err // a name that matches nothing is not "nothing is ignored"
				}
			}
			found := []jsonIgnore{}
			text := []string{}
			for _, c := range s.Workspace.Collections().List() {
				if f.collection != "" && c.Manifest.Name != f.collection && string(c.Manifest.ID) != f.collection {
					continue
				}
				list, err := s.Workspace.Analysis().IgnoredProblems(c.Manifest.ID)
				if err != nil {
					return err
				}
				for _, r := range list {
					found = append(found, jsonIgnore{Collection: c.Manifest.Name, Code: string(r.Code), File: r.File, Host: r.Host})
					text = append(text, fmt.Sprintf("%s: %s", c.Manifest.Name, describeIgnore(r)))
				}
			}
			if do.MustInvoke[*GlobalOptions](i).Output == OutputJSON {
				return writeJSON(cmd.OutOrStdout(), found)
			}
			if len(text) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No problem is ignored. flowi ignore add <code> chooses one.")
				return nil
			}
			for _, line := range text {
				fmt.Fprintln(cmd.OutOrStdout(), line)
			}
			return nil
		},
	}
	f.add(cmd, false)
	return cmd
}
