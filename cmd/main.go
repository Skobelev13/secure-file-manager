package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"log"
	"mime"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"secure-file-manager/internal/archive"
	"secure-file-manager/internal/audit"
	"secure-file-manager/internal/auth"
	"secure-file-manager/internal/database"
	"secure-file-manager/internal/filesystem"
	"secure-file-manager/internal/serialization"
)

const (
	operationTimeout = 5 * time.Second
	maxUploadSize    = 100 * 1024 * 1024
)

func main() {
	reader := bufio.NewReader(os.Stdin)

	connString := os.Getenv("DATABASE_URL")
	if connString == "" {
		log.Fatal("DATABASE_URL не задана")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		operationTimeout,
	)

	pool, err := database.NewPool(ctx, connString)
	cancel()

	if err != nil {
		log.Fatalf("Ошибка подключения: %v", err)
	}
	defer pool.Close()

	ctx, cancel = context.WithTimeout(
		context.Background(),
		operationTimeout,
	)

	var dbName string

	err = pool.QueryRow(
		ctx,
		"SELECT current_database()",
	).Scan(&dbName)

	cancel()

	if err != nil {
		log.Fatalf("Ошибка SQL-запроса: %v", err)
	}

	storageDir, err := filepath.Abs("storage")
	if err != nil {
		log.Fatalf("Ошибка определения хранилища: %v", err)
	}

	fileManager, err := filesystem.NewFileManager(storageDir)
	if err != nil {
		log.Fatalf("Ошибка создания хранилища: %v", err)
	}
	defer fileManager.Close()

	userRepo := database.NewUserRepository(pool)
	fileRepo := database.NewFileRepository(pool)
	auditRepo := audit.NewPostgresRepository(pool)

	userService := auth.NewUserService(userRepo)
	auditService := audit.NewService(auditRepo)

	ctx, cancel = context.WithTimeout(
		context.Background(),
		operationTimeout,
	)

	err = auditService.Log(ctx, audit.Event{
		ActorUsername: "system",
		Action:        "application_started",
		Details: map[string]any{
			"database": dbName,
		},
	})

	cancel()

	if err != nil {
		log.Fatalf("Ошибка записи аудита: %v", err)
	}

	fmt.Println("========================================")
	fmt.Println("       БЕЗОПАСНЫЙ ФАЙЛОВЫЙ МЕНЕДЖЕР")
	fmt.Println("========================================")
	fmt.Println("PostgreSQL: подключено")
	fmt.Println("База данных:", dbName)
	fmt.Println("Файловое хранилище:", storageDir)

	for {
		fmt.Println("\n========== ГЛАВНОЕ МЕНЮ ==========")
		fmt.Println("1. Регистрация")
		fmt.Println("2. Авторизация")
		fmt.Println("0. Выход")

		choice, err := readInput(reader, "Выберите действие: ")
		if err != nil {
			fmt.Println("\nЗавершение приложения.")
			return
		}

		switch strings.TrimSpace(choice) {
		case "1":
			registerUser(reader, userService, auditService)

		case "2":
			user, ok := loginUser(
				reader,
				userService,
				auditService,
			)

			if ok {
				if !authenticatedMenu(
					reader,
					user,
					auditService,
					fileRepo,
					fileManager,
					storageDir,
				) {
					return
				}
			}

		case "0":
			fmt.Println("Работа приложения завершена.")
			return

		default:
			fmt.Println("Неверный пункт меню.")
		}
	}
}

// readInput считывает пользовательский ввод.
func readInput(
	reader *bufio.Reader,
	prompt string,
) (string, error) {
	fmt.Print(prompt)

	line, err := reader.ReadString('\n')

	if err != nil && len(line) == 0 {
		return "", err
	}

	return strings.TrimRight(line, "\r\n"), nil
}

