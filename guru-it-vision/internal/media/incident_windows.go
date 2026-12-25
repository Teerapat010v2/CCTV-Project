//go:build windows

package media

import (
	"log"
	"sync"
	"syscall"
	"unsafe"
)

var (
	kernel32        = syscall.NewLazyDLL("kernel32.dll")
	procCreateJob   = kernel32.NewProc("CreateJobObjectW")
	procSetJobInfo  = kernel32.NewProc("SetInformationJobObject")
	procAssignToJob = kernel32.NewProc("AssignProcessToJobObject")
)

// childJob is a job object whose processes Windows ends when this program ends, however it ends
// (a self-update exits without waiting). The handle stays open on purpose.
var childJob = sync.OnceValue(func() uintptr {
	job, _, _ := procCreateJob.Call(0, 0)
	if job == 0 {
		return 0
	}
	var info [18]uint64 // JOBOBJECT_EXTENDED_LIMIT_INFORMATION, 144 bytes on 64-bit
	info[2] = 0x2000    // LimitFlags = JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if ok, _, _ := procSetJobInfo.Call(job, 9, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); ok == 0 {
		return 0
	}
	return job
})

// killWithParent makes the child end together with this program.
func killWithParent(pid int) {
	h, err := syscall.OpenProcess(0x0101, false, uint32(pid)) // PROCESS_SET_QUOTA | PROCESS_TERMINATE
	if err == nil {
		defer syscall.CloseHandle(h)
		if job := childJob(); job != 0 {
			if ok, _, _ := procAssignToJob.Call(job, uintptr(h)); ok != 0 {
				return
			}
		}
	}
	log.Printf("[incident] the model process may outlive this program")
}
