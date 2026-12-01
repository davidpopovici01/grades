package portalserver

import "testing"

func TestPendingActionSkipsExtraCredit(t *testing.T) {
	missing, redo := pendingAction(snapshotAssignment{
		SchemeKey: "extra-credit",
		MaxPoints: 100,
		Flags:     []string{"missing", "redo"},
	})
	if missing || redo {
		t.Fatalf("optional extra credit produced pending actions: missing=%t redo=%t", missing, redo)
	}
}
