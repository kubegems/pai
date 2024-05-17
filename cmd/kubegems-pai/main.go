// Copyright (C) 2023 The Kubegems Authors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"kubegems.io/library/config"
	"kubegems.io/pai/pkg/api"
	"kubegems.io/pai/pkg/controller"
	"kubegems.io/pai/pkg/node"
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
		NewServerCmd(),
		NewControllerCmd(),
		NewNodeCmd(),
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

func NewServerCmd() *cobra.Command {
	options := api.NewDefaultOptions()
	cmd := &cobra.Command{
		Use:   "api",
		Short: "Start kubegems pai api",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.Parse(cmd.Flags()); err != nil {
				return err
			}
			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer cancel()
			return api.Run(ctx, options)
		},
	}
	config.AutoRegisterFlags(cmd.Flags(), "", options)
	return cmd
}

// node
func NewNodeCmd() *cobra.Command {
	options := node.NewDefaultOptions()
	cmd := &cobra.Command{
		Use:   "node",
		Short: "Start kubegems pai node annotator",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.Parse(cmd.Flags()); err != nil {
				return err
			}
			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer cancel()
			return node.Run(ctx, options)
		},
	}
	config.AutoRegisterFlags(cmd.Flags(), "", options)
	return cmd
}

// controller --leaderelection --probeaddr=:8080   use juicefs
// controller --leaderelection --probeaddr=:8080 --storageType=cephfs  use cephfs
func NewControllerCmd() *cobra.Command {
	options := controller.NewDefaultOptions()
	cmd := &cobra.Command{
		Use:   "controller",
		Short: "Start kubegems pai controller",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.Parse(cmd.Flags()); err != nil {
				return err
			}
			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer cancel()
			return controller.Run(ctx, options)
		},
	}
	config.AutoRegisterFlags(cmd.Flags(), "", options)
	return cmd
}
