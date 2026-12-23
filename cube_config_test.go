package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

func TestCubeConfig(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.yaml")
	secret := filepath.Join(dir, "secret")
	old := *system_setting.GetOIDCSettings()
	t.Cleanup(func() { *system_setting.GetOIDCSettings() = old; os.Unsetenv("CUBE_CONFIG_TEST_TOKEN") })
	t.Setenv("PORT", "1234")
	if err := os.WriteFile(secret, []byte("fake\n"), 0600); err != nil {
		t.Fatal(err)
	}
	load := func(s string) error {
		if err := os.WriteFile(file, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		return loadCubeConfig(file)
	}
	for _, s := range []string{"unknown: true", "defaults: {requests_per_minute: 0}", "environment: {PORT: 0}", "environment: {PORT: 1, PORT: 2}", "defaults: {}\n---\n{}", "secret_files: {NO_SUCH_SECRET: /nonexistent/none}"} {
		if load(s) == nil {
			t.Fatal("accepted invalid configuration")
		}
	}
	if err := load("environment: {PORT: 4567}\nsecret_files: {CUBE_CONFIG_TEST_TOKEN: " + secret + "}\ndefaults:\n  oidc: {client_id: ai, client_secret_file: " + secret + ", base_url: https://id.example.org/application/o/}"); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("PORT") != "1234" || os.Getenv("CUBE_CONFIG_TEST_TOKEN") != "fake" || system_setting.GetOIDCSettings().TokenEndpoint != "https://id.example.org/application/o/token/" {
		t.Fatal("configuration precedence or endpoint failed")
	}
}

func TestCubeExampleConfig(t *testing.T) {
	// Run with a clean process so settings are never shared with other tests.
	if os.Getenv("CUBE_EXAMPLE_CHILD") == "1" {
		if err := loadCubeConfig("config.example.yaml"); err != nil {
			t.Fatal(err)
		}
		if common.PasswordRegisterEnabled || setting.ModelRequestRateLimitCount != 600 || !setting.ModelRequestRateLimitEnabled || common.SystemName != "Cube AI" || os.Getenv("CUBE_V1_ONLY_RATE_LIMIT") != "true" {
			t.Fatal("example not applied")
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestCubeExampleConfig$")
	cmd.Env = []string{"CUBE_EXAMPLE_CHILD=1"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
