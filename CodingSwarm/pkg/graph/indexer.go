package graph

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "github.com/mattn/go-sqlite3"
)

// CodeSnippet represents a piece of code from the graph
type CodeSnippet struct {
	Filepath  string `json:"filepath"`
	LineStart int    `json:"line_start"`
	LineEnd   int    `json:"line_end"`
	Type      string `json:"type"` // function, struct, interface, import, route
	Name      string `json:"name"`
	Signature string `json:"signature"`
	Content   string `json:"content"`
}

// Indexer builds and queries a semantic code graph
type Indexer struct {
	mu       sync.Mutex
	db       *sql.DB
	dbPath   string
	embeddingsPath string
}

// NewIndexer creates a new code indexer
func NewIndexer(dbPath, embeddingsPath string) (*Indexer, error) {
	if dbPath == "" {
		dbPath = "./graph/code_graph.db"
	}
	if embeddingsPath == "" {
		embeddingsPath = "./graph/embeddings.bin"
	}
	
	// Ensure directory exists
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create directory: %w", err)
	}
	
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	
	idx := &Indexer{
		db:       db,
		dbPath:   dbPath,
		embeddingsPath: embeddingsPath,
	}
	
	if err := idx.initSchema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}
	
	return idx, nil
}

// initSchema creates the database schema
func (idx *Indexer) initSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS code_elements (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		filepath TEXT NOT NULL,
		line_start INTEGER NOT NULL,
		line_end INTEGER NOT NULL,
		type TEXT NOT NULL,
		name TEXT NOT NULL,
		signature TEXT,
		content TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	
	CREATE VIRTUAL TABLE IF NOT EXISTS code_fts USING fts5(
		name, signature, content, filepath,
		content='code_elements',
		content_rowid='id'
	);
	
	CREATE INDEX IF NOT EXISTS idx_filepath ON code_elements(filepath);
	CREATE INDEX IF NOT EXISTS idx_type ON code_elements(type);
	CREATE INDEX IF NOT EXISTS idx_name ON code_elements(name);
	
	-- Triggers to keep FTS index in sync
	CREATE TRIGGER IF NOT EXISTS code_ai AFTER INSERT ON code_elements BEGIN
		INSERT INTO code_fts(rowid, name, signature, content, filepath)
		VALUES (new.id, new.name, new.signature, new.content, new.filepath);
	END;
	
	CREATE TRIGGER IF NOT EXISTS code_ad AFTER DELETE ON code_elements BEGIN
		INSERT INTO code_fts(code_fts, rowid, name, signature, content, filepath)
		VALUES ('delete', old.id, old.name, old.signature, old.content, old.filepath);
	END;
	
	CREATE TRIGGER IF NOT EXISTS code_au AFTER UPDATE ON code_elements BEGIN
		INSERT INTO code_fts(code_fts, rowid, name, signature, content, filepath)
		VALUES ('delete', old.id, old.name, old.signature, old.content, old.filepath);
		INSERT INTO code_fts(rowid, name, signature, content, filepath)
		VALUES (new.id, new.name, new.signature, new.content, new.filepath);
	END;
	`
	
	_, err := idx.db.Exec(schema)
	return err
}

// IndexFile parses a source file and extracts code elements
func (idx *Indexer) IndexFile(filepath string) error {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	
	data, err := os.ReadFile(filepath)
	if err != nil {
		return fmt.Errorf("failed to read file: %w", err)
	}
	
	content := string(data)
	lines := strings.Split(content, "\n")
	
	// Delete existing entries for this file
	_, err = idx.db.Exec("DELETE FROM code_elements WHERE filepath = ?", filepath)
	if err != nil {
		return err
	}
	
	// Parse based on file extension
	ext := filepath.Ext(filepath)
	switch ext {
	case ".go":
		return idx.indexGoFile(filepath, lines, content)
	case ".py":
		return idx.indexPythonFile(filepath, lines, content)
	case ".ts", ".tsx", ".js", ".jsx":
		return idx.indexTypeScriptFile(filepath, lines, content)
	default:
		return nil // Skip unsupported files
	}
}

// indexGoFile indexes a Go source file
func (idx *Indexer) indexGoFile(filepath string, lines []string, content string) error {
	tx, err := idx.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	
	for i, line := range lines {
		line = strings.TrimSpace(line)
		
		// Detect functions
		if strings.HasPrefix(line, "func ") {
			parts := strings.Fields(strings.TrimPrefix(line, "func "))
			if len(parts) > 0 {
				name := parts[0]
				if idx := strings.Index(name, "("); idx != -1 {
					name = name[:idx]
				}
				
				_, err := tx.Exec(
					`INSERT INTO code_elements (filepath, line_start, line_end, type, name, signature, content)
					 VALUES (?, ?, ?, ?, ?, ?, ?)`,
					filepath, i+1, i+1, "function", name, line, line,
				)
				if err != nil {
					return err
				}
			}
		}
		
		// Detect structs
		if strings.HasPrefix(line, "type ") && strings.Contains(line, "struct") {
			parts := strings.Fields(strings.TrimPrefix(line, "type "))
			if len(parts) > 0 {
				name := parts[0]
				_, err := tx.Exec(
					`INSERT INTO code_elements (filepath, line_start, line_end, type, name, signature, content)
					 VALUES (?, ?, ?, ?, ?, ?, ?)`,
					filepath, i+1, i+1, "struct", name, line, line,
				)
				if err != nil {
					return err
				}
			}
		}
		
		// Detect interfaces
		if strings.HasPrefix(line, "type ") && strings.Contains(line, "interface") {
			parts := strings.Fields(strings.TrimPrefix(line, "type "))
			if len(parts) > 0 {
				name := parts[0]
				_, err := tx.Exec(
					`INSERT INTO code_elements (filepath, line_start, line_end, type, name, signature, content)
					 VALUES (?, ?, ?, ?, ?, ?, ?)`,
					filepath, i+1, i+1, "interface", name, line, line,
				)
				if err != nil {
					return err
				}
			}
		}
	}
	
	return tx.Commit()
}

// indexPythonFile indexes a Python source file
func (idx *Indexer) indexPythonFile(filepath string, lines []string, content string) error {
	tx, err := idx.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	
	for i, line := range lines {
		line = strings.TrimSpace(line)
		
		// Detect functions
		if strings.HasPrefix(line, "def ") {
			parts := strings.Fields(strings.TrimPrefix(line, "def "))
			if len(parts) > 0 {
				name := strings.Split(parts[0], "(")[0]
				_, err := tx.Exec(
					`INSERT INTO code_elements (filepath, line_start, line_end, type, name, signature, content)
					 VALUES (?, ?, ?, ?, ?, ?, ?)`,
					filepath, i+1, i+1, "function", name, line, line,
				)
				if err != nil {
					return err
				}
			}
		}
		
		// Detect classes
		if strings.HasPrefix(line, "class ") {
			parts := strings.Fields(strings.TrimPrefix(line, "class "))
			if len(parts) > 0 {
				name := strings.Split(parts[0], "(")[0]
				_, err := tx.Exec(
					`INSERT INTO code_elements (filepath, line_start, line_end, type, name, signature, content)
					 VALUES (?, ?, ?, ?, ?, ?, ?)`,
					filepath, i+1, i+1, "class", name, line, line,
				)
				if err != nil {
					return err
				}
			}
		}
	}
	
	return tx.Commit()
}

// indexTypeScriptFile indexes a TypeScript/JavaScript source file
func (idx *Indexer) indexTypeScriptFile(filepath string, lines []string, content string) error {
	tx, err := idx.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	
	for i, line := range lines {
		line = strings.TrimSpace(line)
		
		// Detect functions
		if strings.HasPrefix(line, "function ") || strings.HasPrefix(line, "const ") || 
		   strings.HasPrefix(line, "let ") || strings.HasPrefix(line, "var ") {
			if strings.Contains(line, "=>") || strings.Contains(line, "function") {
				var name string
				if strings.HasPrefix(line, "function ") {
					parts := strings.Fields(strings.TrimPrefix(line, "function "))
					if len(parts) > 0 {
						name = strings.Split(parts[0], "(")[0]
					}
				} else {
					parts := strings.Fields(strings.TrimPrefix(line, "const "))
					if len(parts) > 0 {
						name = strings.Split(parts[0], "=")[0]
					}
				}
				
				if name != "" {
					_, err := tx.Exec(
						`INSERT INTO code_elements (filepath, line_start, line_end, type, name, signature, content)
						 VALUES (?, ?, ?, ?, ?, ?, ?)`,
						filepath, i+1, i+1, "function", name, line, line,
					)
					if err != nil {
						return err
					}
				}
			}
		}
		
		// Detect interfaces/types
		if strings.HasPrefix(line, "interface ") || strings.HasPrefix(line, "type ") {
			parts := strings.Fields(line)
			if len(parts) > 1 {
				name := parts[1]
				_, err := tx.Exec(
					`INSERT INTO code_elements (filepath, line_start, line_end, type, name, signature, content)
					 VALUES (?, ?, ?, ?, ?, ?, ?)`,
					filepath, i+1, i+1, "interface", name, line, line,
				)
				if err != nil {
					return err
				}
			}
		}
	}
	
	return tx.Commit()
}

// Query searches the code graph for relevant snippets
func (idx *Indexer) Query(query string, limit int) ([]CodeSnippet, error) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	
	if limit <= 0 {
		limit = 10
	}
	
	rows, err := idx.db.Query(`
		SELECT filepath, line_start, line_end, type, name, signature, content
		FROM code_elements
		WHERE code_elements MATCH ?
		LIMIT ?
	`, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	snippets := make([]CodeSnippet, 0)
	for rows.Next() {
		var s CodeSnippet
		if err := rows.Scan(&s.Filepath, &s.LineStart, &s.LineEnd, &s.Type, &s.Name, &s.Signature, &s.Content); err != nil {
			continue
		}
		snippets = append(snippets, s)
	}
	
	return snippets, rows.Err()
}

// GetByFilepath retrieves all code elements from a specific file
func (idx *Indexer) GetByFilepath(filepath string) ([]CodeSnippet, error) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	
	rows, err := idx.db.Query(`
		SELECT filepath, line_start, line_end, type, name, signature, content
		FROM code_elements
		WHERE filepath = ?
		ORDER BY line_start
	`, filepath)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	snippets := make([]CodeSnippet, 0)
	for rows.Next() {
		var s CodeSnippet
		if err := rows.Scan(&s.Filepath, &s.LineStart, &s.LineEnd, &s.Type, &s.Name, &s.Signature, &s.Content); err != nil {
			continue
		}
		snippets = append(snippets, s)
	}
	
	return snippets, rows.Err()
}

// GetByType retrieves code elements of a specific type
func (idx *Indexer) GetByType(elementType string, limit int) ([]CodeSnippet, error) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	
	if limit <= 0 {
		limit = 50
	}
	
	rows, err := idx.db.Query(`
		SELECT filepath, line_start, line_end, type, name, signature, content
		FROM code_elements
		WHERE type = ?
		LIMIT ?
	`, elementType, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	snippets := make([]CodeSnippet, 0)
	for rows.Next() {
		var s CodeSnippet
		if err := rows.Scan(&s.Filepath, &s.LineStart, &s.LineEnd, &s.Type, &s.Name, &s.Signature, &s.Content); err != nil {
			continue
		}
		snippets = append(snippets, s)
	}
	
	return snippets, rows.Err()
}

// Close closes the database connection
func (idx *Indexer) Close() error {
	if idx.db != nil {
		return idx.db.Close()
	}
	return nil
}

// ExportJSON exports the entire code graph as JSON
func (idx *Indexer) ExportJSON() ([]byte, error) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	
	rows, err := idx.db.Query(`
		SELECT filepath, line_start, line_end, type, name, signature, content
		FROM code_elements
		ORDER BY filepath, line_start
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	
	snippets := make([]CodeSnippet, 0)
	for rows.Next() {
		var s CodeSnippet
		if err := rows.Scan(&s.Filepath, &s.LineStart, &s.LineEnd, &s.Type, &s.Name, &s.Signature, &s.Content); err != nil {
			continue
		}
		snippets = append(snippets, s)
	}
	
	if err := rows.Err(); err != nil {
		return nil, err
	}
	
	return json.MarshalIndent(snippets, "", "  ")
}
