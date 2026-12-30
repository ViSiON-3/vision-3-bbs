package menu

import (
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
)

// v3ScriptCanDownload is the CanDownload a v3_script door gives its script:
// whether the caller may download from area a. DOWNLOADFILE checks only the
// area's download ACS, because the caller passed its list ACS to choose the
// area; a script can name any area by its ID, so both are checked here, or
// a script could read and queue files from an area hidden from the caller.
func v3ScriptCanDownload(ctx *DoorCtx) func(*file.FileArea) bool {
	return func(a *file.FileArea) bool {
		u := ctx.CurrentUser
		return u != nil &&
			checkACS(a.ACSList, u, ctx.Session, ctx.Terminal, ctx.SessionStartTime) &&
			(a.ACSDownload == "" || checkACS(a.ACSDownload, u, ctx.Session, ctx.Terminal, ctx.SessionStartTime))
	}
}

// v3ScriptCanList is the CanList a v3_script door gives its script: whether
// the caller may see area a and its files, by the area's list ACS, as the
// file area menus check it.
func v3ScriptCanList(ctx *DoorCtx) func(*file.FileArea) bool {
	return func(a *file.FileArea) bool {
		u := ctx.CurrentUser
		return u != nil && checkACS(a.ACSList, u, ctx.Session, ctx.Terminal, ctx.SessionStartTime)
	}
}

// v3ScriptCanRead is the CanRead a v3_script door gives its script: whether
// the caller may read message area a, by its read ACS, as the message menus
// check it. PRIVMAIL is open to everyone, as the mail commands open it: a
// caller sees only their own mail in it. A door with AllMessageAreas set reads
// every area.
func v3ScriptCanRead(ctx *DoorCtx) func(*message.MessageArea) bool {
	return func(a *message.MessageArea) bool {
		return ctx.Config.AllMessageAreas || isMailbox(a) || v3ScriptPasses(ctx, a.ACSRead)
	}
}

// v3ScriptCanPost is the CanPost a v3_script door gives its script: whether
// the caller may post in message area a, by its write ACS, as COMPOSEMSG
// checks it. SENDPRIVMAIL checks none, so neither does private mail in
// PRIVMAIL. A door with AllMessageAreas set posts in every area.
func v3ScriptCanPost(ctx *DoorCtx) func(*message.MessageArea, bool) bool {
	return func(a *message.MessageArea, private bool) bool {
		return ctx.Config.AllMessageAreas || private && isMailbox(a) || v3ScriptPasses(ctx, a.ACSWrite)
	}
}

// v3ScriptPasses reports whether the door's caller passes acs.
func v3ScriptPasses(ctx *DoorCtx, acs string) bool {
	u := ctx.CurrentUser
	return u != nil && checkACS(acs, u, ctx.Session, ctx.Terminal, ctx.SessionStartTime)
}

// isMailbox reports whether a is the area private mail is kept in.
func isMailbox(a *message.MessageArea) bool { return strings.EqualFold(a.Tag, "PRIVMAIL") }
