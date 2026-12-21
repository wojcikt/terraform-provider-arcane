package acctest

import (
	"os"
	"testing"
)

func TestAccProvider(t *testing.T) {
	if os.Getenv("TF_ACC") != "1" {
		t.Skip("set TF_ACC=1 to run acceptance tests")
	}
	keys := startStack(t)
	t.Run("credential", func(t *testing.T) { testGitCredentials(t, keys) })
	t.Run("repository", func(t *testing.T) { testGitRepositories(t, keys) })
	t.Run("gitops_sync", func(t *testing.T) { testGitOpsSync(t, keys) })
	t.Run("backup_s3_destination", testBackupS3Destination)
	t.Run("secret", testSecret)
}
