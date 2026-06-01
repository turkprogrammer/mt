// Команда simulate.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/turkprogrammer/mt/internal/analyzer"
	"github.com/turkprogrammer/mt/internal/simulator"
)

var simulateCmd = &cobra.Command{
	Use:   "simulate <файл>",
	Short: "Симуляция GOGC — торговые kompromisy",
	Long: `Симулирует разные значения GOGC на основе данных из gctrace или pprof.

Показывает как изменение GOGC влияет на:
  - Размер heap
  - CPU overhead на GC
  - Задержку (latency) GC

Примеры:
  mt simulate gctrace.log
  mt simulate gctrace.log --gogc 50,100,200
  mt simulate heap.pprof --format pprof --output json`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		file := args[0]
		format, _ := cmd.Flags().GetString("format")
		output, _ := cmd.Flags().GetString("output")
		gogcStr, _ := cmd.Flags().GetString("gogc")

		// Проверяем отмену контекста перед чтением файла
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("отмена операции: %w", err)
		}

		// Парсим значения GOGC
		gogcValues := parseGOGCValues(gogcStr)

		// Открываем файл
		f, err := os.Open(file)
		if err != nil {
			return fmt.Errorf("открытие файла: %w", err)
		}
		defer func() { _ = f.Close() }()

		// Получаем данные в зависимости от формата
		switch format {
		case "pprof":
			return simulatePprof(cmd, f, gogcValues, output)
		default: // gctrace
			return simulateGctrace(cmd, f, gogcValues, output)
		}
	},
}

// simulateGctrace — симуляция на основе gctrace
func simulateGctrace(cmd *cobra.Command, f *os.File, gogcValues []int, output string) error {
	stats, err := analyzer.ParseGctrace(f)
	if err != nil {
		return fmt.Errorf("разбор gctrace: %w", err)
	}

	if len(stats) == 0 {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Предупреждение: не найдено записей gctrace")
		return nil
	}

	// Берём последние данные как baseline
	last := stats[len(stats)-1]
	curHeap := last.HeapLiveMB
	if curHeap == 0 {
		curHeap = last.HeapGoalMB
	}

	// Симулируем
	scenarios := simulator.Simulate(simulator.SimulationInput{
		BaseGOGC:      last.GoalPercent,
		HeapAllocMB:   curHeap,
		GCCPUFraction: last.CPUFraction,
		GCCount:       last.NumGC,
		PauseTotalMS:  last.PauseTotalMS,
	}, gogcValues)

	// Выводим результат
	return printScenarios(cmd, scenarios, curHeap, output)
}

// simulatePprof — симуляция на основе pprof
func simulatePprof(cmd *cobra.Command, f *os.File, gogcValues []int, output string) error {
	profile, err := analyzer.ParsePprofHeap(f)
	if err != nil {
		return fmt.Errorf("разбор pprof: %w", err)
	}

	// Симулируем
	scenarios := simulator.Simulate(simulator.SimulationInput{
		BaseGOGC:      100, // дефолт GOGC если нет данных
		HeapAllocMB:   profile.HeapAllocMB,
		GCCPUFraction: 0.0, // нет данных по CPU fraction
		GCCount:       profile.NumGC,
		PauseTotalMS:  profile.PauseTotalMS,
	}, gogcValues)

	// Выводим результат
	return printScenarios(cmd, scenarios, profile.HeapAllocMB, output)
}

// printScenarios — вывод результатов симуляции
func printScenarios(cmd *cobra.Command, scenarios []simulator.Scenario, baselineHeap float64, output string) error {
	switch output {
	case "json":
		enc := json.NewEncoder(cmd.OutOrStdout())
		enc.SetIndent("", "  ")
		return enc.Encode(struct {
			BaselineHeapMB float64              `json:"baseline_heap_mb"`
			Scenarios      []simulator.Scenario `json:"scenarios"`
		}{
			BaselineHeapMB: baselineHeap,
			Scenarios:      scenarios,
		})
	default: // table
		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintf(w, "GOGC\tHeap (MB)\tCPU overhead\tЧастота GC\tЗадержка p99 (мс)\tTrade-off\n")
		for _, s := range scenarios {
			_, _ = fmt.Fprintf(w, "%d\t%.1f\t%.1f%%\t%.2fx\t%.1f\t%s\n",
				s.GOGC,
				s.HeapMB,
				s.CPUOverhead,
				s.GCFrequency,
				s.PauseP99MS,
				s.TradeOff,
			)
		}
		_ = w.Flush()
	}

	return nil
}

// parseGOGCValues — разбор строки с значениями GOGC (через запятую)
func parseGOGCValues(s string) []int {
	if s == "" {
		return nil
	}

	parts := strings.Split(s, ",")
	values := make([]int, 0, len(parts))

	for _, p := range parts {
		p = strings.TrimSpace(p)
		if v, err := strconv.Atoi(p); err == nil {
			values = append(values, v)
		}
	}

	return values
}

func init() {
	rootCmd.AddCommand(simulateCmd)

	simulateCmd.Flags().String("format", "gctrace", "формат входных данных (gctrace, pprof)")
	simulateCmd.Flags().StringP("output", "o", "table", "формат вывода (table, json)")
	simulateCmd.Flags().String("gogc", "50,100,200,400", "значения GOGC через запятую")

	_ = simulateCmd.RegisterFlagCompletionFunc("format", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"gctrace", "pprof"}, cobra.ShellCompDirectiveNoFileComp
	})

	_ = simulateCmd.RegisterFlagCompletionFunc("output", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"table", "json"}, cobra.ShellCompDirectiveNoFileComp
	})
}
