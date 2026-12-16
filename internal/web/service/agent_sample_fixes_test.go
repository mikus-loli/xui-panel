package service

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/inboundsummary"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func createAgentInboundOnNode(t *testing.T, nodeID int, tag, email string, port int) *model.Inbound {
	t.Helper()
	inbound := &model.Inbound{
		UserId:   1,
		NodeID:   &nodeID,
		Tag:      tag,
		Enable:   true,
		Port:     port,
		Protocol: model.VLESS,
		Settings: `{"clients":[{"email":"` + email + `","id":"e9d43c8d-2e0a-4d31-9b65-4f2a1c7d8e21","enable":true}],"decryption":"none"}`,
	}
	if err := database.GetDB().Create(inbound).Error; err != nil {
		t.Fatalf("create agent inbound %s: %v", tag, err)
	}
	clients, err := (&InboundService{}).GetClients(inbound)
	if err != nil {
		t.Fatalf("parse clients: %v", err)
	}
	if err := (&ClientService{}).SyncInbound(database.GetDB(), inbound.Id, clients); err != nil {
		t.Fatalf("sync clients: %v", err)
	}
	for i := range clients {
		if err := (&InboundService{}).AddClientStat(database.GetDB(), inbound.Id, &clients[i]); err != nil {
			t.Fatalf("add client stat: %v", err)
		}
	}
	return inbound
}

func inboundSummaryRow(t *testing.T, tag string) inboundsummary.Row {
	t.Helper()
	rows, err := (&InboundService{}).GetInboundSummaries(t.Context(), 1)
	if err != nil {
		t.Fatalf("inbound summaries: %v", err)
	}
	for _, row := range rows {
		if row.Tag == tag {
			return row
		}
	}
	t.Fatalf("inbound summary missing %q", tag)
	return inboundsummary.Row{}
}

func runAgentOnlineClearsOnActiveTags(t *testing.T, idleTags []string) {
	initAgentTestDB(t)
	useOnlineTestProcess(t)
	node, token, _ := createAgentNodeWithInbound(t)
	enrolled := enrollAgent(t, node, token)
	first, err := (&AgentService{}).Sync(&AgentSyncRequest{NodeId: node.Id, Guid: enrolled.Guid}, enrolled.Secret)
	if err != nil {
		t.Fatalf("initial sync: %v", err)
	}

	active := &AgentSample{
		Id:                1,
		OnlineEmails:      []string{"edge-user@example.com"},
		ActiveInboundTags: []string{"edge-vless"},
	}
	response, err := (&AgentService{}).Sync(&AgentSyncRequest{
		NodeId: node.Id, Guid: enrolled.Guid, AppliedRevision: first.Revision, Sample: active,
	}, enrolled.Secret)
	if err != nil {
		t.Fatalf("active sample sync: %v", err)
	}
	if row := inboundSummaryRow(t, "edge-vless"); row.Online == nil || *row.Online != 1 || row.OnlineAttribution != "inbound" {
		t.Fatalf("active sample online=%v attribution=%q, want 1/inbound", row.Online, row.OnlineAttribution)
	}

	idle := &AgentSample{Id: 2, OnlineEmails: []string{"edge-user@example.com"}, ActiveInboundTags: idleTags}
	if _, err := (&AgentService{}).Sync(&AgentSyncRequest{
		NodeId: node.Id, Guid: enrolled.Guid, AppliedRevision: response.Revision, Sample: idle,
	}, enrolled.Secret); err != nil {
		t.Fatalf("idle sample sync: %v", err)
	}
	row := inboundSummaryRow(t, "edge-vless")
	if row.Online == nil || *row.Online != 0 {
		t.Fatalf("idle sample online=%v, want explicit 0", row.Online)
	}
	if row.OnlineAttribution != "inbound" {
		t.Fatalf("idle sample attribution=%q, want inbound (not legacy node fallback)", row.OnlineAttribution)
	}
}

func TestAgentOnlineEmptyActiveTagsClearsAttribution(t *testing.T) {
	runAgentOnlineClearsOnActiveTags(t, []string{})
}

// The agent protocol omits empty activeInboundTags, so a legacy/missing field
// means measured idle, not "unknown".
func TestAgentOnlineMissingActiveTagsClearsAttribution(t *testing.T) {
	runAgentOnlineClearsOnActiveTags(t, nil)
}

