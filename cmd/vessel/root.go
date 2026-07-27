package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/longlodw/vessel/internal/admin"
	"github.com/longlodw/vessel/internal/storage"
)

// defaultDataDir returns the platform-appropriate default Vessel data
// directory. It honors the VESSEL_DATA_DIR environment variable; otherwise it
// uses the OS user-config directory (~/.config/vessel on Linux,
// ~/Library/Application Support/vessel on macOS, %AppData%\vessel on Windows).
// Production Linux daemons override this with --data-dir (see deploy/systemd).
func defaultDataDir() string {
	if d := os.Getenv("VESSEL_DATA_DIR"); d != "" {
		return d
	}
	if cfg, err := os.UserConfigDir(); err == nil {
		return filepath.Join(cfg, "vessel")
	}
	return "vessel"
}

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
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	dataDir := defaultDataDir()
	root.PersistentFlags().StringVar(&flags.dataDir, "data-dir", dataDir, "path to the vessel data directory")
	root.PersistentFlags().StringVar(&flags.db, "db", filepath.Join(dataDir, "vessel.db"), "path to the vessel SQLite database")

	// When --data-dir is overridden but --db is not, keep the database inside
	// the chosen data directory instead of the default one.
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		if cmd.Flags().Changed("data-dir") && !cmd.Flags().Changed("db") {
			flags.db = filepath.Join(flags.dataDir, "vessel.db")
		}
		return nil
	}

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
