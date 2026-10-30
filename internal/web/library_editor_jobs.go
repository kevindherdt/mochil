package web

import "net/http"

// stopEditorJob answers DELETE on a long editor action (counting, the quality check, matching): it stops the
// library's job at once. Whatever was already done stays done, and the rest is left as it was. It reports whether it
// was handled, so the action's own handler can carry on for other methods.
func (m *multiServer) stopEditorJob(w http.ResponseWriter, r *http.Request, key func(library string) string) bool {
	if r.Method != http.MethodDelete {
		return false
	}
	lib, ok := m.editorLibrary(w, r.URL.Query().Get("library"))
	if !ok {
		return true
	}
	writeJSON(w, http.StatusOK, map[string]any{"stopped": m.backgroundJobs.Cancel(key(lib.ID))})
	return true
}
