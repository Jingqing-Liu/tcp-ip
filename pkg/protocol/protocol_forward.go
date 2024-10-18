package protocol

import (
	"fmt"
	"net/netip"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
	"github.com/google/netstack/tcpip/header"
)

func (ipStack *IPStack) forwardPacket(ipHeader *ipv4header.IPv4Header, packet []byte) error {
	// Decrement TTL
	// fmt.Println("Current TTL:", ipHeader.TTL)
	ipHeader.TTL -= 1
	if ipHeader.TTL <= 0 {
		// Optionally send an ICMP Time Exceeded message
		fmt.Println("Packet TTL expired, dropping packet")
		return nil
	}

	// Recalculate checksum
	ipHeader.Checksum = 0
	ipHeaderBytes, err := ipHeader.Marshal()
	if err != nil {
		return fmt.Errorf("failed to marshal IP header: %v", err)
	}
	checksum := header.Checksum(ipHeaderBytes, 0)
	ipHeader.Checksum = int(^checksum)
	ipHeaderBytes, err = ipHeader.Marshal()
	if err != nil {
		return fmt.Errorf("failed to marshal IP header: %v", err)
	}

	// Update the packet with the new header
	headerLen := ipHeader.Len
	packet = append(ipHeaderBytes, packet[headerLen:]...)

	// Find the route to the destination
	dst := ipHeader.Dst
	route, err := ipStack.findRoute(dst)
	if err != nil {
		fmt.Printf("No route to host %s\n", dst)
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
	outIface, err := ipStack.findInterface(nextHop, route.InterfaceName)
	if err != nil {
		fmt.Printf("No interface to host %s\n", nextHop)
		return err
	}

	// Send the packet
	err = outIface.sendPacket(nextHop, packet)
	if err != nil {
		return fmt.Errorf("failed to send packet: %v", err)
	}

	return nil
}

func (ipStack *IPStack) AddRoute(route Route) {
	// check if the route already exists
	for i := range ipStack.routes {
		if ipStack.routes[i].Prefix == route.Prefix {
			ipStack.routes[i] = route
			return
		}
	}
	// if not found, add it
	ipStack.routes = append(ipStack.routes, route)
}

func (ipStack *IPStack) RemoveRoute(prefix netip.Prefix) {
	for i, route := range ipStack.routes {
		if route.Prefix == prefix {
			ipStack.routes = append(ipStack.routes[:i], ipStack.routes[i+1:]...)
			break
		}
	}
}
