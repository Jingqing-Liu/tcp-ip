package router_protocol

import (
	"ip-team-26-love-and-peace/pkg/lnxconfig"
	"ip-team-26-love-and-peace/pkg/protocol"
	"net/netip"
	"sync"
	"time"
)

// RIP protocol constants
const (
	// RIP messages are sent directly inside our (virtual) IP packets, using IP protocol 200.
	RIPProtocolNumber = 200

	// command will be 1 for a request of routing information, and 2 for a response
	RIPRequest  = 1
	RIPResponse = 2

	// cost will not exceed 16. We define infinity to be 16.
	RIPInfinity = 16
)

// RIPProtocol RIP protocol structure
type RIPProtocol struct {
	router            *Router
	updateChan        chan *RIPMessage
	triggeredUpdateCh chan struct{}
}

// Router Structures
type Router struct {
	IpStack   *protocol.IPStack
	Cfg       *lnxconfig.IPConfig
	Routes    map[string]*RouteEntry
	Neighbors []RIPNeighbor
	Rip       *RIPProtocol

	mu sync.Mutex
}

// RIPMessage RIP message
type RIPMessage struct {
	Command    uint16
	NumEntries uint16
	Entries    []RIPEntity
	From       netip.Addr // Source IP address
}

// RIPEntity RIP router entry
type RIPEntity struct {
	Cost    uint32 // Integer value of cost
	Address uint32 // Byte representation of the IP address
	Mask    uint32 // Byte representation of the subnet mask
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
