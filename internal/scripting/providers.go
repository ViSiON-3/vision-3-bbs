package scripting

import (
	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/session"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// Providers holds optional manager references for V3 script API access.
// These are nil for Phase 1 (console-only) scripts and populated as
// later phases add user, message, and file bindings.
type Providers struct {
	UserMgr         *user.UserMgr
	CurrentUser     *user.User // live pointer to current session's user
	MessageMgr      *message.MessageManager
	FileMgr         *file.FileManager
	SessionRegistry *session.SessionRegistry
	// CanDownload reports whether the caller may download from an area,
	// by its download ACS. v3.file.read, members, readMember and mark need
	// it; nil means no area is readable or markable.
	CanDownload func(*file.FileArea) bool
	// CanList reports whether the caller may see an area and its files, by
	// its list ACS. v3.file.areas, area, list, count, search and totalCount
	// leave out the areas it refuses; nil means no area is visible.
	CanList func(*file.FileArea) bool
	// CanRead reports whether the caller may read a message area.
	// v3.message.areas, area, count, get, newCount and totalCount leave out
	// the areas it refuses; nil means no area is visible.
	CanRead func(*message.MessageArea) bool
	// CanPost reports whether the caller may post in a message area, or send
	// a private message in it. v3.message.post and postPrivate need it; nil
	// means no area takes posts.
	CanPost func(a *message.MessageArea, private bool) bool
}
