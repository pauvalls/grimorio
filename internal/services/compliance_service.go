package services

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/pauvalls/grimorio/internal/compliance"
)

// ComplianceService runs deterministic SRD 5.2.1 / CC-BY-4.0 checks on
// campaigns, arbitrary content paths and the repository's shipped assets.
type ComplianceService struct {
	baseDir string
}

// NewComplianceService creates a compliance service whose campaign scans are
// rooted at baseDir (the campaigns directory).
func NewComplianceService(baseDir string) *ComplianceService {
	return &ComplianceService{baseDir: baseDir}
}

// CheckCampaign scans a campaign directory for protected terms and verifies
// that the required SRD attribution is present (missing attribution is a
// warning; protected terms are errors).
func (s *ComplianceService) CheckCampaign(campaign string) (*compliance.Report, error) {
	if campaign == "" {
		return nil, fmt.Errorf("campaign is required")
	}
	dir := filepath.Join(s.baseDir, campaign)
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("campaign %q not found: %w", campaign, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("campaign path %q is not a directory", dir)
	}
	report, err := compliance.ScanDir(dir, compliance.ScanOptions{RequireAttribution: true})
	if err != nil {
		return nil, err
	}
	report.Target = campaign
	return &report, nil
}

// CheckPath scans an arbitrary file or directory. Attribution is optional so
// ad-hoc scans can inspect drafts before export.
func (s *ComplianceService) CheckPath(target string) (*compliance.Report, error) {
	if target == "" {
		return nil, fmt.Errorf("path is required")
	}
	info, err := os.Stat(target)
	if err != nil {
		return nil, fmt.Errorf("path %q not accessible: %w", target, err)
	}
	if info.IsDir() {
		report, err := compliance.ScanDir(target, compliance.ScanOptions{})
		if err != nil {
			return nil, err
		}
		return &report, nil
	}
	violations, err := compliance.ScanFile(target)
	if err != nil {
		return nil, err
	}
	text, err := os.ReadFile(target)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", target, err)
	}
	report := compliance.Report{
		Passed:             true,
		Target:             target,
		Policy:             compliance.PolicyInfo(),
		AttributionPresent: compliance.HasAttribution(string(text)),
		Violations:         violations,
		FilesScanned:       1,
	}
	for _, v := range violations {
		if v.Severity == "error" {
			report.Passed = false
			break
		}
	}
	return &report, nil
}

// CheckRepo scans the repository's shipped content targets (README, skills,
// agents, docs, embedded rules data). Legal-policy allowlist files are
// excluded by compliance.ScanRepo.
func (s *ComplianceService) CheckRepo(root string) (*compliance.Report, error) {
	if root == "" {
		root = "."
	}
	report, err := compliance.ScanRepo(root)
	if err != nil {
		return nil, err
	}
	return &report, nil
}
