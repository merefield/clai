package runner

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func processLookup() func(int) processInfo {
	// Take one snapshot for the entire walk, including the Git Bash wrapper.
	processes := make(map[int]processInfo)
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err == nil {
		defer windows.CloseHandle(snapshot)
		var entry windows.ProcessEntry32
		entry.Size = uint32(unsafe.Sizeof(entry))
		for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
			processes[int(entry.ProcessID)] = processInfo{int(entry.ParentProcessID), windows.UTF16ToString(entry.ExeFile[:])}
		}
	}
	return func(pid int) processInfo { return processes[pid] }
}
