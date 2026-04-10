package platform

import (
	"runtime"
	"sync"
)

// Platform defines the interface for platform-specific operations
type Platform interface {
	GetAvailableMemory() (uint64, error)
	GetTotalMemory() (uint64, error)
	GetUsedMemory() (uint64, error)
	GetCPUCount() int
	GetArchitecture() string
	GetOS() string
	CheckThermalState() (float64, error)
	IsAppleSilicon() bool
	OptimizeForMLX()
}

var (
	currentPlatform Platform
	platformOnce    sync.Once
)

// GetPlatform returns the current platform implementation
func GetPlatform() Platform {
	platformOnce.Do(func() {
		switch runtime.GOOS {
		case "darwin":
			if runtime.GOARCH == "arm64" {
				currentPlatform = getDarwinPlatform()
			} else {
				currentPlatform = getGenericPlatform()
			}
		case "linux":
			currentPlatform = getLinuxPlatform()
		case "windows":
			currentPlatform = getWindowsPlatform()
		default:
			currentPlatform = getGenericPlatform()
		}
	})
	return currentPlatform
}

// Helper functions to get platform instances (implemented in platform-specific files)
// These are declared here but implemented in the respective platform files

// GetAvailableMemory returns available memory in bytes (delegated to platform)
func GetAvailableMemory() (uint64, error) {
	return GetPlatform().GetAvailableMemory()
}

// GetTotalMemory returns total physical memory in bytes
func GetTotalMemory() (uint64, error) {
	return GetPlatform().GetTotalMemory()
}

// GetUsedMemory returns used memory in bytes
func GetUsedMemory() (uint64, error) {
	return GetPlatform().GetUsedMemory()
}

// GetCPUCount returns the number of CPU cores
func GetCPUCount() int {
	return GetPlatform().GetCPUCount()
}

// GetArchitecture returns the system architecture
func GetArchitecture() string {
	return GetPlatform().GetArchitecture()
}

// GetOS returns the operating system name
func GetOS() string {
	return GetPlatform().GetOS()
}

// CheckThermalState returns current thermal state in Celsius
func CheckThermalState() (float64, error) {
	return GetPlatform().CheckThermalState()
}

// IsAppleSilicon returns true if running on Apple Silicon (M1/M2/M3)
func IsAppleSilicon() bool {
	return GetPlatform().IsAppleSilicon()
}

// OptimizeForMLX applies MLX-specific optimizations for the current platform
func OptimizeForMLX() {
	GetPlatform().OptimizeForMLX()
}
