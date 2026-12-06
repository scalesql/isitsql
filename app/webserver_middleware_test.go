package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTopFolder(t *testing.T) {
	assert := assert.New(t)
	type test struct {
		got  string
		want string
	}
	tests := []test{
		{"", ""},
		{"/", ""},
		{"/about", "about"},
		{"//about", "about"},
		{"/about/values", "about"},
		{"/metrics/isitsql", "metrics"},
		{"/api/cpu/d40-sql2022", "api"},
		{"/static/js/isitsql-charting-1.0.js", "static"},
	}
	for _, tc := range tests {
		top := topfolder(tc.got)
		assert.Equal(tc.want, top)
	}
}

func TestCrossOriginProtection(t *testing.T) {
	assert := assert.New(t)
	reached := false
	h := crossOriginProtection(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	}))

	type test struct {
		name    string
		method  string
		headers map[string]string
		want    int
	}
	tests := []test{
		// a browser on HTTPS or localhost sends Sec-Fetch-Site
		{"same-origin post", "POST", map[string]string{"Sec-Fetch-Site": "same-origin"}, 200},
		{"typed url post", "POST", map[string]string{"Sec-Fetch-Site": "none"}, 200},
		{"cross-site post", "POST", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"same-site other host post", "POST", map[string]string{"Sec-Fetch-Site": "same-site"}, 403},
		// a browser on plain HTTP sends only Origin
		{"origin matches host", "POST", map[string]string{"Origin": "http://isitsql.example.com:8143"}, 200},
		{"origin is another site", "POST", map[string]string{"Origin": "http://evil.example.org"}, 403},
		{"origin is null", "POST", map[string]string{"Origin": "null"}, 403},
		// not a browser
		{"curl post", "POST", nil, 200},
		// reads are never blocked
		{"cross-site get", "GET", map[string]string{"Sec-Fetch-Site": "cross-site"}, 200},
		{"cross-site delete", "DELETE", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
	}
	for _, tc := range tests {
		reached = false
		req := httptest.NewRequest(tc.method, "http://isitsql.example.com:8143/settings", nil)
		for k, v := range tc.headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		assert.Equal(tc.want, rec.Code, tc.name)
		assert.Equal(tc.want == 200, reached, tc.name)
	}
}
