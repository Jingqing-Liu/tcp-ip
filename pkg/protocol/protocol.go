package protocol

import (
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
	"github.com/google/netstack/tcpip/header"
)

func (ipStack *IPStack) SendIPPacket(dst netip.Addr, protocolNum uint8, data []byte) error {
	route, err := ipStack.findRoute(dst)
	if err != nil {
		return err
	}

	iface, err := ipStack.findInterface(route.NextHop)
	if err != nil {
		return err
	}

	ipHeaderBytes, err := buildIPHeader(iface, dst, protocolNum, data)
	if err != nil {
		return err
	}

	packet := append(ipHeaderBytes, data...)

	err = iface.sendPacket(route.NextHop, packet)
	if err != nil {
		return err
	}

	fmt.Printf("Send packet to %s via interface %s, destination %s\n",
		iface.Name, route.NextHop, dst)
	return nil
}

func (ipStack *IPStack) findRoute(dst netip.Addr) (*Route, error) {
	var selectedRoute *Route
	longestPrefixLen := -1
	for _, route := range ipStack.Routes {
		if route.Prefix.Contains(dst) {
			// selectedRoute is a pointer to a Route
			// route.Prefix.Bits() returns the number of bits in the prefix
			// if route.Prefix.Bits() > longestPrefixLen, then set selectedRoute to route
			// set longestPrefixLen to route.Prefix.Bits()
			if route.Prefix.Bits() > longestPrefixLen {
				selectedRoute = &route
				longestPrefixLen = route.Prefix.Bits()
			}
		}
	}
	// if no routes to host, return error
	if selectedRoute == nil {
		return nil, fmt.Errorf("no routes to host %s", dst)
	}
	return selectedRoute, nil
}

func (ipStack *IPStack) findInterface(nextHop netip.Addr) (*Interface, error) {
	for _, itf := range ipStack.Interfaces {
		if itf.IPPrefix.Contains(nextHop) {
			return itf, nil
		}
	}
	return nil, fmt.Errorf("no interface to host %s", nextHop)
}

func buildIPHeader(iface *Interface, dst netip.Addr, protocolNum uint8, data []byte) ([]byte, error) {
	ipHeader := ipv4header.IPv4Header{
		Version:  4,
		Len:      ipv4header.HeaderLen,
		TotalLen: ipv4header.HeaderLen + len(data),
		TTL:      64,
		Protocol: int(protocolNum),
		Src:      iface.IPPrefix.Addr(),
		Dst:      dst,
	}

	ipHeaderBytes, err := ipHeader.Marshal()
	if err != nil {
		return nil, err
	}
	checksum := header.Checksum(ipHeaderBytes, 0)
	binary.BigEndian.PutUint16(ipHeaderBytes[10:], checksum)

	return ipHeaderBytes, nil
}

func (iface *Interface) sendPacket(nextHop netip.Addr, packet []byte) error {
	destUDPAddr, err := iface.findNeighborUDPAddr(nextHop)
	if err != nil {
		return err
	}

	_, err = iface.UDPConn.WriteToUDP(packet, destUDPAddr)
	if err != nil {
		return err
	}
	return nil
}

func (iface *Interface) findNeighborUDPAddr(nextHop netip.Addr) (*net.UDPAddr, error) {
	for _, neighbor := range iface.Neighbors {
		if neighbor.IPAddr == nextHop {
			return neighbor.UDPAddr, nil
		}
	}
	return nil, fmt.Errorf("no neighbor info for next hop %s", nextHop)
}