// registerUser регистрирует нового пользователя.
func registerUser(
	reader *bufio.Reader,
	service *auth.UserService,
	auditService *audit.Service,
) {
	fmt.Println("\n========== РЕГИСТРАЦИЯ ==========")

	username, err := readInput(reader, "Введите логин: ")
	if err != nil {
		fmt.Println("Ошибка ввода:", err)
		return
	}

	password, err := readInput(reader, "Введите пароль: ")
	if err != nil {
		fmt.Println("Ошибка ввода:", err)
		return
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		operationTimeout,
	)

	user, err := service.Register(ctx, username, password)
	cancel()

	if err != nil {
		fmt.Println("Ошибка регистрации:", err)
		return
	}

	fmt.Println("\nПользователь успешно зарегистрирован!")
	fmt.Println("ID:", user.ID)
	fmt.Println("Логин:", user.Username)
	fmt.Println("Роль:", user.Role)

	recordUserAction(auditService, user, "user_registered")
}

// loginUser выполняет авторизацию.
func loginUser(
	reader *bufio.Reader,
	service *auth.UserService,
	auditService *audit.Service,
) (*database.User, bool) {
	fmt.Println("\n========== АВТОРИЗАЦИЯ ==========")

	username, err := readInput(reader, "Введите логин: ")
	if err != nil {
		fmt.Println("Ошибка ввода:", err)
		return nil, false
	}

	password, err := readInput(reader, "Введите пароль: ")
	if err != nil {
		fmt.Println("Ошибка ввода:", err)
		return nil, false
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		operationTimeout,
	)

	user, err := service.Authenticate(ctx, username, password)
	cancel()

	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			fmt.Println("Неверный логин или пароль.")
		} else {
			fmt.Println("Ошибка авторизации:", err)
		}

		return nil, false
	}

	fmt.Println("\nАвторизация успешна!")
	fmt.Println("Добро пожаловать,", user.Username)
	fmt.Println("Ваша роль:", user.Role)

	recordUserAction(auditService, user, "user_login")

	return user, true
}

// authenticatedMenu показывает меню авторизованного пользователя.
func authenticatedMenu(
	reader *bufio.Reader,
	user *database.User,
	auditService *audit.Service,
	fileRepo *database.FileRepository,
	fileManager *filesystem.FileManager,
	storageDir string,
) bool {
	for {
		fmt.Println("\n========== ФАЙЛОВЫЙ МЕНЕДЖЕР ==========")
		fmt.Println("Пользователь:", user.Username)
		fmt.Println("---------------------------------------")
		fmt.Println("1. Загрузить файл")
		fmt.Println("2. Показать мои файлы")
		fmt.Println("3. Скачать файл")
		fmt.Println("4. Удалить файл")
		fmt.Println("5. Создать ZIP-архив")
		fmt.Println("6. Показать информацию о дисках")
		fmt.Println("7. Работа с JSON и XML")
		fmt.Println("8. Выйти из аккаунта")
		fmt.Println("9. Распаковать ZIP-архив")
		fmt.Println("10. Редактировать файл")
		fmt.Println("0. Завершить программу")

		choice, err := readInput(reader, "Выберите действие: ")
		if err != nil {
			return false
		}

		switch strings.TrimSpace(choice) {
		case "1":
			uploadUserFile(
				reader,
				user,
				fileRepo,
				fileManager,
				auditService,
			)

		case "2":
			listUserFiles(
				user,
				fileRepo,
				auditService,
			)

		case "3":
			downloadUserFile(
				reader,
				user,
				fileRepo,
				fileManager,
				auditService,
			)

		case "4":
			deleteUserFile(
				reader,
				user,
				fileRepo,
				fileManager,
				auditService,
			)

		case "5":
			createUserArchive(
				user,
				fileRepo,
				fileManager,
				auditService,
				storageDir,
			)

		case "6":
			showDisks(user, auditService)

		case "7":
			serializationMenu(reader, user, fileRepo, fileManager, auditService)

		case "8":
			recordUserAction(auditService, user, "user_logout")
			fmt.Println("Вы вышли из аккаунта.")
			return true

		case "9":
			extractUserArchive(reader, user, fileRepo, fileManager, auditService, storageDir)

		case "10":
			editUserFile(reader, user, fileRepo, fileManager, auditService)

		case "0":
			recordUserAction(auditService, user, "user_logout")
			fmt.Println("Работа приложения завершена.")
			return false

		default:
			fmt.Println("Неверный пункт меню.")
		}
	}
}

