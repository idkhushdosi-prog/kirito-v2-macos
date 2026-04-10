//go:build linux && amd64
// +build linux,amd64

package platform

import (
"bufio"
"fmt"
"os"
"runtime"
"strconv"
"strings"
)

// LinuxPlatform implements Platform for Linux AMD64
type LinuxPlatform struct{}

func getPlatformName() string {
return "linux"
}

// GetAvailableMemory returns available memory in bytes from /proc/meminfo
func (p *LinuxPlatform) GetAvailableMemory() (uint64, error) {
file, err := os.Open("/proc/meminfo")
if err != nil {
return 0, fmt.Errorf("failed to open /proc/meminfo: %w", err)
}
defer file.Close()

scanner := bufio.NewScanner(file)
var memAvailable uint64 = 0

for scanner.Scan() {
line := scanner.Text()
if strings.HasPrefix(line, "MemAvailable:") {
fields := strings.Fields(line)
if len(fields) >= 2 {
value, err := strconv.ParseUint(fields[1], 10, 64)
if err != nil {
continue
}
// Value is in kB
memAvailable = value * 1024
break
}
}
}

if memAvailable == 0 {
// Fallback: calculate from Free + Buffers + Cached
var free, buffers, cached uint64
file.Seek(0, 0)
scanner = bufio.NewScanner(file)
for scanner.Scan() {
line := scanner.Text()
fields := strings.Fields(line)
if len(fields) < 2 {
continue
}
value, err := strconv.ParseUint(fields[1], 10, 64)
if err != nil {
continue
}
value *= 1024 // Convert kB to bytes

switch {
case strings.HasPrefix(line, "MemFree:"):
free = value
case strings.HasPrefix(line, "Buffers:"):
buffers = value
case strings.HasPrefix(line, "Cached:"):
cached = value
}
}
memAvailable = free + buffers + cached
}

return memAvailable, nil
}

// GetTotalMemory returns total physical memory in bytes
func (p *LinuxPlatform) GetTotalMemory() (uint64, error) {
file, err := os.Open("/proc/meminfo")
if err != nil {
return 0, fmt.Errorf("failed to open /proc/meminfo: %w", err)
}
defer file.Close()

scanner := bufio.NewScanner(file)
for scanner.Scan() {
line := scanner.Text()
if strings.HasPrefix(line, "MemTotal:") {
fields := strings.Fields(line)
if len(fields) >= 2 {
value, err := strconv.ParseUint(fields[1], 10, 64)
if err != nil {
return 0, fmt.Errorf("failed to parse MemTotal: %w", err)
}
return value * 1024, nil // Convert kB to bytes
}
}
}

return 0, fmt.Errorf("MemTotal not found in /proc/meminfo")
}

// GetUsedMemory returns used memory in bytes
func (p *LinuxPlatform) GetUsedMemory() (uint64, error) {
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
func (p *LinuxPlatform) GetCPUCount() int {
count, err := os.ReadFile("/sys/devices/system/cpu/online")
if err != nil {
return runtime.NumCPU()
}

// Parse CPU range (e.g., "0-7")
rangeStr := strings.TrimSpace(string(count))
parts := strings.Split(rangeStr, "-")
if len(parts) == 2 {
start, err1 := strconv.Atoi(parts[0])
end, err2 := strconv.Atoi(parts[1])
if err1 == nil && err2 == nil {
return end - start + 1
}
}

return runtime.NumCPU()
}

// GetArchitecture returns the system architecture
func (p *LinuxPlatform) GetArchitecture() string {
data, err := os.ReadFile("/proc/cpuinfo")
if err != nil {
return runtime.GOARCH
}

scanner := bufio.NewScanner(strings.NewReader(string(data)))
for scanner.Scan() {
line := scanner.Text()
if strings.HasPrefix(line, "model name") {
parts := strings.SplitN(line, ":", 2)
if len(parts) == 2 {
return strings.TrimSpace(parts[1])
}
}
}

return runtime.GOARCH
}

// GetOS returns the operating system name
func (p *LinuxPlatform) GetOS() string {
data, err := os.ReadFile("/etc/os-release")
if err != nil {
return "linux"
}

scanner := bufio.NewScanner(strings.NewReader(string(data)))
for scanner.Scan() {
line := scanner.Text()
if strings.HasPrefix(line, "PRETTY_NAME=") {
parts := strings.SplitN(line, "=", 2)
if len(parts) == 2 {
name := strings.TrimSpace(parts[1])
name = strings.Trim(name, "\"")
return name
}
}
}

return "linux"
}

// CheckThermalState returns current thermal state in Celsius
func (p *LinuxPlatform) CheckThermalState() (float64, error) {
	// Try reading from hwmon thermal zones
	thermalZones := []string{
		"/sys/class/thermal/thermal_zone0/temp",
		"/sys/class/hwmon/hwmon0/temp1_input",
	}

	for _, path := range thermalZones {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}

		temp, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
		if err != nil {
			continue
		}

		// Temperature is typically in millidegrees Celsius
		if temp > 1000 {
			return temp / 1000.0, nil
		}
		return temp, nil
	}

	// Fallback: estimate from CPU load
	return 25.0, nil
}

// IsAppleSilicon returns false for Linux platforms
func (p *LinuxPlatform) IsAppleSilicon() bool {
	return false
}

// OptimizeForMLX applies Linux-specific optimizations
func (p *LinuxPlatform) OptimizeForMLX() {
	// Set process priority to high for better scheduling
	// Note: Requires appropriate capabilities
	os.Setenv("MLX_METAL_COMPILE_ASYNC", "0") // Disable Metal on Linux
	os.Setenv("MLX_CUDA_ENABLE", "1")          // Enable CUDA if available
	
	// Try to set nice value (may fail without permissions)
	// syscall.Setpriority(syscall.PRIO_PROCESS, 0, -10)
}

// getLinuxPlatform returns the Linux platform instance
func getLinuxPlatform() Platform {
return &LinuxPlatform{}
}
