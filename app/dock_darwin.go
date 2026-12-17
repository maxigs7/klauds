package main

import "github.com/wailsapp/wails/v3/pkg/services/dock"

// showDockIcon and hideDockIcon make the app a regular one or a menu bar one. They wait for the main thread: never
// call them from it.
func showDockIcon() { dock.New().ShowAppIcon() }

func hideDockIcon() { dock.New().HideAppIcon() }
