package filesystem

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// FileManager управляет файлами внутри заданной директории.
type FileManager struct {
	root *os.Root
}

// NewFileManager создаёт файловый менеджер.
func NewFileManager(rootDir string) (*FileManager, error) {
	if strings.TrimSpace(rootDir) == "" {
		return nil, fmt.Errorf("root directory is empty")
	}

	absDir, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, fmt.Errorf("resolve root directory: %w", err)
	}

	if err := os.MkdirAll(absDir, 0700); err != nil {
		return nil, fmt.Errorf("create root directory: %w", err)
	}

	root, err := os.OpenRoot(absDir)
	if err != nil {
		return nil, fmt.Errorf("open root directory: %w", err)
	}

	return &FileManager{root: root}, nil
}

// Close закрывает файловый менеджер.
func (fm *FileManager) Close() error {
	if fm == nil || fm.root == nil {
		return nil
	}

	return fm.root.Close()
}

// validatePath проверяет относительный путь.
func (fm *FileManager) validatePath(path string) (string, error) {
	if fm == nil || fm.root == nil {
		return "", fmt.Errorf("file manager is not initialized")
	}

	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("file path is empty")
	}

	if filepath.IsAbs(path) {
		return "", fmt.Errorf("absolute paths are not allowed")
	}

	cleanPath := filepath.Clean(path)

	if cleanPath == "." ||
		cleanPath == ".." ||
		strings.HasPrefix(cleanPath, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("invalid file path")
	}

	return cleanPath, nil
}

// ReadFile читает содержимое файла.
func (fm *FileManager) ReadFile(path string) ([]byte, error) {
	cleanPath, err := fm.validatePath(path)
	if err != nil {
		return nil, err
	}

	file, err := fm.root.Open(cleanPath)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	return data, nil
}

// WriteFile создаёт файл или перезаписывает существующий.
func (fm *FileManager) WriteFile(path string, data []byte) error {
	cleanPath, err := fm.validatePath(path)
	if err != nil {
		return err
	}

	parent := filepath.Dir(cleanPath)

	if parent != "." {
		if err := fm.root.MkdirAll(parent, 0700); err != nil {
			return fmt.Errorf("create parent directory: %w", err)
		}
	}

	file, err := fm.root.OpenFile(
		cleanPath,
		os.O_WRONLY|os.O_CREATE|os.O_TRUNC,
		0600,
	)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}

	if err := file.Chmod(0600); err != nil {
		file.Close()
		return fmt.Errorf("set file permissions: %w", err)
	}

	_, writeErr := file.Write(data)
	closeErr := file.Close()

	if writeErr != nil {
		return fmt.Errorf("write file: %w", writeErr)
	}

	if closeErr != nil {
		return fmt.Errorf("close file: %w", closeErr)
	}

	return nil
}

// DeleteFile удаляет файл.
func (fm *FileManager) DeleteFile(path string) error {
	cleanPath, err := fm.validatePath(path)
	if err != nil {
		return err
	}

	file, err := fm.root.Open(cleanPath)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}

	info, statErr := file.Stat()
	closeErr := file.Close()

	if statErr != nil {
		return fmt.Errorf("get file information: %w", statErr)
	}

	if closeErr != nil {
		return fmt.Errorf("close file: %w", closeErr)
	}

	if info.IsDir() {
		return fmt.Errorf("path points to a directory")
	}

	if err := fm.root.Remove(cleanPath); err != nil {
		return fmt.Errorf("delete file: %w", err)
	}

	return nil
}
