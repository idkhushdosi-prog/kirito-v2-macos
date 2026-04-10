package compliance

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// SBOM represents a Software Bill of Materials
type SBOM struct {
	SPDXVersion    string      `json:"spdxVersion"`
	DataLicense    string      `json:"dataLicense"`
	SPDXID         string      `json:"SPDXID"`
	DocumentName   string      `json:"documentName"`
	DocumentNamespace string   `json:"documentNamespace"`
	CreationInfo   CreationInfo `json:"creationInfo"`
	Packages       []Package   `json:"packages"`
}

// CreationInfo contains SBOM metadata
type CreationInfo struct {
	Created            string   `json:"created"`
	Creators           []string `json:"creators"`
	LicenseListVersion string   `json:"licenseListVersion"`
}

// Package represents a software package in the SBOM
type Package struct {
	SPDXID             string   `json:"SPDXID"`
	Name               string   `json:"name"`
	VersionInfo        string   `json:"versionInfo"`
	DownloadLocation   string   `json:"downloadLocation"`
	FilesAnalyzed      bool     `json:"filesAnalyzed"`
	LicenseConcluded   string   `json:"licenseConcluded"`
	LicenseDeclared    string   `json:"licenseDeclared"`
	CopyrightText      string   `json:"copyrightText"`
	Checksums          []Checksum `json:"checksums,omitempty"`
	ExternalRefs       []ExternalRef `json:"externalRefs,omitempty"`
}

// Checksum is a cryptographic hash
type Checksum struct {
	Algorithm string `json:"algorithm"`
	ChecksumValue string `json:"checksumValue"`
}

// ExternalRef points to external package information
type ExternalRef struct {
	ReferenceCategory string `json:"referenceCategory"`
	ReferenceType     string `json:"referenceType"`
	ReferenceLocator  string `json:"referenceLocator"`
}

// Vulnerability represents a CVE finding
type Vulnerability struct {
	ID          string    `json:"id"`
	Package     string    `json:"package"`
	Version     string    `json:"version"`
	Severity    string    `json:"severity"`
	Description string    `json:"description"`
	FixedIn     string    `json:"fixed_in_version,omitempty"`
	FoundAt     time.Time `json:"found_at"`
}

// LicenseViolation represents a license compatibility issue
type LicenseViolation struct {
	Package       string `json:"package"`
	License       string `json:"license"`
	ConflictType  string `json:"conflict_type"`
	Explanation   string `json:"explanation"`
}

// Scanner performs compliance scanning
type Scanner struct {
	mu              sync.Mutex
	sbomDir         string
	vulnerabilities []Vulnerability
	licenses        map[string]string // package -> license
	policy          CompliancePolicy
}

// CompliancePolicy defines allowed/denied licenses and severity thresholds
type CompliancePolicy struct {
	AllowedLicenses    []string `json:"allowed_licenses"`
	DeniedLicenses     []string `json:"denied_licenses"`
	MaxSeverity        string   `json:"max_severity"` // "low", "medium", "high", "critical"
	BlockCriticalCVEs  bool     `json:"block_critical_cves"`
}

// NewScanner creates a new compliance scanner
func NewScanner(sbomDir string, policy CompliancePolicy) *Scanner {
	if sbomDir == "" {
		sbomDir = "./compliance/sbom"
	}
	
	return &Scanner{
		sbomDir:         sbomDir,
		vulnerabilities: make([]Vulnerability, 0),
		licenses:        make(map[string]string),
		policy:          policy,
	}
}

