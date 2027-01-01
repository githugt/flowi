// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"strings"
	"testing"
)

func TestRunner_Settings_Given_the_setup_Then_each_choice_is_kept_in_the_window_and_Reset_puts_the_list_back(t *testing.T) {
	// Arrange
	app, _, _ := runShop(t)
	opened, _ := app.Run().Open("c:C1", "")
	run := app.Run()

	// Act
	_, _ = run.SetRetries(3)
	_, _ = run.SetIterations(4)
	_, _ = run.SetTimeout(9)
	_, _ = run.SetWait(250)
	_, _ = run.SetInput("email", "ada@example.com")
	_, _ = run.SetName("nightly checkout")
	toggled, _ := run.Toggle("pay/charge")
	shifted, _ := run.Shift("orders/get", -1)
	reset, err := run.Reset()

	// Assert
	if err != nil || reset.Retries != 3 || reset.Iterations != 4 || reset.Timeout != 9 || reset.Wait != 250 {
		t.Fatalf("settings after Reset: %+v (%v)", reset, err)
	}
	if toggled.Ticked != opened.Ticked-1 {
		t.Errorf("ticked %d, then %d after one tick came off", opened.Ticked, toggled.Ticked)
	}
	if slices.Equal(rowIDs(shifted), rowIDs(opened)) {
		t.Errorf("Shift did not move a step: %v", rowIDs(shifted))
	}
	if !slices.Equal(rowIDs(reset), rowIDs(opened)) || reset.Ticked != opened.Ticked {
		t.Errorf("Reset left the list as %v (%d ticked); it opened as %v (%d)", rowIDs(reset), reset.Ticked, rowIDs(opened), opened.Ticked)
	}
}

func TestRunner_ToggleGroup_Given_a_folder_Then_all_its_steps_are_ticked_and_a_second_press_takes_every_tick_off(t *testing.T) {
	// Arrange
	app, _, _ := runShop(t)
	opened, _ := app.Run().Open("c:C1", "")
	first := opened.Groups[0].Steps[0].ID

	// Act
	off, errOff := app.Run().ToggleGroup(first)
	on, errOn := app.Run().ToggleGroup(first)

	// Assert
	groupSize := len(opened.Groups[0].Steps)
	if errOff != nil || off.Ticked != opened.Ticked-groupSize || errOn != nil || on.Ticked != opened.Ticked {
		t.Fatalf("ticked %d at first, %d after the group went off, %d after it came back", opened.Ticked, off.Ticked, on.Ticked)
	}
}

func TestRunner_SetMethod_Given_a_way_that_does_not_exist_Then_the_window_says_so_and_keeps_the_old_one(t *testing.T) {
	// Arrange
	app, _, _ := runShop(t)
	_, _ = app.Run().Open("c:C1", "")

	// Act
	good, goodErr := app.Run().SetMethod("cli")
	bad, badErr := app.Run().SetMethod("carrier-pigeon")
	env, envErr := app.Run().SetEnv("nowhere")

	// Assert
	if goodErr != nil || good.Method != "cli" {
		t.Fatalf("a good method: %q (%v)", good.Method, goodErr)
	}
	if badErr != nil || bad.Method != "cli" || !strings.Contains(bad.Notice, "carrier-pigeon") {
		t.Errorf("a method that does not exist: method %q, notice %q (%v)", bad.Method, bad.Notice, badErr)
	}
	if envErr != nil || env.Env == "nowhere" || !strings.Contains(env.Notice, "no environment") {
		t.Errorf("an environment that does not exist: env %q, notice %q (%v)", env.Env, env.Notice, envErr)
	}
}

func TestRunner_Back_Given_a_finished_run_Then_the_settings_come_back_with_the_choices_made_and_Close_forgets_the_window(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	b.NextRun = passedRun("create", "get", "charge")
	_, _ = app.Run().Open("c:C1", "")
	_, _ = app.Run().SetRetries(2)
	finished, err := ended(app)(app.Run().Start(false))

	// Act
	back, backErr := app.Run().Back()
	app.Run().Close()
	_, closedErr := app.Run().Back()

	// Assert
	if err != nil || finished.Phase != "finished" {
		t.Fatalf("the run: phase %q (%v)", finished.Phase, err)
	}
	if backErr != nil || back.Phase != "setup" || back.Result != nil || back.Retries != 2 {
		t.Errorf("after Back: phase %q, result %v, retries %d (%v)", back.Phase, back.Result, back.Retries, backErr)
	}
	if closedErr == nil || !strings.Contains(closedErr.Error(), "not open") {
		t.Errorf("Back with the window closed: %v", closedErr)
	}
}
