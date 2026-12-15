// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// sharedConnections are the workspace's connections: the ones every collection can use.
func (s *RequestService) sharedConnections() []model.Connection {
	if s.app.connections == nil {
		return nil
	}
	return s.app.connections.WorkspaceConnections()
}

// connectionNamed is the connection called name that the open request can use: its collection's own, else the workspace's.
func (s *RequestService) connectionNamed(o *openRequest, name string) (model.Connection, bool) {
	c, ok := s.app.workspace.Collection(o.req.Target().Collection)
	if !ok {
		return model.Connection{}, false
	}
	return vm.FindConnection(c, s.sharedConnections(), name)
}

// linkedConnection is the name of the connection the open request's address starts with, "" for none: the name is noted on
// the version, the connection exists, and the address still starts with it.
func (s *RequestService) linkedConnection(o *openRequest) string {
	cur := o.req.Current()
	if cur.Connection == "" {
		return ""
	}
	if c, ok := s.connectionNamed(o, cur.Connection); ok && cur.LinkedTo(c) {
		return c.Name
	}
	return ""
}

// UseConnection starts the address of the request with the connection called name: its address is written into the
// request, as text, and the name is noted beside it. The request is the file's own from then on (it works where the
// connection is not defined); the note only lets a later change of the connection reach it.
func (s *RequestService) UseConnection(node, name string) {
	s.with(node, func(o *openRequest) {
		c, ok := s.connectionNamed(o, name)
		if !ok {
			return
		}
		o.req.Edit(func(v *model.RequestVersion) {
			if v.Async == nil && v.GRPC == nil && v.Dataset == nil {
				v.URL, v.Query = vm.SplitURL(c.URL, v.Query)
			} else {
				*v = v.WithAddress(c.URL)
			}
			v.Connection = c.Name
		})
	})
}