// uploadUserFile загружает файл в хранилище.
func uploadUserFile(
	reader *bufio.Reader,
	user *database.User,
	repo *database.FileRepository,
	fm *filesystem.FileManager,
	auditService *audit.Service,
) {
	fmt.Println("\n========== ЗАГРУЗКА ФАЙЛА ==========")

	source, err := readInput(reader, "Путь к файлу: ")
	if err != nil {
		fmt.Println("Ошибка ввода:", err)
		return
	}

	source = strings.TrimSpace(source)

	info, err := os.Stat(source)
	if err != nil {
		fmt.Println("Файл не найден:", err)
		return
	}

	if !info.Mode().IsRegular() {
		fmt.Println("Можно загружать только обычные файлы.")
		return
	}

	if info.Size() > maxUploadSize {
		fmt.Println("Максимальный размер файла: 100 МБ.")
		return
	}

	data, err := os.ReadFile(source)
	if err != nil {
		fmt.Println("Ошибка чтения файла:", err)
		return
	}

	name := filepath.Base(source)

	relativePath := filepath.Join(
		strconv.FormatInt(user.ID, 10),
		fmt.Sprintf("%d_%s", time.Now().UnixNano(), name),
	)

	if err := fm.WriteFile(relativePath, data); err != nil {
		fmt.Println("Ошибка сохранения:", err)
		return
	}

	hash := sha256.Sum256(data)
	hashString := hex.EncodeToString(hash[:])
	mimeType := mime.TypeByExtension(filepath.Ext(name))

	ctx, cancel := context.WithTimeout(
		context.Background(),
		operationTimeout,
	)

	file, err := repo.CreateFile(
		ctx,
		user.ID,
		name,
		relativePath,
		int64(len(data)),
		mimeType,
		hashString,
	)

	cancel()

	if err != nil {
		_ = fm.DeleteFile(relativePath)
		fmt.Println("Ошибка записи в БД:", err)
		return
	}

	fmt.Println("\nФайл успешно загружен!")
	fmt.Println("ID:", file.ID)
	fmt.Println("Имя:", file.FileName)
	fmt.Println("Размер:", file.SizeBytes, "байт")

	recordUserAction(
		auditService,
		user,
		"file_uploaded",
		auditMetadata{
			FileID: &file.ID,
			Details: map[string]any{
				"file_name":  file.FileName,
				"size_bytes": file.SizeBytes,
			},
		},
	)
}

// listUserFiles показывает файлы пользователя.
func listUserFiles(
	user *database.User,
	repo *database.FileRepository,
	auditService *audit.Service,
) {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		operationTimeout,
	)

	files, err := repo.ListFilesByOwner(ctx, user.ID)
	cancel()

	if err != nil {
		fmt.Println("Ошибка получения файлов:", err)
		return
	}

	recordUserAction(
		auditService,
		user,
		"files_listed",
		auditMetadata{
			Details: map[string]any{
				"files_count": len(files),
			},
		},
	)

	fmt.Println("\n========== МОИ ФАЙЛЫ ==========")

	if len(files) == 0 {
		fmt.Println("Файлов пока нет.")
		return
	}

	for _, file := range files {
		fmt.Printf(
			"ID: %d | %s | %d байт | %s\n",
			file.ID,
			file.FileName,
			file.SizeBytes,
			file.CreatedAt.Format("02.01.2006 15:04"),
		)
	}
}

// readFileID считывает ID файла.
func readFileID(reader *bufio.Reader) (int64, error) {
	input, err := readInput(reader, "Введите ID файла: ")
	if err != nil {
		return 0, err
	}

	id, err := strconv.ParseInt(
		strings.TrimSpace(input),
		10,
		64,
	)

	if err != nil || id <= 0 {
		return 0, fmt.Errorf("некорректный ID файла")
	}

	return id, nil
}

