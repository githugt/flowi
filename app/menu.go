// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"runtime"
	"strings"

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
			item := m.Add(menuLabel(it.label))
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
	// The tools sit in five areas, named as the screens, the Linux menu and the command palette name them (screens.ts).
	workspace := menu.AddSubmenu("Workspace")
	add(workspace, menuAction{"Home", "", "home"}, menuAction{"", "", ""})
	add(workspace.AddSubmenu("Traffic"),
		menuAction{"Replayer…", "", "replayer"},
		menuAction{"Record…", "", "record"},
		menuAction{"Workbench…", "", "workbench"},
		menuAction{"Webhooks…", "", "webhooks"},
		menuAction{"Decoder…", "", "decoder"},
		menuAction{"HAR viewer…", "", "har"},
	)
	add(workspace.AddSubmenu("Automation"),
		menuAction{"Schedules…", "", "schedules"},
		menuAction{"Destinations…", "", "destinations"},
		menuAction{"Ledger…", "", "ledger"},
		menuAction{"Tracing…", "", "tracing"},
		menuAction{"", "", ""},
		menuAction{"Run in CI…", "", "run-in-ci"},
	)
	add(workspace.AddSubmenu("Library"),
		menuAction{"Import…", "CmdOrCtrl+I", "import"},
		menuAction{"Collections…", "", "collections"},
		menuAction{"Blueprints…", "", "blueprints"},
		menuAction{"Trash…", "", "trash"},
	)
	add(workspace.AddSubmenu("Environments"),
		menuAction{"Secrets…", "", "secrets"},
		menuAction{"Authentications…", "", "auths"},
		menuAction{"Connections…", "", "connections"},
		menuAction{"Database browser…", "", "database"},
		menuAction{"Manage environments…", "", "envmanage"},
		menuAction{"Compare environments…", "", "envcompare"},
	)
	add(workspace.AddSubmenu("Quality"),
		menuAction{"API coverage & contract…", "", "checks"},
		menuAction{"Compare…", "", "compare"},
		menuAction{"Security check…", "", "security"},
		menuAction{"Review changes…", "", "review-changes"},
	)
	add(workspace,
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

// menuLabel is a label as the menu shows it. Windows reads "&" as the mark of a mnemonic, so a literal one is doubled.
func menuLabel(label string) string {
	if runtime.GOOS == "windows" {
		return strings.ReplaceAll(label, "&", "&&")
	}
	return label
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
