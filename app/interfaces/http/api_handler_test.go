package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/config"
	api "github.com/3a9f6a8896/kcaddy2/app/contract"
	httpapi "github.com/3a9f6a8896/kcaddy2/app/interfaces/http"
	"github.com/3a9f6a8896/kcaddy2/app/services/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	cfg, err := config.Parse(config.DefaultYAML())
	require.NoError(t, err)
	return httptest.NewServer(httpapi.New(cfg, zap.NewNop()).Handler())
}

func loginAccessToken(t *testing.T, baseURL, username string) string {
	t.Helper()
	loginBody := bytes.NewBufferString(`{"username":"` + username + `","password":"password"}`)
	loginResp, err := http.Post(baseURL+"/api/v1/auth/login", "application/json", loginBody)
	require.NoError(t, err)
	defer loginResp.Body.Close()
	require.Equal(t, http.StatusOK, loginResp.StatusCode)

	var login api.LoginResult
	require.NoError(t, json.NewDecoder(loginResp.Body).Decode(&login))
	require.NotNil(t, login.Session)
	return login.Session.AccessToken
}

func TestP0_LoginSuccess(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	body := bytes.NewBufferString(`{"username":"admin","password":"password"}`)
	resp, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", body)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var result api.LoginResult
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	assert.Equal(t, api.Authenticated, result.Status)
	require.NotNil(t, result.Session)
	assert.NotEmpty(t, result.Session.AccessToken)
}

func TestP0_LoginLocked(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	body := bytes.NewBufferString(`{"username":"locked","password":"password"}`)
	resp, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", body)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusLocked, resp.StatusCode)
}

func TestP0_LoginSecondFactor(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	body := bytes.NewBufferString(`{"username":"2fa","password":"password"}`)
	resp, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", body)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var result api.LoginResult
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	assert.Equal(t, api.SecondFactorRequired, result.Status)
	require.NotNil(t, result.Challenge)
}

func TestP0_GetMeRequiresAuth(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/me")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestP0_GetMeWithBearer(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	loginBody := bytes.NewBufferString(`{"username":"admin","password":"password"}`)
	loginResp, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", loginBody)
	require.NoError(t, err)
	defer loginResp.Body.Close()

	var login api.LoginResult
	require.NoError(t, json.NewDecoder(loginResp.Body).Decode(&login))
	require.NotNil(t, login.Session)

	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/me", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+login.Session.AccessToken)

	meResp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer meResp.Body.Close()
	require.Equal(t, http.StatusOK, meResp.StatusCode)

	var me api.MeResponse
	require.NoError(t, json.NewDecoder(meResp.Body).Decode(&me))
	assert.True(t, me.IsAdmin)
	assert.Equal(t, "admin", me.User.Alias)
}

func TestP0_RefreshRememberMeCookie(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	loginBody := bytes.NewBufferString(`{"username":"admin","password":"password","extend_30_days":true}`)
	loginResp, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", loginBody)
	require.NoError(t, err)
	defer loginResp.Body.Close()
	require.Equal(t, http.StatusOK, loginResp.StatusCode)

	var cookies []*http.Cookie
	for _, c := range loginResp.Cookies() {
		if c.Name == auth.RememberMeCookie {
			cookies = append(cookies, c)
		}
	}
	require.Len(t, cookies, 1)

	refreshReq, err := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/auth/refresh", nil)
	require.NoError(t, err)
	refreshReq.AddCookie(cookies[0])

	refreshResp, err := http.DefaultClient.Do(refreshReq)
	require.NoError(t, err)
	defer refreshResp.Body.Close()
	require.Equal(t, http.StatusOK, refreshResp.StatusCode)

	var session api.Session
	require.NoError(t, json.NewDecoder(refreshResp.Body).Decode(&session))
	assert.NotEmpty(t, session.AccessToken)
}

func TestP0_ProbesStayAtRoot(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	for _, path := range []string{"/healthz", "/readyz", "/livez"} {
		resp, err := http.Get(ts.URL + path)
		require.NoError(t, err)
		resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode, path)
	}
}

func TestProfileGetAuthorized(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	token := loginAccessToken(t, ts.URL, "admin")
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/profile", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var profile api.Profile
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&profile))
	assert.Equal(t, "admin", profile.Alias)
}

func TestProfileChangePasswordUpdatesLogin(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	token := loginAccessToken(t, ts.URL, "admin")
	changeBody := bytes.NewBufferString(`{"current_password":"password","new_password":"newpass123"}`)
	changeReq, err := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/profile/password", changeBody)
	require.NoError(t, err)
	changeReq.Header.Set("Authorization", "Bearer "+token)
	changeReq.Header.Set("Content-Type", "application/json")

	changeResp, err := http.DefaultClient.Do(changeReq)
	require.NoError(t, err)
	defer changeResp.Body.Close()
	require.Equal(t, http.StatusOK, changeResp.StatusCode)

	oldLogin := bytes.NewBufferString(`{"username":"admin","password":"password"}`)
	oldResp, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", oldLogin)
	require.NoError(t, err)
	oldResp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, oldResp.StatusCode)

	newLogin := bytes.NewBufferString(`{"username":"admin","password":"newpass123"}`)
	newResp, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", newLogin)
	require.NoError(t, err)
	defer newResp.Body.Close()
	require.Equal(t, http.StatusOK, newResp.StatusCode)
}

func TestRequireAdminForbidden(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	token := loginAccessToken(t, ts.URL, "analyst")
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/admin/users", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusForbidden, resp.StatusCode)

	var apiErr api.Error
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&apiErr))
	assert.Equal(t, "forbidden", apiErr.Error.Code)
}

func TestAdminListUsersSuccess(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	token := loginAccessToken(t, ts.URL, "admin")
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/admin/users", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var list api.UserList
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&list))
	assert.NotEmpty(t, list.Data)
}
