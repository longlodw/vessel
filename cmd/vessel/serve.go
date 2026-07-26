package main

import (
	"log"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/longlodw/vessel/internal/server"
	"github.com/longlodw/vessel/internal/workspace"
)

func newServeCmd(flags *rootFlags) *cobra.Command {
	var addr string

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run the ContainerSSH webhook server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			db, err := flags.openDB()
			if err != nil {
				return err
			}
			defer db.Close()

			svc := workspace.NewService(db, workspace.Config{
				DataDir:       flags.dataDir,
				ContainerPath: "/workspace",
			})
			handler := server.New(svc)

			log.Printf("vessel: listening on %s", addr)
			return http.ListenAndServe(addr, handler)
		},
	}

	cmd.Flags().StringVar(&addr, "addr", ":8080", "address to listen on")

	return cmd
}
