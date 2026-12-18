// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/internal/ids"
	"github.com/githugt/flowi/lib/internal/ostrash"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/store"
)

// registryFile is the small file beside the workspaces that says which one opens and which ones were put away.
const registryFile = "workspaces.json"

// EnvWorkspace names the workspace to open, for one run, in place of the chosen one.
const EnvWorkspace = "FLOWI_WORKSPACE"

// Errors a caller can tell apart.
var (
	ErrUnknown   = errors.New("no such workspace")
	ErrActive    = errors.New("that workspace is the one in use")
	ErrNameTaken = errors.New("a workspace already has that name")
	ErrNoName    = errors.New("a workspace needs a name")
)

// Info is one workspace as the list shows it.
type Info struct {
	// Name is the folder under workspaces/: what the command line takes, and what never changes.
	Name string `json:"name"`
	// Display is the name the person gave it (workspace.yaml's name); renaming changes this and not the folder.
	Display string `json:"display"`
	// Avatar is the character the person chose (workspace.yaml's avatar); empty when the window should pick one.
	Avatar      string   `json:"avatar"`
	ID          model.ID `json:"id"`
	Path        string   `json:"path"`
	Collections int      `json:"collections"`
	// Active is the workspace the next start opens.
	Active bool `json:"active"`
	// Hidden is a workspace that was put away: its folder is still there, and it is not listed unless asked for.
	Hidden bool `json:"hidden"`
}

// registry is what workspaces.json holds.
type registry struct {
	Active string   `json:"active,omitempty"`
	Hidden []string `json:"hidden,omitempty"`
}

// Catalog manages the set of workspaces under a config folder: it lists them, makes them, renames them, chooses the one
// that opens, puts one away and removes one. It never opens a workspace.
//
// Before: there was one workspace, `default-workspace`, and nothing could make, choose or remove another.
type Catalog struct {
	paths settings.Paths
	codec Codec
	ids   *ids.Source
	trash func(path string) error // moves a folder to the system's trash; replaced in tests
}

// NewCatalog returns the catalog of the workspaces under paths. idSource makes the ids of new workspaces.
func NewCatalog(p settings.Paths, c Codec, idSource *ids.Source) *Catalog {
	return &Catalog{paths: p, codec: c, ids: idSource, trash: ostrash.Move}
}

func (c *Catalog) registryPath() string { return filepath.Join(c.paths.ConfigDir, registryFile) }

func (c *Catalog) readRegistry() (registry, error) {
	var r registry
	data, err := os.ReadFile(c.registryPath())
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, fmt.Errorf("reading %s: %w", c.registryPath(), err)
	}
	// A file that cannot be read is treated as empty rather than stopping the app from opening: the default opens.
	if json.Unmarshal(data, &r) != nil {
		return registry{}, nil
	}
	return r, nil
}

func (c *Catalog) writeRegistry(r registry) error {
	slices.Sort(r.Hidden)
	r.Hidden = slices.Compact(r.Hidden)
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return store.Apply([]store.FileChange{{File: c.registryPath(), New: append(data, '\n')}})
}

// folders are the names of the folders under workspaces/ that hold a workspace.yaml.
func (c *Catalog) folders() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(c.paths.ConfigDir, "workspaces"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && DirExists(Dir(c.paths, e.Name())) {
			if _, err := os.Stat(filepath.Join(Dir(c.paths, e.Name()), fileName)); err == nil {
				out = append(out, e.Name())
			}
		}
	}
	return out, nil
}

func (c *Catalog) infoOf(name string, reg registry) Info {
	info := Info{Name: name, Display: name, Path: Dir(c.paths, name), Active: name == c.activeName(reg), Hidden: slices.Contains(reg.Hidden, name)}
	if data, err := os.ReadFile(filepath.Join(info.Path, fileName)); err == nil {
		ws, _ := c.codec.DecodeWorkspace(filepath.Join(info.Path, fileName), data)
		if ws.Name != "" {
			info.Display = ws.Name
		}
		info.ID, info.Collections, info.Avatar = ws.ID, len(ws.Collections), ws.Avatar
	}
	return info
}

func (c *Catalog) activeName(reg registry) string {
	if reg.Active != "" {
		return reg.Active
	}
	return DefaultName
}

