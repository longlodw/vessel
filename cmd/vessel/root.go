package main

import (
	"github.com/spf13/cobra"

	"github.com/longlodw/vessel/internal/admin"
	"github.com/longlodw/vessel/internal/storage"
)

// rootFlags holds the persistent flags shared by all subcommands.
type rootFlags struct {
	db      string
	dataDir string
}

func newRootCmd() *cobra.Command {
	flags := &rootFlags{}

	root := &cobra.Command{
		Use:           "vessel",
		Short:         "Vessel workspace control plane",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.PersistentFlags().StringVar(&flags.db, "db", "/var/lib/vessel/vessel.db", "path to the vessel SQLite database")
	root.PersistentFlags().StringVar(&flags.dataDir, "data-dir", "/var/lib/vessel", "path to the vessel data directory")

	root.AddCommand(newServeCmd(flags))
	root.AddCommand(newUserCmd(flags))
	root.AddCommand(newWorkspaceCmd(flags))

	return root
}

// openDB opens the storage database at the configured path.
func (f *rootFlags) openDB() (*storage.DB, error) {
	return storage.Open(f.db)
}

// openAdmin opens the storage database and wraps it in an admin.Admin. The
// returned close function must be called (e.g. via defer) to close the DB.
func (f *rootFlags) openAdmin() (*admin.Admin, func() error, error) {
	db, err := f.openDB()
	if err != nil {
		return nil, nil, err
	}
	return admin.New(db, f.dataDir), db.Close, nil
}
