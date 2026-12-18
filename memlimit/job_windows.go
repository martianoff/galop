//go:build windows && (amd64 || arm64)

// The structs below have the layout of the Windows API's on 64-bit targets
// only: on 386 and arm, Go aligns int64 to 4 bytes where Windows aligns it to
// 8, so those builds use job_other.go and detect no job limit.

package memlimit

import (
	"syscall"
	"unsafe"
)

// The Windows API's constants for a job object's limits, from winnt.h.
const (
	jobObjectExtendedLimitInformation = 9
	jobObjectLimitProcessMemory       = 0x100
	jobObjectLimitJobMemory           = 0x200
)

// jobBasicLimits is JOBOBJECT_BASIC_LIMIT_INFORMATION.
type jobBasicLimits struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

// ioCounters is IO_COUNTERS.
type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

// jobExtendedLimits is JOBOBJECT_EXTENDED_LIMIT_INFORMATION.
type jobExtendedLimits struct {
	BasicLimitInformation jobBasicLimits
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

// queryInformationJobObject is kernel32's QueryInformationJobObject. The
// standard library's syscall package reaches it without a dependency on
// golang.org/x/sys. kernel32.dll is one of Windows' known DLLs, always loaded
// from the system directory, never from the search path.
var queryInformationJobObject = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryInformationJobObject")

// jobMemoryLimit is the lower of the process and job memory limits of the
// job object this process is in, and whether it has either. A process in no
// job has none. For nested jobs, Windows reports the innermost, so a lower
// limit on an outer job is not seen.
func jobMemoryLimit() (int64, bool) {
	var info jobExtendedLimits
	// A null job handle asks about the job of the calling process.
	ok, _, _ := queryInformationJobObject.Call(0, jobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), 0)
	if ok == 0 {
		return 0, false
	}
	flags := info.BasicLimitInformation.LimitFlags
	var limit uint64
	if flags&jobObjectLimitProcessMemory != 0 {
		limit = uint64(info.ProcessMemoryLimit)
	}
	if flags&jobObjectLimitJobMemory != 0 && (limit == 0 || uint64(info.JobMemoryLimit) < limit) {
		limit = uint64(info.JobMemoryLimit)
	}
	if limit == 0 || limit >= 1<<62 {
		return 0, false
	}
	return int64(limit), true
}
