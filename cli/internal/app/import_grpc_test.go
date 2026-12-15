// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Before: asking a running gRPC server for its methods (reflection) was only possible in the app.
func TestImportGRPC_Given_a_server_with_reflection_Then_one_request_per_method_is_created(t *testing.T) {
	e := newSendEnv(t)
	addr := startShopServer(t)
	collection := "Tools"

	dryCode, dryOut, _ := e.run(t.Context(), "import", "grpc", "--reflect", addr, "--collection", collection, "--dry-run")
	code, out, errOut := e.run(t.Context(), "import", "grpc", "--reflect", "grpc://"+addr, "--collection", collection)
	againCode, _, againErr := e.run(t.Context(), "import", "grpc", "--reflect", "grpc://"+addr, "--collection", collection)
	missingCode, _, missingErr := e.run(t.Context(), "import", "grpc")
	downCode, _, _ := e.run(t.Context(), "import", "grpc", "--reflect", "grpc://127.0.0.1:1", "--collection", collection)

	if dryCode != 0 || !strings.Contains(dryOut, "shop.Shop/Get") || !strings.Contains(dryOut, "shop.Shop/Fail") {
		t.Fatalf("dry run: %d %q", dryCode, dryOut)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "tools", "requests", "grpc", "Shop", "Get.req.yaml")); code != 0 || err != nil {
		t.Fatalf("import: %d %q %s (%v)", code, out, errOut, err)
	}
	data, _ := os.ReadFile(filepath.Join(e.dir, "tools", "requests", "grpc", "Shop", "Get.req.yaml"))
	if !strings.Contains(string(data), "grpc://"+addr) || !strings.Contains(string(data), "shop.Shop/Get") || !strings.Contains(out, "Created request grpc/Shop/Fail") {
		t.Errorf("request file:\n%s\nstdout %s", data, out)
	}
	if againCode != 0 || !strings.Contains(againErr, "Left alone") {
		t.Errorf("a second import must leave the requests alone: %d %s", againCode, againErr)
	}
	if missingCode != 2 || !strings.Contains(missingErr, "--reflect") {
		t.Errorf("without --reflect: %d %s", missingCode, missingErr)
	}
	if downCode == 0 {
		t.Error("an unreachable server was imported")
	}
	// The created requests send: the whole point of importing them.
	sendCode, sendOut, sendErr := e.run(t.Context(), "send", "grpc/Shop/Get")
	if sendCode != 0 || !strings.Contains(sendOut, "name") {
		t.Errorf("send: %d %s %s", sendCode, sendOut, sendErr)
	}
}
