// Package agent provides cluster agent functionality
package agent

import (
	"context"
	"log"
	"time"
)

// HeartbeatManager sends periodic heartbeats to the control plane
type HeartbeatManager struct {
	controlPlane *ControlPlaneClient
	config       *AgentConfig
	controller   *Controller
}

// NewHeartbeatManager creates a new heartbeat manager
func NewHeartbeatManager(controlPlane *ControlPlaneClient, config *AgentConfig, controller *Controller) *HeartbeatManager {
	return &HeartbeatManager{
		controlPlane: controlPlane,
		config:       config,
		controller:   controller,
	}
}

// Run starts the heartbeat loop
func (h *HeartbeatManager) Run(ctx context.Context) {
	ticker := time.NewTicker(h.config.HeartbeatInterval)
	defer ticker.Stop()

	// Send initial heartbeat
	h.sendHeartbeat(ctx)

	for {
		select {
		case <-ctx.Done():
			log.Println("Heartbeat manager stopping")
			return
		case <-ticker.C:
			h.sendHeartbeat(ctx)
		}
	}
}

// sendHeartbeat sends a heartbeat to the control plane
func (h *HeartbeatManager) sendHeartbeat(ctx context.Context) {
	status := h.controller.GetClusterStatus(ctx)

	if err := h.controlPlane.Heartbeat(ctx, status); err != nil {
		log.Printf("Failed to send heartbeat: %v", err)
	} else {
		log.Printf("Heartbeat sent - Active jobs: %d, Status: %s",
			h.controller.GetActiveJobCount(), status.Status)
	}
}
