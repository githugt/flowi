// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// CollectionVariables lists the variables of a collection, in file order.
func (w *Workspace) CollectionVariables(collection model.ID) ([]model.KeyValue, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	c, ok := w.collection(collection)
	if !ok {
		return nil, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	return append([]model.KeyValue(nil), c.Manifest.Variables...), nil
}

// SetCollectionVariables replaces the variables of a collection, written to
// its flowi.yaml. Requests and flows read them as {{collection_var.name}}; the
// selected environment overrides one of the same name. A name is letters,
// digits and underscores, and a name given twice is refused.
func (w *Workspace) SetCollectionVariables(collection model.ID, vars []model.KeyValue, o SaveOptions) error {
	if err := checkVariableNames(vars); err != nil {
		return err
	}
	defer w.lockCollection(collection)()
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	man := c.Manifest
	man.Variables = append([]model.KeyValue(nil), vars...)
	data, err := w.store.EncodeManifest(man)
	if err != nil {
		return fmt.Errorf("encoding %s: %w", man.File, err)
	}
	return w.writeAndReloadLocked(collection, man.File, data, o)
}

var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func checkVariableNames(vars []model.KeyValue) error {
	seen := map[string]bool{}
	for _, kv := range vars {
		switch {
		case !variableName.MatchString(kv.Key):
			return fmt.Errorf("%q is not a variable name: use letters, digits and underscores, not starting with a digit", kv.Key)
		case seen[kv.Key]:
			return fmt.Errorf("the variable %q is given twice", kv.Key)
		}
		seen[kv.Key] = true
	}
	return nil
}

// SetCollectionDetails sets the name and the description of a collection, written to its flowi.yaml. The name may not be
// empty or span lines. Collections that depend on this one keep their own label for it, so a new name breaks no
// reference. Before: the name and the description could only be changed with a hand edit of flowi.yaml.
func (w *Workspace) SetCollectionDetails(collection model.ID, name, description string, o SaveOptions) error {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, "\r\n") {
		return fmt.Errorf("a collection needs a name on one line")
	}
	defer w.lockCollection(collection)()
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	man := c.Manifest
	man.Name, man.Description = name, strings.TrimSpace(description)
	data, err := w.store.EncodeManifest(man)
	if err != nil {
		return fmt.Errorf("encoding %s: %w", man.File, err)
	}
	return w.writeAndReloadLocked(collection, man.File, data, o)
}
