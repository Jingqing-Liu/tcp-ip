package router_protocol

import (
	"ip-team-26-love-and-peace/pkg/host_protocol"
	"ip-team-26-love-and-peace/pkg/lnxconfig"
	"net/netip"
	"time"
)

// Router Structures
type Router struct {
	IpStack   *host_protocol.IPStack
	Cfg       *lnxconfig.IPConfig
	Routes    map[string]*RouteEntry
	Neighbors []RIPNeighbor
	Rip       *RIPProtocol
}

// Routing table entries
type RouteEntry struct {
	Prefix    netip.Prefix
	NextHop   netip.Addr
	Cost      uint32
	Interface string
	Timer     *TimerEntry
}

// Timer entries
type TimerEntry struct {
	Timer       *time.Timer
	GarbageChan chan struct{}
}

// RIP Neighbors
type RIPNeighbor struct {
	Addr netip.Addr
}

// RIP protocol constants
const (
	RIPProtocolNumber = 200
	RIPRequest        = 1
	RIPResponse       = 2
	RIPInfinity       = 16
)

// RIPProtocol RIP protocol structure
type RIPProtocol struct {
	router            *Router
	updateChan        chan *RIPMessage
	triggeredUpdateCh chan struct{}
}

// RIPMessage RIP message
type RIPMessage struct {
	Command    uint16
	NumEntries uint16
	Entries    []RIPEntity
	From       netip.Addr // Source IP address
}

// RIPEntity RIP 路由条目
type RIPEntity struct {
	Cost    uint32
	Address uint32 // Network address
	Mask    uint32 // Subnet mask
}
