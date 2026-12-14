// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// menuAction is one custom item of the application menu: its label, the
// shortcut ("" for none) and the action the window runs (the "menu" event).
type menuAction struct{ label, shortcut, action string }

// buildMenu is the application menu. The standard roles (app, edit, window)
// give the system's own items and shortcuts; the rest asks the window to open
// a screen or close a tab, which only it knows about.
func buildMenu(wails *application.App, emit func(name string, data any)) *application.Menu {
	menu := wails.Menu.New()
	if runtime.GOOS == "darwin" {
		menu.AddRole(application.AppMenu)
	}
	add := func(m *application.Menu, items ...menuAction) {
		for _, it := range items {
			if it.label == "" {
				m.AddSeparator()
				continue
			}
			item := m.Add(it.label)
			if it.shortcut != "" {
				item.SetAccelerator(it.shortcut)
			}
			item.OnClick(func(*application.Context) { emit("menu", it.action) })
		}
	}
	add(menu.AddSubmenu("File"),
		menuAction{"New request", "CmdOrCtrl+N", "new-request"},
		menuAction{"New flow", "CmdOrCtrl+Shift+N", "new-flow"},
		menuAction{"", "", ""},
		menuAction{"Find anything…", "CmdOrCtrl+K", "jump"},
		menuAction{"Command palette…", "CmdOrCtrl+Shift+P", "palette"},
		menuAction{"Close tab", "CmdOrCtrl+W", "close-tab"},
		menuAction{"Reopen closed tab", "CmdOrCtrl+Shift+T", "reopen-tab"},
		menuAction{"Next tab", "CmdOrCtrl+Shift+]", "next-tab"},
		menuAction{"Previous tab", "CmdOrCtrl+Shift+[", "previous-tab"},
		menuAction{"", "", ""},
		// No accelerator: Ctrl+Enter is the editor's own key and runs the flow from the page; a menu shortcut as well
		// would run it twice.
		menuAction{"Run flow", "", "run-flow"},
	)
	addEditMenu(menu)
	add(menu.AddSubmenu("Workspace"),
		menuAction{"Home", "", "home"},
		menuAction{"", "", ""},
		menuAction{"Collections…", "", "collections"},
		menuAction{"Import…", "CmdOrCtrl+I", "import"},
		menuAction{"", "", ""},
		menuAction{"Secrets…", "", "secrets"},
		menuAction{"Manage environments…", "", "envmanage"},
		menuAction{"Compare environments…", "", "envcompare"},
		menuAction{"Schedules…", "", "schedules"},
		menuAction{"Replayer…", "", "replayer"},
		menuAction{"Checks…", "", "checks"},
		menuAction{"Authentications…", "", "auths"},
		menuAction{"Connections…", "", "connections"},
		menuAction{"Blueprints…", "", "blueprints"},
		menuAction{"Tracing…", "", "tracing"},
		menuAction{"Trash…", "", "trash"},
		menuAction{"", "", ""},
		menuAction{"Settings…", "CmdOrCtrl+,", "settings"},
	)
	menu.AddRole(application.WindowMenu)
	add(menu.AddSubmenu("Help"),
		menuAction{"Documentation", "", "docs"},
		menuAction{"Keyboard shortcuts", "", "shortcuts"},
		menuAction{"Report a problem…", "", "report"},
		menuAction{"", "", ""},
		menuAction{"Welcome", "", "welcome"},
		menuAction{"Usage reporting…", "", "telemetry"},
		menuAction{"", "", ""},
		menuAction{"About Flowi", "", "about"},
	)
	return menu
}

// addEditMenu adds the Edit menu. Off the Mac it is built here, not taken
// from the EditMenu role: that role's Delete item has Backspace as its
// shortcut, so the menu took the key and typing Backspace in a text field
// deleted nothing unless something was selected.
func addEditMenu(menu *application.Menu) {
	if runtime.GOOS == "darwin" {
		menu.AddRole(application.EditMenu)
		return
	}
	edit := menu.AddSubmenu("Edit")
	for _, role := range editRoles() {
		edit.AddRole(role)
	}
}

// editRoles are the Edit menu's items off the Mac: everything the standard
// menu has but Delete.
func editRoles() []application.Role {
	return []application.Role{application.Undo, application.Redo, application.Cut, application.Copy, application.Paste, application.SelectAll}
}
