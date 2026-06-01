// Команда tune.
package main

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/turkprogrammer/mt/internal/runtime"
)

var tuneCmd = &cobra.Command{
	Use:   "tune",
	Short: "Применить настройки Go runtime",
	Long: `Применяет параметры GOGC, GOMEMLIMIT, GOMAXPROCS и другие
настройки Go runtime из конфигурационного файла или флагов.

Пример:
  mt tune
  mt tune --gogc 50
  mt tune --gome-mlimit 4GiB
  mt tune --gomax-procs 4 --gc-percent 50`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()

		// Собираем настройки из флагов и конфигурации
		s := runtime.Settings{
			GOGC:         viper.GetInt("gogc"),
			GOMEMLIMIT:   viper.GetString("gome-mlimit"),
			GOMAXPROCS:   viper.GetInt("gomax-procs"),
			GCPercent:    viper.GetInt("gc-percent"),
			PanicOnFault: viper.GetBool("panic-on-fault"),
		}

		// Проверяем отмену контекста перед применением
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("отмена операции: %w", err)
		}

		// Применяем настройки
		if err := runtime.Apply(s); err != nil {
			return fmt.Errorf("применение настроек: %w", err)
		}

		// Выводим текущие значения
		cur := runtime.CurrentSettings()
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Настройки Go runtime применены:\n")
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  GOGC:         %d\n", cur.GOGC)
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  GOMEMLIMIT:   %d байт\n", cur.GOMEMLIMIT)
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  GOMAXPROCS:   %d\n", cur.GOMAXPROCS)
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  NumCPU:       %d\n", cur.NumCPU)

		return nil
	},
}

func init() {
	rootCmd.AddCommand(tuneCmd)

	tuneCmd.Flags().Int("gogc", 100, "целевая загрузка heap (в процентах, -1 = отключить GC)")
	tuneCmd.Flags().String("gome-mlimit", "", "ограничение памяти (например 4GiB, 2048MB)")
	tuneCmd.Flags().Int("gomax-procs", 0, "максимальное количество процессоров (0 = авто)")
	tuneCmd.Flags().Int("gc-percent", 0, "процент heap перед GC (синоним GOGC)")
	tuneCmd.Flags().Bool("panic-on-fault", false, "вызывать panic при fault")

	_ = viper.BindPFlag("gogc", tuneCmd.Flags().Lookup("gogc"))
	_ = viper.BindPFlag("gome-mlimit", tuneCmd.Flags().Lookup("gome-mlimit"))
	_ = viper.BindPFlag("gomax-procs", tuneCmd.Flags().Lookup("gomax-procs"))
	_ = viper.BindPFlag("gc-percent", tuneCmd.Flags().Lookup("gc-percent"))
	_ = viper.BindPFlag("panic-on-fault", tuneCmd.Flags().Lookup("panic-on-fault"))
}
