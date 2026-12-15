// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"strconv"
	"strings"
)

// CITestOptions are the choices of the "flowi test" tab of the "Run in CI…" dialog. Every field is optional.
type CITestOptions struct {
	Jobs             int      `json:"jobs"`
	Tags             []string `json:"tags"`
	SkipTags         []string `json:"skipTags"`
	ValidateResponse string   `json:"validateResponses"` // "", "warn" or "error"
	FailUnder        int      `json:"failUnder"`
	FailUndocumented bool     `json:"failUndocumented"`
	Drift            bool     `json:"drift"`
	FailFast         bool     `json:"failFast"`
}

// CIExit is one line of the exit-code table.
type CIExit struct {
	Code    int    `json:"code"`
	Meaning string `json:"meaning"`
}

// CITestPlan is what the dialog shows for `flowi test`: the command, the same with the merged reports, the job files that
// use the setup action, and the exit codes.
type CITestPlan struct {
	Command string   `json:"command"`
	Reports string   `json:"reports"`
	GitHub  string   `json:"github"`
	GitLab  string   `json:"gitlab"`
	Exits   []CIExit `json:"exits"`
}

const (
	ciSetupAction = "githugt/flowi/.github/actions/setup-flowi@master"
	ciTestJUnit   = "flowi.xml"
	ciTestHTML    = "flowi.html"
)

// CIExitCodes are the exit codes of `flowi test`, in the order the first failed stage decides.
func CIExitCodes() []CIExit {
	return []CIExit{
		{0, "everything passed"},
		{1, "a flow, hook or assertion failed"},
		{2, "validation found errors, or the usage or configuration is wrong"},
		{3, "cancelled"},
		{4, "a system failure in a flow, such as the network"},
		{5, "some flows failed and others hit a system failure"},
		{6, "the coverage gate failed: too few operations used, or an undocumented status seen"},
		{7, "drift: a response no longer matches the schema learned before"},
	}
}

// PlanCITest builds the `flowi test` plan for the environment and the options. Only flags `flowi test` has.
func PlanCITest(env string, o CITestOptions, secrets []string) CITestPlan {
	cmd := ciTestLine(env, o, "")
	reports := ciTestLine(env, o, "junit")
	p := CITestPlan{Command: cmd, Reports: reports, Exits: CIExitCodes()}
	p.GitHub = githubTestJob(reports, secrets)
	p.GitLab = gitlabTestJob(reports, secrets)
	return p
}

func ciTestLine(env string, o CITestOptions, reports string) string {
	words := []string{"flowi", "test"}
	if env != "" {
		words = append(words, "--env", ciWord(env))
	}
	if o.Jobs > 1 {
		words = append(words, "--jobs", strconv.Itoa(o.Jobs))
	}
	for _, t := range o.Tags {
		if t = strings.TrimSpace(t); t != "" {
			words = append(words, "--tag", ciWord(t))
		}
	}
	for _, t := range o.SkipTags {
		if t = strings.TrimSpace(t); t != "" {
			words = append(words, "--skip-tag", ciWord(t))
		}
	}
	if o.FailFast {
		words = append(words, "--fail-fast")
	}
	if o.ValidateResponse == "warn" || o.ValidateResponse == "error" {
		words = append(words, "--validate-responses", o.ValidateResponse)
	}
	if o.FailUnder > 0 {
		words = append(words, "--fail-under", strconv.Itoa(min(o.FailUnder, 100)))
	}
	if o.FailUndocumented {
		words = append(words, "--fail-undocumented")
	}
	if o.Drift {
		words = append(words, "--drift")
	}
	if reports != "" {
		words = append(words, "--report", "junit="+ciTestJUnit, "--report", "html="+ciTestHTML)
	}
	return strings.Join(words, " ")
}

func githubTestJob(command string, secrets []string) string {
	var b strings.Builder
	b.WriteString("name: Flowi\non: [push, pull_request]\njobs:\n  api:\n    runs-on: ubuntu-latest\n    steps:\n")
	b.WriteString("      - uses: actions/checkout@v4\n")
	b.WriteString("      - uses: " + ciSetupAction + "\n")
	b.WriteString("      - name: Test the API\n        run: |\n          flowi workspace mount .\n          " + command + "\n")
	if len(secrets) > 0 {
		b.WriteString("        env:\n")
		for _, s := range secrets {
			b.WriteString("          " + s + ": ${{ secrets." + s + " }}\n")
		}
	}
	b.WriteString("      - uses: actions/upload-artifact@v4\n        if: always()\n        with:\n          name: flowi\n          path: flowi.*\n")
	return b.String()
}

func gitlabTestJob(command string, secrets []string) string {
	var b strings.Builder
	b.WriteString("flowi:\n  image: golang:1\n")
	if len(secrets) > 0 {
		b.WriteString("  # Add these as masked CI/CD variables (Settings, CI/CD, Variables):\n")
		for _, s := range secrets {
			b.WriteString("  #   " + s + "\n")
		}
	}
	b.WriteString("  script:\n    - " + ciInstall + "\n    - export PATH=\"$PATH:$(go env GOPATH)/bin\"\n    - flowi workspace mount .\n    - " + command + "\n")
	b.WriteString("  artifacts:\n    when: always\n    paths:\n      - flowi.html\n    reports:\n      junit: " + ciTestJUnit + "\n")
	return b.String()
}
