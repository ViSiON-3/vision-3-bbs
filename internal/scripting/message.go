package scripting

import (
	"fmt"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/jam"
	"github.com/ViSiON-3/vision-3-bbs/internal/jsutil"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/dop251/goja"
)

// registerMessage creates the v3.message object for message area access. Only
// the areas the caller may read (Providers.CanRead) are seen, and only those
// they may post in (Providers.CanPost) take posts.
func registerMessage(v3 *goja.Object, eng *Engine) {
	vm := eng.vm
	obj := vm.NewObject()
	mgr := eng.providers.MessageMgr

	// areas() — the message areas the caller may read [{id, tag, name, description, type}].
	jsutil.Set(obj, "areas", func(call goja.FunctionCall) goja.Value {
		arr := vm.NewArray()
		i := 0
		for _, a := range mgr.ListAreas() {
			if eng.canRead(a) {
				jsutil.Set(arr, itoa(i), messageAreaToJS(vm, a))
				i++
			}
		}
		return arr
	})

	// area(tag) — get a single area by tag, returns object or null.
	jsutil.Set(obj, "area", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return goja.Null()
		}
		tag := call.Arguments[0].String()
		a, found := mgr.GetAreaByTag(tag)
		if !found || !eng.canRead(a) {
			return goja.Null()
		}
		return messageAreaToJS(vm, a)
	})

	// count(areaID) — message count in an area.
	jsutil.Set(obj, "count", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return vm.ToValue(0)
		}
		areaID := int(call.Arguments[0].ToInteger())
		if !eng.canReadID(areaID) {
			return vm.ToValue(0)
		}
		count, err := mgr.GetMessageCountForArea(areaID)
		if err != nil {
			return vm.ToValue(0)
		}
		return vm.ToValue(count)
	})

	// get(areaID, msgNum) — get a message, returns object or null (also null
	// for another user's private message).
	jsutil.Set(obj, "get", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 2 {
			return goja.Null()
		}
		areaID := int(call.Arguments[0].ToInteger())
		msgNum := int(call.Arguments[1].ToInteger())
		if !eng.canReadID(areaID) {
			return goja.Null()
		}
		msg, err := mgr.GetMessage(areaID, msgNum)
		if err != nil {
			return goja.Null()
		}
		// Scripts run as the caller, so they see what the caller could read
		// in the message reader: another user's private mail is absent.
		if !msg.VisibleTo(eng.session.UserHandle, eng.session.UserID) {
			return goja.Null()
		}
		return displayMessageToJS(vm, msg)
	})

	// newCount(areaID) — count of unread messages for current user.
	jsutil.Set(obj, "newCount", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			return vm.ToValue(0)
		}
		areaID := int(call.Arguments[0].ToInteger())
		if !eng.canReadID(areaID) {
			return vm.ToValue(0)
		}
		count, err := mgr.GetNewMessageCount(areaID, eng.session.UserHandle)
		if err != nil {
			return vm.ToValue(0)
		}
		return vm.ToValue(count)
	})

	// post(areaID, {to, subject, body}) — post a message to an area.
	jsutil.Set(obj, "post", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 2 {
			panic(vm.NewGoError(errMissingArgs("post", "areaID, {to, subject, body}")))
		}
		areaID := int(call.Arguments[0].ToInteger())
		opts := call.Arguments[1].ToObject(vm)
		to := jsString(opts, "to", "All")
		subject := jsString(opts, "subject", "")
		body := jsString(opts, "body", "")
		replyTo := jsString(opts, "replyTo", "")
		if err := checkPost("v3.message.post", to, subject, body, isNetmailArea(mgr, areaID)); err != nil {
			panic(vm.NewGoError(err))
		}
		if err := eng.checkCanPost("v3.message.post", areaID, false); err != nil {
			panic(vm.NewGoError(err))
		}

		// Signed as the message reader signs a post: the real name where the
		// area requires one. A missing area is left for AddMessage to report.
		from := eng.session.UserHandle
		if area, ok := mgr.GetAreaByID(areaID); ok {
			from = area.PostingName(eng.session.UserHandle, eng.session.UserRealName)
		}
		// The account is recorded with the post (#1048), and its handle
		// when it is signed with the real name.
		msgNum, err := mgr.Post(areaID, from, to, subject, body, message.PostOptions{
			ReplyToMsgID: replyTo, SenderHandle: eng.session.UserHandle, SenderID: eng.session.UserID,
		})
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(msgNum)
	})

	// postPrivate(areaID, {to, subject, body}) — post a private message.
	jsutil.Set(obj, "postPrivate", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 2 {
			panic(vm.NewGoError(errMissingArgs("postPrivate", "areaID, {to, subject, body}")))
		}
		areaID := int(call.Arguments[0].ToInteger())
		opts := call.Arguments[1].ToObject(vm)
		to := jsString(opts, "to", "")
		if to == "" {
			panic(vm.NewGoError(fmt.Errorf("postPrivate: missing required 'to' recipient")))
		}
		subject := jsString(opts, "subject", "")
		body := jsString(opts, "body", "")
		replyTo := jsString(opts, "replyTo", "")
		if err := checkPost("v3.message.postPrivate", to, subject, body, isNetmailArea(mgr, areaID)); err != nil {
			panic(vm.NewGoError(err))
		}
		if err := eng.checkCanPost("v3.message.postPrivate", areaID, true); err != nil {
			panic(vm.NewGoError(err))
		}

		to, toID, err := privateRecipient(mgr, eng.providers.UserMgr, areaID, to)
		if err != nil {
			panic(vm.NewGoError(err))
		}

		msgNum, err := mgr.Post(areaID, eng.session.UserHandle, to, subject, body, message.PostOptions{
			Private: true, ReplyToMsgID: replyTo, SenderID: eng.session.UserID, RecipientID: toID,
		})
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(msgNum)
	})

	// totalCount() — total messages across the areas the caller may read.
	jsutil.Set(obj, "totalCount", func(call goja.FunctionCall) goja.Value {
		total := 0
		for _, a := range mgr.ListAreas() {
			if !eng.canRead(a) {
				continue
			}
			if n, err := mgr.GetMessageCountForArea(a.ID); err == nil {
				total += n
			}
		}
		return vm.ToValue(total)
	})

	jsutil.Set(v3, "message", obj)
}

