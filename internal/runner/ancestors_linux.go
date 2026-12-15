package runner

import (
	"os"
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
		if len(fields) < 20 {
			return processInfo{}
		}
		parent, _ := strconv.Atoi(fields[1])
		// Field 22 is the process start time in ticks since boot.
		started, _ := strconv.ParseUint(fields[19], 10, 64)
		return processInfo{parent: parent, started: started}
	}
}
