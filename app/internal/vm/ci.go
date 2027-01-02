// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/vault"
)

// CIFlow is a flow chosen for a CI job: its path in the collection and the collection's name.
type CIFlow struct{ Collection, Path string }

// CIInput is what the "Run in CI…" dialog is about.
type CIInput struct {
	// Flows are the chosen flows. With none, Collection names the collection whose every flow runs; with that empty
	// too, every flow of the workspace runs.
	Flows      []CIFlow
	Collection string
	// Env is the selected environment, "" for none.
	Env string
}

// CIPlan is the dialog's content: the commands, the same with a JUnit report, the secrets and the two job files. It holds
// names only: no secret value is ever in it.
type CIPlan struct {
	// Scope says in words what runs: "the flow checkout", "3 flows", "every flow of Petstore".
	Scope string `json:"scope"`
	// Empty warns that there is no flow for the job to run; "" when there is one.
	Empty string `json:"empty"`
	// Unshipped warns that the environment is not in the collection's folder, so a checkout lacks it; "" when it is.
	Unshipped string `json:"unshipped"`
	// Commands are the `flowi run` lines for the choice; JUnit is each with a JUnit report written beside it.
	Commands []string `json:"commands"`
	JUnit    []string `json:"junit"`
	// ReportFiles are the files the JUnit lines write.
	ReportFiles []string `json:"reportFiles"`
	// Secrets are the environment variables that give the environment's secrets to the job (FLOWI_SECRET_<ENV>_<NAME>).
	Secrets []string `json:"secrets"`
	GitHub  string   `json:"github"`
	GitLab  string   `json:"gitlab"`
}

const (
	ciReportBase = "flowi-report"
	ciInstall    = "go install github.com/githugt/flowi/cli/cmd/flowi@latest"
)

// PlanCI builds what the dialog shows for a choice and the names of the secrets the environment declares.
func PlanCI(in CIInput, secrets []string) CIPlan {
	p := CIPlan{Secrets: secrets}
	switch {
	case len(in.Flows) > 0:
		p.Scope = ciFlowsScope(in.Flows)
		for _, f := range in.Flows {
			p.Commands = append(p.Commands, ciRun(in.Env, false, "", f.Path, f.Collection))
			file := ciReportBase + ".xml"
			if len(in.Flows) > 1 {
				file = ciReportBase + "-" + ciSlug(f.Path) + ".xml"
			}
			p.ReportFiles = append(p.ReportFiles, file)
			p.JUnit = append(p.JUnit, ciRun(in.Env, false, file, f.Path, f.Collection))
		}
	case in.Collection != "":
		p.Scope = "every flow of " + in.Collection
		p.Commands = []string{ciRun(in.Env, true, "", "", in.Collection)}
		p.ReportFiles = []string{ciReportBase + ".xml"}
		p.JUnit = []string{ciRun(in.Env, true, ciReportBase+".xml", "", in.Collection)}
	default:
		p.Scope = "every flow in the workspace"
		p.Commands = []string{ciRun(in.Env, true, "", "", "")}
		p.ReportFiles = []string{ciReportBase + ".xml"}
		p.JUnit = []string{ciRun(in.Env, true, ciReportBase+".xml", "", "")}
	}
	p.GitHub = githubJob(p.JUnit, secrets)
	p.GitLab = gitlabJob(p.JUnit, secrets)
	return p
}

func ciFlowsScope(flows []CIFlow) string {
	if len(flows) == 1 {
		return "the flow " + flows[0].Path
	}
	return fmt.Sprintf("%d flows", len(flows))
}

// ciRun is one `flowi run` line. Only flags the command has: --all, --collection, --env and --report.
func ciRun(env string, all bool, junitFile, flow, collection string) string {
	words := []string{"flowi", "run"}
	if flow != "" {
		words = append(words, ciWord(flow))
	}
	if all {
		words = append(words, "--all")
	}
	if collection != "" {
		words = append(words, "--collection", ciWord(collection))
	}
	if env != "" {
		words = append(words, "--env", ciWord(env))
	}
	if junitFile != "" {
		words = append(words, "--report", "junit="+junitFile)
	}
	return strings.Join(words, " ")
}

// ciSafe keeps a name from changing the job file it is written into: a line break would end the command's line, and the
// CI services fill in ${{ … }} even inside quotes.
func ciSafe(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ", "\u0085", " ", "\u2028", " ", "\u2029", " ", "${{", "$ {{").Replace(s)
}

// ciWord quotes a word for a POSIX shell when it needs it.
func ciWord(w string) string {
	w = ciSafe(w)
	if w != "" && strings.Trim(w, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._/-=:,@%+") == "" {
		return w
	}
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}

// ciSlug is a flow's path as a part of a file name.
func ciSlug(path string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, path)
}

// CISecrets names the environment variables that give a job the secrets an environment declares, sorted and without
// repeats. It reads names only: the vault is not opened and a value is never looked at.
func CISecrets(infos []flowi.SecretInfo, env string) []string {
	if env == "" {
		return nil
	}
	var out []string
	for _, s := range infos {
		if s.Environment == env {
			out = append(out, vault.OverrideName(s.Environment, s.Name))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func githubJob(commands, secrets []string) string {
	var b strings.Builder
	b.WriteString("name: Flowi\non: [push, pull_request]\njobs:\n  flows:\n    runs-on: ubuntu-latest\n    steps:\n")
	b.WriteString("      - uses: actions/checkout@v4\n")
	b.WriteString("      - uses: actions/setup-go@v5\n        with:\n          go-version: stable\n")
	b.WriteString("      - name: Install flowi\n        run: |\n          " + ciInstall + "\n          echo \"$(go env GOPATH)/bin\" >> \"$GITHUB_PATH\"\n")
	b.WriteString("      - name: Run the flows\n        run: |\n          # the folder of the collection in this repository\n          flowi workspace mount .\n")
	for _, c := range commands {
		b.WriteString("          " + c + "\n")
	}
	if len(secrets) > 0 {
		b.WriteString("        env:\n")
		for _, s := range secrets {
			b.WriteString("          " + s + ": ${{ secrets." + s + " }}\n")
		}
	}
	b.WriteString("      - uses: actions/upload-artifact@v4\n        if: always()\n        with:\n          name: flowi-report\n          path: " + ciReportBase + "*.xml\n")
	return b.String()
}

func gitlabJob(commands, secrets []string) string {
	var b strings.Builder
	b.WriteString("flowi:\n  image: golang:1\n")
	if len(secrets) > 0 {
		b.WriteString("  # Add these as masked CI/CD variables (Settings, CI/CD, Variables):\n")
		for _, s := range secrets {
			b.WriteString("  #   " + s + "\n")
		}
	}
	b.WriteString("  script:\n    - " + ciInstall + "\n    - export PATH=\"$PATH:$(go env GOPATH)/bin\"\n    - flowi workspace mount .\n")
	for _, c := range commands {
		b.WriteString("    - " + c + "\n")
	}
	b.WriteString("  artifacts:\n    when: always\n    reports:\n      junit: " + ciReportBase + "*.xml\n")
	return b.String()
}
