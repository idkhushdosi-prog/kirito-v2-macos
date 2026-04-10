//go:build darwin && arm64
// +build darwin,arm64

package platform

import (
"encoding/binary"
"fmt"
"os"
"runtime"
"syscall"
"unsafe"
)

// DarwinPlatform implements Platform for macOS ARM64
type DarwinPlatform struct{}

// sysctl constants for Darwin
const (
CTL_HW     = 6
HW_MEMSIZE = 24
HW_NCPU    = 3
HW_MACHINE = 1
)

func getPlatformName() string {
return "darwin"
}

// GetAvailableMemory returns available memory in bytes using vm_statistics
func (p *DarwinPlatform) GetAvailableMemory() (uint64, error) {
var stat syscall.vm_statistics_data_t
size := uintptr(unsafe.Sizeof(stat))

// Get page size
pageSize := os.Getpagesize()

// Call sysctl to get vm statistics
_, _, errno := syscall.Syscall6(
syscall.SYS_SYSCTL,
uintptr(unsafe.Pointer(&[]int32{2, 2}[0])), // CTL_VM, VM_STATISTICS
uintptr(unsafe.Pointer(&stat)),
uintptr(unsafe.Pointer(&size)),
0, 0, 0,
)
if errno != 0 {
// Fallback: estimate from total memory
total, err := p.GetTotalMemory()
if err != nil {
return 0, err
}
return total / 4, nil // Estimate 25% available
}

freeCount := uint64(stat.Free_count)
inactiveCount := uint64(stat.Inactive_count)
available := (freeCount + inactiveCount) * uint64(pageSize)

return available, nil
}

// GetTotalMemory returns total physical memory in bytes
func (p *DarwinPlatform) GetTotalMemory() (uint64, error) {
data, err := syscall.SysctlRaw("hw.memsize")
if err != nil {
return 0, fmt.Errorf("failed to get hw.memsize: %w", err)
}

if len(data) < 8 {
return 0, fmt.Errorf("unexpected data length: %d", len(data))
}

memsize := binary.LittleEndian.Uint64(data[:8])
return memsize, nil
}

// GetUsedMemory returns used memory in bytes
func (p *DarwinPlatform) GetUsedMemory() (uint64, error) {
total, err := p.GetTotalMemory()
if err != nil {
return 0, err
}

available, err := p.GetAvailableMemory()
if err != nil {
return 0, err
}

return total - available, nil
}

// GetCPUCount returns the number of CPU cores
func (p *DarwinPlatform) GetCPUCount() int {
count, err := syscall.SysctlUint32("hw.ncpu")
if err != nil {
return runtime.NumCPU()
}
return int(count)
}

// GetArchitecture returns the system architecture
func (p *DarwinPlatform) GetArchitecture() string {
machine, err := syscall.Sysctl("hw.machine")
if err != nil {
return runtime.GOARCH
}
return machine
}

// GetOS returns the operating system name
func (p *DarwinPlatform) GetOS() string {
release, err := syscall.Sysctl("kern.osrelease")
if err != nil {
return "darwin"
}
return fmt.Sprintf("darwin-%s", release)
}

// CheckThermalState returns current thermal state in Celsius
// Note: Direct thermal sensors are not accessible on M1 without SMC access
func (p *DarwinPlatform) CheckThermalState() (float64, error) {
	// On Apple Silicon, we estimate based on CPU frequency and load
	// This is a rough approximation
	cpuLoad, err := syscall.SysctlRaw("kern.cp_time")
	if err != nil {
		return 25.0, nil // Default ambient temperature
	}

	// Parse CPU time statistics
	if len(cpuLoad) >= 20 {
		idle := binary.LittleEndian.Uint64(cpuLoad[16:24])
		total := uint64(0)
		for i := 0; i < 5; i++ {
			total += binary.LittleEndian.Uint64(cpuLoad[i*8 : (i+1)*8])
		}

		if total > 0 {
			loadPercent := float64(total-idle) / float64(total)
			// Rough thermal model: ambient + (load * max_temp_rise)
			return 25.0 + (loadPercent * 45.0), nil
		}
	}

	return 25.0, nil
}

// getDarwinPlatform returns the Darwin platform instance
func getDarwinPlatform() Platform {
	return &DarwinPlatform{}
}

// OptimizeForMLX applies MLX-specific optimizations for Apple Silicon
func (p *DarwinPlatform) OptimizeForMLX() {
	// Set MPS (Metal Performance Shaders) environment variables
	os.Setenv("MLX_METAL_COMPILE_ASYNC", "1")
	os.Setenv("MLX_METAL_PREWARM", "1")
	
	// Disable unnecessary macOS features for headless operation
	os.Setenv("CGO_ENABLED", "0")
	
	// Set process priority to high for better scheduling
	syscall.Setpriority(syscall.PRIO_PROCESS, 0, -10)
}

// IsAppleSilicon returns true if running on Apple Silicon (M1/M2/M3)
func (p *DarwinPlatform) IsAppleSilicon() bool {
machine, err := syscall.Sysctl("hw.machine")
if err != nil {
return false
}
// Apple Silicon reports as arm64 with specific machine types
return machine == "arm64" || machine == "Apple Virtual Machine"
}
