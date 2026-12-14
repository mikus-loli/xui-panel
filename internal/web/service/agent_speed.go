package service

import (
	"sort"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

// nodeSpeedSample is one node inbound's latest reported per-interval delta.
type nodeSpeedSample struct {
	up, down int64
	at       time.Time
}

// agentSpeeds caches the latest agent-reported inbound speed per node so the
// traffic job broadcasts a merged nodeTraffics payload on its own cadence.
// applySample replaces one node's map each sync; NodeInboundSpeeds reads it.
var agentSpeeds = struct {
	mu     sync.Mutex
	byNode map[int]map[string]nodeSpeedSample
}{byNode: map[int]map[string]nodeSpeedSample{}}

// PublishAgentSpeed records one node's inbound deltas (bytes since its last
// poll) as the freshest speed samples for that node's tags.
func (s *XrayService) PublishAgentSpeed(nodeID int, traffics []*xray.Traffic, observedAt time.Time) {
	if nodeID <= 0 {
		return
	}
	samples := make(map[string]nodeSpeedSample, len(traffics))
	for _, t := range traffics {
		if t == nil || t.Tag == "" {
			continue
		}
		samples[t.Tag] = nodeSpeedSample{up: t.Up, down: t.Down, at: observedAt}
	}
	agentSpeeds.mu.Lock()
	defer agentSpeeds.mu.Unlock()
	agentSpeeds.byNode[nodeID] = samples
}

// NodeInboundSpeeds returns the merged per-tag inbound speed samples fresh
// within maxAge, pruning stale entries so the cache stays bounded. When several
// nodes report the same tag the newest sample wins, ties going to the higher
// node id, so the broadcast is deterministic.
func (s *XrayService) NodeInboundSpeeds(maxAge time.Duration) []*xray.Traffic {
	cutoff := time.Now().Add(-maxAge)
	agentSpeeds.mu.Lock()
	defer agentSpeeds.mu.Unlock()

	nodeIDs := make([]int, 0, len(agentSpeeds.byNode))
	for id := range agentSpeeds.byNode {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Ints(nodeIDs)

	best := make(map[string]nodeSpeedSample)
	for _, id := range nodeIDs {
		samples := agentSpeeds.byNode[id]
		fresh := make(map[string]nodeSpeedSample, len(samples))
		for tag, sample := range samples {
			if sample.at.Before(cutoff) {
				continue
			}
			fresh[tag] = sample
			if prev, ok := best[tag]; !ok || !sample.at.Before(prev.at) {
				best[tag] = sample
			}
		}
		if len(fresh) == 0 {
			delete(agentSpeeds.byNode, id)
		} else {
			agentSpeeds.byNode[id] = fresh
		}
	}

	out := make([]*xray.Traffic, 0, len(best))
	for tag, sample := range best {
		out = append(out, &xray.Traffic{IsInbound: true, Tag: tag, Up: sample.up, Down: sample.down})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Tag < out[j].Tag })
	return out
}
