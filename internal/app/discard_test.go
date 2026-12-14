package app

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestCloseWithUnsavedChanges(t *testing.T) {
	a := fixture(t)
	tt := ui.NewTester(a.View, 1120, 780)
	closeRequested := func() bool {
		event := &mygo.CloseEvent{Window: &mygo.Window{}}
		a.onClose(event)
		tt.Frame()
		return event.DefaultPrevented()
	}
	if closeRequested() {
		t.Fatal("a clean window should close immediately")
	}
	editNumber(t, tt, a.T("Money"), "123456")
	if !closeRequested() || !tt.Focused(a.T("Cancel")) {
		t.Fatal("closing with a focused draft must prompt with Cancel focused")
	}
	tt.Key(0, ui.KeyEscape)
	if a.confirm || a.confirmAction != nil || a.Save.Money() != 123456 {
		t.Fatal("Escape must leave the edit intact and clear the close request")
	}
	if !closeRequested() {
		t.Fatal("closing with an applied but unsaved edit must still prompt")
	}
	if err := tt.Click(a.T("Cancel")); err != nil {
		t.Fatal(err)
	}
	if a.confirm || a.confirmAction != nil || !a.Session.Changed() {
		t.Fatal("canceling must preserve unsaved changes")
	}
}

func TestDiscardOnlyRunsOriginalActionOnce(t *testing.T) {
	a := fixture(t)
	tt := ui.NewTester(a.View, 1120, 780)
	editNumber(t, tt, a.T("Money"), "invalid")
	calls := 0
	if !a.confirmDiscard(func() { calls++ }) {
		t.Fatal("an invalid draft needs confirmation")
	}
	tt.Frame()
	event := &mygo.CloseEvent{Window: &mygo.Window{}}
	a.onClose(event)
	if !event.DefaultPrevented() {
		t.Fatal("a second close request bypassed the prompt")
	}
	if err := tt.Click(a.T("Discard")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if calls != 1 || a.confirm || a.confirmAction != nil {
		t.Fatal("discard must run the original action exactly once")
	}
}

func TestOpenWithUnsavedChangesDefaultsToCancel(t *testing.T) {
	a := fixture(t)
	tt := ui.NewTester(a.View, 1120, 780)
	editNumber(t, tt, a.T("Money"), "234567")
	current := a.Session
	a.openPath("another.sav")
	tt.Frame()
	if !a.confirm || !tt.Focused(a.T("Cancel")) {
		t.Fatal("opening another save should default to Cancel")
	}
	tt.Key(0, ui.KeyEnter)
	if a.confirm || a.confirmAction != nil || a.Session != current || a.Save.Money() != 234567 {
		t.Fatal("Enter should cancel opening another save and preserve the edit")
	}
}
