package files

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Limits that keep a hostile or mistaken archive from exhausting the edge
// node. The original 10k-entry cap is retained; extraction additionally
// refuses any single member larger than 512 MiB and never follows symlinks.
const (
	maxArchiveEntries = 10000
	maxExtractFile    = int64(512 << 20)

	// uploadTmpPrefix marks staged uploads/extraction temps. Listings,
	// searches and archives skip these names so a half-written file never
	// shows up as user content.
	uploadTmpPrefix = ".ksupload-"
)

func isInternalFileName(name string) bool {
	return strings.HasPrefix(name, uploadTmpPrefix) || strings.HasPrefix(name, trashPrefix)
}

// copyCtx copies while honouring cancellation. io.Copy alone can block for the
// duration of a multi-gigabyte file, which would make job cancellation
// unresponsive.
func copyCtx(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	buf := make([]byte, 1<<20)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		nr, rerr := src.Read(buf)
		if nr > 0 {
			nw, werr := dst.Write(buf[:nr])
			written += int64(nw)
			if werr != nil {
				return written, werr
			}
			if nw != nr {
				return written, io.ErrShortWrite
			}
		}
		if rerr == io.EOF {
			return written, nil
		}
		if rerr != nil {
			return written, rerr
		}
	}
}

// validateArchivePicks confirms every requested name stays inside srcDir.
func validateArchivePicks(srcDir string, picks []string) error {
	for _, n := range picks {
		if strings.Contains(n, "..") && filepath.ToSlash(filepath.Clean(filepath.FromSlash(n))) != filepath.ToSlash(n) {
			return fmt.Errorf("invalid entry %q", n)
		}
		abs := filepath.Join(srcDir, filepath.FromSlash(n))
		if abs != srcDir && !within(srcDir, abs) {
			return fmt.Errorf("invalid entry %q", n)
		}
	}
	return nil
}

// countArchiveEntries walks the picks (metadata only) so an async job can
// report a real total before it starts writing. It enforces the same 10k cap
// as the writers and skips the same internal names.
func countArchiveEntries(ctx context.Context, srcDir string, picks []string) (int64, int64, error) {
	var entries, bytes int64
	for _, rel := range picks {
		abs := filepath.Join(srcDir, filepath.FromSlash(rel))
		err := filepath.WalkDir(abs, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if p != abs && isInternalFileName(d.Name()) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			entries++
			if entries > maxArchiveEntries {
				return fmt.Errorf("too many files (max %d)", maxArchiveEntries)
			}
			if fi, ierr := d.Info(); ierr == nil && !fi.IsDir() && fi.Mode()&os.ModeSymlink == 0 {
				bytes += fi.Size()
			}
			return nil
		})
		if err != nil {
			return entries, bytes, err
		}
	}
	return entries, bytes, nil
}

