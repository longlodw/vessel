package main

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

func newWorkspaceCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "workspace",
		Short: "Manage workspaces",
	}
	cmd.AddCommand(newWorkspaceCreateCmd(flags))
	cmd.AddCommand(newWorkspaceListCmd(flags))
	return cmd
}

func newWorkspaceCreateCmd(flags *rootFlags) *cobra.Command {
	var image string

	cmd := &cobra.Command{
		Use:   "create <username> <name>",
		Short: "Create a workspace for a user",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			username, name := args[0], args[1]

			a, closeDB, err := flags.openAdmin()
			if err != nil {
				return err
			}
			defer closeDB()

			ws, err := a.CreateWorkspace(cmd.Context(), username, name, image)
			if err != nil {
				return err
			}
			fmt.Printf("created workspace %s/%s (id=%s, image=%s)\n", username, ws.Name, ws.ID, ws.Image)
			return nil
		},
	}

	cmd.Flags().StringVar(&image, "image", "", "container image for the workspace")
	if err := cmd.MarkFlagRequired("image"); err != nil {
		panic(err)
	}

	return cmd
}

func newWorkspaceListCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "list [username]",
		Short: "List workspaces",
		Args:  cobra.RangeArgs(0, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				return listWorkspacesForUser(cmd.Context(), flags, args[0])
			}
			return listAllWorkspaces(cmd.Context(), flags)
		},
	}
}

func listWorkspacesForUser(ctx context.Context, flags *rootFlags, username string) error {
	a, closeDB, err := flags.openAdmin()
	if err != nil {
		return err
	}
	defer closeDB()

	wss, err := a.ListWorkspaces(ctx, username)
	if err != nil {
		return err
	}

	rows := make([][]string, len(wss))
	for i, w := range wss {
		rows[i] = []string{username, w.Name, w.ID, w.Image, w.CreatedAt.Format(timeLayout)}
	}
	return printTable([]string{"USERNAME", "NAME", "ID", "IMAGE", "CREATED_AT"}, rows)
}

func listAllWorkspaces(ctx context.Context, flags *rootFlags) error {
	a, closeDB, err := flags.openAdmin()
	if err != nil {
		return err
	}
	defer closeDB()

	wss, err := a.ListAllWorkspaces(ctx)
	if err != nil {
		return err
	}

	rows := make([][]string, len(wss))
	for i, w := range wss {
		rows[i] = []string{w.Username, w.Name, w.ID, w.Image, w.CreatedAt.Format(timeLayout)}
	}
	return printTable([]string{"USERNAME", "NAME", "ID", "IMAGE", "CREATED_AT"}, rows)
}