// ScanGoModules scans go.mod for dependencies
func (s *Scanner) ScanGoModules(goModPath string) (*SBOM, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	data, err := os.ReadFile(goModPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read go.mod: %w", err)
	}
	
	sbom := s.createBaseSBOM("go-modules")
	packages := make([]Package, 0)
	
	// Parse go.mod (simplified parser)
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "require ") && !strings.HasPrefix(line, "\t") {
			continue
		}
		
		line = strings.TrimPrefix(line, "require ")
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		
		pkgPath := parts[0]
		version := parts[1]
		
		// Extract package name from path
		name := pkgPath
		if idx := strings.LastIndex(pkgPath, "/"); idx != -1 {
			name = pkgPath[idx+1:]
		}
		
		pkg := Package{
			SPDXID:           fmt.Sprintf("SPDXRef-Package-%s", sanitizeName(name)),
			Name:             name,
			VersionInfo:      version,
			DownloadLocation: fmt.Sprintf("https://%s/archive/%s.tar.gz", pkgPath, version),
			FilesAnalyzed:    false,
			LicenseConcluded: "NOASSERTION",
			LicenseDeclared:  "NOASSERTION",
			CopyrightText:    "NOASSERTION",
		}
		
		packages = append(packages, pkg)
		s.licenses[name] = "unknown"
	}
	
	sbom.Packages = packages
	
	if err := s.saveSBOM(sbom); err != nil {
		return sbom, fmt.Errorf("failed to save SBOM: %w", err)
	}
	
	return sbom, nil
}

// ScanNPM scans package.json for dependencies
func (s *Scanner) ScanNPM(packageJSONPath string) (*SBOM, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	data, err := os.ReadFile(packageJSONPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read package.json: %w", err)
	}
	
	var pkgJSON struct {
		Name         string            `json:"name"`
		Version      string            `json:"version"`
		Dependencies map[string]string `json:"dependencies"`
	}
	
	if err := json.Unmarshal(data, &pkgJSON); err != nil {
		return nil, fmt.Errorf("failed to parse package.json: %w", err)
	}
	
	sbom := s.createBaseSBOM(fmt.Sprintf("npm-%s", pkgJSON.Name))
	packages := make([]Package, 0)
	
	for depName, version := range pkgJSON.Dependencies {
		pkg := Package{
			SPDXID:           fmt.Sprintf("SPDXRef-Package-%s", sanitizeName(depName)),
			Name:             depName,
			VersionInfo:      version,
			DownloadLocation: fmt.Sprintf("https://registry.npmjs.org/%s/-/%s.tgz", depName, strings.TrimPrefix(version, "^")),
			FilesAnalyzed:    false,
			LicenseConcluded: "NOASSERTION",
			LicenseDeclared:  "NOASSERTION",
			CopyrightText:    "NOASSERTION",
		}
		
		packages = append(packages, pkg)
		s.licenses[depName] = "unknown"
	}
	
	sbom.Packages = packages
	
	if err := s.saveSBOM(sbom); err != nil {
		return sbom, fmt.Errorf("failed to save SBOM: %w", err)
	}
	
	return sbom, nil
}

// ScanPython scans requirements.txt for dependencies
func (s *Scanner) ScanPython(requirementsPath string) (*SBOM, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	data, err := os.ReadFile(requirementsPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read requirements.txt: %w", err)
	}
	
	sbom := s.createBaseSBOM("python-requirements")
	packages := make([]Package, 0)
	
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		
		// Parse package==version or package>=version
		parts := strings.Split(line, "==")
		if len(parts) != 2 {
			parts = strings.Split(line, ">=")
		}
		
		name := strings.TrimSpace(parts[0])
		version := ""
		if len(parts) > 1 {
			version = strings.TrimSpace(parts[1])
		}
		
		pkg := Package{
			SPDXID:           fmt.Sprintf("SPDXRef-Package-%s", sanitizeName(name)),
			Name:             name,
			VersionInfo:      version,
			DownloadLocation: fmt.Sprintf("https://pypi.org/project/%s/%s/", name, version),
			FilesAnalyzed:    false,
			LicenseConcluded: "NOASSERTION",
			LicenseDeclared:  "NOASSERTION",
			CopyrightText:    "NOASSERTION",
		}
		
		packages = append(packages, pkg)
		s.licenses[name] = "unknown"
	}
	
	sbom.Packages = packages
	
	if err := s.saveSBOM(sbom); err != nil {
		return sbom, fmt.Errorf("failed to save SBOM: %w", err)
	}
	
	return sbom, nil
}

// FlagCVEs adds vulnerabilities to the scan results
func (s *Scanner) FlagCVEs(vulns []Vulnerability) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.vulnerabilities = append(s.vulnerabilities, vulns...)
}

