package service

import "time"

// PublishAgentOnline feeds one agent sample into the same per-node online tree
// panel nodes use, so quotas, "online" counts and IP limits see it unchanged.
func (s *XrayService) PublishAgentOnline(nodeID int, guid string, emails, activeTags []string, total int, observedAt time.Time) {
	if nodeID <= 0 || guid == "" {
		return
	}
	if activeTags == nil {
		// The agent protocol omits an empty activeInboundTags (omitempty) and a
		// legacy agent never reports it at all; both mean "none active" rather
		// than "unknown", so record an explicit empty active tree.
		activeTags = []string{}
	}
	process := onlinePresenceProcess()
	poll := process.BeginNodeOnlinePoll(nodeID)
	tree := map[string][]string{guid: emails}
	active := map[string][]string{guid: activeTags}
	poll.Publish(process, tree, active, guid, total, observedAt, "")
}

func (s *XrayService) ClearAgentOnline(nodeID int) {
	ClearAgentOnlineCache(nodeID)
}

// ClearAgentOnlineCache drops one agent's online tree when its heartbeat expires.
func ClearAgentOnlineCache(nodeID int) {
	if nodeID <= 0 {
		return
	}
	onlinePresenceProcess().ClearNodeOnlineClients(nodeID)
}
