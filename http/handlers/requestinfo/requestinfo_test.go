package requestinfo_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/weeb-vip/anime-api/http/handlers/requestinfo"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// infoFor runs a request with the given headers through the handler and
// returns the RequestInfo it put on the context.
func infoFor(t *testing.T, headers map[string]string) requestinfo.RequestInfo {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/graphql", nil)
	for k, v := range headers {
		req.Header.Add(k, v)
	}
	var info requestinfo.RequestInfo
	called := false
	requestinfo.Handler()(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		info = requestinfo.FromContext(r.Context())
		called = true
	})).ServeHTTP(httptest.NewRecorder(), req)
	require.True(t, called, "handler did not reach the wrapped handler")
	return info
}

func TestFromContextPanicsWithoutHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/graphql", nil)
	assert.PanicsWithValue(t, "handlers not set correctly", func() {
		requestinfo.FromContext(req.Context())
	})
}

func TestHandlerReadsIdentityHeaders(t *testing.T) {
	info := infoFor(t, map[string]string{
		"x-user-agent":    "user_agent",
		"x-remote-ip":     "192.168.1.1",
		"x-user-id":       "user_something",
		"x-token-purpose": "purpose",
		"x-raw-token":     "raw-token",
	})
	assert.Equal(t, "user_agent", *info.UserAgent)
	assert.Equal(t, "192.168.1.1", *info.RemoteIP)
	assert.Equal(t, "user_something", *info.UserID)
	assert.Equal(t, "purpose", *info.Purpose)
	assert.Equal(t, "raw-token", *info.RawToken)
	assert.Equal(t, requestinfo.UserTypeUser, *info.UserType)
}

func TestHandlerUserType(t *testing.T) {
	guest := requestinfo.UserTypeGuest
	cases := []struct {
		name   string
		userID string
		want   *requestinfo.UserType
	}{
		{"guest id", "guest_something", &guest},
		{"no user", "", nil},
		{"unknown id type", "session_something", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			headers := map[string]string{}
			if tc.userID != "" {
				headers["x-user-id"] = tc.userID
			}
			assert.Equal(t, tc.want, infoFor(t, headers).UserType)
		})
	}
}

func TestHandlerParsesRoles(t *testing.T) {
	cases := []struct {
		name   string
		header string
		want   []string
	}{
		{"missing header", "", nil},
		{"single role", "admin", []string{"admin"}},
		{"several roles", "admin,moderator", []string{"admin", "moderator"}},
		{"spaces and case", " Admin , MODERATOR ", []string{"admin", "moderator"}},
		{"empty entries dropped", ",admin,, ,", []string{"admin"}},
		{"only separators", " , ,", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			headers := map[string]string{}
			if tc.header != "" {
				headers["x-user-roles"] = tc.header
			}
			assert.Equal(t, tc.want, infoFor(t, headers).Roles)
		})
	}
}

func TestRequestInfo_HasRole(t *testing.T) {
	info := requestinfo.RequestInfo{Roles: []string{"admin", "moderator"}}

	assert.True(t, info.HasRole("admin"))
	assert.True(t, info.HasRole(" Admin "))
	assert.True(t, info.HasRole("MODERATOR"))
	assert.False(t, info.HasRole("owner"))
	assert.False(t, info.HasRole(""))
	assert.False(t, requestinfo.RequestInfo{}.HasRole("admin"))
}
