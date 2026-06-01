// Команда version.
package main

import (
	"fmt"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// Задаётся через ldflags при сборке
var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Вывести информацию о версии",
	Run: func(cmd *cobra.Command, args []string) {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "mt %s (коммит: %s, сборка: %s)\n", version, commit, date)

		if info, ok := debug.ReadBuildInfo(); ok {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "go: %s\n", info.GoVersion)
		}
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}

// Сборка с версией:
//
//	go build -ldflags "-X github.com/turkprogrammer/mt/cmd/mt.version=1.0.0 \
//	  -X github.com/turkprogrammer/mt/cmd/mt.commit=$(git rev-parse --short HEAD) \
//	  -X github.com/turkprogrammer/mt/cmd/mt.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
//	  -o bin/mt ./cmd/mt
