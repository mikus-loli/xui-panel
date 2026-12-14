package service

import (
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/web/inboundsummary"
)

// An agent node's reported traffic must attribute to the local inbound sharing
// its node; otherwise the node's presence bucket strands under a synthetic GUID.
func TestGetInboundSummariesNodeTrafficAttribution(t *testing.T) {
	initAgentTestDB(t)
	useOnlineTestProcess(t)
	node, token, _ := createAgentNodeWithInbound(t)
	enrolled := enrollAgent(t, node, token)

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

	rows, err := (&InboundService{}).GetInboundSummaries(t.Context(), 1)
	if err != nil {
		t.Fatalf("inbound summaries: %v", err)
	}
	var row inboundsummary.Row
	tagRows := 0
	for _, candidate := range rows {
		if candidate.Tag == "edge-vless" {
			tagRows++
			row = candidate
		}
	}
	if tagRows != 1 {
		t.Fatalf("rows carrying tag %q = %d, want exactly 1 with no synthetic duplicate", "edge-vless", tagRows)
	}
	if row.Up != 100 || row.Down != 50 {
		t.Fatalf("inbound traffic = up %d down %d, want the node's reported 100/50", row.Up, row.Down)
	}
	if row.OriginNodeGUID != "guid-1" {
		t.Fatalf("originNodeGuid = %q, want the node's effective GUID %q", row.OriginNodeGUID, "guid-1")
	}
	if row.OnlineAttribution != "inbound" {
		t.Fatalf("onlineAttribution = %q, want %q", row.OnlineAttribution, "inbound")
	}
	if row.Online == nil {
		t.Fatal("online = nil, want 1")
	}
	if *row.Online != 1 {
		t.Fatalf("online = %d, want 1", *row.Online)
	}
	claiming := 0
	for _, candidate := range rows {
		if candidate.OriginNodeGUID == "guid-1" {
			claiming++
		}
	}
	if claiming != 1 {
		t.Fatalf("rows claiming node GUID %q = %d, want exactly 1 (presence bucket not orphaned)", "guid-1", claiming)
	}
}
