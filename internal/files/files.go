package files

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	defaultRepository = "."
	defaultRevision   = "HEAD"
)

type languageDefinition struct {
	Name       string   `json:"name"`
	Extensions []string `json:"extensions"`
}

func main() {

}

// Берет распарсенный конфиг флагов, получает список файлов из git-репозитория и применяет все фильтры.
// Ожидаемые ключи: repository, revision, extensions, languages, exclude, restrict-to.
func GetFilteredRepositoryFiles(config map[string][]string) ([]string, error) {
	repository := firstOrDefault(expandCSV(config["repository"]), defaultRepository)
	revision := firstOrDefault(expandCSV(config["revision"]), defaultRevision)
	extensionsFilter := toSet(expandCSV(config["extensions"]))
	languageNames := expandCSV(config["languages"])
	excludePatterns := expandCSV(config["exclude"])
	restrictPatterns := expandCSV(config["restrict-to"])

	languageExtensions, err := resolveLanguageExtensions(languageNames)
	if err != nil {
		return nil, err
	}

	paths, err := listFilesInRevision(repository, revision)
	if err != nil {
		return nil, err
	}

	result := make([]string, 0, len(paths))
	for _, filePath := range paths {
		if !matchesExtensions(filePath, extensionsFilter) {
			continue
		}
		if !matchesExtensions(filePath, languageExtensions) {
			continue
		}
		if matchesAnyPattern(filePath, excludePatterns) {
			continue
		}
		if !matchesRestrictPatterns(filePath, restrictPatterns) {
			continue
		}

		result = append(result, filePath)
	}

	return result, nil
}

// Вызывает команду git ls-tree -r --name-only и возвращает список путей файлов.
func listFilesInRevision(repository, revision string) ([]string, error) {
	cmd := exec.Command("git", "ls-tree", "-r", "--name-only", revision)
	cmd.Dir = repository

	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, fmt.Errorf("git ls-tree failed: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("git ls-tree failed: %w", err)
	}

	lines := strings.Split(string(out), "\n")
	result := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		result = append(result, line)
	}

	return result, nil
}

// Преобразует список языков в множество расширений.
func resolveLanguageExtensions(languageNames []string) (map[string]struct{}, error) {
	if len(languageNames) == 0 {
		return nil, nil
	}

	definitions, err := loadLanguageDefinitions()
	if err != nil {
		return nil, err
	}

	extensions := make(map[string]struct{})
	for _, requested := range languageNames {
		matched := false
		for _, def := range definitions {
			if !strings.EqualFold(def.Name, requested) {
				continue
			}

			for _, ext := range def.Extensions {
				extensions[strings.ToLower(ext)] = struct{}{}
			}
			matched = true
		}

		// Неизвестный язык не влияет на фильтрацию
		if !matched {
			continue
		}
	}

	return extensions, nil
}

// Читает и парсит language_extentions.json в структуру Go.
func loadLanguageDefinitions() ([]languageDefinition, error) {
	configPath, err := findLanguageConfigPath()
	if err != nil {
		return nil, err
	}

	raw, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("read language config %q: %w", configPath, err)
	}

	var definitions []languageDefinition
	if err := json.Unmarshal(raw, &definitions); err != nil {
		return nil, fmt.Errorf("parse language config %q: %w", configPath, err)
	}

	return definitions, nil
}

// Ищет путь к language_extensions.json.
func findLanguageConfigPath() (string, error) {
	candidates := make([]string, 0, 5)
	if custom := strings.TrimSpace(os.Getenv("GITFAME_LANG_CONFIG")); custom != "" {
		candidates = append(candidates, custom)
	}

	if _, sourcePath, _, ok := runtime.Caller(0); ok {
		candidates = append(candidates, filepath.Join(filepath.Dir(sourcePath), "..", "..", "configs", "language_extensions.json"))
	}

	candidates = append(candidates,
		filepath.Join("configs", "language_extensions.json"),
		filepath.Join("..", "configs", "language_extensions.json"),
		filepath.Join("..", "..", "configs", "language_extensions.json"),
	)

	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}

	return "", errors.New("language_extensions.json not found")
}

// Проверяет, подходит ли расширение файла под заданное множество расширений; пустой фильтр = пропускать все.
func matchesExtensions(filePath string, allowed map[string]struct{}) bool {
	if len(allowed) == 0 {
		return true
	}

	ext := strings.ToLower(path.Ext(filePath))
	_, ok := allowed[ext]
	return ok
}

// Проверяет путь файла на совпадение хотя бы с одним glob-шаблоном.
func matchesAnyPattern(filePath string, patterns []string) bool {
	for _, pattern := range patterns {
		ok, err := path.Match(pattern, filePath)
		if err == nil && ok {
			return true
		}
	}

	return false
}

// Логика restrict-to; если шаблонов нет, файл проходит, иначе должен матчиться хотя бы один.
func matchesRestrictPatterns(filePath string, restrictPatterns []string) bool {
	if len(restrictPatterns) == 0 {
		return true
	}

	return matchesAnyPattern(filePath, restrictPatterns)
}

// Переводит список строк в множество (map[string]struct{}) для быстрых проверок membership.
func toSet(values []string) map[string]struct{} {
	if len(values) == 0 {
		return nil
	}

	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}

		set[strings.ToLower(value)] = struct{}{}
	}

	if len(set) == 0 {
		return nil
	}

	return set
}

// Берет первое непустое значение из списка, иначе возвращает дефолтное.
func firstOrDefault(values []string, defaultValue string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return defaultValue
}

// Нормализует значения флагов: режет по запятым, триммит пробелы, удаляет пустые элементы.
func expandCSV(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}

		parts := strings.Split(value, ",")
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			result = append(result, part)
		}
	}

	return result
}