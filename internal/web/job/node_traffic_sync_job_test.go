package job

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/op/go-logging"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	xuilogger "github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/web/global"
	"github.com/mhsanaei/3x-ui/v3/internal/web/runtime"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/web/websocket"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

// The speed-publish tick is the only broadcaster of merged node speeds, and it
// must retire a node whose sample outlived the publish window.
func TestNodeTrafficSyncJobBroadcastsMergedNodeSpeeds(t *testing.T) {
	xuilogger.InitLogger(logging.ERROR)
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))
	runtime.SetManager(runtime.NewManager(runtime.LocalDeps{APIPort: func() int { return 0 }, SetNeedRestart: func() {}}))
	t.Cleanup(func() { runtime.SetManager(nil) })
	process := xray.NewTestProcess(nil, "")
	t.Cleanup(service.SetXrayProcessForTest(process))

	fresh := &model.Node{Name: "fresh", Address: "127.0.0.1", Port: 1, ApiToken: "tok", Enable: true, Status: "online"}
	quiet := &model.Node{Name: "quiet", Address: "127.0.0.2", Port: 1, ApiToken: "tok", Enable: true, Status: "online"}
	for _, n := range []*model.Node{fresh, quiet} {
		if err := database.GetDB().Create(n).Error; err != nil {
			t.Fatalf("create node: %v", err)
		}
	}

	svc := &service.XrayService{}
	svc.NodeInboundSpeeds(-time.Hour) // drain the shared cache
	svc.PublishAgentSpeed(fresh.Id, []*xray.Traffic{{IsInbound: true, Tag: "speed-fresh", Up: 11, Down: 22}}, time.Now())
	svc.PublishAgentSpeed(quiet.Id, []*xray.Traffic{{IsInbound: true, Tag: "speed-quiet", Up: 7, Down: 8}}, time.Now().Add(-20*time.Second))

	hub := websocket.NewHub()
	go hub.Run()
	t.Cleanup(hub.Stop)
	oldServer := global.GetWebServer()
	global.SetWebServer(trafficRetryWebServer{hub: hub})
	t.Cleanup(func() { global.SetWebServer(oldServer) })
	listener := websocket.NewClient("speed-publish")
	hub.Register(listener)
	deadline := time.Now().Add(time.Second)
	for hub.GetClientCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if hub.GetClientCount() != 1 {
		t.Fatal("WebSocket client did not register")
	}

	job := NewNodeTrafficSyncJob()
	job.Run()
	job.workers.Wait()
	job.Close()

	var nodeTraffics []xray.Traffic
	captured := false
	readDeadline := time.After(2 * time.Second)
	for !captured {
		select {
		case raw := <-listener.Send:
			var message struct {
				Type    websocket.MessageType `json:"type"`
				Payload map[string]any        `json:"payload"`
			}
			if err := json.Unmarshal(raw, &message); err != nil {
				t.Fatalf("websocket message is not valid JSON: %v", err)
			}
			if message.Type != websocket.MessageTypeTraffic {
				continue
			}
			merged, ok := message.Payload["nodeTraffics"]
			if !ok {
				continue
			}
			encoded, err := json.Marshal(merged)
			if err != nil {
				t.Fatalf("re-encode nodeTraffics: %v", err)
			}
			if err := json.Unmarshal(encoded, &nodeTraffics); err != nil {
				t.Fatalf("decode nodeTraffics: %v", err)
			}
			captured = true
		case <-readDeadline:
			t.Fatal("no nodeTraffics broadcast arrived from the speed-publish tick")
		}
	}
	if len(nodeTraffics) != 1 {
		t.Fatalf("broadcast nodeTraffics = %+v, want only the fresh sample (the quiet node's stale sample must drop out)", nodeTraffics)
	}
	if got := nodeTraffics[0]; !got.IsInbound || got.Tag != "speed-fresh" || got.Up != 11 || got.Down != 22 {
		t.Fatalf("broadcast entry = %+v, want inbound speed-fresh up=11 down=22", got)
	}
}
