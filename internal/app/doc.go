// Package app is Vessel's desktop application layer.
//
// It owns the MyGo window, view state, user actions, themes, tray and the
// business backend behind Vessel's MCP tools. Runtime rules and machine
// orchestration live in vessel/internal/core, and the MCP wire protocol
// lives in vessel/internal/mcp; this package adapts both to the desktop UI.
//
// The repository root main package is intentionally a thin entrypoint that
// only calls Run.
package app
