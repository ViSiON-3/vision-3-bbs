package syncjs

import (
	"testing"

	"github.com/dop251/goja"
)

func TestTerminalFieldsKeepExplicitNoAndOmitUnknown(t *testing.T) {
	vm := goja.New()
	eng := &Engine{vm: vm, session: &SessionContext{TerminalFields: map[string]string{"TERM_JXL": "0", "TERM_NAME": "SyncTERM"}}}
	registerConsole(vm, eng)
	got, err := vm.RunString("var fields=console.v3_terminal; fields.TERM_NAME==='SyncTERM' && fields.TERM_JXL==='0' && fields.TERM_MOUSE===undefined")
	if err != nil || !got.ToBoolean() {
		t.Fatal(got, err)
	}
}
