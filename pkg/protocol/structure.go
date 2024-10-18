package protocol

import (
	"net"
	"net/netip"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
)

// Interface stands for network interface.
type Interface struct {
	Name      string
	IPAddr    netip.Addr   // the source IP address used to construct the IP header.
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
	Interfaces []*Interface //access the interface list
	routes     []Route      //access the routing table
	handlers   map[uint8]HandlerFunc
	packetChan chan Packet
}

type Packet struct {
	iface  *Interface
	packet []byte
}

// Route stands for route table entry.

// route.NextHop, route.InterfaceName: determine the next hop address and interface name.
type Route struct {
	Prefix        netip.Prefix
	NextHop       netip.Addr
	Type          RouteType
	InterfaceName string
}

type RouteType int // Route type

type HandlerFunc func(header *IPHeader, payload []byte) // Handler function type

type IPHeader struct {
	Header ipv4header.IPv4Header
}

const (
	RouteTypeStatic RouteType = iota
	RouteTypeLocal
)