func TestAgentSampleScopesActiveTagsAndReportsFullOnlineTotal(t *testing.T) {
	initAgentTestDB(t)
	useOnlineTestProcess(t)
	node, token, _ := createAgentNodeWithInbound(t)
	createAgentInboundOnNode(t, node.Id, "edge-other", "other@example.com", 20003)
	enrolled := enrollAgent(t, node, token)
	first, err := (&AgentService{}).Sync(&AgentSyncRequest{NodeId: node.Id, Guid: enrolled.Guid}, enrolled.Secret)
	if err != nil {
		t.Fatalf("initial sync: %v", err)
	}

	sample := &AgentSample{
		Id:                1,
		OnlineEmails:      []string{"foreign@example.com", "edge-user@example.com"},
		ActiveInboundTags: []string{"edge-vless", "foreign-tag", "edge-vless"},
	}
	if _, err := (&AgentService{}).Sync(&AgentSyncRequest{
		NodeId: node.Id, Guid: enrolled.Guid, AppliedRevision: first.Revision, Sample: sample,
	}, enrolled.Secret); err != nil {
		t.Fatalf("sample sync: %v", err)
	}

	if got := (&InboundService{}).GetNodeOnlineTotals()[node.Id]; got != 2 {
		t.Fatalf("node online total = %d, want the full reported 2", got)
	}
	if got := (&InboundService{}).GetOnlineClientsByGuid()[enrolled.Guid]; !slices.Equal(got, []string{"edge-user@example.com"}) {
		t.Fatalf("online by guid = %v, want only the owned email", got)
	}
	if got := (&InboundService{}).GetActiveInboundsByGuid()[enrolled.Guid]; !slices.Equal(got, []string{"edge-vless"}) {
		t.Fatalf("active inbounds by guid = %v, want only owned edge-vless", got)
	}
	active := inboundSummaryRow(t, "edge-vless")
	if active.Online == nil || *active.Online != 1 || active.OnlineAttribution != "inbound" {
		t.Fatalf("edge-vless online=%v attribution=%q, want 1/inbound", active.Online, active.OnlineAttribution)
	}
	idle := inboundSummaryRow(t, "edge-other")
	if idle.Online == nil || *idle.Online != 0 || idle.OnlineAttribution != "inbound" {
		t.Fatalf("edge-other online=%v attribution=%q, want 0/inbound", idle.Online, idle.OnlineAttribution)
	}
}

func TestAgentTrafficNormalizesEmailForLookupAndStorage(t *testing.T) {
	initAgentTestDB(t)
	node, token, err := (&NodeService{}).CreateAgentNode("edge-case", "", "")
	if err != nil {
		t.Fatalf("create agent node: %v", err)
	}
	createAgentInboundOnNode(t, node.Id, "edge-case", "Edge-User@Example.com", 20005)
	if err := database.GetDB().Create(&model.NodeClientTraffic{
		NodeId: node.Id, Email: "Edge-User@Example.com", Up: 10, Down: 20,
	}).Error; err != nil {
		t.Fatalf("seed node client traffic: %v", err)
	}
	enrolled := enrollAgent(t, node, token)
	first, err := (&AgentService{}).Sync(&AgentSyncRequest{NodeId: node.Id, Guid: enrolled.Guid}, enrolled.Secret)
	if err != nil {
		t.Fatalf("initial sync: %v", err)
	}

	sample := &AgentSample{
		Id:              1,
		ClientTraffics:  []AgentClientTraffic{{Email: " EDGE-USER@example.com ", Up: 100, Down: 50}},
		OnlineEmails:    []string{"edge-user@example.com"},
		InboundTraffics: nil,
	}
	if _, err := (&AgentService{}).Sync(&AgentSyncRequest{
		NodeId: node.Id, Guid: enrolled.Guid, AppliedRevision: first.Revision, Sample: sample,
	}, enrolled.Secret); err != nil {
		t.Fatalf("sample sync: %v", err)
	}

	var shared xray.ClientTraffic
	if err := database.GetDB().Where("LOWER(email) = ?", "edge-user@example.com").First(&shared).Error; err != nil {
		t.Fatalf("load shared client traffic: %v", err)
	}
	if shared.Up != 100 || shared.Down != 50 || shared.LastOnline == 0 {
		t.Fatalf("shared traffic = up %d down %d lastOnline %d, want 100/50 and bumped online", shared.Up, shared.Down, shared.LastOnline)
	}
	var rows []model.NodeClientTraffic
	if err := database.GetDB().Where("node_id = ?", node.Id).Find(&rows).Error; err != nil {
		t.Fatalf("load node client traffic: %v", err)
	}
	if len(rows) != 1 || !strings.EqualFold(rows[0].Email, "Edge-User@Example.com") || rows[0].Up != 110 || rows[0].Down != 70 {
		t.Fatalf("node traffic rows = %+v, want one updated row up=110 down=70", rows)
	}

	// A fresh node row must be stored under the normalized email, so later
	// case-insensitive lookups cannot create a duplicate.
	if err := database.GetDB().Where("node_id = ?", node.Id).Delete(&model.NodeClientTraffic{}).Error; err != nil {
		t.Fatalf("delete node traffic: %v", err)
	}
	sample = &AgentSample{
		Id:             2,
		ClientTraffics: []AgentClientTraffic{{Email: "EDGE-USER@EXAMPLE.COM", Up: 1, Down: 2}},
		OnlineEmails:   []string{"EDGE-USER@EXAMPLE.COM"},
	}
	if _, err := (&AgentService{}).Sync(&AgentSyncRequest{
		NodeId: node.Id, Guid: enrolled.Guid, AppliedRevision: first.Revision, Sample: sample,
	}, enrolled.Secret); err != nil {
		t.Fatalf("second sample sync: %v", err)
	}
	rows = nil
	if err := database.GetDB().Where("node_id = ?", node.Id).Find(&rows).Error; err != nil {
		t.Fatalf("reload node traffic: %v", err)
	}
	if len(rows) != 1 || rows[0].Email != "edge-user@example.com" || rows[0].Up != 1 || rows[0].Down != 2 {
		t.Fatalf("inserted node traffic = %+v, want normalized email up=1 down=2", rows)
	}
}

