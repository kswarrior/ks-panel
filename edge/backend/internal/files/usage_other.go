//go:build !linux

package files

import "fmt"

func hostDiskUsage(string) (map[string]any, error) {
	return nil, fmt.Errorf("disk usage is not supported on this platform")
}