// downloadUserFile скачивает файл.
func downloadUserFile(
	reader *bufio.Reader,
	user *database.User,
	repo *database.FileRepository,
	fm *filesystem.FileManager,
	auditService *audit.Service,
) {
	fmt.Println("\n========== СКАЧИВАНИЕ ФАЙЛА ==========")

	id, err := readFileID(reader)
	if err != nil {
		fmt.Println(err)
		return
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		operationTimeout,
	)

	file, err := repo.GetFileByID(ctx, user.ID, id)
	cancel()

	if err != nil {
		fmt.Println("Файл не найден:", err)
		return
	}

	data, err := fm.ReadFile(file.StoragePath)
	if err != nil {
		fmt.Println("Ошибка чтения файла:", err)
		return
	}

	destination, err := readInput(
		reader,
		"Куда сохранить файл (полный путь): ",
	)
	if err != nil {
		fmt.Println(err)
		return
	}

	destination = strings.TrimSpace(destination)

	out, err := os.OpenFile(
		destination,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		0600,
	)

	if err != nil {
		fmt.Println("Ошибка создания файла:", err)
		fmt.Println("Если файл уже существует, выберите другое имя.")
		return
	}

	_, writeErr := out.Write(data)
	closeErr := out.Close()

	if writeErr != nil {
		_ = os.Remove(destination)
		fmt.Println("Ошибка записи:", writeErr)
		return
	}

	if closeErr != nil {
		_ = os.Remove(destination)
		fmt.Println("Ошибка закрытия файла:", closeErr)
		return
	}

	fmt.Println("Файл успешно скачан:", destination)

	recordUserAction(
		auditService,
		user,
		"file_downloaded",
		auditMetadata{
			FileID: &file.ID,
			Details: map[string]any{
				"file_name":  file.FileName,
				"size_bytes": file.SizeBytes,
			},
		},
	)
}

// deleteUserFile удаляет файл пользователя.
func deleteUserFile(
	reader *bufio.Reader,
	user *database.User,
	repo *database.FileRepository,
	fm *filesystem.FileManager,
	auditService *audit.Service,
) {
	fmt.Println("\n========== УДАЛЕНИЕ ФАЙЛА ==========")

	id, err := readFileID(reader)
	if err != nil {
		fmt.Println(err)
		return
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		operationTimeout,
	)

	file, err := repo.GetFileByID(ctx, user.ID, id)
	cancel()

	if err != nil {
		fmt.Println("Файл не найден:", err)
		return
	}

	// Сохраняем данные на случай ошибки удаления записи из БД.
	data, readErr := fm.ReadFile(file.StoragePath)

	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		fmt.Println("Ошибка чтения файла:", readErr)
		return
	}

	if readErr == nil {
		if err := fm.DeleteFile(file.StoragePath); err != nil {
			fmt.Println("Ошибка удаления физического файла:", err)
			return
		}
	}

	ctx, cancel = context.WithTimeout(
		context.Background(),
		operationTimeout,
	)

	err = repo.DeleteFileByID(ctx, user.ID, id)
	cancel()

	if err != nil {
		// Пытаемся восстановить физический файл.
		if readErr == nil {
			if restoreErr := fm.WriteFile(file.StoragePath, data); restoreErr != nil {
				fmt.Println("Не удалось восстановить физический файл:", restoreErr)
			}
		}

		fmt.Println("Ошибка удаления записи из БД:", err)
		return
	}

	fmt.Println("Файл успешно удалён!")

	// Файл уже удалён из БД, поэтому FileID оставляем nil.
	// ID удалённого файла сохраняем в Details.
	recordUserAction(
		auditService,
		user,
		"file_deleted",
		auditMetadata{
			FileID: nil,
			Details: map[string]any{
				"file_id":    file.ID,
				"file_name":  file.FileName,
				"size_bytes": file.SizeBytes,
			},
		},
	)
}

