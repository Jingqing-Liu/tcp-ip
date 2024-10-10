package protocol

import (
	"net"
	"net/netip"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
)

type Interface struct {
	Name      string
	IPPrefix  netip.Prefix
	UDPAddr   *net.UDPAddr
	UDPConn   *net.UDPConn
	Neighbors []Neighbor
}

type Neighbor struct {
	IPAddr  netip.Addr
	UDPAddr *net.UDPAddr
}

type IPStack struct {
	Interfaces []*Interface
	Routes     []Route
	Handlers   map[uint8]HandlerFunc
}

type Route struct {
	Prefix  netip.Prefix
	NextHop netip.Addr
}

type IPHeader struct {
	*ipv4header.IPv4Header
}

type HandlerFunc func(header *IPHeader, payload []byte)