func TestGetInboundDetailAnnotatesOriginGuidLikeList(t *testing.T) {
	initAgentTestDB(t)
	svc := &InboundService{}
	local := &model.Inbound{UserId: 1, Tag: "local-detail", Enable: true, Port: 20009, Protocol: model.VLESS}
	if err := database.GetDB().Create(local).Error; err != nil {
		t.Fatalf("create local inbound: %v", err)
	}
	node, _, nodeInbound := createAgentNodeWithInbound(t)

	list, err := svc.GetInbounds(1)
	if err != nil {
		t.Fatalf("list inbounds: %v", err)
	}
	listed := make(map[int]string, len(list))
	for _, ib := range list {
		listed[ib.Id] = ib.OriginNodeGuid
	}
	for _, id := range []int{local.Id, nodeInbound.Id} {
		detail, err := svc.GetInboundDetail(id)
		if err != nil {
			t.Fatalf("detail inbound %d: %v", id, err)
		}
		if detail.OriginNodeGuid == "" {
			t.Fatalf("detail inbound %d originNodeGuid is empty", id)
		}
		if detail.OriginNodeGuid != listed[id] {
			t.Fatalf("detail inbound %d originNodeGuid = %q, list has %q", id, detail.OriginNodeGuid, listed[id])
		}
	}
	_ = node
}

func TestAgentOnlineSurvivesCoreReplacementThenClears(t *testing.T) {
	previousProcess, previousResult := xrayState.snapshot()
	xrayState.replace(nil)
	t.Cleanup(func() {
		xrayState.mu.Lock()
		xrayState.process = previousProcess
		xrayState.result = previousResult
		xrayState.mu.Unlock()
		standingPresence.ClearNodeOnlineClients(4242)
		standingPresence.InvalidateNodeOnlinePolls(4242)
		if current := currentXrayProcess(); current != nil && current != previousProcess {
			current.ClearNodeOnlineClients(4242)
			current.InvalidateNodeOnlinePolls(4242)
		}
	})

	guid := "guid-replace"
	(&XrayService{}).PublishAgentOnline(4242, guid, []string{"a@example.com"}, []string{"tag-a"}, 1, time.Now())
	if got := (&InboundService{}).GetNodeOnlineTotals()[4242]; got != 1 {
		t.Fatalf("standing presence total = %d, want 1", got)
	}

	replacement := xray.NewTestProcess(nil, "")
	xrayState.replace(replacement)
	if got := (&InboundService{}).GetNodeOnlineTotals()[4242]; got != 1 {
		t.Fatalf("replacement core total = %d, want migrated 1", got)
	}
	if got := (&InboundService{}).GetOnlineClientsByGuid()[guid]; !slices.Equal(got, []string{"a@example.com"}) {
		t.Fatalf("replacement core online = %v, want a@example.com", got)
	}
	if got := (&InboundService{}).GetActiveInboundsByGuid()[guid]; !slices.Equal(got, []string{"tag-a"}) {
		t.Fatalf("replacement core active = %v, want tag-a", got)
	}

	ClearAgentOnlineCache(4242)
	if _, ok := (&InboundService{}).GetNodeOnlineTotals()[4242]; ok {
		t.Fatal("clear after replacement kept the migrated online total")
	}
	if _, ok := (&InboundService{}).GetOnlineClientsByGuid()[guid]; ok {
		t.Fatal("clear after replacement kept the migrated online tree")
	}
	if _, ok := (&InboundService{}).GetActiveInboundsByGuid()[guid]; ok {
		t.Fatal("clear after replacement kept the migrated active tree")
	}
}

