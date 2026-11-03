package web

import "net/http"

// The Android app reaches the Hermes chat under /api/android/v1/hermes/, which is the same handler as /api/hermes/.
// The administrator rule for /api/hermes is checked on the original path before the device is known, so a forwarded
// request has to be checked here: Hermes can act on this server, so a paired device of an ordinary account is refused.
func (m *multiServer) androidHermes(w http.ResponseWriter, r *http.Request) {
	if m.accounts != nil {
		identity, ok := identityFromRequest(r)
		if !ok || !identity.Administrator() {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Administrator access is required"})
			return
		}
	}
	forwardAndroidPath(r, "/api/android/v1/hermes", "/api/hermes", m.apiHermes, w)
}
