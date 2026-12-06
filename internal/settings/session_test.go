package settings

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// useTestSessionKey sets a DPAPI encrypted session key for the test
func useTestSessionKey(t *testing.T) {
	t.Helper()
	key, err := newEncryptedSessionKey()
	require.NoError(t, err)
	t.Setenv("ISITSQL_SESSION_KEY", key)
}

// login saves an admin session and returns the cookie the browser would get
func login(t *testing.T, url string, headers map[string]string) *http.Cookie {
	t.Helper()
	req := httptest.NewRequest("POST", url, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	session, err := GetSession(req)
	require.NoError(t, err)
	require.True(t, session.IsNew)
	session.Values["admin"] = true
	rec := httptest.NewRecorder()
	require.NoError(t, session.Save(req, rec))
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	return cookies[0]
}

func TestSessionCookieAttributes(t *testing.T) {
	assert := assert.New(t)
	useTestSessionKey(t)

	c := login(t, "http://isitsql.example.com:8143/login", nil)
	assert.Equal(CookieSession, c.Name)
	assert.True(c.HttpOnly, "HttpOnly")
	assert.Equal(http.SameSiteLaxMode, c.SameSite, "SameSite")
	assert.Equal(7*24*60*60, c.MaxAge, "seven days")
	assert.Equal("/", c.Path)
	assert.False(c.Secure, "plain HTTP can't use a Secure cookie")

	c = login(t, "http://isitsql.example.com:8143/login", map[string]string{"X-Forwarded-Proto": "https"})
	assert.True(c.Secure, "HTTPS through a proxy")
}

func TestSessionRoundTrip(t *testing.T) {
	assert := assert.New(t)
	useTestSessionKey(t)
	c := login(t, "http://isitsql.example.com:8143/login", nil)

	req := httptest.NewRequest("GET", "http://isitsql.example.com:8143/settings", nil)
	req.AddCookie(c)
	session, err := GetSession(req)
	require.NoError(t, err)
	assert.False(session.IsNew)
	admin, _ := session.Values["admin"].(bool)
	assert.True(admin)
}

// A cookie that can't be read is not an error.  The user just isn't logged in.
func TestSessionBadCookie(t *testing.T) {
	assert := assert.New(t)
	useTestSessionKey(t)
	good := login(t, "http://isitsql.example.com:8143/login", nil)

	bad := []string{"garbage", "", good.Value[:len(good.Value)-4] + "AAAA"}
	for _, value := range bad {
		req := httptest.NewRequest("GET", "http://isitsql.example.com:8143/settings", nil)
		req.AddCookie(&http.Cookie{Name: CookieSession, Value: value})
		session, err := GetSession(req)
		require.NoError(t, err, value)
		assert.True(session.IsNew, value)
		admin, _ := session.Values["admin"].(bool)
		assert.False(admin, value)
	}

	// signed with a different key
	useTestSessionKey(t)
	req := httptest.NewRequest("GET", "http://isitsql.example.com:8143/settings", nil)
	req.AddCookie(good)
	session, err := GetSession(req)
	require.NoError(t, err)
	assert.True(session.IsNew)
}

// The server rejects a cookie older than SessionMaxAge even if the browser still sends it
func TestSessionExpires(t *testing.T) {
	assert := assert.New(t)
	useTestSessionKey(t)
	old := SessionMaxAge
	SessionMaxAge = time.Second
	defer func() { SessionMaxAge = old }()

	c := login(t, "http://isitsql.example.com:8143/login", nil)
	time.Sleep(2100 * time.Millisecond)

	req := httptest.NewRequest("GET", "http://isitsql.example.com:8143/settings", nil)
	req.AddCookie(c)
	session, err := GetSession(req)
	require.NoError(t, err)
	assert.True(session.IsNew, "expired cookie is a new session")
	admin, _ := session.Values["admin"].(bool)
	assert.False(admin)
}