// createUserArchive создаёт ZIP-архив файлов пользователя.
func createUserArchive(
	user *database.User,
	repo *database.FileRepository,
	fm *filesystem.FileManager,
	auditService *audit.Service,
	storageDir string,
) {
	fmt.Println("\n========== СОЗДАНИЕ ZIP-АРХИВА ==========")

	userDir := filepath.Join(
		storageDir,
		strconv.FormatInt(user.ID, 10),
	)

	entries, err := os.ReadDir(userDir)
	if err != nil || len(entries) == 0 {
		fmt.Println("Нет файлов для архивирования.")
		return
	}

	relativePath := fmt.Sprintf(
		"%d_backup_%d.zip",
		user.ID,
		time.Now().UnixNano(),
	)

	absolutePath := filepath.Join(storageDir, relativePath)

	if err := archive.CreateZIP(userDir, absolutePath); err != nil {
		fmt.Println("Ошибка создания архива:", err)
		return
	}

	data, err := fm.ReadFile(relativePath)
	if err != nil {
		_ = fm.DeleteFile(relativePath)
		fmt.Println("Ошибка чтения архива:", err)
		return
	}

	hash := sha256.Sum256(data)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		operationTimeout,
	)

	file, err := repo.CreateFile(
		ctx,
		user.ID,
		filepath.Base(relativePath),
		relativePath,
		int64(len(data)),
		"application/zip",
		hex.EncodeToString(hash[:]),
	)

	cancel()

	if err != nil {
		_ = fm.DeleteFile(relativePath)
		fmt.Println("Ошибка сохранения архива в БД:", err)
		return
	}

	fmt.Println("Архив успешно создан!")
	fmt.Println("ID:", file.ID)
	fmt.Println("Имя:", file.FileName)
	fmt.Println("Размер:", file.SizeBytes, "байт")

	recordUserAction(
		auditService,
		user,
		"files_archived",
		auditMetadata{
			FileID: &file.ID,
			Details: map[string]any{
				"file_name":  file.FileName,
				"size_bytes": file.SizeBytes,
			},
		},
	)
}

// fileExport — структура для сохранения метаданных файлов в JSON и XML.
type fileExport struct {
	XMLName xml.Name         `xml:"files" json:"-"`
	Files   []fileExportItem `json:"files" xml:"file"`
}

type fileExportItem struct {
	ID        int64     `json:"id" xml:"id"`
	Name      string    `json:"name" xml:"name"`
	SizeBytes int64     `json:"size_bytes" xml:"size_bytes"`
	MIMEType  string    `json:"mime_type" xml:"mime_type"`
	SHA256    string    `json:"sha256" xml:"sha256"`
	CreatedAt time.Time `json:"created_at" xml:"created_at"`
}

// serializationMenu предоставляет экспорт и чтение списка файлов в JSON/XML.
func serializationMenu(
	reader *bufio.Reader,
	user *database.User,
	repo *database.FileRepository,
	fm *filesystem.FileManager,
	auditService *audit.Service,
) {
	for {
		fmt.Println("\n========== JSON И XML ==========")
		fmt.Println("1. Сохранить список файлов в JSON")
		fmt.Println("2. Прочитать список файлов из JSON")
		fmt.Println("3. Сохранить список файлов в XML")
		fmt.Println("4. Прочитать список файлов из XML")
		fmt.Println("0. Назад")

		choice, err := readInput(reader, "Выберите действие: ")
		if err != nil {
			return
		}

		switch strings.TrimSpace(choice) {
		case "1":
			exportFileList(user, repo, fm, auditService, "json")
		case "2":
			readExportedFileList(user, fm, auditService, "json")
		case "3":
			exportFileList(user, repo, fm, auditService, "xml")
		case "4":
			readExportedFileList(user, fm, auditService, "xml")
		case "0":
			return
		default:
			fmt.Println("Неверный пункт меню.")
		}
	}
}

