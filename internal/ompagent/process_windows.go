//go:build windows

package ompagent

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// processTree keeps the omp process and every descendant it starts inside a
// job object. OMP normally spawns its background daemon with
// CREATE_BREAKAWAY_FROM_JOB; this job does not allow breakaway, so that spawn
// stays inside the job and closing the job on Run return also stops the daemon
// and releases files it has loaded (notably the .node runtime in the task home).
type processTree struct {
	job windows.Handle
}

func newProcessTree(pid int) *processTree {
	if pid <= 0 {
		return nil
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return nil
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		_ = windows.CloseHandle(job)
		return nil
	}
	defer windows.CloseHandle(proc)
	if err = windows.AssignProcessToJobObject(job, proc); err != nil {
		_ = windows.CloseHandle(job)
		return nil
	}
	return &processTree{job: job}
}

func (t *processTree) close() {
	if t == nil || t.job == 0 {
		return
	}
	_ = windows.TerminateJobObject(t.job, 1)
	_ = windows.CloseHandle(t.job)
	t.job = 0
}
