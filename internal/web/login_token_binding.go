package web

import (
	"crypto/subtle"
	"net/http"
)

const loginTokenCookieName = "mochil_form"

// bindLoginToken ties a form token to the browser that was shown the form. The tokens used to be valid for anyone who
// held one: an attacker could fetch a token from /login, put it in a form on their own page, and submit it from the
// victim's browser with the attacker's credentials — signing the victim in as the attacker (login CSRF), or posting
// the first-run form for them. SameSite=Strict keeps the cookie off cross-site posts, so the token alone no longer
// works.
func bindLoginToken(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{Name: loginTokenCookieName, Value: token, Path: "/", HttpOnly: true, Secure: requestIsHTTPS(r), SameSite: http.SameSiteStrictMode, MaxAge: int(loginTokenLifetime.Seconds())})
}

// issueBoundLoginToken mints the token a fresh form is rendered with, and re-binds the one this browser already
// holds when it is still unspent. Rendering used to mint unconditionally: any second render of the same page — a
// prefetch, a reload, a restored tab — replaced the cookie while the form on screen kept the older token, and the
// sign-in died with "That sign-in page expired". Firefox loads the login document once more as an image, which is
// how a plain visit to /login bricked every Firefox sign-in.
func (a *sessionAuth) issueBoundLoginToken(w http.ResponseWriter, r *http.Request) (string, bool) {
	if cookie, err := r.Cookie(loginTokenCookieName); err == nil && a.loginTokenLive(cookie.Value) {
		bindLoginToken(w, r, cookie.Value)
		return cookie.Value, true
	}
	token, ok := randomToken(24)
	if !ok {
		return "", false
	}
	a.rememberLoginToken(token)
	bindLoginToken(w, r, token)
	return token, true
}

// consumeBoundLoginToken accepts a form token only from the browser it was issued to, and spends it either way.
func (a *sessionAuth) consumeBoundLoginToken(r *http.Request, token string) bool {
	valid := a.consumeLoginToken(token)
	cookie, err := r.Cookie(loginTokenCookieName)
	if err != nil || len(cookie.Value) != len(token) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(token)) == 1 && valid
}
