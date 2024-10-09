package protocol

import (
	"net"
	"net/netip"
)

type Interface struct {
	Name      string
	virtualIP netip.Prefix
	UDPAddr   *net.UDPAddr
	UDPConn   *net.UDPConn
	Neighbors []Neighbor
}

type Neighbor struct {
	IP      netip.Addr
	UDPAddr *net.UDPAddr
}

type IPStack struct {
	Interfaces []*Interface
	Routes     []Route
}

type Route struct {
	Prefix  netip.Prefix
	NextHop netip.Addr
}
