package files

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
)

func jobOwner(r *http.Request) string {
	return r.URL.Query().Get("kind") + "\x00" + r.URL.Query().Get("name")
}

func writeJobJSON(w http.ResponseWriter, code int, snap jobSnapshot) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(snap)
}

// handleJobOp serves op=job (poll) and op=jobcancel. Jobs are scoped to the
// requesting instance, so a token-holding caller can't read another
// instance's archive progress.
func handleJobOp(w http.ResponseWriter, r *http.Request, op, owner string) {
	id := strings.TrimSpace(r.URL.Query().Get("job"))
	if id == "" {
		writeErr(w, http.StatusBadRequest, "job id is required")
		return
	}
	j, ok := fileJobs.get(id, owner)
	if !ok {
		writeErr(w, http.StatusNotFound, "job not found")
		return
	}
	if op == "jobcancel" {
		j.cancelJob()
	}
	writeJobJSON(w, http.StatusOK, j.snapshot())
}

// startJobOrReply starts a job and replies 202. It owns the 429 mapping.
func startJobOrReply(w http.ResponseWriter, r *http.Request, kind string, run func(context.Context, *jobProgress) (map[string]any, error)) bool {
	j, err := fileJobs.startJob(jobOwner(r), kind, run)
	if err != nil {
		if errors.Is(err, errTooManyJobs) {
			writeErr(w, http.StatusTooManyRequests, err.Error())
			return false
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return false
	}
	snap := j.snapshot()
	writeJobJSON(w, http.StatusAccepted, snap)
	return true
}

// archiveHostAsync starts a host archive job when async=1. Callers must have
// validated srcDir/picks/dst already.
func archiveHostAsync(w http.ResponseWriter, r *http.Request, srcDir string, picks []string, dst string) bool {
	if r.URL.Query().Get("async") != "1" {
		return false
	}
	total, _, err := countArchiveEntries(r.Context(), srcDir, picks)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return true
	}
	return startJobOrReply(w, r, "archive", func(ctx context.Context, p *jobProgress) (map[string]any, error) {
		p.SetTotal(total)
		add := func(n int64) { p.Add(n) }
		var aerr error
		if isZipName(dst) {
			aerr = createZipCtx(ctx, srcDir, picks, dst, add)
		} else {
			aerr = createTarGzCtx(ctx, srcDir, picks, dst, add)
		}
		if aerr != nil {
			_ = os.Remove(dst)
			return nil, aerr
		}
		return map[string]any{"ok": true, "path": dst, "count": len(picks)}, nil
	})
}

// extractHostAsync starts a host extraction job when async=1. Zip totals are
// exact (central directory); tar totals are unknown until the stream ends, so
// those jobs report indeterminate progress with a live entry/byte count.
func extractHostAsync(w http.ResponseWriter, r *http.Request, src, dest string) bool {
	if r.URL.Query().Get("async") != "1" {
		return false
	}
	var total int64
	indeterminate := true
	if isZipName(src) {
		if zr, err := zip.OpenReader(src); err == nil {
			total = int64(len(zr.File))
			indeterminate = false
			_ = zr.Close()
		}
	}
	return startJobOrReply(w, r, "extract", func(ctx context.Context, p *jobProgress) (map[string]any, error) {
		p.SetTotal(total)
		p.SetIndeterminate(indeterminate)
		add := func(n int64) { p.Add(n) }
		var (
			n   int
			err error
		)
		if isZipName(src) {
			n, err = extractZipCtx(ctx, src, dest, add)
		} else {
			n, err = extractTarGzCtx(ctx, src, dest, add)
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "path": dest, "count": n}, nil
	})
}
