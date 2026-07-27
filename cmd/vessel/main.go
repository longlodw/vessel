// Command vessel is the Vessel CLI: server mode plus admin operations for
// users, SSH keys, and workspaces.
package main

import (
	"fmt"
	"os"
)

// version is the build version, overridden at release time via
// -ldflags "-X main.version=...". It defaults to "dev" for source builds.
var version = "dev"

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
