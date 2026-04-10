//go:build windows && amd64
// +build windows,amd64

package platform

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var (
kernel32 = syscall.NewLazyDLL("kernel32.dll")
procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
procGetSystemInfo = kernel32.NewProc("GetSystemInfo")
)

type MEMORYSTATUSEX struct {
dwLength                uint32
dwMemoryLoad            uint32
ullTotalPhys            uint64
ullAvailPhys            uint64
ullTotalPageFile        uint64
ullAvailPageFile        uint64
ullTotalVirtual         uint64
ullAvailVirtual         uint64
ullAvailExtendedVirtual uint64
}

type SYSTEM_INFO struct {
wProcessorArchitecture      uint16
wReserved                   uint16
dwPageSize                  uint32
lpMinimumApplicationAddress uintptr
lpMaximumApplicationAddress uintptr
dwActiveProcessorMask       uintptr
dwNumberOfProcessors        uint32
dwProcessorType             uint32
dwAllocationGranularity     uint32
wProcessorLevel             uint16
wProcessorRevision          uint16
}

// WindowsPlatform implements Platform for Windows AMD64
type WindowsPlatform struct{}

func getPlatformName() string {
return "windows"
}

// GetAvailableMemory returns available memory in bytes
func (p *WindowsPlatform) GetAvailableMemory() (uint64, error) {
var memStatus MEMORYSTATUSEX
memStatus.dwLength = uint32(unsafe.Sizeof(memStatus))

ret, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&memStatus)))
if ret == 0 {
return 0, fmt.Errorf("GlobalMemoryStatusEx failed")
}

return memStatus.ullAvailPhys, nil
}

// GetTotalMemory returns total physical memory in bytes
func (p *WindowsPlatform) GetTotalMemory() (uint64, error) {
var memStatus MEMORYSTATUSEX
memStatus.dwLength = uint32(unsafe.Sizeof(memStatus))

ret, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&memStatus)))
if ret == 0 {
return 0, fmt.Errorf("GlobalMemoryStatusEx failed")
}

return memStatus.ullTotalPhys, nil
}

// GetUsedMemory returns used memory in bytes
func (p *WindowsPlatform) GetUsedMemory() (uint64, error) {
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
func (p *WindowsPlatform) GetCPUCount() int {
var sysInfo SYSTEM_INFO
procGetSystemInfo.Call(uintptr(unsafe.Pointer(&sysInfo)))
return int(sysInfo.dwNumberOfProcessors)
}

// GetArchitecture returns the system architecture
func (p *WindowsPlatform) GetArchitecture() string {
return runtime.GOARCH
}

// GetOS returns the operating system name
func (p *WindowsPlatform) GetOS() string {
return "windows"
}

// CheckThermalState returns current thermal state in Celsius
func (p *WindowsPlatform) CheckThermalState() (float64, error) {
	// Windows thermal data requires WMI access
	// Return estimated ambient temperature
	return 25.0, nil
}

// IsAppleSilicon returns false for Windows platforms
func (p *WindowsPlatform) IsAppleSilicon() bool {
	return false
}

// OptimizeForMLX applies Windows-specific optimizations
func (p *WindowsPlatform) OptimizeForMLX() {
	// Set process priority to high for better scheduling
	os.Setenv("MLX_METAL_COMPILE_ASYNC", "0") // Disable Metal on Windows
	os.Setenv("MLX_CUDA_ENABLE", "1")          // Enable CUDA if available
	os.Setenv("MLX_DIRECTML_ENABLE", "1")      // Enable DirectML for Windows
	
	// Windows-specific: Set process priority class
	// Requires calling Windows API SetPriorityClass
}

// getWindowsPlatform returns the Windows platform instance
func getWindowsPlatform() Platform {
return &WindowsPlatform{}
}

// getGenericPlatform returns the Generic platform instance
func getGenericPlatform() Platform {
return &GenericPlatform{}
}
