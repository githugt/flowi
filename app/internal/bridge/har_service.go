// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/githugt/flowi/lib/importers/har"

	"github.com/githugt/flowi/app/internal/vm"
)

const maxHARFile = 64 << 20

var errNoHAR = errors.New("open a HAR file first")

// HARService is the page that reads a HAR file. The file is held while the app runs and written nowhere.
type HARService struct {
	app *App

	mu   sync.Mutex
	file *vm.HARFile
	path string // "" for a file that was dropped
	src  []byte
	stop context.CancelFunc
}

// State is the opened file's list, or an empty view when none is open.
func (s *HARService) State() vm.HARView { return s.Rows("all", "") }

// Open reads the HAR file at path.
func (s *HARService) Open(path string) (vm.HARView, error) {
	path = strings.TrimSpace(path)
	f, err := os.Open(path)
	if err != nil {
		return vm.HARView{}, fmt.Errorf("the file cannot be opened: %w", err)
	}
	defer func() { _ = f.Close() }() // only read
	src, err := io.ReadAll(io.LimitReader(f, maxHARFile+1))
	if err != nil {
		return vm.HARView{}, fmt.Errorf("the file cannot be read: %w", err)
	}
	return s.hold(filepath.Base(path), path, src)
}

// OpenText reads a HAR file that was dropped on the page.
func (s *HARService) OpenText(name, text string) (vm.HARView, error) {
	return s.hold(filepath.Base(name), "", []byte(text))
}

func (s *HARService) hold(name, path string, src []byte) (vm.HARView, error) {
	if len(src) > maxHARFile {
		return vm.HARView{}, errors.New("the file is larger than 64 MB, which is more than the viewer reads")
	}
	file, err := vm.OpenHAR(name, src)
	if err != nil {
		return vm.HARView{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopRun()
	s.file, s.path, s.src = file, path, src
	return file.View("all", ""), nil
}

// Rows lists the calls that pass the filter ("all", "errors", "slow" or "api") and hold the query.
func (s *HARService) Rows(filter, query string) vm.HARView {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil {
		return vm.HARView{Rows: []vm.HARRow{}}
	}
	return s.file.View(filter, query)
}

// Detail is one call.
func (s *HARService) Detail(index int) (vm.HARDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil {
		return vm.HARDetail{}, errNoHAR
	}
	d, ok := s.file.Detail(index)
	if !ok {
		return vm.HARDetail{}, errors.New("that call is not in the file")
	}
	return d, nil
}

// Plan says how many calls Run would send.
func (s *HARService) Plan(writes bool) vm.HARPlan {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil {
		return vm.HARPlan{}
	}
	return s.file.Plan(writes)
}

// Run sends the file's calls to base, one after another. The recorded credentials are not sent; authorization, when
// given, goes in their place. It returns when every call has answered, or Stop was called.
func (s *HARService) Run(base, authorization string, writes bool) error {
	s.mu.Lock()
	file := s.file
	if file == nil {
		s.mu.Unlock()
		return errNoHAR
	}
	s.stopRun()
	ctx, cancel := context.WithCancel(context.Background())
	s.stop = cancel
	s.mu.Unlock()
	defer cancel()

	transport := http.DefaultTransport.(*http.Transport).Clone()
	defer transport.CloseIdleConnections()
	results, err := har.Replay(ctx, transport, file.Calls(), har.ReplayOptions{Base: base, Authorization: authorization, Writes: writes})

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == file {
		file.SetAgain(results)
	}
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

// Stop ends a run.
func (s *HARService) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopRun()
}

func (s *HARService) stopRun() {
	if s.stop != nil {
		s.stop()
		s.stop = nil
	}
}

// Import hands the file to the Import page, which makes requests of its calls.
func (s *HARService) Import() error {
	s.mu.Lock()
	name, path, src := "", s.path, s.src
	if s.file != nil {
		name = s.file.Name
	}
	s.mu.Unlock()
	switch {
	case name == "":
		return errNoHAR
	case path != "":
		s.app.importer.StartOver()
		s.app.importer.SetFile(path)
		return nil
	}
	s.app.importer.StartOver()
	return s.app.importer.Drop(name, string(src))
}
