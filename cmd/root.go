package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var cfgFile string

var rootCmd = &cobra.Command{
	Use:   "quai",
	Short: "quai shows next departures in Île-de-France",
	Long:  `quai is a CLI tool to check real-time train, tram, and metro departures in Île-de-France using Île-de-France Mobilités data.`,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.config/quai/config.json)")
}
