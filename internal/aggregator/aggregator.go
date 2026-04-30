package aggregator

import (
	"bytes"
	"os/exec"
	"strings"
	"sync"

	"gitfame/internal/flags"
)

type AuthorStat struct {
	Name    string `json:"name"`
	Lines   int    `json:"lines"`
	Commits int    `json:"commits"`
	Files   int    `json:"files"`
}

type commitInfo struct {
	author    string
	committer string
	lineCount int
}

type fileBlame struct {
	filePath string
	commits  map[string]commitInfo
}

func ExecuteGitFrame(cfg *flags.Config, files []string) ([]AuthorStat, error) {
	blameResults, err := blameAll(cfg, files)
	if err != nil {
		return nil, err
	}
	return aggregate(cfg, blameResults), nil
}

func blameAll(cfg *flags.Config, files []string) ([]fileBlame, error) {
	type result struct {
		fb  fileBlame
		err error
	}

	ch := make(chan result, len(files))
	sem := make(chan struct{}, 16)

	var wg sync.WaitGroup
	for _, f := range files {
		wg.Add(1)
		go func(path string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			fb, err := blameFile(cfg, path)
			ch <- result{fb, err}
		}(f)
	}

	go func() {
		wg.Wait()
		close(ch)
	}()

	var results []fileBlame
	for r := range ch {
		if r.err != nil {
			return nil, r.err
		}
		results = append(results, r.fb)
	}
	return results, nil
}

func blameFile(cfg *flags.Config, path string) (fileBlame, error) {
	fb := fileBlame{
		filePath: path,
		commits:  make(map[string]commitInfo),
	}

	// Запускаем git blame
	out, err := runGit(cfg.Repository, "blame", "--porcelain", cfg.Revision, "--", path)
	if err != nil || out == "" {
		// Пустой файл или ошибка
		return handleEmptyFile(cfg, path, fb)
	}

	lines := strings.Split(out, "\n")
	currentHash := ""
	lineCount := 0

	for i := 0; i < len(lines); i++ {
		line := lines[i]

		if line == "" {
			continue
		}

		// Заголовок блока (40-символьный хеш)
		if len(line) >= 40 && !strings.HasPrefix(line, "\t") && (len(line) < 41 || line[40] == ' ') {
			fields := strings.Fields(line)
			if len(fields) >= 4 && len(fields[0]) == 40 {
				// fields[0] = hash, fields[3] = количество строк в блоке
				currentHash = fields[0]
				lineCount, _ = parseLineCount(fields[3])

				// Проверяем, есть ли уже этот коммит
				ci, exists := fb.commits[currentHash]
				if !exists {
					// Новый коммит, ищем его поля в следующих строках
					ci = commitInfo{}

					// Ищем author и committer в следующих строках
					for j := i + 1; j < len(lines) && j < i+10; j++ {
						nextLine := lines[j]
						if nextLine == "" {
							break
						}
						if strings.HasPrefix(nextLine, "\t") {
							break
						}
						if strings.HasPrefix(nextLine, "author ") {
							ci.author = strings.TrimPrefix(nextLine, "author ")
							ci.author = strings.TrimSpace(ci.author)
						} else if strings.HasPrefix(nextLine, "committer ") {
							ci.committer = strings.TrimPrefix(nextLine, "committer ")
							ci.committer = strings.TrimSpace(ci.committer)
						}
					}
				}
				ci.lineCount += lineCount
				fb.commits[currentHash] = ci
			}
			continue
		}
	}

	return fb, nil
}

func parseLineCount(s string) (int, error) {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	if n == 0 {
		n = 1
	}
	return n, nil
}

func handleEmptyFile(cfg *flags.Config, path string, fb fileBlame) (fileBlame, error) {
	// Получаем последний коммит для файла до указанной ревизии
	out, err := runGit(cfg.Repository, "log", "-1", "--format=%H", cfg.Revision, "--", path)
	if err != nil || out == "" {
		return fb, nil
	}

	commitHash := strings.TrimSpace(out)
	if commitHash == "" {
		return fb, nil
	}

	// Получаем информацию о коммите
	infoOut, err := runGit(cfg.Repository, "show", "-s", "--format=%an%n%cn", commitHash)
	if err != nil {
		return fb, nil
	}

	infoLines := strings.Split(strings.TrimSpace(infoOut), "\n")
	author := "Unknown"
	committer := "Unknown"
	if len(infoLines) > 0 && infoLines[0] != "" {
		author = infoLines[0]
	}
	if len(infoLines) > 1 && infoLines[1] != "" {
		committer = infoLines[1]
	}

	fb.commits[commitHash] = commitInfo{
		author:    author,
		committer: committer,
		lineCount: 0, // Пустой файл - 0 строк
	}

	return fb, nil
}

func aggregate(cfg *flags.Config, fileBlames []fileBlame) []AuthorStat {
	type authorData struct {
		lines   int
		commits map[string]bool
		files   map[string]bool
	}

	authors := make(map[string]*authorData)

	ensure := func(name string) {
		if _, ok := authors[name]; !ok {
			authors[name] = &authorData{
				commits: make(map[string]bool),
				files:   make(map[string]bool),
			}
		}
	}

	for _, fb := range fileBlames {
		for hash, ci := range fb.commits {
			name := ci.author
			if cfg.UseCommitter {
				name = ci.committer
			}
			if name == "" {
				name = "Unknown"
			}

			ensure(name)
			d := authors[name]
			d.lines += ci.lineCount
			d.commits[hash] = true
			d.files[fb.filePath] = true
		}
	}

	stats := make([]AuthorStat, 0, len(authors))
	for name, d := range authors {
		stats = append(stats, AuthorStat{
			Name:    name,
			Lines:   d.lines,
			Commits: len(d.commits),
			Files:   len(d.files),
		})
	}
	return stats
}

func runGit(repo string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		// Если ошибка, возвращаем пустую строку
		return "", nil
	}
	return stdout.String(), nil
}
