package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func newUserCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "user",
		Short: "Manage users",
	}
	cmd.AddCommand(newUserCreateCmd(flags))
	cmd.AddCommand(newUserListCmd(flags))
	cmd.AddCommand(newUserKeyCmd(flags))
	return cmd
}

func newUserCreateCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "create <username>",
		Short: "Create a new user",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, closeDB, err := flags.openAdmin()
			if err != nil {
				return err
			}
			defer closeDB()

			u, err := a.CreateUser(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			fmt.Printf("created user %s (id=%s)\n", u.Username, u.ID)
			return nil
		},
	}
}

func newUserListCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List users",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			a, closeDB, err := flags.openAdmin()
			if err != nil {
				return err
			}
			defer closeDB()

			users, err := a.ListUsers(cmd.Context())
			if err != nil {
				return err
			}

			rows := make([][]string, len(users))
			for i, u := range users {
				rows[i] = []string{u.Username, u.ID, u.CreatedAt.Format(timeLayout)}
			}
			return printTable([]string{"USERNAME", "ID", "CREATED_AT"}, rows)
		},
	}
}

func newUserKeyCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "key",
		Short: "Manage SSH keys",
	}
	cmd.AddCommand(newUserKeyAddCmd(flags))
	cmd.AddCommand(newUserKeyListCmd(flags))
	return cmd
}

func newUserKeyAddCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "add <username> <path-to-pubkey-file>",
		Short: "Add an SSH public key to a user",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			username, path := args[0], args[1]

			raw, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read public key file %q: %w", path, err)
			}

			a, closeDB, err := flags.openAdmin()
			if err != nil {
				return err
			}
			defer closeDB()

			key, err := a.AddKey(cmd.Context(), username, string(raw))
			if err != nil {
				return err
			}
			fmt.Printf("added key %s for user %s\n", key.ID, username)
			return nil
		},
	}
}

func newUserKeyListCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:   "list <username>",
		Short: "List SSH keys for a user",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			username := args[0]

			a, closeDB, err := flags.openAdmin()
			if err != nil {
				return err
			}
			defer closeDB()

			keys, err := a.ListKeys(cmd.Context(), username)
			if err != nil {
				return err
			}

			rows := make([][]string, len(keys))
			for i, k := range keys {
				rows[i] = []string{k.ID, k.PublicKey, k.CreatedAt.Format(timeLayout)}
			}
			return printTable([]string{"ID", "PUBLIC_KEY", "CREATED_AT"}, rows)
		},
	}
}
