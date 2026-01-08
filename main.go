package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var DefaultRules = map[string]string{
	".jpg":  "Images",
	".jpeg": "Images",
	".png":  "Images",

	".pdf":  "Documents",
	".doc":  "Documents",
	".docx": "Documents",
	".txt":  "Documents",

	".mp3": "Music",
	".wav": "Music",

	".mp4": "Video",
	".avi": "Video",

	".zip": "Archives",
	".rar": "Archives",
}

type FileStats struct {
	Count     int
	TotalSize int64
}

type FileOrganizer struct {
	sourceDir      string
	rulesMap       map[string]string
	processedFiles int
	logFile        *os.File
	statistics     map[string]*FileStats
}

func NewFileOrganizer(sourceDir string) *FileOrganizer {
	f, err := os.OpenFile("organizer.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return &FileOrganizer{
			sourceDir:      sourceDir,
			rulesMap:       DefaultRules,
			processedFiles: 0,
			logFile:        nil,
			statistics:     make(map[string]*FileStats),
		}
	}
	return &FileOrganizer{
		sourceDir:      sourceDir,
		rulesMap:       DefaultRules,
		processedFiles: 0,
		logFile:        f,
		statistics:     make(map[string]*FileStats),
	}
}

func (fo *FileOrganizer) logSuccess(message string) {
	if fo == nil || fo.logFile == nil {
		return
	}
	logger := log.New(fo.logFile, "", log.LstdFlags)
	logger.Printf("[SUCCESS] %s", message)
}

func (fo *FileOrganizer) logError(message string) {
	if fo == nil || fo.logFile == nil {
		return
	}
	logger := log.New(fo.logFile, "", log.LstdFlags)
	logger.Printf("[ERROR] %s", message)
}

func hashFile(path string) ([32]byte, error) {
	var zero [32]byte

	f, err := os.Open(path)
	if err != nil {
		return zero, err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return zero, err
	}

	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

func (fo *FileOrganizer) updateStats(category string, size int64) {
	if fo.statistics == nil {
		fo.statistics = make(map[string]*FileStats)
	}
	st, ok := fo.statistics[category]
	if !ok {
		st = &FileStats{}
		fo.statistics[category] = st
	}
	st.Count++
	st.TotalSize += size
}

func (fo *FileOrganizer) moveFile(sourcePath, targetDir string) error {
	if fo == nil {
		return fmt.Errorf("органайзер не инициализирован")
	}

	info, err := os.Stat(sourcePath)
	if err != nil {
		fo.logError(fmt.Sprintf(`Невозможно прочитать файл "%s": %v`, sourcePath, err))
		return fmt.Errorf(`не удалось получить информацию об исходном файле "%s": %w`, sourcePath, err)
	}
	if info.IsDir() {
		return fmt.Errorf(`"%s" является директорией, ожидался файл`, sourcePath)
	}
	size := info.Size()

	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		fo.logError(fmt.Sprintf(`Невозможно создать директорию "%s": %v`, targetDir, err))
		return fmt.Errorf(`не удалось создать директорию "%s": %w`, targetDir, err)
	}

	beforeHash, err := hashFile(sourcePath)
	if err != nil {
		fo.logError(fmt.Sprintf(`Невозможно проверить целостность до перемещения "%s": %v`, sourcePath, err))
		return fmt.Errorf(`не удалось вычислить хэш исходного файла "%s": %w`, sourcePath, err)
	}

	base := filepath.Base(sourcePath)
	dstPath := filepath.Join(targetDir, base)

	if _, err := os.Stat(dstPath); err == nil {
		ext := filepath.Ext(base)
		name := strings.TrimSuffix(base, ext)
		ts := time.Now().Format("2006-01-02_15-04-05")
		newName := fmt.Sprintf("%s_%s%s", name, ts, ext)
		dstPath = filepath.Join(targetDir, newName)

		fo.logSuccess(fmt.Sprintf(
			`Обнаружен конфликт имени, файл "%s" будет сохранен как "%s"`,
			base, newName,
		))
	}

	if err := os.Rename(sourcePath, dstPath); err != nil {
		fo.logError(fmt.Sprintf(`Невозможно переместить файл "%s" в "%s": %v`, sourcePath, dstPath, err))
		return fmt.Errorf(`не удалось переместить "%s" в "%s": %w`, sourcePath, dstPath, err)
	}

	afterHash, err := hashFile(dstPath)
	if err != nil {
		fo.logError(fmt.Sprintf(`Невозможно проверить целостность после перемещения "%s": %v`, dstPath, err))
		return fmt.Errorf(`файл перемещен, но не удалось вычислить хэш назначения "%s": %w`, dstPath, err)
	}

	if beforeHash != afterHash {
		fo.logError(fmt.Sprintf(`Нарушена целостность при перемещении "%s" -> "%s"`, sourcePath, dstPath))
		return fmt.Errorf(`нарушена целостность файла при перемещении "%s" -> "%s"`, sourcePath, dstPath)
	}

	fo.processedFiles++
	fo.logSuccess(fmt.Sprintf(`Файл "%s" перемещен в директорию "%s"`, filepath.Base(dstPath), targetDir))

	category := filepath.Base(targetDir)
	fo.updateStats(category, size)

	return nil
}

