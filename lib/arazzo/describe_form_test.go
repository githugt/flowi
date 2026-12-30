// SPDX-License-Identifier: Apache-2.0

package arazzo

import (
	"testing"

	yaml "github.com/goccy/go-yaml"

	"github.com/githugt/flowi/lib/model"
)

// Before: no test described a request with a form body, so its schema was never checked.
func TestDescribe_Given_a_form_body_Then_it_is_written_as_a_form_with_a_string_for_each_field(t *testing.T) {
	c := model.Collection{Manifest: model.Manifest{Meta: model.Meta{Name: "Shop"}}, Requests: []model.Request{{
		Meta: model.Meta{ID: "01JA00000000000000000000F1", Name: "login"}, Path: "login",
		Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "http://x/login", Body: model.Body{Form: []model.KeyValue{{Key: "user", Value: "ann"}, {Key: "remember", Value: "true"}}}}},
	}}}

	data, err := Describe(c, nil)

	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			RequestBody struct {
				Content map[string]struct {
					Schema struct {
						Type       string                       `yaml:"type"`
						Properties map[string]map[string]string `yaml:"properties"`
					} `yaml:"schema"`
				} `yaml:"content"`
			} `yaml:"requestBody"`
		} `yaml:"paths"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	got := doc.Paths["/login"]["post"].RequestBody.Content["application/x-www-form-urlencoded"].Schema
	if got.Type != "object" || got.Properties["user"]["type"] != "string" || got.Properties["remember"]["type"] != "string" {
		t.Errorf("schema %+v in\n%s", got, data)
	}
}
