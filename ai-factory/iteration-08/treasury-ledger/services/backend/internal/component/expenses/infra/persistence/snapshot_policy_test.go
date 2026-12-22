package persistence

import "testing"

func TestSnapshotPolicyEveryFiveEvents(t *testing.T) {
	t.Parallel()

	if SnapshotEveryNEvents != 5 {
		t.Fatalf("SnapshotEveryNEvents = %d, want 5", SnapshotEveryNEvents)
	}

	policy := NewSnapshotPolicy()
	if policy(0, 0, 4) {
		t.Fatal("policy should not snapshot after 4 events")
	}
	if !policy(0, 0, 5) {
		t.Fatal("policy should snapshot after 5 events")
	}
	if policy(1, 0, 3) {
		t.Fatal("policy should not snapshot 4 events since prior snapshot")
	}
	if !policy(1, 0, 4) {
		t.Fatal("policy should snapshot 5 events since prior snapshot")
	}
}
