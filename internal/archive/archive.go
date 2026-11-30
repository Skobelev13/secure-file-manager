package archive

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxArchiveEntries = 1000
	maxSingleFileSize = 100 * 1024 * 1024
	maxArchiveSize    = 256 * 1024 * 1024
)

// CreateZIP создает ZIP-архив из содержимого директории.
func CreateZIP(sourceDir, zipPath string) error {
	sourceDir, err := filepath.Abs(sourceDir)
	if err != nil {
		return err
	}

	zipPath, err = filepath.Abs(zipPath)
	if err != nil {
		return err
	}

	info, err := os.Stat(sourceDir)
	if err != nil {
		return fmt.Errorf("source directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("source path is not a directory")
	}

	if err := os.MkdirAll(filepath.Dir(zipPath), 0750); err != nil {
		return err
	}

	file, err := os.Create(zipPath)
	if err != nil {
		return err
	}

	writer := zip.NewWriter(file)

	walkErr := filepath.WalkDir(sourceDir, func(
		filePath string,
		entry os.DirEntry,
		err error,
	) error {
		if err != nil {
			return err
		}

		if filePath == sourceDir {
			return nil
		}

		// Не добавляем создаваемый архив в самого себя.
		if filePath == zipPath {
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}

		// Не архивируем символические ссылки.
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlinks are not allowed: %s", filePath)
		}

		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported file type: %s", filePath)
		}

		relativePath, err := filepath.Rel(sourceDir, filePath)
		if err != nil {
			return err
		}

		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}

		header.Name = filepath.ToSlash(relativePath)

		if info.IsDir() {
			header.Name += "/"
		}

		header.Method = zip.Deflate

		writerEntry, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		src, err := os.Open(filePath)
		if err != nil {
			return err
		}

		_, copyErr := io.Copy(writerEntry, src)
		closeErr := src.Close()

		if copyErr != nil {
			return copyErr
		}

		return closeErr
	})

	writerErr := writer.Close()
	fileErr := file.Close()

	if walkErr != nil {
		return walkErr
	}
	if writerErr != nil {
		return writerErr
	}
	return fileErr
}

// safeArchivePath проверяет путь внутри ZIP-архива.
func safeArchivePath(root, name string) (string, error) {
	if name == "" || strings.ContainsRune(name, '\x00') {
		return "", fmt.Errorf("invalid archive path")
	}

	// Запрещаем обход каталогов через обратные слеши.
	name = strings.ReplaceAll(name, "\\", "/")

	if strings.HasPrefix(name, "/") ||
		(len(name) >= 2 && name[1] == ':') {
		return "", fmt.Errorf("absolute path is not allowed: %s", name)
	}

	clean := path.Clean(name)

	if clean == "." || clean == ".." ||
		strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("path traversal detected: %s", name)
	}

	target := filepath.Join(root, filepath.FromSlash(clean))

	relative, err := filepath.Rel(root, target)
	if err != nil {
		return "", err
	}

	if relative == ".." ||
		strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("path outside destination: %s", name)
	}

	return target, nil
}

// ensureDirectory создает директории,
// не допуская прохождения через символические ссылки.
func ensureDirectory(root, dir string) error {
	relative, err := filepath.Rel(root, dir)
	if err != nil {
		return err
	}

	current := root

	if relative == "." {
		return nil
	}

	for _, part := range strings.Split(relative, string(os.PathSeparator)) {
		current = filepath.Join(current, part)

		info, err := os.Lstat(current)

		if os.IsNotExist(err) {
			if err := os.Mkdir(current, 0750); err != nil {
				return err
			}
			info, err = os.Lstat(current)
		}

		if err != nil {
			return err
		}

		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe directory: %s", current)
		}
	}

	return nil
}

// ExtractZIP безопасно извлекает ZIP-архив.
func ExtractZIP(zipPath, destDir string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open ZIP: %w", err)
	}
	defer reader.Close()

	if err := os.MkdirAll(destDir, 0750); err != nil {
		return err
	}

	destDir, err = filepath.Abs(destDir)
	if err != nil {
		return err
	}

	destDir, err = filepath.EvalSymlinks(destDir)
	if err != nil {
		return err
	}

	if len(reader.File) > maxArchiveEntries {
		return fmt.Errorf("archive contains too many entries: %d", len(reader.File))
	}

	var totalExtracted uint64
	for _, entry := range reader.File {
		target, err := safeArchivePath(destDir, entry.Name)
		if err != nil {
			return err
		}

		mode := entry.Mode()

		// Запрещаем символические ссылки и специальные файлы.
		if mode&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink is not allowed: %s", entry.Name)
		}

		isDir := entry.FileInfo().IsDir()

		if !isDir {
			if entry.UncompressedSize64 > maxSingleFileSize {
				return fmt.Errorf("file exceeds extraction limit: %s", entry.Name)
			}
			if entry.UncompressedSize64 > maxArchiveSize-totalExtracted {
				return fmt.Errorf("archive exceeds total extraction limit")
			}
		}

		if !isDir && !mode.IsRegular() {
			return fmt.Errorf("unsupported file type: %s", entry.Name)
		}

		if isDir {
			if err := ensureDirectory(destDir, target); err != nil {
				return err
			}
			continue
		}

		if err := ensureDirectory(destDir, filepath.Dir(target)); err != nil {
			return err
		}

		// Не перезаписываем существующие файлы.
		out, err := os.OpenFile(
			target,
			os.O_WRONLY|os.O_CREATE|os.O_EXCL,
			0600,
		)
		if err != nil {
			return err
		}

		src, err := entry.Open()
		if err != nil {
			out.Close()
			os.Remove(target)
			return err
		}

		remaining := maxArchiveSize - totalExtracted
		limit := uint64(maxSingleFileSize)
		if remaining < limit {
			limit = remaining
		}
		written, copyErr := io.CopyN(out, src, int64(limit)+1)
		if copyErr == io.EOF {
			copyErr = nil
		}
		srcErr := src.Close()
		outErr := out.Close()

		if copyErr != nil {
			os.Remove(target)
			return copyErr
		}
		if uint64(written) > limit {
			os.Remove(target)
			return fmt.Errorf("archive exceeds extraction size limit")
		}
		totalExtracted += uint64(written)
		if srcErr != nil {
			os.Remove(target)
			return srcErr
		}
		if outErr != nil {
			os.Remove(target)
			return outErr
		}
	}

	return nil
}
