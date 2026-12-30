// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/report"
)

// pruneRuns deletes the oldest report files in dir (one flow's runs folder) beyond keep. Of the ones beyond keep, the
// newest keepFailed whose run did not pass are kept too, so a failure from long ago is still there to look at. keep 0
// keeps everything. Run ids are time-ordered, so the file names sort oldest first. It returns how many it deleted, and
// the errors of the deletions that failed; a file that cannot be deleted does not stop the rest.
//
// Before: the run history was never deleted, so a schedule that ran every minute filled the disk.
func pruneRuns(dir string, keep, keepFailed int, statusOf func(file string) string, remove func(file string) error) (int, error) {
	if keep <= 0 {
		return 0, nil
	}
	// The folder is looked at first. Before: on Windows, listing a file where the folder should be read as "no folder"
	// rather than as an error, so the history was never pruned and nobody was told.
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil // no folder, no reports
	}
	if err == nil && !info.IsDir() {
		return 0, fmt.Errorf("listing the saved runs in %s: it is a file, not a folder", dir)
	}
	var entries []fs.DirEntry
	if err == nil {
		entries, err = os.ReadDir(dir)
	}
	if err != nil {
		// Before: any error (a permission problem, a file where the folder should be) read as "no folder", so the
		// history was never pruned and nobody was told.
		return 0, fmt.Errorf("listing the saved runs in %s: %w", dir, err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	if len(names) <= keep {
		return 0, nil
	}
	slices.Sort(names)
	slices.Reverse(names) // newest first
	removed, failedKept := 0, 0
	var errs []error
	for _, name := range names[keep:] {
		file := filepath.Join(dir, name)
		if failedKept < keepFailed && statusOf(file) != "passed" {
			failedKept++
			continue
		}
		if err := remove(file); err != nil {
			errs = append(errs, err)
			continue
		}
		removed++
	}
	return removed, errors.Join(errs...)
}

// reportStatus is the status a saved report file says the run ended with; "" for a file that cannot be read, which
// counts as not passed and so is kept among the failures rather than deleted unseen.
func reportStatus(file string) string {
	data, err := os.ReadFile(file) //nolint:gosec // file is a name listed from the runs folder, joined to it
	if err != nil {
		return ""
	}
	var r struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(data, &r) != nil {
		return ""
	}
	return r.Status
}

// removeUnlessOwed removes a report, unless it lists something a run made and did not remove: the resource ledger reads
// that from the report, and it is the only record of it.
func removeUnlessOwed(file string) error {
	data, err := os.ReadFile(file) //nolint:gosec // file is a name listed from the runs folder, joined to it
	if err == nil && bytes.Contains(data, []byte(`"resources"`)) {
		var r struct {
			Resources []report.Resource `json:"resources"`
		}
		if json.Unmarshal(data, &r) == nil && slices.ContainsFunc(r.Resources, func(x report.Resource) bool { return x.State != report.ResourceCleaned }) {
			return nil
		}
	}
	return os.Remove(file)
}
