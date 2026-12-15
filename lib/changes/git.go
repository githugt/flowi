// SPDX-License-Identifier: Apache-2.0

package changes

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Errors a Git can return. Both mean "there is nothing to review", not that something broke.
var (
	// ErrGitUnavailable: no git program could be run.
	ErrGitUnavailable = errors.New("git is not installed")
	// ErrNotRepository: the folder is in no git repository.
	ErrNotRepository = errors.New("not a git repository")
)

// Git is the read-only view of a repository that a review needs. It is an interface so the review is tested
// without a git program, and so nothing in this package can write to a repository: there is no method that does.
type Git interface {
	// Status lists the files under dir that differ from the last commit: modified, added, deleted or not yet
	// tracked, with git's own ignore rules applied. Paths are slash-separated and relative to dir.
	Status(ctx context.Context, dir string) (Status, error)
	// Head returns the content of the files under dir as the last commit has them, for the files keep accepts
	// (dir-relative, slash-separated). A repository with no commit yet, or a folder the last commit does not
	// have, gives none.
	Head(ctx context.Context, dir string, keep func(rel string) bool) (map[string][]byte, error)
}

// Status is what differs from the last commit.
type Status struct {
	Files []string // dir-relative paths, sorted as git printed them
	// Unborn says the repository has no commit yet, so every file is new.
	Unborn bool
}

// MaxFileBytes is the largest file Head reads; a larger one is left out (a collection file is never this big).
const MaxFileBytes = 4 << 20

// ExecGit reads a repository by running the git program. It runs only status, rev-parse, ls-tree and cat-file, and
// passes --no-optional-locks so even `status` does not refresh the index: a review never touches the repository.
type ExecGit struct {
	// Bin is the program to run; "" is "git".
	Bin string
}

func (g ExecGit) bin() string {
	if g.Bin == "" {
		return "git"
	}
	return g.Bin
}

// hardening is passed to every git command. A collection folder is somebody else's data: it can come from a clone or a
// download, and its .git/config is then as untrusted as its YAML. git runs programs that config names, and it does so
// on plain read commands. What this neutralises, and what it does not:
//
//   - core.fsmonitor: `status` runs the program it names. Forced off (the config value false also means no built-in
//     monitor daemon).
//   - core.hooksPath: pointed at the null device, so no hook of the repository (nor a hooks path it sets) can run.
//     The read-only commands used here run no hooks anyway; this keeps it so if one is added.
//   - core.attributesFile: emptied, so a user-wide attributes file cannot pull in a filter. Attributes in the
//     repository itself (.gitattributes, .git/info/attributes) still apply.
//   - filter.<name>.clean/smudge/process (run by `status` on a file whose attributes name the filter): neutralised by
//     filterOverrides, which finds the names in the config and empties each of them.
//   - submodules: `status` is told to ignore them (--ignore-submodules=all), because git would run status inside
//     each submodule and read that repository's own config.
//   - ls-tree, rev-parse and `cat-file --batch` by object id run no filter, textconv or external diff at all.
//
// Not neutralised: the system and global git config of the user (they are the user's own, and may hold
// safe.directory, which this relies on), system attributes, and any program a future subcommand would run. Add a
// subcommand only after reading what it can execute.
var hardening = []string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.attributesFile="} //nolint:gochecknoglobals // a read-only list

// filterOverrides returns -c arguments that empty every content filter the repository's config defines. An empty
// clean, smudge or process command is no command, and required=false stops git from failing for want of one.
// The config is only listed, which runs nothing.
func (g ExecGit) filterOverrides(ctx context.Context, dir string) ([]string, error) {
	out, err := g.run(ctx, dir, "config", "--name-only", "-z", "--get-regexp", `^filter\..*\.(clean|smudge|process|required)$`)
	if err != nil {
		var f *gitFailure
		if errors.As(err, &f) && f.exit == 1 {
			return nil, nil // exit 1 is "no such key": there is no filter
		}
		return nil, fmt.Errorf("listing the git filters: %w", err)
	}
	seen := map[string]bool{}
	var args []string
	for _, key := range strings.Split(string(out), "\x00") {
		name, ok := strings.CutPrefix(key, "filter.")
		if !ok {
			continue
		}
		i := strings.LastIndex(name, ".") // the filter's name may itself hold dots
		if i < 1 || seen[name[:i]] {
			continue
		}
		seen[name[:i]] = true
		base := "filter." + name[:i] + "."
		args = append(args, "-c", base+"clean=", "-c", base+"smudge=", "-c", base+"process=", "-c", base+"required=false")
	}
	return args, nil
}

