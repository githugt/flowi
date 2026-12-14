// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"errors"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
)

// newExportK6Command is `flowi export k6`: a flow, or a folder of requests, as a k6 script to hand to a load test.
func newExportK6Command(i do.Injector) *cobra.Command {
	var collection, outFile, requests string
	cmd := &cobra.Command{
		Use:   "k6 [<flow>] [--requests <folder>]",
		Short: "Export a flow, or a folder of requests, as a k6 load-test script",
		Long: "Write a k6 script (JavaScript) for a flow, or with --requests for every request under a folder of the collection\n" +
			"(\"\" or \"/\" for all of them), sent once each in path order. The script has the requests with their URL, query,\n" +
			"headers and body; variables as environment variables (`k6 run -e base_url=https://… script.js`, secrets as\n" +
			"SECRET_<name>, never written into the file); values a step extracts carried to the steps that read them; waits; and\n" +
			"status checks. It is a handoff to k6, not a load mode: what k6 cannot say simply (conditions, loops, messages,\n" +
			"templates with functions…) becomes a comment saying \"not exported\", and is listed on standard error.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExportK6(cmd, i, args, collection, requests, outFile)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&collection, "collection", "", "collection (name or id) to look in")
	fl.StringVar(&requests, "requests", "", "export the requests under this folder (or this one request) instead of a flow")
	fl.StringVarP(&outFile, "out", "o", "", "write to this file instead of standard output")
	return cmd
}

func runExportK6(cmd *cobra.Command, i do.Injector, args []string, collection, requests, outFile string) error {
	folder := requests != "" || cmd.Flags().Changed("requests")
	if folder == (len(args) == 1) {
		return &UsageError{Err: errors.New("export k6 wants a flow, or --requests <folder>, not both and not neither")}
	}
	s, err := session(cmd, i)
	if err != nil {
		return err
	}
	var res flowi.K6Export
	if folder {
		id, ferr := s.Workspace.Collections().Find(collection)
		if ferr != nil {
			return ferr
		}
		res, err = s.Workspace.Exports().K6Requests(id, requests)
	} else {
		target, ferr := s.Workspace.Flows().Find(args[0], collection)
		if ferr != nil {
			return ferr
		}
		res, err = s.Workspace.Exports().K6(target)
	}
	if err != nil {
		return err
	}
	for _, line := range res.Unsupported {
		cmd.PrintErrf("Not exported: %s\n", line)
	}
	return writeExport(cmd, do.MustInvoke[Env](i).Cwd, outFile, []byte(res.Script))
}
