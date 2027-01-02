// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/examples"
	"github.com/githugt/flowi/lib/examples/demoserver"
	"github.com/githugt/flowi/lib/model"
)

// ExampleEnvironment is the name of the environment the example runs in. It is a file in the workspace's
// environments folder like any other, so the person can see and edit it; its base_url is rewritten each time the
// example is opened, because the demo server takes a free port.
const ExampleEnvironment = "demo"

// The demo password is public (it is in the demo server's source), so the example keeps it as a plain variable of
// the environment, not as a vault secret: opening the example must not create a vault or ask for a passphrase.
const (
	examplePassword  = "demo"
	exampleSecretRef = "{{secret.password}}"
	examplePlainRef  = "{{env.password}}"
)

// Example is the example collection opened for trying Flowi without an API of one's own.
type Example struct {
	Collection model.ID
	// Env is the environment to select to run it (ExampleEnvironment).
	Env string
	// ServerURL is where its demo API listens, on the loopback address.
	ServerURL string
}

// exampleState is the example this workspace opened: its collection, folder and demo server.
type exampleState struct {
	info   Example
	dir    string
	server *http.Server
}

// Open opens the example collection (a user signs up, verifies and completes onboarding) as a temporary
// collection, starts its demo API on a free loopback port in this process, and makes the environment "demo" that
// points at it, so the first request can be sent at once. Nothing is mounted into the workspace file: the
// collection and the server last until Examples.Close or Close. Opening it again returns the one
// already open.
func (fa Examples) Open() (Example, error) {
	w := fa.w

	w.exampleMu.Lock()
	defer w.exampleMu.Unlock()
	if w.example != nil && w.hasCollection(w.example.info.Collection) {
		return w.example.info, nil
	}
	// The example was unmounted by someone else (or never finished): release its server and folder before a new one
	// replaces it.
	// Before: w.example was overwritten, so the old demo server kept listening and its folder stayed on disk.
	w.closeExampleLocked()
	url, server, err := startDemoServer()
	if err != nil {
		return Example{}, err
	}
	dir, err := w.writeExample()
	if err != nil {
		stopDemoServer(server)
		return Example{}, err
	}
	if err := w.setExampleEnvironment(url); err != nil {
		stopDemoServer(server)
		_ = os.RemoveAll(dir)
		return Example{}, err
	}
	c, _, err := w.store.Load(dir)
	if err != nil {
		stopDemoServer(server)
		_ = os.RemoveAll(dir)
		return Example{}, fmt.Errorf("loading the example: %w", err)
	}
	c.Manifest.Name += " (example)"
	w.mu.Lock()
	w.collections = append(w.collections, w.withGlobalEnvironments(c))
	w.mu.Unlock()
	w.example = &exampleState{info: Example{Collection: c.Manifest.ID, Env: ExampleEnvironment, ServerURL: url}, dir: dir, server: server}
	return w.example.info, nil
}

// Close removes the example collection and stops its demo server. It does nothing when the example is not
// open. The "demo" environment stays.
func (fa Examples) Close() {
	w := fa.w

	w.exampleMu.Lock()
	defer w.exampleMu.Unlock()
	w.closeExampleLocked()
}

// closeExampleLocked is Examples.Close for a caller that holds exampleMu.
func (w *Workspace) closeExampleLocked() {
	if w.example == nil {
		return
	}
	w.mu.Lock()
	id := w.example.info.Collection
	w.collections = slices.DeleteFunc(w.collections, func(c model.Collection) bool { return c.Manifest.ID == id })
	w.mu.Unlock()
	stopDemoServer(w.example.server)
	_ = os.RemoveAll(w.example.dir)
	w.example = nil
}

func (w *Workspace) hasCollection(id model.ID) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	_, ok := w.collection(id)
	return ok
}

