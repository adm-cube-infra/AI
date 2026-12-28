package logger

import (
	"errors"
	"io/fs"
	"log"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

const runtimeLogLayout = "oneapi-20060102150405.log"

// RunRuntimeLogRetention checks even when all traffic bypasses logHelper.
func RunRuntimeLogRetention() {
	if *common.LogDir == "" {
		return
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for now := range ticker.C {
		maintainRuntimeLogs(now, false)
	}
}

func maintainRuntimeLogs(now time.Time, rotate bool) {
	if *common.LogDir == "" {
		return
	}
	setupLogLock.Lock()
	defer setupLogLock.Unlock()

	days := common.GetEnvOrDefault("RUNTIME_LOG_MAX_DAYS", 14)
	mib := common.GetEnvOrDefault("RUNTIME_LOG_MAX_MIB", 512)
	if days < 0 || days > 36500 {
		days = 14
	}
	if mib < 0 || int64(mib) > math.MaxInt64>>20 {
		mib = 512
	}
	maxBytes := int64(mib) << 20
	if !rotate && days == 0 && maxBytes == 0 {
		return
	}
	if !rotate && currentLogFile != nil {
		info, err := currentLogFile.Stat()
		if err != nil {
			log.Print(common.LogText("runtime log maintenance failed: %s", err.Error()))
			return
		}
		rotate = (days > 0 && !strings.HasPrefix(info.Name(), now.Format("oneapi-20060102"))) ||
			(maxBytes > 0 && info.Size() >= maxBytes)
	}
	if rotate || currentLogFile == nil {
		if err := rotateLog(now); err != nil {
			if currentLogFile == nil {
				log.Fatal(common.LogText("failed to open log file"))
			}
			log.Print(common.LogText("runtime log maintenance failed: %s", err.Error()))
			return
		}
	}
	if days == 0 && maxBytes == 0 {
		return
	}
	active, err := currentLogFile.Stat()
	if err == nil {
		err = pruneRuntimeLogs(*common.LogDir, active, now, days, maxBytes)
	}
	if err != nil {
		log.Print(common.LogText("runtime log maintenance failed: %s", err.Error()))
	}
}

func pruneRuntimeLogs(dir string, active fs.FileInfo, now time.Time, days int, maxBytes int64) error {
	parent, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !parent.IsDir() {
		return errors.New("runtime log directory must be a real directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(parent, opened) {
		return errors.New("runtime log directory changed")
	}
	current, err := root.Lstat(active.Name())
	if err != nil || !os.SameFile(current, active) {
		return errors.New("active runtime log changed")
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	total := active.Size()
	var files []fs.FileInfo
	for _, entry := range entries {
		name := entry.Name()
		if len(name) != len(runtimeLogLayout) || name == active.Name() || !entry.Type().IsRegular() {
			continue
		}
		if _, err := time.Parse(runtimeLogLayout, name); err != nil {
			continue
		}
		info, err := root.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || os.SameFile(active, info) {
			continue
		}
		files = append(files, info)
		total += info.Size()
	}
	slices.SortFunc(files, func(a, b fs.FileInfo) int {
		if byTime := a.ModTime().Compare(b.ModTime()); byTime != 0 {
			return byTime
		}
		return strings.Compare(a.Name(), b.Name())
	})
	cutoff := now.AddDate(0, 0, -days)
	for _, file := range files {
		if (days == 0 || !file.ModTime().Before(cutoff)) && (maxBytes == 0 || total <= maxBytes) {
			break
		}
		current, err := root.Lstat(file.Name())
		if err != nil || !os.SameFile(current, file) || current.Size() != file.Size() || !current.ModTime().Equal(file.ModTime()) {
			return errors.New("runtime log file changed during cleanup")
		}
		if err := root.Remove(file.Name()); err != nil {
			return err
		}
		total -= file.Size()
	}
	return nil
}
