// Корневая команда и инициализация Viper.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// cfgFile — путь к конфигурационному файлу (задаётся через --config)
var cfgFile string

// rootCmd — корневая команда mt
var rootCmd = &cobra.Command{
	Use:   "mt",
	Short: "Тюнер Go runtime",
	Long: `mt — инструмент для настройки параметров Go runtime.

Настраивает GOGC, GOMEMLIMIT, GOMAXPROCS, debug.SetGCPercent,
SetPanicOnFault для вашего сервиса.

Торговля: пропускная способность ↔ размер heap ↔ задержка GC ↔ CPU на сборку.`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return initConfig()
	},
	SilenceUsage:  true, // не печатать справку при ошибках из RunE
	SilenceErrors: true, // обработка ошибок вручную
}

// Execute — запуск корневой команды
func Execute() error {
	return rootCmd.Execute()
}

// ExecuteContext — запуск корневой команды с контекстом (для graceful shutdown)
func ExecuteContext(ctx context.Context) error {
	rootCmd.SetContext(ctx)
	return rootCmd.Execute()
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "путь к конфигурационному файлу (по умолчанию ./mt.yaml)")
	rootCmd.PersistentFlags().String("log-level", "info", "уровень логирования (debug, info, warn, error)")
	_ = viper.BindPFlag("log-level", rootCmd.PersistentFlags().Lookup("log-level"))
}

// initConfig — инициализация конфигурации через Viper
func initConfig() error {
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("поиск домашней директории: %w", err)
		}
		viper.AddConfigPath(home)
		viper.AddConfigPath(".")
		viper.SetConfigName("mt")
		viper.SetConfigType("yaml")
	}

	// Чтение конфигурационного файла — игнорируем "не найден"
	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return fmt.Errorf("чтение конфигурации: %w", err)
		}
	}

	// Настройка логирования на основе конфигурации
	level := slog.LevelInfo
	switch strings.ToLower(viper.GetString("log-level")) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))

	return nil
}