// createZipCtx writes a deflate zip of picks. progress is invoked once per
// entry with the entry size (directories count as zero bytes).
func createZipCtx(ctx context.Context, srcDir string, picks []string, dst string, progress func(int64)) error {
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	count := 0
	addErr := func() error {
		for _, rel := range picks {
			abs := filepath.Join(srcDir, filepath.FromSlash(rel))
			if err := filepath.WalkDir(abs, func(p string, d os.DirEntry, err error) error {
				if err != nil {
					return nil // skip unreadable, like ls does
				}
				if err := ctx.Err(); err != nil {
					return err
				}
				if p != abs && isInternalFileName(d.Name()) {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				if count >= maxArchiveEntries {
					return fmt.Errorf("too many files (max %d)", maxArchiveEntries)
				}
				relPath, err := filepath.Rel(srcDir, p)
				if err != nil {
					return nil
				}
				name := filepath.ToSlash(relPath)
				fi, err := d.Info()
				if err != nil {
					return nil
				}
				if fi.IsDir() {
					if name == "." {
						return nil
					}
					if _, err := zw.Create(name + "/"); err != nil {
						return err
					}
					count++
					if progress != nil {
						progress(0)
					}
					return nil
				}
				if fi.Mode()&os.ModeSymlink != 0 {
					return nil // skip symlinks in archives
				}
				hdr, err := zip.FileInfoHeader(fi)
				if err != nil {
					return nil
				}
				hdr.Name = name
				hdr.Method = zip.Deflate
				wr, err := zw.CreateHeader(hdr)
				if err != nil {
					return err
				}
				in, err := os.Open(p)
				if err != nil {
					return nil
				}
				_, err = copyCtx(ctx, wr, in)
				_ = in.Close()
				if err != nil {
					return err
				}
				count++
				if progress != nil {
					progress(fi.Size())
				}
				return nil
			}); err != nil {
				return err
			}
		}
		return nil
	}()
	if addErr != nil {
		_ = zw.Close()
		_ = f.Close()
		return addErr
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// createTarGzCtx writes a gzip-compressed tar of picks. Symlinks and special
// files are skipped so an archive can never carry a link that escapes the
// destination when extracted elsewhere.
func createTarGzCtx(ctx context.Context, srcDir string, picks []string, dst string, progress func(int64)) error {
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	count := 0
	walkErr := func() error {
		for _, rel := range picks {
			abs := filepath.Join(srcDir, filepath.FromSlash(rel))
			if err := filepath.WalkDir(abs, func(p string, d os.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if err := ctx.Err(); err != nil {
					return err
				}
				if p != abs && isInternalFileName(d.Name()) {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				if count >= maxArchiveEntries {
					return fmt.Errorf("too many files (max %d)", maxArchiveEntries)
				}
				relPath, err := filepath.Rel(srcDir, p)
				if err != nil {
					return nil
				}
				name := filepath.ToSlash(relPath)
				if name == "." {
					return nil
				}
				fi, err := d.Info()
				if err != nil {
					return nil
				}
				if fi.Mode()&os.ModeSymlink != 0 {
					return nil
				}
				hdr, err := tar.FileInfoHeader(fi, "")
				if err != nil {
					return nil
				}
				hdr.Name = name
				if err := tw.WriteHeader(hdr); err != nil {
					return err
				}
				count++
				if fi.IsDir() {
					if progress != nil {
						progress(0)
					}
					return nil
				}
				in, err := os.Open(p)
				if err != nil {
					return nil
				}
				_, err = copyCtx(ctx, tw, in)
				_ = in.Close()
				if err != nil {
					return err
				}
				if progress != nil {
					progress(fi.Size())
				}
				return nil
			}); err != nil {
				return err
			}
		}
		return nil
	}()
	if walkErr != nil {
		_ = tw.Close()
		_ = gz.Close()
		_ = f.Close()
		return walkErr
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		_ = f.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// destParentResolved returns the fully resolved parent of abs and whether it
// stays inside the resolved destination. This blocks a pre-existing symlink
// inside the destination from redirecting extraction writes elsewhere.
func destParentResolved(dest, abs string) bool {
	realDest := filepath.Clean(dest)
	if rp, err := filepath.EvalSymlinks(dest); err == nil {
		realDest = filepath.Clean(rp)
	}
	parent := filepath.Dir(abs)
	cur := parent
	rest := []string{}
	for {
		if rp, err := filepath.EvalSymlinks(cur); err == nil {
			resolved := filepath.Clean(rp)
			for i := len(rest) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, rest[i])
			}
			return resolved == realDest || within(realDest, resolved)
		}
		next := filepath.Dir(cur)
		if next == cur {
			return false
		}
		rest = append(rest, filepath.Base(cur))
		cur = next
	}
}

// writeExtractedFile atomically materialises one archive member. The temp file
// lives in the destination directory and is renamed only after a complete
// write, so cancelled/failed extractions never leave truncated files.
func writeExtractedFile(ctx context.Context, abs string, mode os.FileMode, rc io.Reader, progress func(int64)) error {
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(abs), uploadTmpPrefix+"*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	perm := mode.Perm()
	if perm == 0 {
		perm = 0o644
	}
	n, copyErr := copyCtx(ctx, tmp, io.LimitReader(rc, maxExtractFile+1))
	if copyErr != nil {
		_ = tmp.Close()
		cleanup()
		return copyErr
	}
	if n > maxExtractFile {
		_ = tmp.Close()
		cleanup()
		return fmt.Errorf("%s exceeds the 512 MiB per-file limit", filepath.Base(abs))
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, abs); err != nil {
		cleanup()
		return err
	}
	if progress != nil {
		progress(n)
	}
	return nil
}

// extractZipCtx extracts a zip with ZipSlip protection, symlink-skipping and
// atomic per-file writes. It returns the number of extracted file entries.
func extractZipCtx(ctx context.Context, src, dest string, progress func(int64)) (int, error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return 0, err
	}
	defer zr.Close()
	n := 0
	for _, f := range zr.File {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		if n >= maxArchiveEntries {
			return n, fmt.Errorf("too many files (max %d)", maxArchiveEntries)
		}
		abs, ok := safeJoinDest(dest, f.Name)
		if !ok {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(abs, 0o755)
			continue
		}
		if !destParentResolved(dest, abs) {
			continue
		}
		if f.UncompressedSize64 > uint64(maxExtractFile) {
			return n, fmt.Errorf("%s exceeds the 512 MiB per-file limit", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return n, err
		}
		err = writeExtractedFile(ctx, abs, f.Mode(), rc, progress)
		_ = rc.Close()
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// extractTarGzCtx extracts a .tar.gz with the same protections as the zip
// path. Links/devices are skipped rather than materialised.
func extractTarGzCtx(ctx context.Context, src, dest string, progress func(int64)) (int, error) {
	f, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return 0, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	n := 0
	for {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		if n >= maxArchiveEntries {
			return n, fmt.Errorf("too many files (max %d)", maxArchiveEntries)
		}
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return n, err
		}
		abs, ok := safeJoinDest(dest, hdr.Name)
		if !ok {
			continue
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			_ = os.MkdirAll(abs, 0o755)
		case tar.TypeReg, tar.TypeRegA:
			if !destParentResolved(dest, abs) {
				continue
			}
			if hdr.Size > maxExtractFile {
				return n, fmt.Errorf("%s exceeds the 512 MiB per-file limit", hdr.Name)
			}
			if err := writeExtractedFile(ctx, abs, os.FileMode(hdr.Mode), tr, progress); err != nil {
				return n, err
			}
			n++
		default:
			continue // skip symlinks/hardlinks/devices
		}
	}
	return n, nil
}

// Wrappers kept for the synchronous handler paths and existing tests.
func createZip(srcDir string, picks []string, dst string) error {
	return createZipCtx(context.Background(), srcDir, picks, dst, nil)
}

func createTarGz(srcDir string, picks []string, dst string) error {
	return createTarGzCtx(context.Background(), srcDir, picks, dst, nil)
}

func extractZip(src, dest string) (int, error) {
	return extractZipCtx(context.Background(), src, dest, nil)
}

func extractTarGz(src, dest string) (int, error) {
	return extractTarGzCtx(context.Background(), src, dest, nil)
}
