package acctest

import (
	"os"
	"testing"
)

func TestAccGit(t *testing.T) {
	if os.Getenv("TF_ACC") != "1" {
		t.Skip("set TF_ACC=1 to run Git acceptance tests")
	}
	keys := startStack(t)
	t.Run("credential", func(t *testing.T) { testGitCredentials(t, keys) })
	t.Run("repository", func(t *testing.T) { testGitRepositories(t, keys) })
}
