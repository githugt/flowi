// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// Before: n/a. There was no Compare page.

func TestCompareService_Given_two_environments_Then_variables_are_compared_and_no_secret_is_read(t *testing.T) {
	// Arrange
	c := vmtest.SampleCollection()
	env := func(name, url string) model.Environment {
		return model.Environment{Name: name, File: name + ".yaml", Vars: []model.EnvVar{{Name: "base_url", Value: url}, {Name: "token", Value: "kept-apart", Secret: true}}}
	}
	c.Environments = []model.Environment{env("staging", "https://staging.example.com"), env("prod", "https://api.example.com")}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	s := app.Compare()

	// Act
	choices := s.Choices()
	got, err := s.Compare(bridge.CompareRef{Kind: "env", Env: "staging"}, bridge.CompareRef{Kind: "env", Env: "prod"}, vm.CompareOptions{All: true})
	_, gone := s.Compare(bridge.CompareRef{Kind: "env", Env: "nowhere"}, bridge.CompareRef{Kind: "paste", Text: "{}"}, vm.CompareOptions{})

	// Assert
	if err != nil || gone == nil || len(choices.Envs) != 2 || got.A.Sub != "staging" {
		t.Fatalf("err %v, gone %v, choices %+v", err, gone, choices)
	}
	shown := fmt.Sprintf("%+v", got.View)
	if !strings.Contains(shown, "https://api.example.com") || strings.Contains(shown, "kept-apart") {
		t.Errorf("view %s", shown)
	}
}
