// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
)

type streamFlags struct {
	collection, env, into string
	max                   int
	forDuration           time.Duration
	dry, headers          bool
}

func newStreamCommand(i do.Injector) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "stream",
		Short: "Record the messages a message request listens for, and send recorded ones on",
		Long: "A message request (WebSocket, event stream, MQTT, Kafka, AMQP, NATS, SQS…) says where to listen, with what\n" +
			"credentials, and for which messages (its match). These commands decide how long to listen and what to do with\n" +
			"what arrives: print it, keep it in a CSV a dataset request can read, or send it on with another message request.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newStreamCaptureCommand(i), newStreamForwardCommand(i), newStreamReplayCommand(i))
	return cmd
}

func addListenFlags(cmd *cobra.Command, f *streamFlags) {
	fl := cmd.Flags()
	fl.StringVar(&f.collection, "collection", "", "collection (name or id) to look in (default: the only one mounted)")
	fl.StringVar(&f.env, "env", "", "environment to run in (default: the collection's default)")
	fl.IntVar(&f.max, "max", 0, "stop after this many messages (0: no limit)")
	fl.DurationVar(&f.forDuration, "for", 0, "stop after this long (0: as long as the request listens; Ctrl-C stops it too)")
}

func newStreamCaptureCommand(i do.Injector) *cobra.Command {
	var f streamFlags
	cmd := &cobra.Command{
		Use:   "capture <request>",
		Short: "Listen with a message request and print, and optionally keep, what arrives",
		Long: "Listen with a message request, printing each message as it arrives, until --max messages, --for has passed, the\n" +
			"request ends or you press Ctrl-C. With --into the messages are kept in a CSV file inside the collection (seq, at,\n" +
			"type, key, partition, offset, headers, body), where a dataset request can read it. A header or a JSON field\n" +
			"named like a credential is written as (redacted), and the file is as shared as your collection is.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			c, err := s.Workspace.Streams().Capture(cmd.Context(), flowi.CaptureOptions{
				Collection: f.collection, Request: args[0], Env: f.env, Max: f.max, For: f.forDuration, Into: f.into,
				OnMessage: func(m flowi.CapturedMessage) { fmt.Fprintln(out, messageLine(m)) },
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "%d messages (stopped: %s)\n", len(c.Messages), c.Stopped)
			if c.File != "" {
				fmt.Fprintf(cmd.ErrOrStderr(), "Wrote %s\n", c.File)
			}
			return nil
		},
	}
	addListenFlags(cmd, &f)
	cmd.Flags().StringVar(&f.into, "into", "", "keep the messages in this CSV file, relative to the collection's folder")
	return cmd
}

func messageLine(m flowi.CapturedMessage) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d %s", m.Seq, m.At.Format("15:04:05.000"))
	if m.Key != "" {
		fmt.Fprintf(&b, " key=%s", m.Key)
	}
	if m.Type != "" {
		fmt.Fprintf(&b, " type=%s", m.Type)
	}
	b.WriteString(" ")
	if m.Binary {
		b.WriteString("binary, in base64: ")
	}
	b.WriteString(strings.ReplaceAll(m.Body, "\n", `\n`))
	return b.String()
}

func newStreamForwardCommand(i do.Injector) *cobra.Command {
	var f streamFlags
	cmd := &cobra.Command{
		Use:   "forward <from-request> <to-request>",
		Short: "Listen with one message request and send each message on with another",
		Long: "Listen with the first request and, once it has stopped (see --max and --for), send each message that arrived with\n" +
			"the second, in order. The second request reads {{payload}}, {{key}}, {{type}} and {{seq}}. Use it to copy a topic\n" +
			"to another, drain a queue into a dev one, or play production traffic against a test environment. A message that\n" +
			"carries a masked secret is not sent (it would send the mask). --dry listens and says what would be sent. Exits 1\n" +
			"when a message could not be sent.\n\n" +
			"A message is removed from a queue or a consumer group only once it has been sent: one that was not, and all of a\n" +
			"--dry run, stays there. A message can arrive twice. A source that holds nothing (a WebSocket, a channel) cannot\n" +
			"offer one again: use --into to keep what arrived.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			c, r, err := s.Workspace.Streams().Forward(cmd.Context(), flowi.ForwardOptions{
				Capture: flowi.CaptureOptions{Collection: f.collection, Request: args[0], Env: f.env, Max: f.max, For: f.forDuration, Into: f.into},
				To:      args[1], Dry: f.dry, Headers: f.headers,
			})
			if err != nil {
				return err
			}
			// What went wrong while listening; it can be that a message sent could not be taken off its source.
			for _, p := range c.Problems {
				fmt.Fprintln(cmd.ErrOrStderr(), p)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Heard %d messages (stopped: %s).\n", len(c.Messages), c.Stopped)
			return reportReplay(cmd.OutOrStdout(), r, f.dry)
		},
	}
	addListenFlags(cmd, &f)
	cmd.Flags().StringVar(&f.into, "into", "", "also keep the messages in this CSV file, relative to the collection's folder")
	cmd.Flags().BoolVar(&f.dry, "dry", false, "listen, and say what would be sent, without sending")
	cmd.Flags().BoolVar(&f.headers, "headers", false, "also send the headers each message carried (not the ones named like a credential)")
	return cmd
}

func newStreamReplayCommand(i do.Injector) *cobra.Command {
	var f streamFlags
	cmd := &cobra.Command{
		Use:   "replay <capture-file> <to-request>",
		Short: "Send the messages of a capture file with a message request",
		Long: "Send the messages of a CSV made by 'stream capture --into', in order, with a message request that reads\n" +
			"{{payload}}, {{key}}, {{type}} and {{seq}}. The file never held a credential-named field, so a replayed message\n" +
			"has (redacted) there: replay is for traffic whose credentials do not matter, or that is filled in by the request.\n" +
			"The file is relative to the collection's folder.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			r, err := s.Workspace.Streams().Replay(cmd.Context(), flowi.ReplayOptions{Collection: f.collection, From: args[0], To: args[1], Env: f.env, Max: f.max, Dry: f.dry})
			if err != nil {
				return err
			}
			return reportReplay(cmd.OutOrStdout(), r, f.dry)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.collection, "collection", "", "collection (name or id) to look in (default: the only one mounted)")
	fl.StringVar(&f.env, "env", "", "environment to run in (default: the collection's default)")
	fl.IntVar(&f.max, "max", 0, "send at most this many (0: all)")
	fl.BoolVar(&f.dry, "dry", false, "say what would be sent, without sending")
	return cmd
}

func reportReplay(w io.Writer, r flowi.Replay, dry bool) error {
	verb := "Sent"
	if dry {
		verb = "Would send"
	}
	fmt.Fprintf(w, "%s %d messages.\n", verb, r.Sent)
	if len(r.Skipped) > 0 {
		fmt.Fprintf(w, "Not sent, they carry a masked secret: %v\n", r.Skipped)
	}
	for _, f := range r.Invalid {
		fmt.Fprintf(w, "Message %d not sent, not valid for the destination: %s\n", f.Seq, f.Reason)
	}
	for _, f := range r.Failed {
		fmt.Fprintf(w, "Message %d failed: %s\n", f.Seq, f.Reason)
	}
	if len(r.LeftOut) > 0 {
		fmt.Fprintf(w, "Headers not copied, they are named like a credential: %s\n", strings.Join(r.LeftOut, ", "))
	}
	if len(r.Failed) > 0 || len(r.Invalid) > 0 {
		return Exit(ExitFailed)
	}
	return nil
}
