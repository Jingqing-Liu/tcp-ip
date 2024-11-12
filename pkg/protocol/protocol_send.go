package protocol

import (
	"fmt"
	"net"
	"net/netip"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
	"github.com/google/netstack/tcpip/header"
)

// SendIPPacket constructs and sends an IP packet to the specified destination address.
// Finds routes based on destination addresses and determines next hops and interfaces.
// Constructs IP headers and combines data to form complete packets.
// Send the packet out using the selected interface.
func (ipStack *IPStack) SendIPPacket(dst netip.Addr, protocolNum uint8, data []byte) error {
	// Find the route to the destination
	route, err := ipStack.findRoute(dst)
	if err != nil {
		return err
	}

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
	ipHeader, err := buildIPHeader(iface.IPAddr, dst, protocolNum, data)
	if err != nil {
		return err
	}

	// Combine the IP header and data
	packet := append(ipHeader, data...)
	// fmt.Printf("222IP Header Length: %d\n", len(ipHeader))
	// Send the packet
	err = iface.sendPacket(nextHop, packet)
	if err != nil {
		return err
	}

	return nil
}

// ******************** END PUBLIC *********************************************

// findRoute Finds the best route to a given destination address in the routing table.
// Use the Longest Prefix to find the most specific route.
func (ipStack *IPStack) findRoute(dst netip.Addr) (*Route, error) {
	var bestRoute *Route
	longestPrefixLen := -1

	for i := range ipStack.routes {
		route := &ipStack.routes[i]
		if route.Prefix.Contains(dst) {
			if route.Prefix.Bits() > longestPrefixLen {
				bestRoute = route
				longestPrefixLen = route.Prefix.Bits()
			}
		}
	}
	if bestRoute != nil {
		return bestRoute, nil
	} else {
		return nil, fmt.Errorf("no route to host %s", dst)
	}
}

// findInterface Finds the network interface used to send packets to the next hop.
// Find the appropriate network interface to use for sending packets based on the interface name or next-hop address.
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

// Constructed the complete IPv4 header, including all necessary fields.
// Calculated and set the checksum of the IP header. => ipHeader.Checksum
func buildIPHeader(srcIP, dstIP netip.Addr, protocolNum uint8, data []byte) ([]byte, error) {
	// Calculate the header length
	hdrLen := ipv4header.HeaderLen // 20 bytes, no options

	ipHeader := ipv4header.IPv4Header{
		Version:  4,
		Len:      hdrLen, // Set the header length
		TOS:      0,
		TotalLen: hdrLen + len(data),
		ID:       0,
		Flags:    ipv4header.HeaderFlags(0x2), // Don't Fragment
		FragOff:  0,
		TTL:      64,
		Protocol: int(protocolNum),
		Checksum: 0, // Calculate later
		Src:      srcIP,
		Dst:      dstIP,
		Options:  nil, // No options
	}

	// First serialization of the IP header
	ipHeaderBytes, err := ipHeader.Marshal()
	if err != nil {
		return nil, err
	}

	// Calculate the checksum
	checksum := header.Checksum(ipHeaderBytes, 0)
	checksum = ^checksum
	ipHeader.Checksum = int(checksum)

	// Re-serialize the IP header with the checksum
	ipHeaderBytes, err = ipHeader.Marshal()
	if err != nil {
		return nil, err
	}

	// Print debug information
	// fmt.Printf("Constructed IP Header: %x\n", ipHeaderBytes)
	// fmt.Printf("Calculated Checksum: 0x%x\n", checksum)

	// fmt.Printf("IP Header TotalLen: %d\n", ipHeader.TotalLen)
	// fmt.Printf("IP Header Length: %d\n", hdrLen)
	// fmt.Printf("Data Length: %d\n", len(data))

	return ipHeaderBytes, nil
}

// sendPacket sends a packet to the given next hop.
// Check the status of the interface to ensure that packets can be sent.
// Find the UDP address to the next hop.
// Send the packet to the next hop through the interface's UDP connection.
func (iface *Interface) sendPacket(nextHop netip.Addr, packet []byte) error {
	if !iface.IsUp {
		return fmt.Errorf("interface %s is down", iface.Name)
	}
	destUDPAddr, err := iface.findNeighborUDPAddr(nextHop)
	if err != nil {
		return err
	}

	_, err = iface.UDPConn.WriteToUDP(packet, destUDPAddr)
	if err != nil {
		return fmt.Errorf("failed to send packet: %w", err)
	}
	return nil
}

// findNeighborUDPAddr finds the UDP address of the neighbor.
// Finds a neighbor in the neighbor list that matches the next-hop address and returns its UDP address.
func (iface *Interface) findNeighborUDPAddr(nextHop netip.Addr) (*net.UDPAddr, error) {
	for _, neighbor := range iface.Neighbors {
		if neighbor.IPAddr == nextHop {
			return neighbor.UDPAddr, nil
		}
	}
	return nil, fmt.Errorf("no neighbor info for next hop %s", nextHop)
}
