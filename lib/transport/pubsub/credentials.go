// SPDX-License-Identifier: Apache-2.0

package pubsub

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"google.golang.org/api/option"

	"github.com/githugt/flowi/lib/internal/rootpath"
)

// explicitCredentials builds the option for the credentials_json binding: the
// JSON itself, or the path to a file holding it. The credential type is
// checked (Google's guidance for credentials that come from outside the
// program) and the content is never put in an error. A path is read inside root (symlinks resolved) unless outside
// allows more. Before: any path was read as written, so a cloned collection could name a key file elsewhere on the
// machine and have it used for its own project.
func explicitCredentials(value, root string, outside bool) (option.ClientOption, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("auth is explicit but binding credentials_json is empty")
	}
	data := []byte(value)
	if !strings.HasPrefix(value, "{") {
		path, err := credentialsPath(value, root, outside)
		if err != nil {
			return nil, err
		}
		if data, err = os.ReadFile(path); err != nil {
			return nil, errors.New("binding credentials_json is neither JSON nor a readable file")
		}
	}
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, errors.New("binding credentials_json is not valid JSON")
	}
	switch head.Type {
	case "service_account":
		return option.WithAuthCredentialsJSON(option.ServiceAccount, data), nil
	case "authorized_user":
		return option.WithAuthCredentialsJSON(option.AuthorizedUser, data), nil
	}
	return nil, fmt.Errorf("binding credentials_json must be a service_account or authorized_user key")
}

// credentialsPath is the file credentials_json names: inside root unless outside is set, or as written with no root.
func credentialsPath(p, root string, outside bool) (string, error) {
	if root == "" {
		return p, nil
	}
	resolved, err := rootpath.Resolve(root, p)
	switch {
	case errors.Is(err, rootpath.ErrOutside) && outside:
		if filepath.IsAbs(p) {
			return p, nil
		}
		return filepath.Join(root, p), nil
	case errors.Is(err, rootpath.ErrOutside):
		return "", errors.New("binding credentials_json names a file outside the collection folder: move it into the collection, or turn on the setting files.allow_outside_collection (a collection cannot turn it on)")
	case err != nil:
		return "", errors.New("binding credentials_json is neither JSON nor a readable file")
	}
	return resolved, nil
}
