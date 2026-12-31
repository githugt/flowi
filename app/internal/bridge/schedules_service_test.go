// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/bridge"
)

func TestSchedulesService_PreviewCron_Given_a_line_and_a_zone_Then_it_is_explained_and_a_bad_line_or_zone_says_why(t *testing.T) {
	// Arrange
	b := nightlyFailing()
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	// Act
	good := app.Schedules().PreviewCron("0 3 * * *", "UTC")
	badLine := app.Schedules().PreviewCron("whenever", "UTC")
	badZone := app.Schedules().PreviewCron("0 3 * * *", "Mars/Olympus")

	// Assert
	if good.Error != "" || !strings.Contains(good.Words, "03:00") || len(good.Next) == 0 {
		t.Fatalf("a good line: %+v", good)
	}
	if badLine.Error == "" || badLine.Next == nil || len(badLine.Next) != 0 {
		t.Errorf("a line that is not cron: %+v", badLine)
	}
	if badZone.Error == "" || !strings.Contains(strings.ToLower(badZone.Error), "zone") {
		t.Errorf("a zone that does not exist: %+v", badZone)
	}
}

func TestSchedulesService_Save_Given_a_new_schedule_Then_it_is_listed_and_a_clash_or_a_bad_input_line_is_refused_with_the_reason(t *testing.T) {
	// Arrange
	b := nightlyFailing()
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	app.Schedules().State()
	fresh := bridge.ScheduleView{Name: "weekly", Flow: "signup", Collection: "Shop", Cron: "0 6 * * 1", Env: "staging", OnFailure: "  env:SLACK_HOOK  "}

	// Act
	ok := app.Schedules().Save("", fresh)
	bad := app.Schedules().Save("", bridge.ScheduleView{Name: "other", Flow: "signup", Collection: "Shop", Cron: "0 6 * * 1", Inputs: "no equals sign here"})
	b.Mu.Lock()
	b.ScheduleErr = errors.New("a schedule called weekly already exists")
	b.Mu.Unlock()
	clash := app.Schedules().Save("", fresh)

	// Assert
	b.Mu.Lock()
	defer b.Mu.Unlock()
	if ok != "" || len(b.ScheduleList) != 2 || b.ScheduleList[1].OnFailure != "env:SLACK_HOOK" {
		t.Fatalf("saved: problem %q, schedules %+v", ok, b.ScheduleList)
	}
	if bad == "" {
		t.Error("an input line without a value was accepted")
	}
	if !strings.Contains(clash, "already exists") {
		t.Errorf("a refused write: %q", clash)
	}
}

func TestSchedulesService_Remove_Given_a_schedule_Then_it_goes_and_a_store_that_refuses_gives_the_reason(t *testing.T) {
	// Arrange
	b := nightlyFailing()
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	app.Schedules().State()

	// Act
	done := app.Schedules().Remove("nightly")
	b.Mu.Lock()
	left := len(b.ScheduleList)
	b.ScheduleErr = errors.New("workspace.yaml is read-only")
	b.Mu.Unlock()
	refused := app.Schedules().Remove("nightly")

	// Assert
	if done != "" || left != 0 {
		t.Fatalf("removed: problem %q, %d left", done, left)
	}
	if !strings.Contains(refused, "read-only") {
		t.Errorf("a refused removal: %q", refused)
	}
}

func TestSchedulesService_NewToken_Given_no_token_Then_one_is_made_and_shown_once_and_a_failure_is_an_error(t *testing.T) {
	// Arrange
	b := nightlyFailing()
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	before := app.Schedules().State().HasToken

	// Act
	token, err := app.Schedules().NewToken("ci")
	after := app.Schedules().State().HasToken
	b.Mu.Lock()
	b.TokenErr = errors.New("the vault is locked")
	b.Mu.Unlock()
	failed, failErr := app.Schedules().NewToken("deploy")

	// Assert
	if before || err != nil || token == "" || !after {
		t.Fatalf("before %v, token %q (%v), after %v", before, token, err, after)
	}
	if failErr == nil || failed != "" {
		t.Errorf("a failed token: %q (%v)", failed, failErr)
	}
}
