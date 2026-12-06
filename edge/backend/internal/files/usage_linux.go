//go:build linux

package files

import "syscall"

func hostDiskUsage(hostPath string) (map[string]any, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(hostPath, &st); err != nil {
		return nil, err
	}
	total := st.Blocks * uint64(st.Bsize)
	avail := st.Bavail * uint64(st.Bsize)
	free := st.Bfree * uint64(st.Bsize)
	used := total
	if free <= total {
		used = total - free
	}
	return map[string]any{
		"supported":   true,
		"total_bytes": total,
		"used_bytes":  used,
		"free_bytes":  avail,
		"quota_bytes": nil,
	}, nil
}
