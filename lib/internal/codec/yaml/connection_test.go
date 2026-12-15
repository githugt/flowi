// SPDX-License-Identifier: Apache-2.0

package yamlcodec

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// Before: n/a. A request carries its connection's name beside the address it holds, and the connections of a
// collection and of the workspace are written as lists; both come back as they went.
func TestConnections_should_round_trip_in_a_manifest_a_workspace_and_a_request_version(t *testing.T) {
	c := newCodec()
	conns := []model.Connection{{Name: "shop", Description: "The shop", URL: "{{env.base_url}}", Auth: "partner"}, {Name: "db", URL: "postgres://localhost/db"}}

	man, err := c.EncodeManifest(model.Manifest{ID: "01J9ZA3M4N5P6Q7R8S9T0VWXYZ", Name: "M", Connections: conns})
	gotMan, mDiags := c.DecodeManifest("flowi.yaml", man)
	ws, err2 := c.EncodeWorkspace(model.Workspace{Meta: model.Meta{ID: "01J9ZA3M4N5P6Q7R8S9T0VWXYZ", Name: "W"}, Connections: conns})
	gotWs, wDiags := c.DecodeWorkspace("workspace.yaml", ws)
	req, err3 := c.EncodeRequest(model.Request{Meta: model.Meta{ID: "01J9ZA3M4N5P6Q7R8S9T0VWXYZ", Name: "R"}, Default: "1",
		Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base_url}}/users", Connection: "shop"}}})
	gotReq, rDiags := c.DecodeRequest("r.req.yaml", "r", req)

	if err != nil || err2 != nil || err3 != nil || len(mDiags) != 0 || len(wDiags) != 0 || len(rDiags) != 0 {
		t.Fatalf("errors %v %v %v, diagnostics %v %v %v", err, err2, err3, mDiags, wDiags, rDiags)
	}
	if len(gotMan.Connections) != 2 || gotMan.Connections[0] != conns[0] || len(gotWs.Connections) != 2 || gotWs.Connections[1] != conns[1] {
		t.Fatalf("manifest %+v, workspace %+v", gotMan.Connections, gotWs.Connections)
	}
	if gotReq.Versions[0].Connection != "shop" || !strings.Contains(string(req), "connection: shop") || !strings.Contains(string(req), "url: '{{env.base_url}}/users'") && !strings.Contains(string(req), "{{env.base_url}}/users") {
		t.Fatalf("request %+v\n%s", gotReq.Versions[0], req)
	}
}