// List returns the workspaces, the active one first and the rest by name. Those that were put away are left out unless
// hidden is true. A fresh install has no folder yet, and lists the default one that the first start makes.
func (c *Catalog) List(hidden bool) ([]Info, error) {
	reg, err := c.readRegistry()
	if err != nil {
		return nil, err
	}
	names, err := c.folders()
	if err != nil {
		return nil, err
	}
	if active := c.activeName(reg); !slices.Contains(names, active) {
		names = append(names, active) // opened for the first time by the next start
	}
	var out []Info
	for _, n := range names {
		info := c.infoOf(n, reg)
		if info.Hidden && !hidden {
			continue
		}
		out = append(out, info)
	}
	slices.SortFunc(out, func(a, b Info) int {
		if a.Active != b.Active {
			if a.Active {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Display)+"\x00"+a.Name, strings.ToLower(b.Display)+"\x00"+b.Name)
	})
	return out, nil
}

// Resolve finds a workspace by its folder name or, failing that, by its display name (ignoring case). Put-away
// workspaces are found only when hidden is true.
func (c *Catalog) Resolve(ref string, hidden bool) (Info, error) {
	list, err := c.List(hidden)
	if err != nil {
		return Info{}, err
	}
	ref = strings.TrimSpace(ref)
	for _, i := range list {
		if i.Name == ref {
			return i, nil
		}
	}
	var found []Info
	for _, i := range list {
		if strings.EqualFold(i.Display, ref) {
			found = append(found, i)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return Info{}, fmt.Errorf("%w: %q", ErrUnknown, ref)
	}
	return Info{}, fmt.Errorf("%q names more than one workspace; use its folder name (%s)", ref, strings.Join(namesOf(found), ", "))
}

func namesOf(in []Info) []string {
	out := make([]string, len(in))
	for i, x := range in {
		out[i] = x.Name
	}
	return out
}

// Selected is the name of the workspace to open: the one asked for by ref (a flag), or by FLOWI_WORKSPACE, or the
// chosen one. An unknown ref is an error, so that a typo does not quietly make a new, empty workspace.
func (c *Catalog) Selected(ref string, environ []string) (string, error) {
	if ref == "" {
		ref = lookup(environ, EnvWorkspace)
	}
	if ref == "" {
		reg, err := c.readRegistry()
		if err != nil {
			return "", err
		}
		return c.activeName(reg), nil
	}
	info, err := c.Resolve(ref, false)
	if err != nil {
		return "", err
	}
	return info.Name, nil
}

func lookup(environ []string, key string) string {
	for i := len(environ) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(environ[i], key+"="); ok {
			return v
		}
	}
	return ""
}

