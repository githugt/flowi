// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/grpcx"
	"github.com/githugt/flowi/lib/model"
)

type importGRPCFlags struct {
	reflect, collection string
	dryRun              bool
}

// newImportGRPCCommand is `flowi import grpc --reflect <addr>`: the requests of a running gRPC server, found by
// asking its reflection service, the way the app's gRPC request screen loads methods.
func newImportGRPCCommand(i do.Injector) *cobra.Command {
	var f importGRPCFlags
	cmd := &cobra.Command{
		Use:   "grpc --reflect <address>",
		Short: "Import the methods of a gRPC server found by reflection",
		Long: "Ask the gRPC server at <address> (grpc://host:port for plaintext, grpcs://host:port for TLS, or host:port) which\n" +
			"services it offers by its reflection service, and create one gRPC request per method at grpc/<Service>/<Method>, with an\n" +
			"example message as the body (an array of one message for a method that streams from the client). The requests\n" +
			"keep the address as the server, so replace it with {{env.grpc_server}} if it differs per environment. A request that\n" +
			"already exists is left alone and reported. --dry-run lists the methods without writing anything.\n\n" +
			"A server that does not offer reflection cannot be imported this way: use `flowi import proto <file>`.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return runImportGRPC(cmd, i, f) },
	}
	fl := cmd.Flags()
	fl.StringVar(&f.reflect, "reflect", "", "the server to ask, as grpc://host:port, grpcs://host:port or host:port (required)")
	fl.StringVar(&f.collection, "collection", "", "collection (name or id) to import into (default: the only one mounted)")
	fl.BoolVar(&f.dryRun, "dry-run", false, "list the methods without creating requests")
	return cmd
}

// grpcImportResult is what --output json prints.
type grpcImportResult struct {
	Server  string   `json:"server"`
	Methods []string `json:"methods"`
	Created []string `json:"created"`
	Skipped []string `json:"skipped"`
	DryRun  bool     `json:"dry_run"`
}

func runImportGRPC(cmd *cobra.Command, i do.Injector, f importGRPCFlags) error {
	if f.reflect == "" {
		return &UsageError{Err: errors.New("import grpc needs --reflect <address>: the server to ask for its methods")}
	}
	s, err := session(cmd, i)
	if err != nil {
		return err
	}
	collection, err := s.Workspace.Collections().Resolve(f.collection)
	if err != nil {
		return err
	}
	methods, err := s.Workspace.Sending().ReflectGRPC(cmd.Context(), f.reflect)
	if err != nil {
		return err
	}
	res := grpcImportResult{Server: f.reflect, Methods: methodNames(methods), Created: []string{}, Skipped: []string{}, DryRun: f.dryRun}
	if !f.dryRun {
		made, err := s.Workspace.Requests().GenerateGRPC(collection.ID, model.GRPC{Server: f.reflect}, methods)
		if err != nil {
			return err
		}
		for _, t := range made.Created {
			res.Created = append(res.Created, requestPathOf(s, t))
		}
		res.Skipped = append(res.Skipped, made.Skipped...)
	}
	return printGRPCImport(cmd, do.MustInvoke[*GlobalOptions](i).Output, res)
}

func methodNames(methods []grpcx.Method) []string {
	out := make([]string, len(methods))
	for n, m := range methods {
		out[n] = m.Full()
	}
	return out
}

func printGRPCImport(cmd *cobra.Command, output string, res grpcImportResult) error {
	out := cmd.OutOrStdout()
	if output == OutputJSON {
		data, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			return fmt.Errorf("encoding the import result: %w", err)
		}
		_, err = fmt.Fprintln(out, string(data))
		return err
	}
	if res.DryRun {
		for _, m := range res.Methods {
			if _, err := fmt.Fprintln(out, m); err != nil {
				return err
			}
		}
		cmd.PrintErrf("%s found at %s; nothing was written (--dry-run)\n", plural(len(res.Methods), "method"), res.Server)
		return nil
	}
	for _, p := range res.Created {
		if _, err := fmt.Fprintf(out, "Created request %s\n", p); err != nil {
			return err
		}
	}
	for _, line := range res.Skipped {
		cmd.PrintErrf("Left alone: %s\n", line)
	}
	cmd.PrintErrf("%s found at %s: %d created, %d left alone\n", plural(len(res.Methods), "method"), res.Server, len(res.Created), len(res.Skipped))
	return nil
}

// requestPathOf is the path of the request a target names, or its id when it is gone.
func requestPathOf(s *Session, t flowi.RequestTarget) string {
	for _, c := range s.Workspace.Collections().List() {
		if c.Manifest.ID != t.Collection {
			continue
		}
		for _, r := range c.Requests {
			if r.ID == t.Request {
				return r.Path
			}
		}
	}
	return string(t.Request)
}
