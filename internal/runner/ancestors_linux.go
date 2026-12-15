package runner

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func processLookup() func(int) processInfo {
	return func(pid int) processInfo {
		dir := "/proc/" + strconv.Itoa(pid)
		data, err := os.ReadFile(dir + "/stat")
		if err != nil {
			return processInfo{}
		}
		// The comm field is parenthesized and can contain spaces and ')'.
		stat := string(data)
		left, right := strings.IndexByte(stat, '('), strings.LastIndexByte(stat, ')')
		if left < 0 || right <= left {
			return processInfo{}
		}
		fields := strings.Fields(stat[right+1:])
		if len(fields) < 2 {
			return processInfo{}
		}
		parent, _ := strconv.Atoi(fields[1])
		name := stat[left+1 : right]
		if path, err := os.Readlink(dir + "/exe"); err == nil {
			name = filepath.Base(strings.TrimSuffix(path, " (deleted)"))
		}
		return processInfo{parent, name}
	}
}