// canRead reports whether the caller may read area a (Providers.CanRead).
func (eng *Engine) canRead(a *message.MessageArea) bool {
	can := eng.providers.CanRead
	return can != nil && can(a)
}

// canReadID is canRead for an area named by its ID; an unknown area is not
// readable.
func (eng *Engine) canReadID(id int) bool {
	a, ok := eng.providers.MessageMgr.GetAreaByID(id)
	return ok && eng.canRead(a)
}

// checkCanPost returns why call may not post in the area numbered id
// (Providers.CanPost), nil when it may. A missing area is left for the post
// to report.
func (eng *Engine) checkCanPost(call string, id int, private bool) error {
	a, ok := eng.providers.MessageMgr.GetAreaByID(id)
	if !ok {
		return nil
	}
	if can := eng.providers.CanPost; can == nil || !can(a, private) {
		return fmt.Errorf("%s: the caller may not post in area %d (%s)", call, id, a.Tag)
	}
	return nil
}

// privateRecipient returns the To a script's private message to areaID is
// stored with. Outside netmail, private mail is read only by the account
// whose handle is on it (message.DisplayMessage.VisibleTo), so to must name
// an existing, non-deleted account (its handle, its real name if no other
// account shares it, or "Sysop"), and that account's handle is returned.
// Netmail goes by name and FTN address, so to is returned as given.
func privateRecipient(mgr *message.MessageManager, um *user.UserMgr, areaID int, to string) (string, int, error) {
	area, ok := mgr.GetAreaByID(areaID)
	if !ok {
		return "", 0, fmt.Errorf("postPrivate: area %d: %w", areaID, message.ErrAreaNotFound)
	}
	if jam.DetermineMessageType(area.AreaType, area.EchoTag).IsNetmail() {
		return to, 0, nil
	}
	if um == nil {
		return "", 0, fmt.Errorf("postPrivate: no user base to check recipient %q against", to)
	}
	u, ok := um.ResolveRecipient(to)
	if !ok {
		return "", 0, fmt.Errorf("postPrivate: recipient %q is not a user of this BBS (or matches more than one)", to)
	}
	return u.Handle, u.ID, nil
}

func messageAreaToJS(vm *goja.Runtime, a *message.MessageArea) goja.Value {
	obj := vm.NewObject()
	jsutil.Set(obj, "id", a.ID)
	jsutil.Set(obj, "tag", a.Tag)
	jsutil.Set(obj, "name", a.Name)
	jsutil.Set(obj, "description", a.Description)
	jsutil.Set(obj, "type", a.AreaType)
	jsutil.Set(obj, "echoTag", a.EchoTag)
	jsutil.Set(obj, "conferenceID", a.ConferenceID)
	return obj
}

// displayMessageToJS converts a message for v3.message.get.
//
// body is the message as stored, escape sequences and all, for a script that
// keeps, reposts or exports it. text is the same body decoded to UTF-8 by its
// charset with every escape sequence and control character taken out
// (ansi.PlainText), for a script that prints it: printed raw, body could clear
// the caller's screen or move the cursor.
func displayMessageToJS(vm *goja.Runtime, msg *message.DisplayMessage) goja.Value {
	obj := vm.NewObject()
	jsutil.Set(obj, "msgNum", msg.MsgNum)
	jsutil.Set(obj, "from", msg.From)
	jsutil.Set(obj, "to", msg.To)
	jsutil.Set(obj, "subject", msg.Subject)
	jsutil.Set(obj, "body", msg.Body)
	jsutil.Set(obj, "text", ansi.PlainText(ansi.DecodeBody(msg.Body, msg.Charset)))
	jsutil.Set(obj, "date", msg.DateTime.Unix())
	jsutil.Set(obj, "msgID", msg.MsgID)
	jsutil.Set(obj, "replyID", msg.ReplyID)
	jsutil.Set(obj, "replyToNum", msg.ReplyToNum)
	jsutil.Set(obj, "isPrivate", msg.IsPrivate)
	jsutil.Set(obj, "areaID", msg.AreaID)
	return obj
}

// checkPost returns a limitError when a message a script posts with call has
// a To, subject or body over its limit. In a netmail area a To of
// "name@zone:net/node" is split on export, so only the name counts; anywhere
// else the whole To goes into the packet and counts.
func checkPost(call, to, subject, body string, netmail bool) error {
	name := to
	if netmail {
		if n, addr := message.SplitNetmailTo(to); addr != "" {
			name = n
		}
	}
	if err := checkChars(call, "to", name, maxToChars); err != nil {
		return err
	}
	if err := checkChars(call, "subject", subject, maxSubjectChars); err != nil {
		return err
	}
	return checkBytes(call, "body", len(body), maxMessageBodyBytes)
}

// isNetmailArea reports whether areaID is a netmail area. A missing area is
// not: AddMessage reports it.
func isNetmailArea(mgr *message.MessageManager, areaID int) bool {
	area, ok := mgr.GetAreaByID(areaID)
	return ok && jam.DetermineMessageType(area.AreaType, area.EchoTag).IsNetmail()
}
