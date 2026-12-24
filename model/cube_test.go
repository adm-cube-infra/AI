package model

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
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

func TestCubePrimaryDatabaseIdentity(t *testing.T) {
	const id = "10000000-0000-4000-8000-000000000001"
	const other = "10000000-0000-4000-8000-000000000002"
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")))
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	for _, key := range []string{"CUBE_INTERNAL_DOMAIN", "CUBE_EXTERNAL_DOMAIN", "CUBE_SLO_TOKEN", "CUBE_INSTANCE_UUID", "CUBE_INSTANCE_KEY", "CUBE_ADOPT_INSTANCE_UUID"} {
		t.Setenv(key, "")
	}
	require.NoError(t, checkCubeInstance(db))
	require.False(t, db.Migrator().HasTable(&cubeInstance{}))

	t.Setenv("CUBE_INTERNAL_DOMAIN", "site.invalid")
	require.Error(t, checkCubeInstance(db))
	t.Setenv("CUBE_INSTANCE_UUID", id)
	require.Error(t, checkCubeInstance(db))
	t.Setenv("CUBE_INSTANCE_KEY", strings.Repeat("ab", 32))
	require.NoError(t, checkCubeInstance(db))
	require.NoError(t, checkCubeInstance(db))

	t.Setenv("CUBE_INSTANCE_UUID", other)
	t.Setenv("CUBE_ADOPT_INSTANCE_UUID", other)
	require.Error(t, checkCubeInstance(db))
	t.Setenv("CUBE_INSTANCE_UUID", id)
	t.Setenv("CUBE_ADOPT_INSTANCE_UUID", "")
	t.Setenv("CUBE_INSTANCE_KEY", strings.Repeat("cd", 32))
	require.Error(t, checkCubeInstance(db))
	t.Setenv("CUBE_INSTANCE_KEY", strings.Repeat("ab", 32))
	require.NoError(t, checkCubeInstance(db))
	t.Setenv("CUBE_INTERNAL_DOMAIN", "")
	t.Setenv("CUBE_INSTANCE_KEY", "")
	t.Setenv("CUBE_INSTANCE_UUID", "")
	require.Error(t, checkCubeInstance(db))

	t.Setenv("CUBE_INTERNAL_DOMAIN", "site.invalid")
	t.Setenv("CUBE_INSTANCE_UUID", id)
	t.Setenv("CUBE_INSTANCE_KEY", strings.Repeat("ab", 32))
	require.NoError(t, db.Delete(&cubeInstance{}, 1).Error)
	require.Error(t, checkCubeInstance(db))
	require.NoError(t, db.Migrator().DropTable(&cubeInstance{}))
	require.NoError(t, db.AutoMigrate(&User{}, &Option{}))
	require.Error(t, checkCubeInstance(db))
	t.Setenv("CUBE_ADOPT_INSTANCE_UUID", other)
	require.Error(t, checkCubeInstance(db))
	t.Setenv("CUBE_ADOPT_INSTANCE_UUID", id)
	require.NoError(t, checkCubeInstance(db))
	t.Setenv("CUBE_ADOPT_INSTANCE_UUID", "")
	require.NoError(t, checkCubeInstance(db))
}
