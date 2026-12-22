//go:build integration

package integration_test

import (
	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/diff"
	"eventsalsa.dev/choreo/spec"

	consultationcommands "clinic-queue/backend/internal/component/consultation/public/commands"
)

func resolveCommandBC(cmd any) string {
	switch cmd.(type) {
	case consultationcommands.StartConsultation,
		consultationcommands.RecordClinicalNote,
		consultationcommands.CompleteConsultation,
		consultationcommands.ErasePatientRecords,
		consultationcommands.ScheduleFollowUp:
		return "consultation"
	default:
		return "reception"
	}
}

func (r *testRuntime) waitForTrace(description string, predicate func([]choreo.RawNode) bool) {
	r.t.Helper()
	r.waitFor(description, func() (bool, error) {
		return predicate(r.rec.RawNodes()), nil
	})
}

func hasTracedNode(
	nodes []choreo.RawNode,
	flowKey string,
	kind choreo.NodeKind,
	name string,
) bool {
	for i := range nodes {
		n := &nodes[i]
		if n.FlowKey == flowKey && n.Kind == kind && n.Name == name && (n.Outcome == "" || n.Outcome == choreo.OutcomeSucceeded) {
			return true
		}
	}
	return false
}

func hasTracedNodeOutcome(
	nodes []choreo.RawNode,
	flowKey string,
	kind choreo.NodeKind,
	name string,
	outcome choreo.Outcome,
) bool {
	for i := range nodes {
		n := &nodes[i]
		if n.FlowKey == flowKey && n.Kind == kind && n.Name == name && n.Outcome == outcome {
			return true
		}
	}
	return false
}

func (r *testRuntime) compileAndVerifySnapshot() *choreo.Snapshot {
	r.t.Helper()
	live, err := r.rec.Compile()
	if err != nil {
		r.t.Fatalf("compile trace snapshot: %v", err)
	}
	ws, diags, err := spec.LoadPath("../../../specs")
	if err != nil {
		r.t.Fatalf("load specs: %v", err)
	}
	for i := range diags {
		if diags[i].Severity == spec.SeverityError {
			r.t.Fatalf("spec diagnostic: %s", diags[i].String())
		}
	}
	compiled, err := spec.CompileSnapshot(ws)
	if err != nil {
		r.t.Fatalf("compile spec snapshot: %v", err)
	}
	report, err := spec.Verify(ws, live, spec.VerifyConfig{})
	if err != nil {
		r.t.Fatalf("verify: %v", err)
	}
	if !report.OK {
		for i := range report.Mismatches {
			m := report.Mismatches[i]
			r.t.Logf("[%s] %s: %s", m.Kind, m.Element, m.Detail)
		}
		r.t.Fatalf("choreo verify failed with %d mismatch(es)", len(report.Mismatches))
	}
	parity, err := diff.Compare(compiled, live, diff.WithStructural())
	if err != nil {
		r.t.Fatalf("compare compiled spec with live trace: %v", err)
	}
	s := parity.Summary
	if s.AddedNodes+s.RemovedNodes+s.ChangedNodes+s.AddedEdges+s.RemovedEdges+s.TouchedFlows > 0 {
		r.t.Fatalf(
			"spec/trace parity mismatch: +%d/-%d/~%d nodes, +%d/-%d edges, %d touched flows",
			s.AddedNodes, s.RemovedNodes, s.ChangedNodes, s.AddedEdges, s.RemovedEdges, s.TouchedFlows,
		)
	}
	return live
}
