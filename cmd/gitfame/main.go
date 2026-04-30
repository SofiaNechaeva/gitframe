package main

import (
	"encoding/json"
	"fmt"
	"os"

	"gitfame/internal/aggregator"
	"gitfame/internal/files"
	"gitfame/internal/flags"
	"gitfame/internal/output"
)

func main() {
	// Загружаем маппинг языков для предупреждений
	langMap, err := loadLanguageMap()
	if err != nil {
		// Если не можем загрузить - продолжаем, предупреждения не будут работать
		fmt.Fprintf(os.Stderr, "Warning: cannot load language map: %v\n", err)
		langMap = make(map[string]string)
	}

	// Парсим флаги
	cfg, err := flags.Parse(langMap)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// Получаем список файлов с учетом всех фильтров
	// Конвертируем Config в формат, ожидаемый files.GetFilteredRepositoryFiles
	configMap := map[string][]string{
		"repository":  {cfg.Repository},
		"revision":    {cfg.Revision},
		"extensions":  cfg.Extensions,
		"languages":   cfg.Languages,
		"exclude":     cfg.Exclude,
		"restrict-to": cfg.RestrictTo,
	}

	fileList, err := files.GetFilteredRepositoryFiles(configMap)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting files: %v\n", err)
		os.Exit(1)
	}

	// Отладка: выводим количество найденных файлов в stderr
	fmt.Fprintf(os.Stderr, "Found %d files\n", len(fileList))
	for i, f := range fileList {
		if i < 10 { // Показываем первые 10 файлов
			fmt.Fprintf(os.Stderr, "  File: %s\n", f)
		}
	}

	// Если нет файлов для анализа, выводим только заголовок
	if len(fileList) == 0 {
		// Для CSV формата нужно вывести заголовок даже если нет данных
		if cfg.Format == "csv" {
			fmt.Fprint(os.Stdout, "Name,Lines,Commits,Files\r\n")
		} else if cfg.Format == "tabular" {
			fmt.Fprintln(os.Stdout, "Name\tLines\tCommits\tFiles")
		}
		return
	}

	// Выполняем агрегацию статистики
	stats, err := aggregator.ExecuteGitFrame(cfg, fileList)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error analyzing repository: %v\n", err)
		os.Exit(1)
	}

	// Отладка: выводим количество авторов
	fmt.Fprintf(os.Stderr, "Found %d authors\n", len(stats))

	// Сортируем результаты
	output.Sort(stats, cfg)

	// Выводим результат
	if err := output.Write(os.Stdout, stats, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing output: %v\n", err)
		os.Exit(1)
	}
}

// loadLanguageMap загружает маппинг языков для проверки неизвестных языков
func loadLanguageMap() (map[string]string, error) {
	// Ищем файл language_extensions.json
	var configPath string

	// Пробуем разные пути
	candidates := []string{
		"configs/language_extensions.json",
		"../configs/language_extensions.json",
		"../../configs/language_extensions.json",
	}

	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			configPath = candidate
			break
		}
	}

	if configPath == "" {
		return nil, fmt.Errorf("language_extensions.json not found")
	}

	// Читаем файл
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}

	// Парсим JSON
	var definitions []struct {
		Name       string   `json:"name"`
		Extensions []string `json:"extensions"`
	}

	if err := json.Unmarshal(data, &definitions); err != nil {
		return nil, err
	}

	// Создаем маппинг расширение -> язык
	langMap := make(map[string]string)
	for _, def := range definitions {
		for _, ext := range def.Extensions {
			langMap[ext] = def.Name
		}
	}

	return langMap, nil
}