// CheckLicenses validates licenses against policy
func (s *Scanner) CheckLicenses() []LicenseViolation {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	violations := make([]LicenseViolation, 0)
	
	for pkg, license := range s.licenses {
		// Check if license is denied
		for _, denied := range s.policy.DeniedLicenses {
			if strings.EqualFold(license, denied) {
				violations = append(violations, LicenseViolation{
					Package:      pkg,
					License:      license,
					ConflictType: "denied_license",
					Explanation:  fmt.Sprintf("License %s is explicitly denied by policy", license),
				})
			}
		}
		
		// Check if license is not in allowed list (if specified)
		if len(s.policy.AllowedLicenses) > 0 {
			allowed := false
			for _, allowedLic := range s.policy.AllowedLicenses {
				if strings.EqualFold(license, allowedLic) {
					allowed = true
					break
				}
			}
			if !allowed && license != "unknown" {
				violations = append(violations, LicenseViolation{
					Package:      pkg,
					License:      license,
					ConflictType: "unlisted_license",
					Explanation:  fmt.Sprintf("License %s is not in the allowed list", license),
				})
			}
		}
	}
	
	return violations
}

// HasCriticalCVEs checks if any critical CVEs were found
func (s *Scanner) HasCriticalCVEs() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	for _, vuln := range s.vulnerabilities {
		if strings.EqualFold(vuln.Severity, "critical") {
			return true
		}
	}
	return false
}

// GetVulnerabilities returns all found vulnerabilities
func (s *Scanner) GetVulnerabilities() []Vulnerability {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.vulnerabilities
}

// createBaseSBOM creates a new SBOM with standard metadata
func (s *Scanner) createBaseSBOM(name string) *SBOM {
	return &SBOM{
		SPDXVersion:    "SPDX-2.3",
		DataLicense:    "CC0-1.0",
		SPDXID:         "SPDXRef-DOCUMENT",
		DocumentName:   fmt.Sprintf("sbom-%s", name),
		DocumentNamespace: fmt.Sprintf("https://codingswarm.io/sbom/%s-%d", name, time.Now().Unix()),
		CreationInfo: CreationInfo{
			Created:            time.Now().UTC().Format(time.RFC3339),
			Creators:           []string{"Tool: CodingSwarm-Compliance-Scanner"},
			LicenseListVersion: "3.19",
		},
		Packages: make([]Package, 0),
	}
}

// saveSBOM persists an SBOM to disk
func (s *Scanner) saveSBOM(sbom *SBOM) error {
	if err := os.MkdirAll(s.sbomDir, 0755); err != nil {
		return err
	}
	
	filename := filepath.Join(s.sbomDir, fmt.Sprintf("%s_%d.json", 
		sbom.DocumentName, time.Now().Unix()))
	
	data, err := json.MarshalIndent(sbom, "", "  ")
	if err != nil {
		return err
	}
	
	return os.WriteFile(filename, data, 0644)
}

// sanitizeName makes a string safe for use in SPDX IDs
func sanitizeName(name string) string {
	result := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || 
		   (r >= '0' && r <= '9') || r == '-' || r == '.' {
			return r
		}
		return '_'
	}, name)
	return result
}

// GenerateReport creates a comprehensive compliance report
func (s *Scanner) GenerateReport() (map[string]interface{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	// Sort vulnerabilities by severity
	severityOrder := map[string]int{"critical": 0, "high": 1, "medium": 2, "low": 3}
	sort.Slice(s.vulnerabilities, func(i, j int) bool {
		return severityOrder[strings.ToLower(s.vulnerabilities[i].Severity)] < 
		       severityOrder[strings.ToLower(s.vulnerabilities[j].Severity)]
	})
	
	report := map[string]interface{}{
		"generated_at":      time.Now().UTC().Format(time.RFC3339),
		"total_packages":    len(s.licenses),
		"vulnerabilities":   s.vulnerabilities,
		"has_critical_cves": s.HasCriticalCVEs(),
		"license_violations": s.CheckLicenses(),
		"policy_compliant":  len(s.CheckLicenses()) == 0 && (!s.policy.BlockCriticalCVEs || !s.HasCriticalCVEs()),
	}
	
	return report, nil
}
