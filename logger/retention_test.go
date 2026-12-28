package logger

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRuntimeLogRetention(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	write := func(name string, age int, content string) string {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0600))
		when := now.AddDate(0, 0, -age)
		require.NoError(t, os.Chtimes(path, when, when))
		return path
	}
	activePath := write("oneapi-20261228120000.log", 20, "abcd")
	active, err := os.Stat(activePath)
	require.NoError(t, err)
	expired := write("oneapi-20261223110000.log", 15, "1")
	oldest := write("oneapi-20261224110000.log", 14, "1234")
	newest := write("oneapi-20261222110000.log", 1, "1234")
	unrelated := []string{
		write("one-api.db", 100, "billing"),
		write("oneapi-audit.log", 100, "audit"),
		write("oneapi-20260230110000.log", 100, "invalid"),
	}
	link := filepath.Join(dir, "oneapi-20261225110000.log")
	require.NoError(t, os.Symlink(unrelated[0], link))
	sub := filepath.Join(dir, "oneapi-20261226110000.log")
	require.NoError(t, os.Mkdir(sub, 0700))
	alias := filepath.Join(t.TempDir(), "logs")
	require.NoError(t, os.Symlink(dir, alias))
	require.Error(t, pruneRuntimeLogs(alias, active, now, 14, 0))
	assert.FileExists(t, expired)

	require.NoError(t, pruneRuntimeLogs(dir, active, now, 14, 0))
	assert.NoFileExists(t, expired)
	assert.FileExists(t, oldest)
	require.NoError(t, pruneRuntimeLogs(dir, active, now, 0, 8))
	assert.NoFileExists(t, oldest)
	assert.FileExists(t, newest)
	require.NoError(t, pruneRuntimeLogs(dir, active, now, 0, 1))
	assert.NoFileExists(t, newest)
	assert.FileExists(t, activePath)
	for _, path := range unrelated {
		assert.FileExists(t, path)
	}
	assert.FileExists(t, link)
	assert.DirExists(t, sub)
}

func TestRuntimeLogMaintenanceRotatesBeforeCleanup(t *testing.T) {
	dir := t.TempDir()
	oldDir := *common.LogDir
	writer, errorWriter := gin.DefaultWriter, gin.DefaultErrorWriter
	*common.LogDir = dir
	t.Cleanup(func() {
		*common.LogDir = oldDir
		gin.DefaultWriter, gin.DefaultErrorWriter = writer, errorWriter
		if currentLogFile != nil {
			_ = currentLogFile.Close()
		}
		currentLogFile, currentLogPath = nil, ""
	})
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	t.Setenv("RUNTIME_LOG_MAX_MIB", "0")
	t.Setenv("RUNTIME_LOG_MAX_DAYS", "0")
	maintainRuntimeLogs(now, true)
	first := GetCurrentLogPath()
	require.NoError(t, currentLogFile.Truncate(1<<20+1))
	maintainRuntimeLogs(now.AddDate(0, 0, 1), false)
	assert.Equal(t, first, GetCurrentLogPath())
	t.Setenv("RUNTIME_LOG_MAX_MIB", "1")
	maintainRuntimeLogs(now, false)
	second := GetCurrentLogPath()
	assert.NotEqual(t, first, second)
	assert.NoFileExists(t, first)
	assert.FileExists(t, second)
	t.Setenv("RUNTIME_LOG_MAX_DAYS", "14")
	maintainRuntimeLogs(now.AddDate(0, 0, 1), false)
	assert.NotEqual(t, second, GetCurrentLogPath())
	assert.FileExists(t, GetCurrentLogPath())
}