// writeExample copies the embedded example into a new temporary folder, with the password read from the
// environment rather than the vault (see examplePassword).
func (w *Workspace) writeExample() (string, error) {
	dir, err := os.MkdirTemp("", "flowi-example-")
	if err != nil {
		return "", fmt.Errorf("making a folder for the example: %w", err)
	}
	src := examples.UserCreation()
	err = fs.WalkDir(src, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755) //nolint:gosec // the user's own workspace folder, readable like their other folders
		}
		data, err := fs.ReadFile(src, name)
		if err != nil {
			return err
		}
		if strings.HasPrefix(name, "environments/") {
			return nil // the workspace's environments are global; the example's own two point at other servers
		}
		return os.WriteFile(target, []byte(strings.ReplaceAll(string(data), exampleSecretRef, examplePlainRef)), 0o644) //nolint:gosec // the user's own workspace file, readable like their other files
	})
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("copying the example: %w", err)
	}
	return dir, nil
}

// setExampleEnvironment makes (or updates) the global environment "demo" for the demo server at url.
func (w *Workspace) setExampleEnvironment(url string) error {
	find := func() (model.Environment, bool) {
		// One snapshot: Environments() can change between two calls, so an index from one is not valid in the other.
		// Before: the index of the first call was used on a second call, which could be another environment or out
		// of range.
		envs := w.Environments().List()
		i := slices.IndexFunc(envs, func(e model.Environment) bool { return e.Name == ExampleEnvironment })
		if i < 0 {
			return model.Environment{}, false
		}
		return envs[i], true
	}
	if _, ok := find(); !ok {
		if _, err := w.Environments().New(ExampleEnvironment); err != nil {
			return err
		}
	}
	env, ok := find()
	if !ok {
		return errors.New("the demo environment was not created")
	}
	env.Vars = append([]model.EnvVar{
		{Name: "base_url", Value: url},
		{Name: "password", Value: examplePassword},
		{Name: "verify_wait", Value: "10ms"},
	}, append(sampleInputs(env.Vars), serviceAddresses(env.Vars)...)...)
	return w.Environments().Save(env, SaveOptions{})
}

// sampleInputs are what the example's requests ask their caller for ({{email}}, {{name}}), so each sends as it is. A
// value changed in "demo" is kept. A flow's own input of the same name still wins.
//
// Before: the first send of the example's Login, GraphQL echo or WebSocket echo failed on an undefined name.
func sampleInputs(current []model.EnvVar) []model.EnvVar {
	return keptOr(current, []model.EnvVar{{Name: "email", Value: "ada@example.com"}, {Name: "name", Value: "Ada"}})
}

// keptOr is out, with each variable that current already has taken from there.
func keptOr(current, out []model.EnvVar) []model.EnvVar {
	for i := range out {
		if j := slices.IndexFunc(current, func(v model.EnvVar) bool { return v.Name == out[i].Name }); j >= 0 {
			out[i] = current[j]
		}
	}
	return out
}

// serviceAddresses are where the example's `services` notebook looks for the servers it needs, the ones its page says
// how to start. An address changed in "demo" is kept: opening the example again must not undo it.
func serviceAddresses(current []model.EnvVar) []model.EnvVar {
	out := []model.EnvVar{
		{Name: "postgres_url", Value: "postgres://flowi:flowi@127.0.0.1:5433/flowi?sslmode=disable"}, //nolint:gosec // the made-up password of the throwaway container the notebook page starts
		{Name: "nats_url", Value: "nats://127.0.0.1:4222"},
		{Name: "localstack_url", Value: "http://127.0.0.1:4566"},
	}
	return keptOr(current, out)
}

// startDemoServer serves the demo API on a free loopback port.
func startDemoServer() (string, *http.Server, error) {
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, fmt.Errorf("starting the demo server: %w", err)
	}
	srv := &http.Server{Handler: demoserver.Handler(demoserver.Options{Password: examplePassword}), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(ln) }() // ends with Shutdown; its error is the listener closing
	return "http://" + ln.Addr().String(), srv, nil
}

func stopDemoServer(srv *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if srv.Shutdown(ctx) != nil {
		_ = srv.Close()
	}
}
