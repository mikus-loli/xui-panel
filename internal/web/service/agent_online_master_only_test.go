package service

import (
	"slices"
	"testing"
)

// A master-only panel never starts a local core; agent presence must still
// reach the inbound summary and node counters.
func TestAgentOnlinePublishesWithoutLocalCore(t *testing.T) {
	initAgentTestDB(t)
	previousProcess, previousResult := xrayState.snapshot()
	xrayState.replace(nil)
	t.Cleanup(func() {
		xrayState.mu.Lock()
		xrayState.process = previousProcess
		xrayState.result = previousResult
		xrayState.mu.Unlock()
	})
	node, token, _ := createAgentNodeWithInbound(t)
	enrolled := enrollAgent(t, node, token)
	t.Cleanup(func() {
		standingPresence.ClearNodeOnlineClients(node.Id)
		standingPresence.InvalidateNodeOnlinePolls(node.Id)
	})
	first, err := (&AgentService{}).Sync(&AgentSyncRequest{NodeId: node.Id, Guid: enrolled.Guid}, enrolled.Secret)
	if err != nil {
		t.Fatalf("initial sync: %v", err)
	}
	sample := &AgentSample{
		Id:                1,
		InboundTraffics:   []AgentTrafficEntry{{Tag: "edge-vless", Up: 100, Down: 50}},
		ClientTraffics:    []AgentClientTraffic{{Email: "edge-user@example.com", Up: 100, Down: 50}},
		OnlineEmails:      []string{"edge-user@example.com"},
		ActiveInboundTags: []string{"edge-vless"},
	}
	if _, err := (&AgentService{}).Sync(&AgentSyncRequest{
		NodeId: node.Id, Guid: enrolled.Guid, AppliedRevision: first.Revision, Sample: sample,
	}, enrolled.Secret); err != nil {
		t.Fatalf("sync sample: %v", err)
	}

	svc := &InboundService{}
	if got := svc.GetNodeOnlineTotals()[node.Id]; got != 1 {
		t.Fatalf("node online total = %d, want 1", got)
	}
	if got := svc.GetOnlineClientsByGuid()[enrolled.Guid]; !slices.Contains(got, "edge-user@example.com") {
		t.Fatalf("online by guid = %v, want edge-user@example.com under %s", got, enrolled.Guid)
	}
	rows, err := svc.GetInboundSummaries(t.Context(), 1)
	if err != nil {
		t.Fatalf("inbound summaries: %v", err)
	}
	for _, row := range rows {
		if row.Tag != "edge-vless" {
			continue
		}
		if row.Online == nil || *row.Online != 1 {
			t.Fatalf("online = %v, want 1", row.Online)
		}
		if row.OnlineAttribution != "inbound" {
			t.Fatalf("onlineAttribution = %q, want %q", row.OnlineAttribution, "inbound")
		}
		return
	}
	t.Fatal("inbound summary missing edge-vless")
}
