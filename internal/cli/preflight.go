package cli

import (
	"path/filepath"

	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/ledger"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/loompath"
	"github.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/internal/store"
)

// cliStatePath is the local state file of a project.
func cliStatePath(root string) string {
	return filepath.Join(root, ".trama", "state.json")
}

// cliManifestPath is the manifest of a loom checkout.
func cliManifestPath(root string) string {
	return filepath.Join(root, "loom", "loom.json")
}

// cliKnowledgePath is the descriptor of one knowledge layer.
func cliKnowledgePath(root, layer string) string {
	if layer == "" {
		layer = loompath.Main
	}
	return loompath.File(filepath.Join(root, "loom"), layer, "knowledge.json")
}

// cliLedgerPath is the import ledger inside the loom.
func cliLedgerPath(root string) string {
	return filepath.Join(root, "loom", filepath.FromSlash(ledger.Path))
}

// preflightWritable refuses a command before its first side effect when one of
// the files it may write or delete belongs to an unknown format family.
func preflightWritable(paths ...string) error {
	return store.EnsureWritable(paths...)
}
