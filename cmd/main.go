package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"kubegems.io/pai/pkg/version"
)

const ErrExitCode = 1

func main() {
	if err := NewRootCmd().Execute(); err != nil {
		fmt.Println(err.Error())
		os.Exit(ErrExitCode)
	}
}

func NewRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "kubegems-pai",
		Short:   "kubegems pai binary",
		Version: version.Get().String(),
	}
	cmd.AddCommand(
		NewVersionCmd(),
	)
	return cmd
}

func NewVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Show version information",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.Println(version.Get().String())
			return nil
		},
	}
}