// exportFileList сохраняет метаданные файлов пользователя в JSON или XML.
func exportFileList(
	user *database.User,
	repo *database.FileRepository,
	fm *filesystem.FileManager,
	auditService *audit.Service,
	format string,
) {
	ctx, cancel := context.WithTimeout(context.Background(), operationTimeout)
	files, err := repo.ListFilesByOwner(ctx, user.ID)
	cancel()
	if err != nil {
		fmt.Println("Ошибка получения списка файлов:", err)
		return
	}

	payload := fileExport{Files: make([]fileExportItem, 0, len(files))}
	for _, file := range files {
		payload.Files = append(payload.Files, fileExportItem{
			ID: file.ID, Name: file.FileName, SizeBytes: file.SizeBytes,
			MIMEType: file.MimeType, SHA256: file.SHA256, CreatedAt: file.CreatedAt,
		})
	}

	var buffer bytes.Buffer
	switch format {
	case "json":
		err = serialization.EncodeJSON(&buffer, payload)
	case "xml":
		err = serialization.EncodeXML(&buffer, payload)
	default:
		fmt.Println("Неподдерживаемый формат.")
		return
	}
	if err != nil {
		fmt.Println("Ошибка сериализации:", err)
		return
	}

	relativePath := filepath.Join(strconv.FormatInt(user.ID, 10), "files_export."+format)
	if err := fm.WriteFile(relativePath, buffer.Bytes()); err != nil {
		fmt.Println("Ошибка сохранения:", err)
		return
	}

	fmt.Println("Список файлов сохранён:", relativePath)
	recordUserAction(auditService, user, "files_exported_"+format, auditMetadata{
		Details: map[string]any{"path": relativePath, "files_count": len(files)},
	})
}

// readExportedFileList читает ранее сохранённый список файлов из JSON или XML.
func readExportedFileList(
	user *database.User,
	fm *filesystem.FileManager,
	auditService *audit.Service,
	format string,
) {
	relativePath := filepath.Join(strconv.FormatInt(user.ID, 10), "files_export."+format)
	data, err := fm.ReadFile(relativePath)
	if err != nil {
		fmt.Println("Не удалось прочитать файл. Сначала выполните экспорт:", err)
		return
	}

	var payload fileExport
	switch format {
	case "json":
		err = serialization.DecodeJSON(bytes.NewReader(data), &payload)
	case "xml":
		err = serialization.DecodeXML(bytes.NewReader(data), &payload)
	}
	if err != nil {
		fmt.Println("Ошибка чтения данных:", err)
		return
	}

	fmt.Printf("\nПрочитано записей из %s: %d\n", strings.ToUpper(format), len(payload.Files))
	for _, file := range payload.Files {
		fmt.Printf("ID: %d | %s | %d байт | %s\n", file.ID, file.Name, file.SizeBytes, file.MIMEType)
	}
	recordUserAction(auditService, user, "files_imported_"+format, auditMetadata{
		Details: map[string]any{"path": relativePath, "files_count": len(payload.Files)},
	})
}

