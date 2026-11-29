// SPDX-License-Identifier: Apache-2.0

package authx

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/githugt/flowi/lib/internal/httpx"
)

// basic is HTTP Basic (RFC 7617): "Authorization: Basic base64(user:password)". The auth block takes the two parts as
// they are, so each can be a {{secret.x}} template; before, the header carried the base64 of both as one value, which
// could not hold a secret.
type basic struct{ user, password string }

func newBasic(p params) (Signer, error) {
	if err := p.only(); err != nil {
		return nil, err
	}
	if err := p.need("username"); err != nil {
		return nil, err
	}
	if strings.Contains(p.values["username"], ":") {
		return nil, errors.New("basic auth: a user name cannot contain a colon (it ends the name in the header)")
	}
	return basic{user: p.values["username"], password: p.values["password"]}, nil
}

func (b basic) Apply(_ context.Context, r *httpx.Request) ([]Applied, error) {
	h := "Basic " + base64.StdEncoding.EncodeToString([]byte(b.user+":"+b.password))
	r.Header.Set("Authorization", h)
	return []Applied{{Where: "header", Name: "Authorization", Value: h, Secret: true}}, nil
}
