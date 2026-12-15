package service

import "github.com/mhsanaei/3x-ui/v3/internal/xray"

// A master-only panel never starts a local core, but agent nodes still publish
// online trees through the same per-process API, so they need a standing store.
var standingPresence = xray.NewProcess(&xray.Config{})

func onlinePresenceProcess() *xray.Process {
	if process := currentXrayProcess(); process != nil {
		return process
	}
	return standingPresence
}
