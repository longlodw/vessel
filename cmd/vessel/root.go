package main

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/longlodw/vessel/internal/admin"
	"github.com/longlodw/vessel/internal/storage"
)

// timeLayout is the timestamp format used in CLI table output.
const timeLayout = "2006-01-02T15:04:05Z"

// printTable writes a tab-aligned table of header + rows to stdout.
func printTable(header []string, rows [][]string) error {
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join(header, "\t"))
	for _, r := range rows {
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	return tw.Flush()
}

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
