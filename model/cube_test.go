package model

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCubeSessionScope(t *testing.T) {
	for _, key := range []string{"CUBE_INTERNAL_DOMAIN", "CUBE_EXTERNAL_DOMAIN", "CUBE_SLO_TOKEN"} {
		t.Setenv(key, "")
	}
	req := httptest.NewRequest("GET", "/", nil)
	require.True(t, CubeAllowed(req, 1))
	require.False(t, CubeAllowed(req, 0))
	session := &UserSession{LoginMethod: "oauth:oidc"}
	require.True(t, CubeWebSession(session, "check"))
	t.Setenv("CUBE_INTERNAL_DOMAIN", "example.invalid")
	require.True(t, CubeConfigured())
	require.False(t, CubeWebSession(session, "check"))
	require.True(t, CubeWebSession(&UserSession{LoginMethod: "password"}, "check"))
	session.CubeSession = "00000000-0000-4000-8000-000000000001"
	require.Equal(t, session.CubeSession, session.cacheEntry().session().CubeSession)
}

func TestCubeIdentityChangesRequireIAM(t *testing.T) {
	t.Setenv("CUBE_INTERNAL_DOMAIN", "example.test")
	for _, key := range []string{"oidc", "OIDC", " oidc "} {
		require.ErrorIs(t, (&User{}).ClearBinding(key), ErrAccountBindingChanged)
	}
	require.ErrorIs(t, UpdateUserBindColumnForSessionWithTx(nil, AuthSessionIdentity{}, "oidc_id", "someone"), ErrAccountBindingChanged)
}
