//go:build !solution

package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"

	"gitfame"
	"gitfame/internal/aggregator"
	"gitfame/internal/files"
	"gitfame/internal/flags"
	"gitfame/internal/output"
)

type LanguageEntry struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Extensions []string `json:"extensions"`
}

func loadLanguageMap() (map[string]string, error) {

	// Функция парсит language_extensions.json и возвращает словарь  langMap: ".go" → "Go"

	data, err := gitfame.ConfigFS.ReadFile("configs/language_extensions.json")
	if err != nil {
		return nil, fmt.Errorf("failed to read language_extensions.json: %w", err)
	}

	var arr []LanguageEntry
	if err := json.Unmarshal(data, &arr); err != nil {
		return nil, fmt.Errorf("failed to parse language_extensions.json: %w", err)
	}

	m := make(map[string]string)
	for _, entry := range arr {
		for _, ext := range entry.Extensions {
			m[ext] = entry.Name
		}
	}

	return m, nil
}

func main() {

	//парсим языки
	langMap, err := loadLanguageMap()
	if err != nil {
		log.Fatal(err)
	}

	//парсим флаги и выходим с 1, если некорректны
	cfg, err := flags.Parse(langMap)

	if err != nil {
		fmt.Fprintf(os.Stderr, "Invalid flags: %s\n", err)
		os.Exit(1)
	}

	// Строим map[string][]string для files.GetFilteredRepositoryFiles
	filesConfig := map[string][]string{
		"repository":  {cfg.Repository},
		"revision":    {cfg.Revision},
		"extensions":  cfg.Extensions,
		"languages":   cfg.Languages,
		"exclude":     cfg.Exclude,
		"restrict-to": cfg.RestrictTo,
	}

	// Получаем отфильтрованный список файлов репозитория
	filteredFiles, err := files.GetFilteredRepositoryFiles(filesConfig)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error listing files: %s\n", err)
		os.Exit(1)
	}

	// Параллельно запускаем git blame и считаем статистики по авторам
	stats, err := aggregator.ExecuteGitFrame(cfg, filteredFiles)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error computing stats: %s\n", err)
		os.Exit(1)
	}

	// Сортируем согласно --order-by
	output.Sort(stats, cfg)

	// Выводим в нужном формате
	if err := output.Write(os.Stdout, stats, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing output: %s\n", err)
		os.Exit(1)
	}
}