// slug turns a display name into a folder name: lower case, words joined by dashes.
func slug(display string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(display) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// Create makes a workspace named display and returns it. Its folder is the name in lower case with dashes, with a
// number added when that folder exists (a put-away workspace keeps its folder).
func (c *Catalog) Create(display string) (Info, error) {
	display = strings.TrimSpace(display)
	if display == "" {
		return Info{}, ErrNoName
	}
	if err := c.checkFree(display, ""); err != nil {
		return Info{}, err
	}
	base := slug(display)
	if base == "" {
		base = "workspace"
	}
	name := base
	for n := 2; pathExists(Dir(c.paths, name)); n++ {
		name = fmt.Sprintf("%s-%d", base, n)
	}
	ws := model.Workspace{Meta: model.Meta{ID: c.ids.New(), Name: display}, File: filepath.Join(Dir(c.paths, name), fileName)}
	if err := Save(c.paths, c.codec, ws); err != nil {
		return Info{}, err
	}
	reg, err := c.readRegistry()
	if err != nil {
		return Info{}, err
	}
	return c.infoOf(name, reg), nil
}

func pathExists(p string) bool { _, err := os.Lstat(p); return err == nil }

// checkFree says whether display is not already the display name of another listed workspace (ignoring case). except
// is the folder being renamed.
func (c *Catalog) checkFree(display, except string) error {
	list, err := c.List(true)
	if err != nil {
		return err
	}
	for _, i := range list {
		if i.Name != except && strings.EqualFold(i.Display, display) {
			return fmt.Errorf("%w: %q", ErrNameTaken, i.Display)
		}
	}
	return nil
}

// Rename gives a workspace a new display name. The folder does not move, so the workspace that is open can be renamed.
func (c *Catalog) Rename(ref, display string) (Info, error) {
	display = strings.TrimSpace(display)
	if display == "" {
		return Info{}, ErrNoName
	}
	info, err := c.Resolve(ref, false)
	if err != nil {
		return Info{}, err
	}
	if err := c.checkFree(display, info.Name); err != nil {
		return Info{}, err
	}
	ws, _, err := LoadOrCreate(c.paths, info.Name, c.codec, c.ids)
	if err != nil {
		return Info{}, err
	}
	ws.Name = display
	if err := Save(c.paths, c.codec, ws); err != nil {
		return Info{}, err
	}
	reg, err := c.readRegistry()
	if err != nil {
		return Info{}, err
	}
	return c.infoOf(info.Name, reg), nil
}

// ErrBadAvatar is a character id that is not made of lower-case letters, digits and hyphens, or is too long.
var ErrBadAvatar = errors.New("a character id is lower-case letters, digits and hyphens, and starts with a letter")

var avatarID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// CheckAvatar trims a character id and says whether it is well formed; an empty one is (it means automatic).
func CheckAvatar(avatar string) (string, error) {
	avatar = strings.TrimSpace(avatar)
	if avatar != "" && !avatarID.MatchString(avatar) {
		return "", ErrBadAvatar
	}
	return avatar, nil
}

// SetAvatar chooses the character that stands for a workspace; an empty avatar goes back to the automatic one. The library
// does not know which characters exist (the window draws them), so any well-formed id is kept, and a window that does
// not know it falls back to the automatic one.
func (c *Catalog) SetAvatar(ref, avatar string) (Info, error) {
	avatar, err := CheckAvatar(avatar)
	if err != nil {
		return Info{}, err
	}
	info, err := c.Resolve(ref, false)
	if err != nil {
		return Info{}, err
	}
	ws, _, err := LoadOrCreate(c.paths, info.Name, c.codec, c.ids)
	if err != nil {
		return Info{}, err
	}
	ws.Avatar = avatar
	if err := Save(c.paths, c.codec, ws); err != nil {
		return Info{}, err
	}
	reg, err := c.readRegistry()
	if err != nil {
		return Info{}, err
	}
	return c.infoOf(info.Name, reg), nil
}

// Use chooses the workspace that the next start opens.
func (c *Catalog) Use(ref string) (Info, error) {
	info, err := c.Resolve(ref, false)
	if err != nil {
		return Info{}, err
	}
	reg, err := c.readRegistry()
	if err != nil {
		return Info{}, err
	}
	reg.Active = info.Name
	if err := c.writeRegistry(reg); err != nil {
		return Info{}, err
	}
	info.Active = true
	return info, nil
}

// RemoveResult says what Remove did.
type RemoveResult struct {
	Info Info `json:"info"`
	// Files is true when the folder was removed as well, and Trashed whether it went to the system's trash (otherwise
	// it was erased, because there is none).
	Files   bool `json:"files"`
	Trashed bool `json:"trashed"`
}

// Remove takes a workspace out of the list. By default that is all: the workspace is put away, its folder and
// everything in it stay on the disk, and Restore brings it back. With files, the folder is removed too: moved to the
// system's trash, or erased when the system has none. The workspace in use cannot be removed.
func (c *Catalog) Remove(ref string, files bool) (RemoveResult, error) {
	info, err := c.Resolve(ref, true)
	if err != nil {
		return RemoveResult{}, err
	}
	if info.Active {
		return RemoveResult{}, fmt.Errorf("%w: switch to another one first", ErrActive)
	}
	reg, err := c.readRegistry()
	if err != nil {
		return RemoveResult{}, err
	}
	res := RemoveResult{Info: info}
	if files {
		res.Files = true
		if pathExists(info.Path) {
			if err := c.trash(info.Path); err == nil {
				res.Trashed = true
			} else if err := os.RemoveAll(info.Path); err != nil {
				return RemoveResult{}, fmt.Errorf("removing %s: %w", info.Path, err)
			}
		}
		reg.Hidden = slices.DeleteFunc(reg.Hidden, func(n string) bool { return n == info.Name })
	} else if !slices.Contains(reg.Hidden, info.Name) {
		reg.Hidden = append(reg.Hidden, info.Name)
	}
	return res, c.writeRegistry(reg)
}

// Restore lists a put-away workspace again.
func (c *Catalog) Restore(ref string) (Info, error) {
	info, err := c.Resolve(ref, true)
	if err != nil {
		return Info{}, err
	}
	reg, err := c.readRegistry()
	if err != nil {
		return Info{}, err
	}
	reg.Hidden = slices.DeleteFunc(reg.Hidden, func(n string) bool { return n == info.Name })
	if err := c.writeRegistry(reg); err != nil {
		return Info{}, err
	}
	info.Hidden = false
	return info, nil
}