func (fo *FileOrganizer) Organize() error {
	if fo == nil {
		return fmt.Errorf("органайзер не инициализирован")
	}

	info, err := os.Stat(fo.sourceDir)
	if err != nil {
		fo.logError(fmt.Sprintf(`Невозможно открыть директорию "%s": %v`, fo.sourceDir, err))
		return fmt.Errorf(`не удалось открыть директорию "%s": %w`, fo.sourceDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf(`"%s" не является директорией`, fo.sourceDir)
	}

	fo.logSuccess(fmt.Sprintf(`Начало сортировки директории "%s"`, fo.sourceDir))

	err = filepath.Walk(fo.sourceDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			fo.logError(fmt.Sprintf(`Ошибка при обходе "%s": %v`, path, walkErr))
			return walkErr
		}
		if info.IsDir() {
			return nil
		}
		if filepath.Base(path) == "organizer.log" {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		targetFolder, ok := fo.rulesMap[ext]
		if !ok {
			fo.logError(fmt.Sprintf(`Неизвестное расширение "%s" у файла "%s" — пропуск`, ext, filepath.Base(path)))
			return nil
		}

		targetDir := filepath.Join(fo.sourceDir, targetFolder)

		// если файл уже в нужной папке — пропускаем (чтобы не плодить дубликаты)
		if filepath.Clean(filepath.Dir(path)) == filepath.Clean(targetDir) {
			return nil
		}

		if err := fo.moveFile(path, targetDir); err != nil {
			fo.logError(fmt.Sprintf(`Ошибка сортировки файла "%s": %v`, path, err))
			return nil
		}

		return nil
	})

	if err != nil {
		fo.logError(fmt.Sprintf(`Сортировка завершилась с ошибкой: %v`, err))
		return err
	}

	fo.logSuccess(fmt.Sprintf(`Сортировка завершена. Успешно обработано файлов: %d`, fo.processedFiles))
	return nil
}

func humanSize(bytes int64) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
	)

	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.1f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.1f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.1f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

func (fo *FileOrganizer) Report() string {
	if fo == nil {
		return "органайзер не инициализирован\n"
	}

	var totalCount int
	var totalSize int64

	var b strings.Builder
	b.WriteString("=== Отчет о перемещении файлов ===\n\n")

	for _, st := range fo.statistics {
		totalCount += st.Count
		totalSize += st.TotalSize
	}

	b.WriteString(fmt.Sprintf("Всего обработано файлов: %d\n", totalCount))
	b.WriteString(fmt.Sprintf("Общий размер: %s\n\n", humanSize(totalSize)))

	b.WriteString("Статистика по категориям:\n")
	for category, st := range fo.statistics {
		b.WriteString(fmt.Sprintf("%s:\n", category))
		b.WriteString(fmt.Sprintf("  - Количество файлов: %d\n", st.Count))
		b.WriteString(fmt.Sprintf("  - Общий размер: %s\n", humanSize(st.TotalSize)))
	}

	return b.String()
}

// readDirFromUser спрашивает путь у пользователя, если он не передан аргументом.
// Пустой ввод означает текущую директорию "."
func readDirFromUser() string {
	// 1) если путь передан аргументом командной строки — используем его
	if len(os.Args) > 1 && strings.TrimSpace(os.Args[1]) != "" {
		return strings.TrimSpace(os.Args[1])
	}

	// 2) иначе спрашиваем пользователя в терминале
	fmt.Println("Введите путь к директории для сортировки (Enter = текущая директория):")
	in := bufio.NewReader(os.Stdin)

	line, err := in.ReadString('\n')
	if err != nil && err != io.EOF {
		// если что-то пошло не так — безопасно откатываемся на текущую директорию
		return "."
	}

	dir := strings.TrimSpace(line)
	if dir == "" {
		return "."
	}
	return dir
}

func main() {
	fmt.Println("=== File Organizer (Кибер-7) ===")
	fmt.Println("Я отсортирую файлы по папкам: Images, Documents, Music, Video, Archives")
	fmt.Println()

	dir := readDirFromUser()

	fo := NewFileOrganizer(dir)
	defer func() {
		if fo != nil && fo.logFile != nil {
			_ = fo.logFile.Close()
		}
	}()

	if err := fo.Organize(); err != nil {
		fmt.Println("Ошибка:", err)
		return
	}

	fmt.Println()
	fmt.Println(fo.Report())
}
