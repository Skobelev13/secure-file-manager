package database

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrFileNotFound возвращается, если файл не найден
// или не принадлежит указанному пользователю.
var ErrFileNotFound = errors.New("file not found")

// File описывает файл, сохранённый в системе.
type File struct {
	ID          int64
	OwnerID     int64
	FileName    string
	StoragePath string
	SizeBytes   int64
	MimeType    string
	SHA256      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// FileRepository работает с файлами в PostgreSQL.
type FileRepository struct {
	pool *pgxpool.Pool
}

// NewFileRepository создаёт репозиторий файлов.
func NewFileRepository(pool *pgxpool.Pool) *FileRepository {
	return &FileRepository{pool: pool}
}

// scanFile считывает данные файла из результата SQL-запроса.
func scanFile(row pgx.Row) (*File, error) {
	file := &File{}

	err := row.Scan(
		&file.ID,
		&file.OwnerID,
		&file.FileName,
		&file.StoragePath,
		&file.SizeBytes,
		&file.MimeType,
		&file.SHA256,
		&file.CreatedAt,
		&file.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	return file, nil
}

// CreateFile сохраняет информацию о файле в PostgreSQL.
func (r *FileRepository) CreateFile(
	ctx context.Context,
	ownerID int64,
	fileName string,
	storagePath string,
	sizeBytes int64,
	mimeType string,
	sha256 string,
) (*File, error) {

	if r == nil || r.pool == nil {
		return nil, errors.New("database pool is nil")
	}

	if ownerID <= 0 {
		return nil, errors.New("invalid owner ID")
	}

	if strings.TrimSpace(fileName) == "" {
		return nil, errors.New("file name is required")
	}

	if strings.TrimSpace(storagePath) == "" {
		return nil, errors.New("storage path is required")
	}

	if sizeBytes < 0 {
		return nil, errors.New("file size cannot be negative")
	}

	if sha256 != "" {
		if len(sha256) != 64 {
			return nil, errors.New("invalid SHA-256 length")
		}

		if _, err := hex.DecodeString(sha256); err != nil {
			return nil, fmt.Errorf("invalid SHA-256: %w", err)
		}
	}

	query := `
		INSERT INTO files (
			owner_id,
			file_name,
			storage_path,
			size_bytes,
			mime_type,
			sha256
		)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''))
		RETURNING
			id,
			owner_id,
			file_name,
			storage_path,
			size_bytes,
			COALESCE(mime_type, ''),
			COALESCE(sha256, ''),
			created_at,
			updated_at
	`

	file, err := scanFile(r.pool.QueryRow(
		ctx,
		query,
		ownerID,
		fileName,
		storagePath,
		sizeBytes,
		mimeType,
		sha256,
	))

	if err != nil {
		return nil, fmt.Errorf("create file: %w", err)
	}

	return file, nil
}

// GetFileByID получает файл конкретного пользователя.
func (r *FileRepository) GetFileByID(
	ctx context.Context,
	ownerID int64,
	fileID int64,
) (*File, error) {

	if r == nil || r.pool == nil {
		return nil, errors.New("database pool is nil")
	}

	if ownerID <= 0 || fileID <= 0 {
		return nil, errors.New("invalid user or file ID")
	}

	query := `
		SELECT
			id,
			owner_id,
			file_name,
			storage_path,
			size_bytes,
			COALESCE(mime_type, ''),
			COALESCE(sha256, ''),
			created_at,
			updated_at
		FROM files
		WHERE id = $1 AND owner_id = $2
	`

	file, err := scanFile(r.pool.QueryRow(
		ctx,
		query,
		fileID,
		ownerID,
	))

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrFileNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get file: %w", err)
	}

	return file, nil
}

// ListFilesByOwner возвращает все файлы пользователя.
func (r *FileRepository) ListFilesByOwner(
	ctx context.Context,
	ownerID int64,
) ([]File, error) {

	if r == nil || r.pool == nil {
		return nil, errors.New("database pool is nil")
	}

	if ownerID <= 0 {
		return nil, errors.New("invalid owner ID")
	}

	query := `
		SELECT
			id,
			owner_id,
			file_name,
			storage_path,
			size_bytes,
			COALESCE(mime_type, ''),
			COALESCE(sha256, ''),
			created_at,
			updated_at
		FROM files
		WHERE owner_id = $1
		ORDER BY created_at DESC, id DESC
	`

	rows, err := r.pool.Query(ctx, query, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}
	defer rows.Close()

	files := make([]File, 0)

	for rows.Next() {
		file, err := scanFile(rows)
		if err != nil {
			return nil, fmt.Errorf("scan file: %w", err)
		}

		files = append(files, *file)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate files: %w", err)
	}

	return files, nil
}

// DeleteFileByID удаляет запись о файле
// только у указанного пользователя.
func (r *FileRepository) DeleteFileByID(
	ctx context.Context,
	ownerID int64,
	fileID int64,
) error {

	if r == nil || r.pool == nil {
		return errors.New("database pool is nil")
	}

	if ownerID <= 0 || fileID <= 0 {
		return errors.New("invalid user or file ID")
	}

	query := `
		DELETE FROM files
		WHERE id = $1 AND owner_id = $2
	`

	result, err := r.pool.Exec(
		ctx,
		query,
		fileID,
		ownerID,
	)

	if err != nil {
		return fmt.Errorf("delete file: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrFileNotFound
	}

	return nil
}

// UpdateFileContentMetadata обновляет размер, MIME-тип и SHA-256 файла.
func (r *FileRepository) UpdateFileContentMetadata(
	ctx context.Context,
	ownerID int64,
	fileID int64,
	sizeBytes int64,
	mimeType string,
	sha256 string,
) (*File, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("database pool is nil")
	}
	if ownerID <= 0 || fileID <= 0 {
		return nil, errors.New("invalid user or file ID")
	}
	if sizeBytes < 0 {
		return nil, errors.New("file size cannot be negative")
	}
	if sha256 != "" {
		if len(sha256) != 64 {
			return nil, errors.New("invalid SHA-256 length")
		}
		if _, err := hex.DecodeString(sha256); err != nil {
			return nil, fmt.Errorf("invalid SHA-256: %w", err)
		}
	}

	query := `
		UPDATE files
		SET size_bytes = $3,
		    mime_type = NULLIF($4, ''),
		    sha256 = NULLIF($5, ''),
		    updated_at = NOW()
		WHERE id = $1 AND owner_id = $2
		RETURNING
			id,
			owner_id,
			file_name,
			storage_path,
			size_bytes,
			COALESCE(mime_type, ''),
			COALESCE(sha256, ''),
			created_at,
			updated_at
	`
	file, err := scanFile(r.pool.QueryRow(ctx, query, fileID, ownerID, sizeBytes, mimeType, sha256))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrFileNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update file metadata: %w", err)
	}
	return file, nil
}
