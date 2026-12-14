// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// GitService is what the window does about files git has left unreadable (conflict markers), and the small repository
// chores it can do for a collection: the merge driver and the .gitignore line for saved examples. Each action works on one
// row of the tree; none runs a git command that changes history.
type GitService struct{ app *App }

var errNoOpenFile = errors.New("opening a file is not available here")

// gitTimeout bounds a git call: they read or write a config file, never the network.
const gitTimeout = 15 * time.Second

// ConflictView is what the dialog for an unreadable file offers.
type ConflictView struct {
	Node string `json:"node"`
	// File is the file's path in its collection, as the person knows it.
	File string `json:"file"`
	// Problem is why Flowi cannot read it.
	Problem string `json:"problem"`
	// Conflicted: the file holds git's conflict markers; Hunks says how many places conflict, and CanKeep that they are
	// in the plain shape that taking one side can resolve.
	Conflicted bool `json:"conflicted"`
	Hunks      int  `json:"hunks"`
	CanKeep    bool `json:"canKeep"`
	// Flow: a flow file, which the merge driver can merge. Driver is its state.
	Flow   bool       `json:"flow"`
	Driver DriverView `json:"driver"`
}

// DriverView is the state of the merge driver for the collection's repository.
type DriverView struct {
	// InRepo: the collection is inside a git repository, which the driver needs.
	InRepo    bool `json:"inRepo"`
	Installed bool `json:"installed"`
	// Available: the flowi command-line tool, which git runs as the driver, is on this machine's path.
	Available bool `json:"available"`
	// Install is how to get the tool when it is not there.
	Install string `json:"install"`
}

const cliInstallCommand = "go install github.com/githugt/flowi/cli/cmd/flowi@latest"

// runGit runs git in dir; the output is what it printed.
func runGit(ctx context.Context, dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...) //nolint:gosec // fixed git subcommands; dir is a collection folder
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.Bytes(), err
}

// brokenFile is an unreadable file of a tree row, with its collection.
type brokenFile struct {
	file, rel, problem, code string
	collection               model.Collection
}

// brokenOf finds the unreadable file a tree row stands for; call it on the actor.
func (s *GitService) brokenOf(node string) (brokenFile, error) {
	ws := s.app.workspace
	n := ws.Node(node)
	if n.Kind != vm.NodeBroken {
		return brokenFile{}, fmt.Errorf("%q is not an unreadable file", node)
	}
	c, ok := ws.Collection(n.Collection)
	if !ok {
		return brokenFile{}, errors.New("the collection of this file is not loaded")
	}
	b := brokenFile{file: n.File, rel: n.Path, problem: n.Detail, collection: c}
	for _, x := range c.Broken {
		if x.File == n.File {
			b.code = x.Code
		}
	}
	return b, nil
}

// Conflict says what can be done about the unreadable file of a tree row.
func (s *GitService) Conflict(node string) (ConflictView, error) {
	var b brokenFile
	var err error
	s.app.actor.Do(func() { b, err = s.brokenOf(node) })
	if err != nil {
		return ConflictView{}, err
	}
	v := ConflictView{Node: node, File: b.rel, Problem: b.problem, Flow: vm.IsFlowFile(b.file)}
	if data, rerr := os.ReadFile(b.file); rerr == nil {
		if n, cerr := vm.CountConflicts(string(data)); cerr == nil && n > 0 {
			v.Conflicted, v.Hunks, v.CanKeep = true, n, true
		} else if cerr != nil {
			// Markers are there but not in the plain shape: it is a conflict, and an editor is the way.
			v.Conflicted = true
		}
	}
	v.Driver = s.driverOf(b.collection.Root)
	return v, nil
}

func (s *GitService) driverOf(root string) DriverView {
	d := DriverView{Install: cliInstallCommand}
	if vm.GitRoot(root) == "" {
		return d
	}
	d.InRepo = true
	_, lookErr := exec.LookPath("flowi")
	d.Available = lookErr == nil
	d.Installed = vm.MergeDriverInstalled(context.Background(), runGit, root)
	return d
}

// OpenInEditor opens the unreadable file with the application the system uses for it.
func (s *GitService) OpenInEditor(node string) error {
	var b brokenFile
	var err error
	s.app.actor.Do(func() { b, err = s.brokenOf(node) })
	if err != nil {
		return err
	}
	if s.app.pickers.OpenFile == nil {
		return errNoOpenFile
	}
	if err := s.app.pickers.OpenFile(b.file); err != nil {
		return fmt.Errorf("opening the file: %w", err)
	}
	return nil
}

// Keep resolves every conflict of the file by taking one side ("mine" or "theirs"). It refuses markers that are not in the
// plain shape. Flowi reads the file again when it changes, so the row becomes a request or a flow.
func (s *GitService) Keep(node, side string) error {
	var b brokenFile
	var err error
	s.app.actor.Do(func() { b, err = s.brokenOf(node) })
	if err != nil {
		return err
	}
	info, err := os.Stat(b.file)
	if err != nil {
		return fmt.Errorf("reading the file: %w", err)
	}
	data, err := os.ReadFile(b.file)
	if err != nil {
		return fmt.Errorf("reading the file: %w", err)
	}
	text, err := vm.ResolveConflict(string(data), vm.ConflictSide(side))
	if err != nil {
		return fmt.Errorf("keeping %s: %w", side, err)
	}
	tmp := b.file + ".flowi-tmp"
	if err := os.WriteFile(tmp, []byte(text), info.Mode().Perm()); err != nil { //nolint:gosec // the file of a row in the tree the person opened
		return fmt.Errorf("writing the file: %w", err)
	}
	if err := os.Rename(tmp, b.file); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("writing the file: %w", err)
	}
	return nil
}

// InstallMergeDriver switches the merge driver on for the repository of the file's collection and says what it did. The
// driver is the flowi command-line tool, so it must be on the path: otherwise git would fail every merge of a flow.
func (s *GitService) InstallMergeDriver(node string) (string, error) {
	var b brokenFile
	var err error
	s.app.actor.Do(func() { b, err = s.brokenOf(node) })
	if err != nil {
		return "", err
	}
	root := b.collection.Root
	if vm.GitRoot(root) == "" {
		return "", errors.New("this collection is not in a git repository")
	}
	if _, err := exec.LookPath("flowi"); err != nil {
		return "", fmt.Errorf("git runs the merge driver through the flowi command-line tool, which is not on this machine's path: install it with %s", cliInstallCommand)
	}
	added, err := vm.InstallMergeDriver(context.Background(), runGit, root)
	if err != nil {
		return "", fmt.Errorf("installing the merge driver: %w", err)
	}
	msg := "The merge driver is on for this repository. Git merges flow files with it from now on."
	if added {
		msg += " Commit " + filepath.Join(filepath.Base(root), ".gitattributes") + " so your team gets it too."
	}
	return msg, nil
}

// AddToGitignore adds the line that keeps a collection's saved example folders out of git, and says what it did.
func (s *GitService) AddToGitignore(collection string) (string, error) {
	var dir string
	s.app.actor.Do(func() {
		if c, ok := s.app.workspace.Collection(model.ID(collection)); ok {
			dir = c.Root
		}
	})
	if dir == "" {
		return "", errors.New("the collection is not loaded")
	}
	file, added, err := vm.AddGitignore(dir, vm.GitignoreExamples)
	if err != nil {
		return "", fmt.Errorf("adding to .gitignore: %w", err)
	}
	if !added {
		return filepath.Base(file) + " already ignores them.", nil
	}
	return "Added " + vm.GitignoreExamples + " to " + file + ".", nil
}