// extractUserArchive распаковывает ZIP пользователя и регистрирует извлечённые файлы в БД.
func extractUserArchive(
	reader *bufio.Reader,
	user *database.User,
	repo *database.FileRepository,
	fm *filesystem.FileManager,
	auditService *audit.Service,
	storageDir string,
) {
	fmt.Println("\n========== РАСПАКОВКА ZIP-АРХИВА ==========")
	id, err := readFileID(reader)
	if err != nil {
		fmt.Println(err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), operationTimeout)
	file, err := repo.GetFileByID(ctx, user.ID, id)
	cancel()
	if err != nil {
		fmt.Println("Файл не найден:", err)
		return
	}
	if !strings.EqualFold(filepath.Ext(file.FileName), ".zip") && file.MimeType != "application/zip" {
		fmt.Println("Выбранный файл не является ZIP-архивом.")
		return
	}

	archiveData, err := fm.ReadFile(file.StoragePath)
	if err != nil {
		fmt.Println("Ошибка чтения архива:", err)
		return
	}

	userDir := filepath.Join(storageDir, strconv.FormatInt(user.ID, 10))
	if err := os.MkdirAll(userDir, 0700); err != nil {
		fmt.Println("Ошибка подготовки каталога:", err)
		return
	}
	destination, err := os.MkdirTemp(userDir, "extracted_")
	if err != nil {
		fmt.Println("Ошибка создания каталога распаковки:", err)
		return
	}

	tempDir, err := os.MkdirTemp("", "sfm-zip-")
	if err != nil {
		_ = os.RemoveAll(destination)
		fmt.Println("Ошибка создания временного каталога:", err)
		return
	}
	defer os.RemoveAll(tempDir)
	tempArchive := filepath.Join(tempDir, "archive.zip")
	if err := os.WriteFile(tempArchive, archiveData, 0600); err != nil {
		_ = os.RemoveAll(destination)
		fmt.Println("Ошибка подготовки архива:", err)
		return
	}

	if err := archive.ExtractZIP(tempArchive, destination); err != nil {
		_ = os.RemoveAll(destination)
		fmt.Println("Ошибка распаковки:", err)
		return
	}

	createdIDs := make([]int64, 0)
	var extractedCount int
	walkErr := filepath.WalkDir(destination, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("недопустимый тип файла: %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relativePath, err := filepath.Rel(storageDir, path)
		if err != nil {
			return err
		}
		hash := sha256.Sum256(data)
		mimeType := mime.TypeByExtension(filepath.Ext(path))
		ctx, cancel := context.WithTimeout(context.Background(), operationTimeout)
		created, createErr := repo.CreateFile(ctx, user.ID, filepath.Base(path), relativePath,
			int64(len(data)), mimeType, hex.EncodeToString(hash[:]))
		cancel()
		if createErr != nil {
			return createErr
		}
		createdIDs = append(createdIDs, created.ID)
		extractedCount++
		return nil
	})

	if walkErr != nil {
		for _, createdID := range createdIDs {
			ctx, cancel := context.WithTimeout(context.Background(), operationTimeout)
			_ = repo.DeleteFileByID(ctx, user.ID, createdID)
			cancel()
		}
		_ = os.RemoveAll(destination)
		fmt.Println("Ошибка регистрации распакованных файлов:", walkErr)
		return
	}

	fmt.Printf("Архив успешно распакован. Файлов добавлено: %d\n", extractedCount)
	recordUserAction(auditService, user, "archive_extracted", auditMetadata{
		FileID:  &file.ID,
		Details: map[string]any{"extracted_count": extractedCount, "destination": destination},
	})
}