// subcommand is the first argument that is not a leading "-c name=value" pair.
func subcommand(args []string) string {
	for len(args) >= 2 && args[0] == "-c" {
		args = args[2:]
	}
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

func (g ExecGit) command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	full := append([]string{"--no-optional-locks", "-C", dir}, hardening...)
	full = append(full, args...)
	return exec.CommandContext(ctx, g.bin(), full...) //nolint:gosec // a fixed set of read-only subcommands; dir is a collection folder passed as one argument, never through a shell
}

// run returns the standard output of a git command. A missing program is ErrGitUnavailable.
func (g ExecGit) run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := g.command(ctx, dir, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if errors.Is(err, exec.ErrNotFound) {
		return nil, ErrGitUnavailable
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nil, &gitFailure{args: args, exit: exit.ExitCode(), detail: strings.TrimSpace(stderr.String())}
	}
	return nil, fmt.Errorf("running git %s: %w", subcommand(args), err)
}

// gitFailure is a git command that ran and said no.
type gitFailure struct {
	args   []string
	exit   int
	detail string
}

func (e *gitFailure) Error() string {
	return fmt.Sprintf("git %s exited with %d: %s", subcommand(e.args), e.exit, e.detail)
}

// prefix is where dir sits inside its repository ("" at the top, else "sub/dir/"), and ErrNotRepository when it
// sits in none.
func (g ExecGit) prefix(ctx context.Context, dir string) (string, error) {
	out, err := g.run(ctx, dir, "rev-parse", "--is-inside-work-tree", "--show-prefix")
	if err != nil {
		var f *gitFailure
		if errors.As(err, &f) {
			return "", ErrNotRepository // not a repository, or one git refuses to read; either way there is nothing to show
		}
		return "", err
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) == 0 || lines[0] != "true" {
		return "", ErrNotRepository // a bare repository or the inside of .git
	}
	if len(lines) > 1 {
		return lines[1], nil
	}
	return "", nil
}

