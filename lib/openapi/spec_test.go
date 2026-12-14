// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"encoding/json"
	"testing"
)

func TestImport_should_keep_the_parameters_and_json_body_of_an_operation_as_its_spec(t *testing.T) {
	// Before: nothing of the parameters or the request body schema was kept, so a replayer could not check a call.
	r, _ := importFile(t, "petstore30.yaml")

	get := r.Schemas["pets/getPet"]["1"][SpecKey]
	create := r.Schemas["pets/createPet"]["1"][SpecKey]

	data, _ := json.Marshal(get)
	if string(data) != `{"parameters":[{"in":"path","key":"petId","name":"petId","required":true,"schema":{"type":"integer"}}]}` {
		t.Errorf("getPet spec %s", data)
	}
	body, _ := create.(map[string]any)["requestBody"].(map[string]any)
	if body == nil || body["schema"] == nil {
		t.Errorf("createPet spec %v", create)
	}
}
