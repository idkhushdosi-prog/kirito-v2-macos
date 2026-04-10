//go:build !darwin && !linux && !windows
// +build !darwin,!linux,!windows

package platform

import "runtime"

// GenericPlatform is a fallback implementation for unsupported platforms
type GenericPlatform struct{}

func getPlatformName() string {
return "generic"
}

func (p *GenericPlatform) GetAvailableMemory() (uint64, error) {
return 0, nil
}

func (p *GenericPlatform) GetTotalMemory() (uint64, error) {
return 0, nil
}

func (p *GenericPlatform) GetUsedMemory() (uint64, error) {
return 0, nil
}

func (p *GenericPlatform) GetCPUCount() int {
return runtime.NumCPU()
}

func (p *GenericPlatform) GetArchitecture() string {
return runtime.GOARCH
}

func (p *GenericPlatform) GetOS() string {
return runtime.GOOS
}

func (p *GenericPlatform) CheckThermalState() (float64, error) {
	return 25.0, nil
}

// IsAppleSilicon returns false for generic platforms
func (p *GenericPlatform) IsAppleSilicon() bool {
	return false
}

// OptimizeForMLX is a no-op for generic platforms
func (p *GenericPlatform) OptimizeForMLX() {
	// Not supported on generic platforms
}

// getGenericPlatform returns the Generic platform instance
func getGenericPlatform() Platform {
return &GenericPlatform{}
}