// editUserFile позволяет изменить содержимое текстового файла.
func editUserFile(
	reader *bufio.Reader,
	user *database.User,
	repo *database.FileRepository,
	fm *filesystem.FileManager,
	auditService *audit.Service,
) {
	fmt.Println("\n========== РЕДАКТИРОВАНИЕ ФАЙЛА ==========")
	id, err := readFileID(reader)
	if err != nil {
		fmt.Println(err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), operationTimeout)
	file, err := repo.GetFileByID(ctx, user.ID, id)
	cancel()
	if err != nil {
		fmt.Println("Файл не найден:", err)
		return
	}

	oldData, err := fm.ReadFile(file.StoragePath)
	if err != nil {
		fmt.Println("Ошибка чтения файла:", err)
		return
	}
	if !utf8.Valid(oldData) || bytes.Contains(oldData, []byte{0}) {
		fmt.Println("Редактирование доступно только для текстовых файлов.")
		return
	}

	fmt.Println("Введите новое содержимое. Для завершения введите точку (.) на отдельной строке.")
	var builder strings.Builder
	for {
		line, inputErr := readInput(reader, "")
		if inputErr != nil {
			fmt.Println("Ошибка ввода:", inputErr)
			return
		}
		if line == "." {
			break
		}
		if builder.Len()+len(line)+1 > maxUploadSize {
			fmt.Println("Размер нового содержимого превышает 100 МБ.")
			return
		}
		builder.WriteString(line)
		builder.WriteByte('\n')
	}

	newData := []byte(builder.String())
	if err := fm.WriteFile(file.StoragePath, newData); err != nil {
		fmt.Println("Ошибка сохранения файла:", err)
		return
	}

	hash := sha256.Sum256(newData)
	mimeType := mime.TypeByExtension(filepath.Ext(file.FileName))
	if mimeType == "" {
		mimeType = file.MimeType
	}
	ctx, cancel = context.WithTimeout(context.Background(), operationTimeout)
	updated, updateErr := repo.UpdateFileContentMetadata(ctx, user.ID, file.ID,
		int64(len(newData)), mimeType, hex.EncodeToString(hash[:]))
	cancel()
	if updateErr != nil {
		if restoreErr := fm.WriteFile(file.StoragePath, oldData); restoreErr != nil {
			fmt.Println("Не удалось восстановить исходное содержимое:", restoreErr)
		}
		fmt.Println("Ошибка обновления данных в БД:", updateErr)
		return
	}

	fmt.Println("Файл успешно изменён. Новый размер:", updated.SizeBytes, "байт")
	recordUserAction(auditService, user, "file_edited", auditMetadata{
		FileID:  &file.ID,
		Details: map[string]any{"file_name": file.FileName, "size_bytes": updated.SizeBytes},
	})
}

// showDisks отображает информацию о доступных дисках компьютера.
func showDisks(
	user *database.User,
	auditService *audit.Service,
) {
	fmt.Println("\n========== ИНФОРМАЦИЯ О ДИСКАХ ==========")

	disks, err := filesystem.GetDisks()
	if err != nil {
		fmt.Println("Ошибка получения дисков:", err)
		return
	}

	for i, disk := range disks {
		fmt.Printf("\nДиск №%d\n", i+1)
		fmt.Println("Устройство:", disk.Device)
		fmt.Println("Точка монтирования:", disk.Mountpoint)
		fmt.Println("Файловая система:", disk.FSType)
		fmt.Printf("Общий объём: %s\n", formatBytes(disk.Total))
		fmt.Printf("Свободно: %s\n", formatBytes(disk.Free))
		fmt.Printf("Занято: %s\n", formatBytes(disk.Used))
		fmt.Printf("Использовано: %.2f%%\n", disk.UsedPercent)
	}

	recordUserAction(
		auditService,
		user,
		"disks_listed",
		auditMetadata{
			Details: map[string]any{
				"disks_count": len(disks),
			},
		},
	)
}

// formatBytes переводит размер из байтов в удобный формат.
func formatBytes(bytes uint64) string {
	units := []string{"Б", "КБ", "МБ", "ГБ", "ТБ", "ПБ"}
	value := float64(bytes)
	unit := 0

	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}

	return fmt.Sprintf("%.2f %s", value, units[unit])
}

// auditMetadata содержит дополнительные данные для записи в журнал аудита.
type auditMetadata struct {
	FileID  *int64
	Details map[string]any
}

// recordUserAction записывает действие пользователя в аудит.
// metadata необязательна, поэтому старые вызовы функции продолжают работать.
func recordUserAction(
	service *audit.Service,
	user *database.User,
	action string,
	metadata ...auditMetadata,
) {
	userID := user.ID

	var fileID *int64
	details := map[string]any{}

	if len(metadata) > 0 {
		fileID = metadata[0].FileID

		if metadata[0].Details != nil {
			details = metadata[0].Details
		}
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		operationTimeout,
	)
	defer cancel()

	err := service.Log(ctx, audit.Event{
		UserID:        &userID,
		ActorUsername: user.Username,
		Action:        action,
		FileID:        fileID,
		Details:       details,
	})

	if err != nil {
		log.Printf("Ошибка записи аудита: %v", err)
	}
}
