//go:build boilerplate_e2e

package project

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

//go:embed testdata/msk_staging_test.go
var mskStagingProbe []byte

func TestSmokeMSKStaging(t *testing.T) {
	if os.Getenv("MSK_STAGING_SMOKE") != "1" {
		t.Skip("enable the staging smoke test with make smoke-msk-staging")
	}
	for _, name := range []string{"MSK_STAGING_BROKERS", "MSK_STAGING_TOPIC", "MSK_STAGING_ROLE_ARN"} {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			t.Fatalf("%s is required", name)
		}
	}
	t.Setenv("GOWORK", "off")
	project := filepath.Join(t.TempDir(), "msk-staging")
	smokeOK(t, newProject(testPins, project, templateModule, []string{"consumer"}, exampleNone, DatabaseNone), "generate staging smoke project")
	probe := filepath.Join(project, "internal", "security", "msk_staging_test.go")
	smokeOK(t, os.WriteFile(probe, mskStagingProbe, 0o600), "install the staging smoke test")
	buildSmokeCommand(t, t.Context(), project, "go", "test", "-run", "^TestMSKStagingReconnect$", "-count=1", "-timeout=3m", "-v", "./internal/security")
}