func TestAgentOnlineSurvivesCoreStop(t *testing.T) {
	previousProcess, previousResult := xrayState.snapshot()
	first := xray.NewTestProcess(nil, "")
	xrayState.replace(first)
	t.Cleanup(func() {
		xrayState.mu.Lock()
		xrayState.process = previousProcess
		xrayState.result = previousResult
		xrayState.mu.Unlock()
		standingPresence.ClearNodeOnlineClients(4243)
		standingPresence.InvalidateNodeOnlinePolls(4243)
		first.ClearNodeOnlineClients(4243)
		first.InvalidateNodeOnlinePolls(4243)
	})

	const nodeID = 4243
	guid := "guid-stop"
	(&XrayService{}).PublishAgentOnline(nodeID, guid, []string{"a@example.com"}, []string{"tag-a"}, 1, time.Now())
	if got := (&InboundService{}).GetNodeOnlineTotals()[nodeID]; got != 1 {
		t.Fatalf("running core total = %d, want 1", got)
	}

	xrayState.replace(nil)
	if got := (&InboundService{}).GetNodeOnlineTotals()[nodeID]; got != 1 {
		t.Fatalf("stopped core total = %d, want migrated 1", got)
	}
	if got := (&InboundService{}).GetOnlineClientsByGuid()[guid]; !slices.Equal(got, []string{"a@example.com"}) {
		t.Fatalf("stopped core online = %v, want a@example.com", got)
	}
	if got := (&InboundService{}).GetActiveInboundsByGuid()[guid]; !slices.Equal(got, []string{"tag-a"}) {
		t.Fatalf("stopped core active = %v, want tag-a", got)
	}

	ClearAgentOnlineCache(nodeID)
	if _, ok := (&InboundService{}).GetNodeOnlineTotals()[nodeID]; ok {
		t.Fatal("clear after stop kept the migrated online total")
	}
	if _, ok := (&InboundService{}).GetOnlineClientsByGuid()[guid]; ok {
		t.Fatal("clear after stop kept the migrated online tree")
	}
	if _, ok := (&InboundService{}).GetActiveInboundsByGuid()[guid]; ok {
		t.Fatal("clear after stop kept the migrated active tree")
	}
}

func TestAgentOnlineSampleExpiresAfterFreshWindow(t *testing.T) {
	useOnlineTestProcess(t)
	const nodeID = 4244
	guid := "guid-ttl"
	// The panel accepts the sample but drops its live attribution once the
	// reported sample age passes the local fresh window.
	(&XrayService{}).PublishAgentOnline(nodeID, guid, []string{"a@example.com"}, []string{"tag-ttl"}, 3, time.Now().Add(-16*time.Second))

	if _, ok := (&InboundService{}).GetNodeOnlineTotals()[nodeID]; ok {
		t.Fatal("aged agent sample kept its online total")
	}
	if _, ok := (&InboundService{}).GetOnlineClientsByGuid()[guid]; ok {
		t.Fatal("aged agent sample kept its online tree")
	}
	if _, ok := (&InboundService{}).GetActiveInboundsByGuid()[guid]; ok {
		t.Fatal("aged agent sample kept its active tree")
	}
	if got, ok := currentXrayProcess().GetNodeOnlineObservations(time.Now())[nodeID]; !ok || got.Status != "stale" || got.Total != 3 {
		t.Fatalf("aged observation = %+v ok=%v, want stale/3", got, ok)
	}
	ClearAgentOnlineCache(nodeID)
}
