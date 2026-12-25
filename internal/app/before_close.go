package app

import "context"

// SetUnsavedChanges records whether the frontend currently holds unsaved edits (e.g. Logbook notes)
// so native window closing can prompt before discarding them.
func (s *Service) SetUnsavedChanges(dirty bool) {
	if s == nil {
		return
	}
	s.hasUnsavedChanges.Store(dirty)
}

// HandleBeforeClose prompts via confirmDialog only when unsaved edits are active.
// Returning true cancels close; dialog errors always fail open so the user can exit.
func HandleBeforeClose(_ context.Context, svc *Service, confirmDialog func(title, message, exitBtn, stayBtn string) (string, error)) bool {
	if svc == nil || !svc.hasUnsavedChanges.Load() || confirmDialog == nil {
		return false
	}
	loc := svc.currentLocale()
	title := msg(loc, "before_close.title")
	message := msg(loc, "before_close.message")
	exitBtn := msg(loc, "before_close.exit_btn")
	stayBtn := msg(loc, "before_close.stay_btn")
	chosen, err := confirmDialog(title, message, exitBtn, stayBtn)
	if err != nil {
		return false
	}
	return chosen == stayBtn
}
