// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/githugt/flowi/lib/store"
)

// The merge driver is the one `flowi merge-driver install` sets up (cli/internal/cli/mergedriver.go): the same
// .gitattributes line and the same git config, so installing from the window and from the terminal are the same thing.
const (
	// MergeAttributesLine sends flow files to the merge driver named flowi.
	MergeAttributesLine = "*.arazzo.yaml merge=flowi"
	mergeDriverCommand  = "flowi merge-driver run %O %A %B %P"
	mergeDriverName     = "Flowi flow files"
	// GitignoreExamples is the line that keeps saved example folders out of git.
	GitignoreExamples = "*.examples/"
)

// GitRunner runs git in dir and returns what it printed.
type GitRunner func(ctx context.Context, dir string, args ...string) ([]byte, error)

// IsFlowFile says whether a file is a flow: the merge driver merges those.
func IsFlowFile(file string) bool { return strings.HasSuffix(file, ".arazzo.yaml") }

// MergeDriverInstalled says whether the repository of root already sends flow files to the driver: the attributes line
// is in root's .gitattributes and the driver is in the repository's git config.
func MergeDriverInstalled(ctx context.Context, run GitRunner, root string) bool {
	if !mentions(filepath.Join(root, ".gitattributes"), MergeAttributesLine) {
		return false
	}
	out, err := run(ctx, root, "config", "--local", "--get", "merge.flowi.driver")
	return err == nil && len(bytes.TrimSpace(out)) > 0
}

// InstallMergeDriver switches the merge driver on for the repository of the collection at root: the line in
// .gitattributes (to commit) and the driver in the repository's git config (which git does not share, so each clone
// installs it once). added says whether the line was new.
func InstallMergeDriver(ctx context.Context, run GitRunner, root string) (added bool, err error) {
	added, err = ensureLine(filepath.Join(root, ".gitattributes"), MergeAttributesLine)
	if err != nil {
		return false, fmt.Errorf("writing .gitattributes: %w", err)
	}
	for _, kv := range [][2]string{{"merge.flowi.name", mergeDriverName}, {"merge.flowi.driver", mergeDriverCommand}} {
		if out, err := run(ctx, root, "config", "--local", kv[0], kv[1]); err != nil {
			return added, fmt.Errorf("git config: %w: %s (is %s in a git repository?)", err, bytes.TrimSpace(out), root)
		}
	}
	return added, nil
}

// AddGitignore adds line to the .gitignore at the git root above dir, keeping what it has. added is false when the line
// is there already. It refuses a folder that is in no repository.
func AddGitignore(dir, line string) (file string, added bool, err error) {
	root := gitRoot(dir)
	if root == "" {
		return "", false, errors.New("this folder is not in a git repository")
	}
	file = filepath.Join(root, ".gitignore")
	added, err = ensureLine(file, line)
	if err != nil {
		return file, false, fmt.Errorf("writing .gitignore: %w", err)
	}
	return file, added, nil
}

// GitRoot is the folder of the git repository at or above dir, or "" when there is none.
func GitRoot(dir string) string { return gitRoot(dir) }

// ensureLine appends line to the file unless a line of it is that already; a missing file is made.
func ensureLine(file, line string) (bool, error) {
	// git does not follow a linked .gitattributes or .gitignore, and writing would copy what it leads to into the
	// repository.
	if info, err := os.Lstat(file); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return false, fmt.Errorf("%s is a link, which git does not follow: replace it with a file", filepath.Base(file))
	}
	data, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	for _, l := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(l) == line {
			return false, nil
		}
	}
	text := string(data)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return true, store.Apply([]store.FileChange{{File: file, New: []byte(text + line + "\n")}})
}