// hasHead says whether the repository has a commit.
func (g ExecGit) hasHead(ctx context.Context, dir string) (bool, error) {
	_, err := g.run(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD")
	var f *gitFailure
	if errors.As(err, &f) {
		return false, nil
	}
	return err == nil, err
}

// Status implements Git.
func (g ExecGit) Status(ctx context.Context, dir string) (Status, error) {
	prefix, err := g.prefix(ctx, dir)
	if err != nil {
		return Status{}, err
	}
	head, err := g.hasHead(ctx, dir)
	if err != nil {
		return Status{}, err
	}
	// --no-renames: a rename is a deleted file and a new one here; the review matches them by id, which also
	// finds a rename git has not been told about yet.
	filters, err := g.filterOverrides(ctx, dir)
	if err != nil {
		return Status{}, err
	}
	args := slices.Concat(filters, []string{"status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames", "--ignore-submodules=all", "--", "."})
	out, err := g.run(ctx, dir, args...)
	if err != nil {
		return Status{}, fmt.Errorf("reading the git status: %w", err)
	}
	return Status{Files: statusPaths(out, prefix), Unborn: !head}, nil
}

// statusPaths reads `git status --porcelain=v1 -z`: records "XY path" separated by NUL, paths relative to the
// top of the repository. prefix, where the folder sits, is taken off.
func statusPaths(out []byte, prefix string) []string {
	var files []string
	for _, rec := range bytes.Split(out, []byte{0}) {
		if len(rec) < 4 {
			continue
		}
		p := strings.TrimPrefix(string(rec[3:]), prefix)
		files = append(files, path.Clean(p))
	}
	return files
}

// Head implements Git: it lists the committed tree under dir and reads each wanted blob once, through one
// `cat-file --batch` process, so the files come out exactly as committed (no attribute filters, no line-end changes).
func (g ExecGit) Head(ctx context.Context, dir string, keep func(string) bool) (map[string][]byte, error) {
	if _, err := g.prefix(ctx, dir); err != nil {
		return nil, err
	}
	if head, err := g.hasHead(ctx, dir); err != nil || !head {
		return map[string][]byte{}, err
	}
	out, err := g.run(ctx, dir, "ls-tree", "-r", "-z", "HEAD", "--", ".")
	if err != nil {
		return nil, fmt.Errorf("listing the last commit: %w", err)
	}
	wanted := wantedBlobs(out, keep)
	files := make(map[string][]byte, len(wanted))
	if len(wanted) == 0 {
		return files, nil
	}
	return files, g.readBlobs(ctx, dir, wanted, files)
}

type blob struct{ sha, rel string }

// wantedBlobs reads `ls-tree -r -z`: "mode type sha<TAB>path" records, paths relative to the folder git ran in.
func wantedBlobs(out []byte, keep func(string) bool) []blob {
	var wanted []blob
	for _, rec := range bytes.Split(out, []byte{0}) {
		meta, name, ok := strings.Cut(string(rec), "\t")
		if !ok {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 || fields[1] != "blob" || fields[0] == "120000" { // a link is not a file to read
			continue
		}
		if rel := path.Clean(name); keep(rel) {
			wanted = append(wanted, blob{sha: fields[2], rel: rel})
		}
	}
	return wanted
}

func (g ExecGit) readBlobs(ctx context.Context, dir string, wanted []blob, into map[string][]byte) error {
	cmd := g.command(ctx, dir, "cat-file", "--batch")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("starting git cat-file: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("starting git cat-file: %w", err)
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return ErrGitUnavailable
		}
		return fmt.Errorf("starting git cat-file: %w", err)
	}
	readErr := readBatch(bufio.NewReader(stdout), stdin, wanted, into)
	_ = stdin.Close() // lets cat-file end
	if err := cmd.Wait(); err != nil && readErr == nil {
		readErr = fmt.Errorf("git cat-file: %w", err)
	}
	return readErr
}

// readBatch asks for one blob at a time and reads its answer ("<sha> blob <size>\n<content>\n") before asking for
// the next, so neither pipe can fill up and stop the other.
func readBatch(r *bufio.Reader, w io.Writer, wanted []blob, into map[string][]byte) error {
	for _, b := range wanted {
		if _, err := io.WriteString(w, b.sha+"\n"); err != nil {
			return fmt.Errorf("asking git for %s: %w", b.rel, err)
		}
		header, err := r.ReadString('\n')
		if err != nil {
			return fmt.Errorf("reading %s from git: %w", b.rel, err)
		}
		fields := strings.Fields(header)
		if len(fields) != 3 || fields[1] != "blob" {
			return fmt.Errorf("git did not have %s: %s", b.rel, strings.TrimSpace(header))
		}
		size, err := strconv.ParseInt(fields[2], 10, 64)
		if err != nil {
			return fmt.Errorf("reading the size of %s: %w", b.rel, err)
		}
		if size > MaxFileBytes {
			if _, err := io.CopyN(io.Discard, r, size+1); err != nil { // the content and its closing newline
				return fmt.Errorf("skipping %s: %w", b.rel, err)
			}
			continue
		}
		data := make([]byte, size+1)
		if _, err := io.ReadFull(r, data); err != nil {
			return fmt.Errorf("reading %s from git: %w", b.rel, err)
		}
		into[b.rel] = data[:size]
	}
	return nil
}
