package host_protocol

import (
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
	"github.com/google/netstack/tcpip/header"
)

// sendPacket sends a packet to the given destination.
func (ipStack *IPStack) sendPacket(dst netip.Addr, protocolNum uint8, data []byte) error {
	// Find route
	replyChan := make(chan RouteResponse) // Create a channel to receive the route response
	routeReq := RouteRequest{             // Create a route request
		Operation: "find",
		DestAddr:  dst,
		ReplyChan: replyChan,
	}
	ipStack.routeRequests <- routeReq // Send the route request to the IP stack
	routeResp := <-replyChan          // Receive the route response
	if routeResp.Err != nil {
		return routeResp.Err
	}

	route := routeResp.Route // Get the route

	// Determine the next hop
	var nextHop netip.Addr
	if route.NextHop.IsValid() {
		nextHop = route.NextHop
	} else {
		nextHop = dst
	}

	// Find the interface to the next hop
	iface, err := ipStack.findInterface(nextHop, route.InterfaceName)
	if err != nil {
		return err
	}

	// Build the IP header
	ipHeader, err := buildIPHeader(iface, dst, protocolNum, data)
	if err != nil {
		return err
	}

	// Combine the IP header and data
	packet := append(ipHeader, data...)

	// Send the packet
	err = iface.sendPacket(nextHop, packet)
	if err != nil {
		return err
	}
	return nil
}

// findInterface finds the interface to the given next hop.
func (ipStack *IPStack) findInterface(nextHop netip.Addr, interfaceName string) (*Interface, error) {
	// If interface name is specified, find the interface by name.
	if interfaceName != "" {
		for _, itf := range ipStack.Interfaces {
			if itf.Name == interfaceName {
				return itf, nil
			}
		}
	} else { // Otherwise, find the interface by next hop.
		for _, itf := range ipStack.Interfaces {
			if itf.IPPrefix.Contains(nextHop) {
				return itf, nil
			}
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

	// Calculate checksum
	checksum := header.Checksum(ipHeaderBytes, 0)
	binary.BigEndian.PutUint16(ipHeaderBytes[10:], checksum)

	// Debugging output
	fmt.Printf("Constructed IP Header: %x\n", ipHeaderBytes)
	fmt.Printf("Calculated Checksum: 0x%04x\n", checksum)

	return ipHeaderBytes, nil
}

// sendPacket sends a packet to the given next hop.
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

// findNeighborUDPAddr finds the UDP address of the neighbor.
func (iface *Interface) findNeighborUDPAddr(nextHop netip.Addr) (*net.UDPAddr, error) {
	for _, neighbor := range iface.Neighbors {
		if neighbor.IPAddr == nextHop {
			return neighbor.UDPAddr, nil
		}
	}
	return nil, fmt.Errorf("no neighbor info for next hop %s", nextHop)
}
