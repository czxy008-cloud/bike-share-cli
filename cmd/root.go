package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	dbPath string
	version = "1.0.0"
)

var rootCmd = &cobra.Command{
	Use:   "bikeops",
	Short: "共享单车运维调度与健康监测工具",
	Long: `bikeops - 面向共享单车运维团队的命令行工具
支持离线故障录入、智能调度路线规划及车队健康报告生成。`,
	Version: version,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&dbPath, "db", "", "自定义SQLite数据库路径 (默认: ~/.bike-share-cli/bikeops.db)")
	rootCmd.SetHelpCommand(&cobra.Command{Hidden: true})
	rootCmd.CompletionOptions.DisableDefaultCmd = true
}
