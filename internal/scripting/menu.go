package scripting

import (
	"github.com/ViSiON-3/vision-3-bbs/internal/jsutil"
	"github.com/dop251/goja"
)

// MenuItem is one command of a menu a script draws (ScriptConfig.Menu), as
// the script reads it from v3.menu.items.
type MenuItem struct {
	Key      string // the first of the command's keys, as typed to choose it
	Label    string // the command's LABEL, or its node activity without one
	Activity string // the command's node activity; may be ""
}

// MenuCommand is caller input for normal menu dispatch, even when the
// text also names a prompt instruction such as LOGOFF.
type MenuCommand string

// registerMenu creates v3.menu for a script that draws a menu: items, an
// array of {key, label, activity} in menu order. It is not registered for
// any other script.
func registerMenu(v3 *goja.Object, eng *Engine) {
	vm := eng.vm
	items := make([]any, len(eng.cfg.Menu))
	for i, it := range eng.cfg.Menu {
		o := vm.NewObject()
		jsutil.Set(o, "key", it.Key)
		jsutil.Set(o, "label", it.Label)
		jsutil.Set(o, "activity", it.Activity)
		items[i] = o
	}
	obj := vm.NewObject()
	jsutil.Set(obj, "items", vm.NewArray(items...))
	jsutil.Set(obj, "command", func(call goja.FunctionCall) goja.Value {
		line, ok := call.Argument(0).Export().(string)
		if !ok {
			panic(vm.NewTypeError("v3.menu.command expects a string"))
		}
		eng.answer, eng.answered = MenuCommand(line), true
		return goja.Undefined()
	})
	jsutil.Set(v3, "menu", obj)
}
