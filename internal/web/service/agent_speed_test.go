package service

import (
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

// The shared speed cache merges per-node samples into one per-tag speed: the
// newest wins, ties go to the higher node id, stale entries prune for good.
func TestNodeInboundSpeeds(t *testing.T) {
	svc := &XrayService{}
	drain := func() { svc.NodeInboundSpeeds(-time.Hour) }
	drain()
	t.Cleanup(drain)

	t.Run("newest sample wins across nodes", func(t *testing.T) {
		drain()
		now := time.Now()
		svc.PublishAgentSpeed(9001, []*xray.Traffic{{IsInbound: true, Tag: "shared-tag", Up: 20, Down: 7}}, now)
		svc.PublishAgentSpeed(9002, []*xray.Traffic{{IsInbound: true, Tag: "shared-tag", Up: 10, Down: 3}}, now.Add(-time.Minute))
		got := svc.NodeInboundSpeeds(2 * time.Minute)
		if len(got) != 1 {
			t.Fatalf("merged speeds = %+v, want exactly the newest sample", got)
		}
		if !got[0].IsInbound || got[0].Tag != "shared-tag" || got[0].Up != 20 || got[0].Down != 7 {
			t.Fatalf("merged entry = %+v, want inbound shared-tag up=20 down=7 from the newer node", got[0])
		}
	})

	t.Run("tie goes to the higher node id", func(t *testing.T) {
		drain()
		at := time.Now()
		svc.PublishAgentSpeed(9001, []*xray.Traffic{{IsInbound: true, Tag: "tie-tag", Up: 1, Down: 1}}, at)
		svc.PublishAgentSpeed(9002, []*xray.Traffic{{IsInbound: true, Tag: "tie-tag", Up: 2, Down: 2}}, at)
		got := svc.NodeInboundSpeeds(time.Minute)
		if len(got) != 1 {
			t.Fatalf("merged speeds = %+v, want exactly one entry for tie-tag", got)
		}
		if got[0].Up != 2 || got[0].Down != 2 {
			t.Fatalf("tie entry = up %d down %d, want the higher node id's 2/2", got[0].Up, got[0].Down)
		}
	})

	t.Run("stale samples prune and stay pruned", func(t *testing.T) {
		drain()
		svc.PublishAgentSpeed(9003, []*xray.Traffic{{IsInbound: true, Tag: "revive-tag", Up: 9, Down: 4}}, time.Now().Add(-40*time.Second))
		if got := svc.NodeInboundSpeeds(time.Minute); len(got) != 1 {
			t.Fatalf("speeds under a 60s window = %+v, want the 40s-old sample present", got)
		}
		if got := svc.NodeInboundSpeeds(30 * time.Second); len(got) != 0 {
			t.Fatalf("speeds under a 30s window = %+v, want the 40s-old sample dropped", got)
		}
		if got := svc.NodeInboundSpeeds(time.Minute); len(got) != 0 {
			t.Fatalf("speeds under a 60s window after pruning = %+v, want the entry gone for good, not merely filtered", got)
		}
	})

	t.Run("output sorted by tag", func(t *testing.T) {
		drain()
		now := time.Now()
		svc.PublishAgentSpeed(9002, []*xray.Traffic{{IsInbound: true, Tag: "zeta-tag", Up: 1, Down: 1}}, now)
		svc.PublishAgentSpeed(9001, []*xray.Traffic{{IsInbound: true, Tag: "alpha-tag", Up: 2, Down: 2}}, now)
		got := svc.NodeInboundSpeeds(time.Minute)
		if len(got) != 2 {
			t.Fatalf("speeds = %+v, want both tags present", got)
		}
		if got[0].Tag != "alpha-tag" || got[1].Tag != "zeta-tag" {
			t.Fatalf("tags = %q then %q, want sorted alpha-tag then zeta-tag", got[0].Tag, got[1].Tag)
		}
	})
}
