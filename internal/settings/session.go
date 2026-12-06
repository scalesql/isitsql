package settings

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gorilla/securecookie"
	"github.com/gorilla/sessions"
	"github.com/pkg/errors"
)

var CookieSession = "isitsql-session"

// SessionMaxAge is how long an admin login lasts.  The browser drops the
// cookie after this and the server also rejects any cookie older than this.
var SessionMaxAge = 7 * 24 * time.Hour

// GetSession returns the session for the request.  A missing, expired or
// invalid cookie returns a new session, which is not logged in.
func GetSession(r *http.Request) (*sessions.Session, error) {
	sessionKey, err := DecryptString(os.Getenv("ISITSQL_SESSION_KEY"))
	if err != nil {
		return &sessions.Session{}, errors.Wrap(err, "settings.decryptstring")
	}

	var store = sessions.NewCookieStore(sessionKey)
	store.Options = &sessions.Options{
		Path: "/",
		// script in a page can't read the cookie
		HttpOnly: true,
		// the browser doesn't send the cookie with a form posted from another site
		SameSite: http.SameSiteLaxMode,
		// a Secure cookie is dropped by the browser over plain HTTP,
		// so only set it when the request came in over HTTPS
		Secure: isHTTPS(r),
	}
	// sets the cookie's lifetime and how old a cookie the server accepts
	store.MaxAge(int(SessionMaxAge.Seconds()))

	session, err := store.Get(r, CookieSession)
	if err != nil {
		// An expired or invalid cookie isn't an error.  The user just isn't
		// logged in.  store.Get returns a new session in that case.
		var scErr securecookie.Error
		if errors.As(err, &scErr) && scErr.IsDecode() && session != nil {
			return session, nil
		}
		return &sessions.Session{}, errors.Wrap(err, "store.get")
	}
	return session, nil
}

// isHTTPS is true if the request came in over HTTPS, either directly
// or through a proxy that sets X-Forwarded-Proto
func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}
