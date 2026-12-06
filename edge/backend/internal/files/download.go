package files

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/example/ksedge/internal/drivers"
)

// maxDownloadEntries bounds a streamed folder download. Unlike archive jobs
// this path streams straight to the browser, so we pre-walk metadata (cheap)
// to reject absurd trees before sending any bytes.
const maxDownloadEntries = 200000

func safeAttachmentName(name string) string {
	name = strings.ReplaceAll(name, "\\", "_")
	name = strings.ReplaceAll(name, "\"", "_")
	name = strings.ReplaceAll(name, "\r", "")
	name = strings.ReplaceAll(name, "\n", "")
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		return "files"
	}
	return name
}

// downloadHost streams a single host file as-is or a directory as a tar.gz
// without buffering the tree in memory.
func downloadHost(w http.ResponseWriter, r *http.Request, hostPath string, info os.FileInfo) {
	if info == nil {
		st, err := os.Stat(hostPath)
		if err != nil {
			if os.IsNotExist(err) {
				writeErr(w, http.StatusNotFound, "no such file or directory")
				return
			}
			writeErr(w, http.StatusBadGateway, fmt.Sprintf("stat: %v", err))
			return
		}
		info = st
	}
	if !info.IsDir() {
		readHostFile(w, hostPath, info)
		return
	}
	base := filepath.Base(hostPath)
	if base == "." || base == string(filepath.Separator) || base == "" {
		base = "files"
	}
	base = safeAttachmentName(base)

	entries := 0
	walkErr := filepath.WalkDir(hostPath, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if p == hostPath {
				return err
			}
			return nil
		}
		if err := r.Context().Err(); err != nil {
			return err
		}
		if p != hostPath && isInternalFileName(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		entries++
		if entries > maxDownloadEntries {
			return fmt.Errorf("directory has too many entries (max %d)", maxDownloadEntries)
		}
		return nil
	})
	if walkErr != nil {
		if r.Context().Err() != nil {
			return
		}
		writeErr(w, http.StatusBadGateway, fmt.Sprintf("scan: %v", walkErr))
		return
	}

	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.tar.gz"`, base))
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	rootHdr, _ := tar.FileInfoHeader(info, "")
	if rootHdr != nil {
		rootHdr.Name = base + "/"
		_ = tw.WriteHeader(rootHdr)
	}
	err := filepath.WalkDir(hostPath, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if err := r.Context().Err(); err != nil {
			return err
		}
		if p == hostPath {
			return nil
		}
		if isInternalFileName(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(hostPath, p)
		if rerr != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return nil
		}
		fi, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		name := base + "/" + filepath.ToSlash(rel)
		if fi.IsDir() {
			hdr, herr := tar.FileInfoHeader(fi, "")
			if herr != nil {
				return nil
			}
			hdr.Name = name + "/"
			return tw.WriteHeader(hdr)
		}
		if !fi.Mode().IsRegular() {
			return nil
		}
		hdr, herr := tar.FileInfoHeader(fi, "")
		if herr != nil {
			return nil
		}
		hdr.Name = name
		if herr := tw.WriteHeader(hdr); herr != nil {
			return herr
		}
		f, oerr := os.Open(p)
		if oerr != nil {
			return nil
		}
		_, cerr := copyCtx(r.Context(), tw, f)
		_ = f.Close()
		return cerr
	})
	if err != nil {
		// Headers are gone; closing the writers flushes what we have and
		// lets the client observe a truncated gzip stream.
		_ = tw.Close()
		_ = gz.Close()
		return
	}
	_ = tw.Close()
	_ = gz.Close()
}

// downloadWorkload streams a directory out of a workload as tar.gz, or a file
// via the existing read path. The archive stream is produced inside the
// container (`tar -czf -`) and piped through without buffering.
func downloadWorkload(ctx context.Context, w http.ResponseWriter, r *http.Request, drv drivers.Driver, name, filePath string) {
	ex := workloadExec{drv: drv, name: name}
	qp := shellQuote(filePath)
	out, stderr, code, err := ex.run(ctx, []string{"/bin/sh", "-c",
		"if [ -d " + qp + " ]; then echo dir; elif [ -f " + qp + " ]; then echo file; else echo missing; fi"})
	if err != nil || code != 0 {
		writeErr(w, http.StatusBadGateway, workloadError("download", ex.name, code, stderr, err))
		return
	}
	switch strings.TrimSpace(string(out)) {
	case "file":
		readWorkloadFile(ctx, w, drv, name, filePath)
		return
	case "dir":
		// fall through
	default:
		writeErr(w, http.StatusNotFound, "no such file or directory")
		return
	}

	base := path.Base(filePath)
	parent := path.Dir(filePath)
	target := base
	if filePath == "/" || filePath == "" {
		base = "root"
		parent = "/"
		target = "."
	} else if strings.HasPrefix(base, "-") {
		target = "./" + base
	}
	base = safeAttachmentName(base)

	sess, err := ex.start(ctx, []string{"/bin/sh", "-c", "cd " + shellQuote(parent) + " && exec tar -czf - " + shellQuote(target)})
	if err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Sprintf("exec tar: %v", err))
		return
	}
	defer sess.Close()
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.tar.gz"`, base))
	stderrCh := make(chan []byte, 1)
	go func() {
		b, _ := io.ReadAll(sess.Stderr)
		stderrCh <- b
	}()
	_, copyErr := copyCtx(ctx, w, sess.Stdout)
	msg := <-stderrCh
	_, _ = sess.Wait()
	if copyErr != nil {
		return
	}
	if strings.TrimSpace(string(msg)) != "" && r.Context().Err() == nil {
		// Status is already committed; nothing useful to add, but don't
		// pretend success either. The browser sees a truncated archive.
		return
	}
}
