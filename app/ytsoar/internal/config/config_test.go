package config_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMakeMigrate(t *testing.T) {
	makefile, err := os.ReadFile("../../Makefile")
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Makefile"), makefile, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".env"), []byte("DB_HOST=from-file\n"), 0o644))

	dryRun := func(t *testing.T, env ...string) string {
		cmd := exec.Command("make", "-n", "migrate")
		cmd.Dir = dir
		cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, env...)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return string(out)
	}

	t.Run("uses .env when the environment has no database", func(t *testing.T) {
		assert.Contains(t, dryRun(t), "@from-file:")
	})

	t.Run("keeps the database of the environment", func(t *testing.T) {
		assert.Contains(t, dryRun(t, "DB_HOST=from-env"), "@from-env:")
	})
}
