package output

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"text/tabwriter"

	"gitfame/internal/aggregator"
	"gitfame/internal/flags"
)

// Sort сортирует срез AuthorStat согласно cfg.OrderBy.
// Первичный ключ — выбранное поле (убывание), вторичные — остальные поля (убывание),
// при полном равенстве — лексикографически меньшее имя автора идёт первым.
func Sort(stats []aggregator.AuthorStat, cfg *flags.Config) {
	sort.Slice(stats, func(i, j int) bool {
		a, b := stats[i], stats[j]

		cmp := func(ai, bi int) int {
			if ai != bi {
				if ai > bi {
					return -1
				}
				return 1
			}
			return 0
		}

		var keys []int
		switch cfg.OrderBy {
		case "commits":
			keys = []int{cmp(a.Commits, b.Commits), cmp(a.Lines, b.Lines), cmp(a.Files, b.Files)}
		case "files":
			keys = []int{cmp(a.Files, b.Files), cmp(a.Lines, b.Lines), cmp(a.Commits, b.Commits)}
		default: // "lines"
			keys = []int{cmp(a.Lines, b.Lines), cmp(a.Commits, b.Commits), cmp(a.Files, b.Files)}
		}

		for _, k := range keys {
			if k != 0 {
				return k < 0
			}
		}
		// При полном равенстве — лексикографически меньшее имя вперёд
		return a.Name < b.Name
	})
}

// Write выводит stats в w в формате, указанном cfg.Format.
func Write(w io.Writer, stats []aggregator.AuthorStat, cfg *flags.Config) error {
	switch cfg.Format {
	case "tabular":
		return writeTabular(w, stats)
	case "csv":
		return writeCSV(w, stats)
	case "json":
		return writeJSON(w, stats)
	case "json-lines":
		return writeJSONLines(w, stats)
	default:
		return fmt.Errorf("unknown format: %s", cfg.Format)
	}
}

func writeTabular(w io.Writer, stats []aggregator.AuthorStat) error {
	tw := tabwriter.NewWriter(w, 0, 0, 1, ' ', 0)
	fmt.Fprint(tw, "Name\tLines\tCommits\tFiles\r\n")
	for _, s := range stats {
		fmt.Fprintf(tw, "%s\t%d\t%d\t%d\r\n", s.Name, s.Lines, s.Commits, s.Files)
	}
	return tw.Flush()
}

func writeCSV(w io.Writer, stats []aggregator.AuthorStat) error {
	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	if err := cw.Write([]string{"Name", "Lines", "Commits", "Files"}); err != nil {
		return err
	}
	for _, s := range stats {
		row := []string{
			s.Name,
			fmt.Sprint(s.Lines),
			fmt.Sprint(s.Commits),
			fmt.Sprint(s.Files),
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func writeJSON(w io.Writer, stats []aggregator.AuthorStat) error {
	data, err := json.Marshal(stats)
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(w, string(data))
	return err
}

func writeJSONLines(w io.Writer, stats []aggregator.AuthorStat) error {
	for _, s := range stats {
		data, err := json.Marshal(s)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "%s\r\n", data); err != nil {
			return err
		}
	}
	return nil
}
