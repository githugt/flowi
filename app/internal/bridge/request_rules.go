// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/lib/settings"
)

// decide fills in what the editor and the response pane decide from the request (see vm.Sections): they read these
// fields and work nothing out themselves. Call it once the view's pipeline and response are set.
func (s *RequestService) decide(v *RequestView, st settings.Resolved) {
	shape := vm.EditorShape{Kind: v.Kind, Method: v.Current.Method, Preferred: defaultSection(st)}
	if v.Dataset != nil {
		shape.Driver = v.Dataset.Block.Driver
	}
	if v.Async != nil {
		shape.Protocol, shape.Sends = v.Async.Block.Protocol, v.Async.Block.Send != nil
		switch {
		case v.Async.Auth:
			shape.SignIn = "auth"
		case len(v.Async.Credentials) > 0:
			shape.SignIn = "credentials"
		}
	}
	v.Sections = vm.Sections(shape)
	v.CheckContext, v.CheckExample = vm.CheckHelp(v.Kind)
	v.SimpleBody = vm.SimpleBodyKind(v.BodyKind, v.BodyFormat)
	rows := make([]vm.HookRow, len(v.Pipeline))
	for i, p := range v.Pipeline {
		rows[i] = vm.HookRow{Kind: p.Kind, State: p.State}
	}
	v.Hooks = vm.SummariseHooks(rows)
	messages := 0
	if v.Response != nil {
		messages = len(v.Response.Messages)
	}
	v.ShowsMessages = vm.ShowsMessagesTab(v.Kind, messages)
}

// headerCountOf is how many header rows the parts of a response list.
func headerCountOf(parts []PartView) int {
	rows := make([]vm.TablePart, len(parts))
	for i, p := range parts {
		rows[i] = vm.TablePart{Kind: p.Kind, Heading: p.Heading, Rows: len(p.Rows)}
	}
	return vm.HeaderCount(rows)
}

// defaultSection is ui.default_section: the section a request opens on, or "auto" to let the request decide. It is read
// from the settings the view already holds: a library call here would run on the UI goroutine.
func defaultSection(st settings.Resolved) string {
	if v, ok := st.Get("ui.default_section"); ok {
		if name, isString := v.Value.(string); isString {
			return name
		}
	}
	return "auto"
}
