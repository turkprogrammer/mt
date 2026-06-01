// Команда config.
package main

import (
	"encoding/json"
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/turkprogrammer/mt/internal/runtime"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Показать текущую конфигурацию",
	Long: `Выводит объединённую конфигурацию из всех источников:
  - Конфигурационный файл (mt.yaml)
  - Флаги командной строки
  - Значения по умолчанию

Пример:
  mt config
  mt config --output json`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		output, _ := cmd.Flags().GetString("output")

		// Проверяем отмену контекста
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("отмена операции: %w", err)
		}

		// Собираем конфигурацию из всех источников
		cfg := map[string]any{
			"gogc":           viper.GetInt("gogc"),
			"gome-mlimit":    viper.GetString("gome-mlimit"),
			"goma-xprocs":    viper.GetInt("goma-xprocs"),
			"gc-percent":     viper.GetInt("gc-percent"),
			"panic-on-fault": viper.GetBool("panic-on-fault"),
			"log-level":      viper.GetString("log-level"),
			"config-file":    viper.ConfigFileUsed(),
		}

		// Текущие значения runtime
		cur := runtime.CurrentSettings()

		switch output {
		case "json":
			data := map[string]any{
				"config":  cfg,
				"runtime": cur,
			}
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetIndent("", "  ")
			return enc.Encode(data)
		default: // table
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)

			_, _ = fmt.Fprintln(w, "=== Конфигурация ===")
			_, _ = fmt.Fprintf(w, "Источник конфигурации:\t%s\n", cfg["config-file"])
			_, _ = fmt.Fprintf(w, "Уровень логирования:\t%s\n", cfg["log-level"])
			_, _ = fmt.Fprintln(w)
			_, _ = fmt.Fprintln(w, "=== Параметры runtime ===")
			_, _ = fmt.Fprintf(w, "GOGC:\t%d\n", cur.GOGC)
			_, _ = fmt.Fprintf(w, "GOMEMLIMIT:\t%d байт\n", cur.GOMEMLIMIT)
			_, _ = fmt.Fprintf(w, "GOMAXPROCS:\t%d\n", cur.GOMAXPROCS)
			_, _ = fmt.Fprintf(w, "NumCPU:\t%d\n", cur.NumCPU)
			_, _ = fmt.Fprintln(w)
			_, _ = fmt.Fprintln(w, "=== Статистика памяти ===")
			_, _ = fmt.Fprintf(w, "Heap alloc (MB):\t%.1f\n", cur.HeapAllocMB)
			_, _ = fmt.Fprintf(w, "Heap sys (MB):\t%.1f\n", cur.HeapSysMB)
			_, _ = fmt.Fprintf(w, "Всего сборок GC:\t%d\n", cur.NumGC)
			_, _ = fmt.Fprintf(w, "Общая пауза GC (мс):\t%.2f\n", float64(cur.PauseTotalNS)/1000000)
			_ = w.Flush()
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(configCmd)

	configCmd.Flags().StringP("output", "o", "table", "формат вывода (table, json)")

	_ = configCmd.RegisterFlagCompletionFunc("output", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"table", "json"}, cobra.ShellCompDirectiveNoFileComp
	})
}
