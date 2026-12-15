package runner

import "golang.org/x/sys/unix"

func processLookup() func(int) processInfo {
	return func(pid int) processInfo {
		p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
		if err != nil || p == nil {
			return processInfo{}
		}
		return processInfo{int(p.Eproc.Ppid), unix.ByteSliceToString(p.Proc.P_comm[:])}
	}
}
