package webui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
)

// The update CLI must compare against the running program, not the image seed.
func publishInspirationLock(files fs.FS, root string) error {
	data, err := fs.ReadFile(files, ".inspiration-content.lock.json")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(root, "embedded.json"), data, 0600)
}

var inspirationPath = regexp.MustCompile(`^(inspirations/((manifest|seedance|haohaoxue|youmind)\.json|credits\.txt)|inspiration-thumbs/(seedance|haohaoxue|youmind)/[A-Za-z0-9_-]+\.webp)$`)
var inspirationRelease = regexp.MustCompile(`^releases/[a-f0-9]{64}$`)

func serveInspirationOverride(c *gin.Context, root, name string) bool {
	if !inspirationPath.MatchString(name) {
		return false
	}
	store := filepath.Join(root, ".canvas-inspirations")
	target, err := os.Readlink(filepath.Join(store, "current"))
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil || !inspirationRelease.MatchString(target) {
		c.AbortWithStatus(500)
		return true
	}
	// Pin the same release for the ETag and file, even during a concurrent switch.
	file, err := os.OpenInRoot(store, filepath.Join(target, name))
	if err != nil {
		missing(c)
		return true
	}
	defer file.Close()
	serveContent(c, name, target, false, time.Time{}, file)
	return true
}
