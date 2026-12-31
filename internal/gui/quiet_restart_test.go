package gui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

// markOldQuietRestart writes the mark as a version before this one did,
// minimised when its window was.
func markOldQuietRestart(minimised bool) {
	markQuietRestart(false)
	if minimised {
		f := filepath.Join(settings.Dir(), quietRestartFile)
		b, _ := os.ReadFile(f)
		os.WriteFile(f, []byte(strings.TrimSpace(string(b))+" "+quietMinimisedWord+"\n"), 0o644)
	}
}

func quietStampNow() string { return strconv.FormatInt(time.Now().Unix(), 10) }
