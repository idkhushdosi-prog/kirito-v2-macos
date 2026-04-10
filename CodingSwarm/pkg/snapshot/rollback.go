package snapshot

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SnapshotManager handles workspace snapshots for rollback
type SnapshotManager struct {
	snapshotDir string
	workspaceDir string
}

// NewSnapshotManager creates a new snapshot manager
func NewSnapshotManager(snapshotDir, workspaceDir string) (*SnapshotManager, error) {
	if _, err := os.Stat(snapshotDir); os.IsNotExist(err) {
		if err := os.MkdirAll(snapshotDir, 0755); err != nil {
			return nil, err
		}
	}

	return &SnapshotManager{
		snapshotDir:  snapshotDir,
		workspaceDir: workspaceDir,
	}, nil
}

// CreateSnapshot creates a tar.gz snapshot of the workspace
func (m *SnapshotManager) CreateSnapshot(name string) (string, error) {
	timestamp := time.Now().Format("20060102-150405")
	filename := fmt.Sprintf("%s-%s.tar.gz", name, timestamp)
	snapshotPath := filepath.Join(m.snapshotDir, filename)

	// Create snapshot file
	outFile, err := os.Create(snapshotPath)
	if err != nil {
		return "", fmt.Errorf("failed to create snapshot file: %w", err)
	}
	defer outFile.Close()

	// Create gzip writer
	gzWriter := gzip.NewWriter(outFile)
	defer gzWriter.Close()

	// Create tar writer
	tarWriter := tar.NewWriter(gzWriter)
	defer tarWriter.Close()

	// Walk workspace directory
	err = filepath.Walk(m.workspaceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip the root directory itself
		if path == m.workspaceDir {
			return nil
		}

		// Get relative path
		relPath, err := filepath.Rel(m.workspaceDir, path)
		if err != nil {
			return err
		}

		// Skip hidden files and directories
		if strings.HasPrefix(filepath.Base(path), ".") {
			return nil
		}

		// Create tar header
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = relPath

		if err := tarWriter.WriteHeader(header); err != nil {
			return err
		}

		// If it's a file, write its contents
		if !info.IsDir() {
			fileData, err := os.Open(path)
			if err != nil {
				return err
			}
			defer fileData.Close()

			if _, err := io.Copy(tarWriter, fileData); err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		return "", fmt.Errorf("failed to walk workspace: %w", err)
	}

	return snapshotPath, nil
}

// RestoreSnapshot restores a workspace from a snapshot
func (m *SnapshotManager) RestoreSnapshot(snapshotPath string) error {
	// Open snapshot file
	file, err := os.Open(snapshotPath)
	if err != nil {
		return fmt.Errorf("failed to open snapshot: %w", err)
	}
	defer file.Close()

	// Create gzip reader
	gzReader, err := gzip.NewReader(file)
	if err != nil {
		return fmt.Errorf("failed to create gzip reader: %w", err)
	}
	defer gzReader.Close()

	// Create tar reader
	tarReader := tar.NewReader(gzReader)

	// Clear workspace
	if err := os.RemoveAll(m.workspaceDir); err != nil {
		return fmt.Errorf("failed to clear workspace: %w", err)
	}

	if err := os.MkdirAll(m.workspaceDir, 0755); err != nil {
		return fmt.Errorf("failed to recreate workspace: %w", err)
	}

	// Extract files
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read tar: %w", err)
		}

		targetPath := filepath.Join(m.workspaceDir, header.Name)

		// Create parent directories
		if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
			return err
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(targetPath, os.FileMode(header.Mode)); err != nil {
				return err
			}
		case tar.TypeReg:
			outFile, err := os.Create(targetPath)
			if err != nil {
				return err
			}

			if _, err := io.Copy(outFile, tarReader); err != nil {
				outFile.Close()
				return err
			}
			outFile.Close()

			if err := os.Chmod(targetPath, os.FileMode(header.Mode)); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown file type: %c", header.Typeflag)
		}
	}

	return nil
}

// ListSnapshots returns all available snapshots
func (m *SnapshotManager) ListSnapshots() ([]string, error) {
	files, err := os.ReadDir(m.snapshotDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read snapshot directory: %w", err)
	}

	var snapshots []string
	for _, file := range files {
		if filepath.Ext(file.Name()) == ".gz" {
			snapshots = append(snapshots, file.Name())
		}
	}

	return snapshots, nil
}

// GetLatestSnapshot returns the most recent snapshot
func (m *SnapshotManager) GetLatestSnapshot() (string, error) {
	snapshots, err := m.ListSnapshots()
	if err != nil {
		return "", err
	}

	if len(snapshots) == 0 {
		return "", fmt.Errorf("no snapshots available")
	}

	// Sort by name (timestamp ensures correct order)
	latest := snapshots[len(snapshots)-1]
	return filepath.Join(m.snapshotDir, latest), nil
}

// DeleteSnapshot removes a snapshot
func (m *SnapshotManager) DeleteSnapshot(name string) error {
	snapshotPath := filepath.Join(m.snapshotDir, name)
	return os.Remove(snapshotPath)
}

// CleanupOldSnapshots removes snapshots older than maxAge
func (m *SnapshotManager) CleanupOldSnapshots(maxAge time.Duration) error {
	files, err := os.ReadDir(m.snapshotDir)
	if err != nil {
		return err
	}

	now := time.Now()
	for _, file := range files {
		if filepath.Ext(file.Name()) != ".gz" {
			continue
		}

		info, err := file.Info()
		if err != nil {
			continue
		}

		if now.Sub(info.ModTime()) > maxAge {
			os.Remove(filepath.Join(m.snapshotDir, file.Name()))
		}
	}

	return nil
}

// CreatePreTaskSnapshot creates a snapshot before task execution
func (m *SnapshotManager) CreatePreTaskSnapshot(taskID string) (string, error) {
	name := fmt.Sprintf("pre-task-%s", taskID)
	return m.CreateSnapshot(name)
}

// RollbackToPreTask restores workspace to pre-task state
func (m *SnapshotManager) RollbackToPreTask(taskID string) error {
	// Find pre-task snapshot
	files, err := os.ReadDir(m.snapshotDir)
	if err != nil {
		return err
	}

	prefix := fmt.Sprintf("pre-task-%s-", taskID)
	var matchingSnapshot string

	for _, file := range files {
		if strings.HasPrefix(file.Name(), prefix) {
			matchingSnapshot = file.Name()
			break
		}
	}

	if matchingSnapshot == "" {
		return fmt.Errorf("pre-task snapshot not found for task %s", taskID)
	}

	return m.RestoreSnapshot(filepath.Join(m.snapshotDir, matchingSnapshot))
}
