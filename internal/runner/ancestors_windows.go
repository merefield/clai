package runner

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func processLookup() func(int) processInfo {
	// Take one snapshot for the entire walk, including the Git Bash wrapper.
	parents := make(map[int]int)
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err == nil {
		defer windows.CloseHandle(snapshot)
		var entry windows.ProcessEntry32
		entry.Size = uint32(unsafe.Sizeof(entry))
		for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
			parents[int(entry.ProcessID)] = int(entry.ParentProcessID)
		}
	}
	return func(pid int) processInfo {
		handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
		if err != nil {
			return processInfo{}
		}
		defer windows.CloseHandle(handle)
		var start, exit, kernel, user windows.Filetime
		if windows.GetProcessTimes(handle, &start, &exit, &kernel, &user) != nil {
			return processInfo{}
		}
		return processInfo{parent: parents[pid], started: uint64(start.HighDateTime)<<32 | uint64(start.LowDateTime)}
	}
}

func requestName(id string) *uint16 {
	name, _ := windows.UTF16PtrFromString(`Local\` + id)
	return name
}

func registerRequest(id string) (func(), error) {
	event, err := windows.CreateEvent(nil, 1, 0, requestName(id))
	if err != nil {
		if event != 0 {
			windows.CloseHandle(event)
		}
		return nil, err
	}
	return func() { windows.CloseHandle(event) }, nil
}

func activeRequest(pid int, started uint64) bool {
	event, err := windows.OpenEvent(windows.SYNCHRONIZE, false, requestName(requestID(pid, started)))
	if err != nil {
		return false
	}
	windows.CloseHandle(event)
	return true
}
