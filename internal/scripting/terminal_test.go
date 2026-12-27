package scripting

import (
	"testing"

	"github.com/dop251/goja"
)

func TestTerminalFieldsKeepExplicitNoAndOmitUnknown(t *testing.T) {
	vm := goja.New()
	eng := &Engine{vm: vm, session: &SessionContext{TerminalFields: map[string]string{"TERM_JXL": "0", "TERM_NAME": "SyncTERM"}}}
	v3 := vm.NewObject()
	if err := vm.Set("v3", v3); err != nil {
		t.Fatal(err)
	}
	registerSession(v3, eng)
	got, err := vm.RunString("var fields=v3.session.terminal; fields.TERM_NAME==='SyncTERM' && fields.TERM_JXL==='0' && fields.TERM_MOUSE===undefined")
	if err != nil || !got.ToBoolean() {
		t.Fatal(got, err)
	}
}
