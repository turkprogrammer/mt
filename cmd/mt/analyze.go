// Команда analyze.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/turkprogrammer/mt/internal/analyzer"
)

var analyzeCmd = &cobra.Command{
	Use:   "analyze <файл>",
	Short: "Анализ логов gctrace или pprof heap",
	Long: `Анализирует вывод GODEBUG=gctrace=1 или pprof heap профиль.

Поддерживаемые форматы:
  - Логи GODEBUG=gctrace=1 (вывод go build с GODEBUG=gctrace=1)
  - Pprof heap профили (текстовый формат)

Примеры:
  mt analyze gctrace.log
  mt analyze heap.pprof --format pprof
  mt analyze gctrace.log --output json`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		file := args[0]
		format, _ := cmd.Flags().GetString("format")
		output, _ := cmd.Flags().GetString("output")

		// Проверяем отмену контекста перед чтением файла
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("отмена операции: %w", err)
		}

		// Открываем файл
		f, err := os.Open(file)
		if err != nil {
			return fmt.Errorf("открытие файла: %w", err)
		}
		defer func() { _ = f.Close() }()

		// Анализ в зависимости от формата
		switch format {
		case "pprof":
			return analyzePprof(cmd, f, output)
		default: // gctrace
			return analyzeGctrace(cmd, f, output)
		}
	},
}

// analyzeGctrace — анализ gctrace лога
func analyzeGctrace(cmd *cobra.Command, r *os.File, output string) error {
	stats, err := analyzer.ParseGctrace(r)
	if err != nil {
		return fmt.Errorf("разбор gctrace: %w", err)
	}

	if len(stats) == 0 {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Предупреждение: не найдено записей gctrace")
		return nil
	}

	summary := analyzer.Summarize(stats)

	switch output {
	case "json":
		enc := json.NewEncoder(cmd.OutOrStdout())
		enc.SetIndent("", "  ")
		return enc.Encode(summary)
	default: // table
		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(w, "Метрика\tЗначение")
		_, _ = fmt.Fprintf(w, "Всего сборок GC\t%d\n", summary.TotalGCs)
		_, _ = fmt.Fprintf(w, "Общее время GC (мс)\t%.2f\n", summary.TotalTimeMS)
		_, _ = fmt.Fprintf(w, "Средняя пауза (мс)\t%.3f\n", summary.AvgPauseMS)
		_, _ = fmt.Fprintf(w, "Максимальная пауза (мс)\t%.3f\n", summary.MaxPauseMS)
		_, _ = fmt.Fprintf(w, "Средний heap (MB)\t%.1f\n", summary.AvgHeapMB)
		_, _ = fmt.Fprintf(w, "Максимальный heap (MB)\t%.1f\n", summary.MaxHeapMB)
		_, _ = fmt.Fprintf(w, "Средняя доля CPU на GC\t%.4f\n", summary.AvgCPUFrac)
		_ = w.Flush()
	}

	return nil
}

// analyzePprof — анализ pprof heap профиля
func analyzePprof(cmd *cobra.Command, r *os.File, output string) error {
	profile, err := analyzer.ParsePprofHeap(r)
	if err != nil {
		return fmt.Errorf("разбор pprof: %w", err)
	}

	switch output {
	case "json":
		enc := json.NewEncoder(cmd.OutOrStdout())
		enc.SetIndent("", "  ")
		return enc.Encode(profile)
	default: // table
		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(w, "Метрика\tЗначение (MB)")
		_, _ = fmt.Fprintf(w, "Heap alloc\t%.1f\n", profile.HeapAllocMB)
		_, _ = fmt.Fprintf(w, "Heap sys\t%.1f\n", profile.HeapSysMB)
		_, _ = fmt.Fprintf(w, "Heap idle\t%.1f\n", profile.HeapIdleMB)
		_, _ = fmt.Fprintf(w, "Heap in use\t%.1f\n", profile.HeapInuseMB)
		_, _ = fmt.Fprintf(w, "Heap released\t%.1f\n", profile.HeapReleasedMB)
		_, _ = fmt.Fprintf(w, "Heap objects\t%d\n", profile.HeapObjects)
		_, _ = fmt.Fprintf(w, "Total alloc\t%.1f\n", profile.TotalAllocMB)
		_, _ = fmt.Fprintf(w, "Stack in use\t%.1f\n", profile.StackInuseMB)
		_, _ = fmt.Fprintf(w, "Next GC\t%.1f\n", profile.NextGCMB)
		_, _ = fmt.Fprintf(w, "Pause total (мс)\t%.2f\n", profile.PauseTotalMS)
		_, _ = fmt.Fprintf(w, "Num GC\t%d\n", profile.NumGC)
		_ = w.Flush()
	}

	return nil
}

func init() {
	rootCmd.AddCommand(analyzeCmd)

	analyzeCmd.Flags().String("format", "gctrace", "формат входных данных (gctrace, pprof)")
	analyzeCmd.Flags().StringP("output", "o", "table", "формат вывода (table, json)")

	_ = analyzeCmd.RegisterFlagCompletionFunc("format", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"gctrace", "pprof"}, cobra.ShellCompDirectiveNoFileComp
	})

	_ = analyzeCmd.RegisterFlagCompletionFunc("output", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"table", "json"}, cobra.ShellCompDirectiveNoFileComp
	})
}
