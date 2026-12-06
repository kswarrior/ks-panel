package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sync/atomic"
	"time"
)

var uploadSeq atomic.Uint64

// workloadTempPath returns a same-directory staging name inside a workload.
func workloadTempPath(dir string) string {
	return path.Join(dir, fmt.Sprintf("%s%d-%d-%d", uploadTmpPrefix, os.Getpid(), time.Now().UnixNano(), uploadSeq.Add(1)))
}

// maxHostUploadBytes bounds the panel-proxied inline upload. The panel also
// enforces a limit, but the edge is the trust boundary.
var errFileTooLarge = errors.New("upload exceeds the size limit")

// stagedWriteTarget resolves a write to its real destination (following an
// existing symlink so configs linked into place keep working), rejects
// directories and makes the parent directory.
func stagedWriteTarget(hostPath string) (string, error) {
	if st, err := os.Stat(hostPath); err == nil && st.IsDir() {
		return "", fmt.Errorf("cannot overwrite a directory")
	}
	target := hostPath
	if li, err := os.Lstat(hostPath); err == nil && li.Mode()&os.ModeSymlink != 0 {
		if rp, err := filepath.EvalSymlinks(hostPath); err == nil {
			target = rp
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	return target, nil
}

// writeHostFileStaged writes body to hostPath through a temp file in the same
// directory, renaming only on success. consumed reports whether bytes were
// read from body; callers must NOT fall back to a container write once the
// request body has been drained.
func writeHostFileStaged(hostPath string, body io.Reader, maxBytes int64) (consumed bool, err error) {
	target, err := stagedWriteTarget(hostPath)
	if err != nil {
		if os.IsPermission(err) && tryFixPermission(filepath.Dir(hostPath)) {
			target, err = stagedWriteTarget(hostPath)
		}
		if err != nil {
			return false, err
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), uploadTmpPrefix+"*")
	if err != nil {
		if os.IsPermission(err) && tryFixPermission(filepath.Dir(target)) {
			tmp, err = os.CreateTemp(filepath.Dir(target), uploadTmpPrefix+"*")
		}
		if err != nil {
			return false, err
		}
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	reader := body
	if maxBytes > 0 {
		reader = io.LimitReader(body, maxBytes+1)
	}
	n, copyErr := copyCtx(context.Background(), tmp, reader)
	consumed = true
	if copyErr != nil {
		cleanup()
		return true, copyErr
	}
	if maxBytes > 0 && n > maxBytes {
		cleanup()
		return true, errFileTooLarge
	}
	if err := tmp.Chmod(0o644); err != nil {
		cleanup()
		return true, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return true, err
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return true, err
	}
	return true, nil
}
