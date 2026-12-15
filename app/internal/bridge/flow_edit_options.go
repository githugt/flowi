// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// SetConcurrent says whether the selected step may run alongside earlier ones.
func (s *FlowService) SetConcurrent(node string, on bool) {
	_ = s.edit(node, func(o *openFlow) error {
		o.doc.EditNode(o.selected, func(n *model.Node) { n.Concurrent = on })
		return nil
	})
}

// SetClose says whether the selected request step closes the connection it runs over.
func (s *FlowService) SetClose(node string, on bool) {
	_ = s.edit(node, func(o *openFlow) error {
		o.doc.EditNode(o.selected, func(n *model.Node) {
			if n.Request != nil {
				n.Request.Close = on
			}
		})
		return nil
	})
}

// SetListen says whether the selected request step keeps listening: it opens its connection, returns once subscribed
// (sending first, when its request sends) and leaves what arrives for the steps that run over the connection. Turning
// it on names the connection after the request when the step has no name for it yet; turning it off leaves the name,
// and the step waits for what its request receives again.
func (s *FlowService) SetListen(node string, on bool) {
	_ = s.edit(node, func(o *openFlow) error {
		d := o.doc
		taken := d.OpenConnections()
		d.EditNode(o.selected, func(n *model.Node) {
			if n.Request == nil {
				return
			}
			n.Request.Listen = on
			if on && n.Request.Open == "" && n.Request.Over == "" {
				n.Request.Open = freeConnectionName(taken, connectionBase(n.Request.Request))
			}
		})
		return nil
	})
}

// listenByDefault makes a request step new in a flow keep listening when its request receives and can be kept open:
// it opens a connection named after the request and returns once subscribed. A flow written before this keeps what its
// steps say, since only a step being added gets it.
func listenByDefault(req model.Request, call *model.RequestCall, taken []string) {
	v, ok := versionOf(req, call.Version)
	if !ok || v.Async == nil || !v.Async.Listens() {
		return
	}
	call.Listen, call.Open = true, freeConnectionName(taken, connectionBase(call.Request))
}

// connectionBase is a connection name made from the request a step calls: its path's last part, as a plain word.
func connectionBase(ref model.Ref) string {
	base := path.Base(ref.Path)
	var b strings.Builder
	for _, r := range strings.ToLower(base) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	if name := strings.Trim(b.String(), "-"); name != "" {
		return name
	}
	return "connection"
}

// freeConnectionName is base, or base-2, base-3, … when the flow already opens that name.
func freeConnectionName(taken []string, base string) string {
	name := base
	for i := 2; slices.Contains(taken, name); i++ {
		name = base + "-" + strconv.Itoa(i)
	}
	return name
}

// canListen says whether the request step's request receives and can be kept open.
func (s *FlowService) canListen(c model.Collection, n model.Node) bool {
	_, req, ok := s.requestOf(c, n.Request.Request)
	if !ok {
		return false
	}
	v, found := versionOf(req, n.Request.Version)
	return found && v.Async != nil && v.Async.Listens()
}

// SetBranchPolicy sets the flow's on-branch-error policy.
func (s *FlowService) SetBranchPolicy(node, policy string) {
	_ = s.edit(node, func(o *openFlow) error {
		o.doc.EditFlow(func(f *model.Flow) { f.Execution.OnBranchError = policy })
		return nil
	})
}
