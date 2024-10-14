package host_protocol

import (
	"net"
	"net/netip"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
)

// Interface stands for network interface.
type Interface struct {
	Name      string
	IPAddr    netip.Addr   // Assigned IP address
	IPPrefix  netip.Prefix // Network prefix
	UDPAddr   *net.UDPAddr
	UDPConn   *net.UDPConn
	Neighbors []Neighbor
	IsUp      bool // Interface state: true for up, false for down
}

// Neighbor stands for neighbor node.
type Neighbor struct {
	IPAddr  netip.Addr
	UDPAddr *net.UDPAddr
}

// IPStack stands for IP protocol stack.
type IPStack struct {
	Interfaces             []*Interface
	routes                 []Route
	handlers               map[uint8]HandlerFunc
	routeRequests          chan RouteRequest
	handlerRequests        chan HandlerRequest
	interfaceStateRequests chan InterfaceStateRequest
}

// Route stands for route table entry.
type Route struct {
	Prefix        netip.Prefix
	NextHop       netip.Addr
	Type          RouteType
	InterfaceName string
}

type RouteType int // Route type

type HandlerFunc func(header *IPHeader, payload []byte) // Handler function type

const (
	RouteTypeStatic RouteType = iota
	RouteTypeLocal
)

type IPHeader struct {
	Header ipv4header.IPv4Header
}

// RouteRequest is used to request route operations.
type RouteRequest struct {
	Operation string
	Route     Route
	DestAddr  netip.Addr
	ReplyChan chan RouteResponse
}

// RouteResponse is used to respond to route operations.
type RouteResponse struct {
	Route  *Route
	Routes []Route
	Err    error
}

// HandlerRequest is used to request handler operations.
type HandlerRequest struct {
	Operation string
	Protocol  uint8
	Handler   HandlerFunc
	ReplyChan chan HandlerResponse
}

// HandlerResponse is used to respond to handler operations.
type HandlerResponse struct {
	Handler HandlerFunc
	Err     error
}

// InterfaceStateRequest is used to request interface state operations.
type InterfaceStateRequest struct {
	InterfaceName string
	State         bool
	ReplyChan     chan error
}
