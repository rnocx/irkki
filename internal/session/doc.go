// Package session is the toolkit-neutral connection layer of the desktop
// client. It owns the networks of a running client (direct IRC, soju and ZNC
// children, WeeChat Relay and Injected sessions), folds server events into
// core.State, and keeps the things a frontend should not have to rebuild:
// IRCv3 history and read markers, typing indicators, ignore rules, the local
// SQLite log, per-buffer flags and the saved buffer layout.
//
// It imports neither Gio nor Fyne. A frontend owns presentation only: it takes
// the Manager lock while it draws, and background goroutines reach shared state
// exclusively through Manager.Update.
package session
