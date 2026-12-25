package app

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestG20HandleBeforeClose(t *testing.T) {
	h := newTestHarness(t, nil)
	svc := h.svc

	// Clean state never opens dialog or blocks close.
	called := false
	block := HandleBeforeClose(context.Background(), svc, func(_, _, _, _ string) (string, error) {
		called = true
		return "", nil
	})
	if block || called {
		t.Fatalf("expected clean close allowed without dialog, block=%v called=%v", block, called)
	}

	// Dirty state in Spanish: Stay blocks close, Exit allows close, dialog error allows close.
	svc.locale = "es"
	svc.SetUnsavedChanges(true)

	var gotTitle, gotMsg, gotExit, gotStay string
	block = HandleBeforeClose(context.Background(), svc, func(title, message, exitBtn, stayBtn string) (string, error) {
		gotTitle, gotMsg, gotExit, gotStay = title, message, exitBtn, stayBtn
		return stayBtn, nil
	})
	if !block {
		t.Fatal("expected Stay button to prevent window close")
	}
	if !strings.Contains(strings.ToLower(gotTitle), "cambios") || gotMsg == "" || gotExit == "" || gotStay == "" {
		t.Fatalf("unexpected ES dialog strings: title=%q msg=%q exit=%q stay=%q", gotTitle, gotMsg, gotExit, gotStay)
	}

	block = HandleBeforeClose(context.Background(), svc, func(_, _, exitBtn, _ string) (string, error) {
		return exitBtn, nil
	})
	if block {
		t.Fatal("expected Exit button to allow window close")
	}

	block = HandleBeforeClose(context.Background(), svc, func(_, _, _, _ string) (string, error) {
		return "", errors.New("dialog unavailable")
	})
	if block {
		t.Fatal("expected dialog error to fail open and allow window close")
	}

	// English locale check.
	svc.locale = "en"
	var enTitle string
	_ = HandleBeforeClose(context.Background(), svc, func(title, _, exitBtn, _ string) (string, error) {
		enTitle = title
		return exitBtn, nil
	})
	if !strings.Contains(strings.ToLower(enTitle), "unsaved") {
		t.Fatalf("expected EN dialog title, got %q", enTitle)
	}

	// Clearing unsaved flag allows immediate close.
	svc.SetUnsavedChanges(false)
	called = false
	block = HandleBeforeClose(context.Background(), svc, func(_, _, _, _ string) (string, error) {
		called = true
		return "", nil
	})
	if block || called {
		t.Fatalf("expected close allowed after clearing flag, block=%v called=%v", block, called)
	}
}
