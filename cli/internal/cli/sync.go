// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
)

type syncFlags struct {
	collection, spec string
	apply            bool
}

func newSyncCommand(i do.Injector) *cobra.Command {
	var f syncFlags
	cmd := &cobra.Command{
		Use:   "sync <spec>",
		Short: "Compare the OpenAPI description a collection kept with a newer one, and bring the requests up to date",
		Long: "Compare the OpenAPI description the collection kept when it was imported with a newer version of it (a file\n" +
			"or URL), and say what changed: each change is breaking (a caller written for the old description can stop\n" +
			"working) or safe, with the requests and flows of the collection that it reaches.\n\n" +
			"Nothing is written unless you pass --apply, which is how you say you have looked at the changes: the new\n" +
			"description is then kept and the requests are brought up to date, keeping what you edited in them.\n\n" +
			"Exits 1 when a change is breaking and --apply was not given, so a pipeline can stop on it.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runSync(cmd, i, args[0], f) },
	}
	fl := cmd.Flags()
	fl.StringVar(&f.collection, "collection", "", "collection (name or id) to look in (default: the only one mounted)")
	fl.StringVar(&f.spec, "spec", "", "the name of the kept description to compare with (default: the only one)")
	fl.BoolVar(&f.apply, "apply", false, "write the new description and the updated requests after showing the changes")
	return cmd
}

func runSync(cmd *cobra.Command, i do.Injector, arg string, f syncFlags) error {
	env := do.MustInvoke[Env](i)
	src, err := importSource(cmd, flowi.ImportOpenAPI, arg, env.Cwd)
	if err != nil {
		return err
	}
	s, err := session(cmd, i)
	if err != nil {
		return err
	}
	collection, err := s.Workspace.Collections().Find(f.collection)
	if err != nil {
		return err
	}
	sync, err := s.Workspace.Specs().Sync(collection, f.spec, src.Data)
	if err != nil {
		return err
	}
	g := do.MustInvoke[*GlobalOptions](i)
	if err := writeSync(cmd.OutOrStdout(), g.Output, sync, f.apply); err != nil {
		return err
	}
	if f.apply {
		if err := s.Workspace.Specs().ApplySync(sync, true); err != nil {
			return err
		}
		return nil
	}
	if sync.Breaking > 0 {
		return Exit(ExitFailed)
	}
	return nil
}

// syncJSON is the machine-readable form of a sync: the changes and what they reach, and the files an apply writes.
// from_version and to_version are the info.version of the kept description and of the new one, "" when it gives none.
type syncJSON struct {
	Name        string             `json:"name"`
	FromVersion string             `json:"from_version"`
	ToVersion   string             `json:"to_version"`
	Breaking    int                `json:"breaking"`
	Safe        int                `json:"safe"`
	Info        int                `json:"info"`
	Changes     []flowi.SpecChange `json:"changes"`
	Hits        []flowi.SpecHit    `json:"hits"`
	Requests    []string           `json:"requests"`
	Flows       []string           `json:"flows"`
	Files       []string           `json:"files"`
	Applied     bool               `json:"applied"`
}

func syncFiles(s flowi.SpecSync) []string {
	var out []string
	for _, f := range s.Plan.Files {
		if !f.Same {
			out = append(out, f.Rel)
		}
	}
	return out
}

func writeSync(w io.Writer, output string, s flowi.SpecSync, applied bool) error {
	if output == OutputJSON {
		data, err := json.MarshalIndent(syncJSON{Name: s.Name, FromVersion: s.FromVersion, ToVersion: s.ToVersion, Breaking: s.Breaking, Safe: s.Safe, Info: s.Info, Changes: nonNil(s.Changes),
			Hits: nonNil(s.Hits), Requests: nonNil(s.Requests), Flows: nonNil(s.Flows), Files: nonNil(syncFiles(s)), Applied: applied}, "", "  ")
		if err != nil {
			return fmt.Errorf("encoding the sync: %w", err)
		}
		_, err = fmt.Fprintln(w, string(data))
		return err
	}
	writeSyncText(w, s, applied)
	return nil
}

func nonNil[T any](l []T) []T {
	if l == nil {
		return []T{}
	}
	return l
}

func syncMark(severity string) string {
	switch severity {
	case flowi.SpecBreaking:
		return "✗ breaking"
	case flowi.SpecSafe:
		return "✓ safe    "
	}
	return "· info    "
}

func writeSyncText(w io.Writer, s flowi.SpecSync, applied bool) {
	if len(s.Changes) == 0 {
		fmt.Fprintf(w, "%s: the new description changes nothing a caller sees.\n", s.Title())
	} else {
		fmt.Fprintf(w, "%s: %d breaking, %d safe, %d info\n\n", s.Title(), s.Breaking, s.Safe, s.Info)
	}
	for i, c := range s.Changes {
		fmt.Fprintf(w, "%s  %s  %s\n", syncMark(c.Severity), c.Operation, c.Text)
		for _, h := range s.Hits {
			if h.Change != i {
				continue
			}
			fmt.Fprintf(w, "              reaches %s\n", syncHitName(h))
		}
	}
	if len(s.Requests)+len(s.Flows) > 0 {
		fmt.Fprintf(w, "\nBreaking changes reach %d requests and %d flows.\n", len(s.Requests), len(s.Flows))
	}
	files := syncFiles(s)
	switch {
	case applied:
		fmt.Fprintf(w, "\nWrote %d files.\n", len(files))
	case len(files) > 0:
		fmt.Fprintf(w, "\nApplying would write %d files. Nothing was written; run again with --apply to write them.\n", len(files))
	}
}

func syncHitName(h flowi.SpecHit) string {
	where := h.Request
	switch {
	case h.Flow != "":
		where = "flow " + h.Flow + ", step " + h.Node
	case h.Hook != "":
		where = "hook " + h.Hook
	}
	if !h.Certain {
		where += " (maybe)"
	}
	return where + ": " + h.Via
}
