package syncer

import (
	"testing"

	"github.com/helixdb/helix-foundry/backend/connector"
)

// A retry reads a published table into discard: a shortfall found then still
// fails the sync.
func TestDiscardKeepsShortfall(t *testing.T) {
	var short []string
	var w connector.RowWriter = discard{short: &short}
	s, ok := w.(connector.Shortfaller)
	if !ok {
		t.Fatal("discard takes no shortfall")
	}
	s.Short("orders may be incomplete")
	if len(short) != 1 {
		t.Fatalf("short = %v", short)
	}
}
