package service

import "github.com/mikus-loli/xui-agent/agentproto"

type (
	AgentEnrollRequest  = agentproto.EnrollRequest
	AgentEnrollResponse = agentproto.EnrollResponse
	AgentSample         = agentproto.Sample
	AgentSyncRequest    = agentproto.SyncRequest
	AgentSyncResponse   = agentproto.SyncResponse
	AgentTrafficEntry   = agentproto.TrafficEntry
	AgentClientTraffic  = agentproto.ClientTrafficEntry
)
