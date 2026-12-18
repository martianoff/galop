//go:build !windows || !(amd64 || arm64)

package memlimit

// jobMemoryLimit is the memory limit of the Windows job object the process is
// in. Job objects exist only on Windows, and job_windows.go reads them only
// on 64-bit targets.
func jobMemoryLimit() (int64, bool) {
	return 0, false
}
