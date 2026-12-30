// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func TestDestinations_Given_a_name_used_twice_When_saved_Then_FLW_DEST_001_says_so_and_nothing_is_written(t *testing.T) {
	w := demoWorkspace(t)
	collection := w.Collections().List()[0].Manifest.ID
	twice := []model.Destination{{Name: "team", Kind: model.DestSlack, URL: "{{secret.hook}}"}, {Name: "team", Kind: model.DestTeams, URL: "{{secret.hook}}"}}

	err := w.Collections().SetDestinations(collection, twice, SaveOptions{})

	var list *diag.ListError
	if !errors.As(err, &list) || len(list.List) != 1 || list.List[0].Code != diag.CodeDestInvalid || !strings.Contains(err.Error(), "already a destination") {
		t.Fatalf("err = %v", err)
	}
	if got, _ := w.Collections().Destinations(collection); len(got) != 0 {
		t.Errorf("nothing may be saved, got %+v", got)
	}
}

func TestDestinations_Given_a_collection_that_is_not_mounted_Then_listing_and_saving_are_refused(t *testing.T) {
	w := demoWorkspace(t)

	_, listErr := w.Collections().Destinations("01JNOSUCHCOLLECTION00000000")
	saveErr := w.Collections().SetDestinations("01JNOSUCHCOLLECTION00000000", []model.Destination{{Name: "team", Kind: model.DestSlack, URL: "{{secret.hook}}"}}, SaveOptions{})

	if listErr == nil || saveErr == nil {
		t.Fatalf("list %v, save %v", listErr, saveErr)
	}
}

func TestDestinations_Given_the_emptied_list_When_saved_Then_the_destinations_are_gone(t *testing.T) {
	w := demoWorkspace(t)
	collection := w.Collections().List()[0].Manifest.ID
	if err := w.Collections().SetDestinations(collection, []model.Destination{{Name: "team", Kind: model.DestSlack, URL: "{{secret.hook}}"}}, SaveOptions{}); err != nil {
		t.Fatal(err)
	}

	err := w.Collections().SetDestinations(collection, nil, SaveOptions{})

	got, _ := w.Collections().Destinations(collection)
	if err != nil || len(got) != 0 {
		t.Fatalf("err %v, destinations %+v", err, got)
	}
}

func TestTestDestination_Given_an_address_nothing_listens_at_When_tested_Then_the_problem_says_it_was_not_reached_without_the_address(t *testing.T) {
	isolateTempDir(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	gone := srv.URL
	srv.Close()
	w := demoWorkspace(t)
	collection := w.Collections().List()[0].Manifest.ID
	dest := model.Destination{Name: "team", Kind: model.DestSlack, URL: gone + "/hook/{{secret.password}}"}
	if err := w.Collections().SetDestinations(collection, []model.Destination{dest}, SaveOptions{}); err != nil {
		t.Fatal(err)
	}

	got, err := w.Sending().TestDestination(context.Background(), collection, "team", "local")

	if err != nil || got.Sent || got.Problem == "" || strings.Contains(got.Problem, "demo") || strings.Contains(got.Problem, gone) {
		t.Fatalf("result %+v, err %v", got, err)
	}
}

func TestTestDestination_Given_a_request_destination_When_tested_Then_the_saved_request_is_sent(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)
	collection := w.Collections().List()[0].Manifest.ID
	if err := w.Collections().SetDestinations(collection, []model.Destination{{Name: "log", Kind: model.DestRequest, Request: "config"}}, SaveOptions{}); err != nil {
		t.Fatal(err)
	}

	got, err := w.Sending().TestDestination(context.Background(), collection, "log", "local")

	if err != nil || !got.Sent {
		t.Fatalf("result %+v, err %v", got, err)
	}
}
