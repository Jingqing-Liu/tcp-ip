package host_protocol

import (
	"fmt"
	"net/netip"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
	"github.com/google/netstack/tcpip/header"
)

func (ipStack *IPStack) receivePackets(iface *Interface) {
	buf := make([]byte, 65535)
	for {
		n, _, err := iface.UDPConn.ReadFromUDP(buf)
		if err != nil {
			fmt.Printf("Error receiving data on interface %s: %v\n", iface.Name, err)
			continue
		}
		// fmt.Printf("Interface %s received %d bytes\n", iface.Name, n)
		if !iface.IsUp {
			continue
		}
		packet := make([]byte, n)
		copy(packet, buf[:n])
		ipStack.packetChan <- Packet{iface: iface, packet: packet}
	}
}

func (ipStack *IPStack) processPackets() {
	for pkt := range ipStack.packetChan {
		ipStack.handlePacket(pkt.iface, pkt.packet)
	}
}

func (ipStack *IPStack) handlePacket(iface *Interface, packet []byte) {
	// Parse the IP header
	var ipHeader ipv4header.IPv4Header
	err := ipHeader.Parse(packet)
	if err != nil {
		fmt.Printf("Interface %s received an invalid IP packet\n", iface.Name)
		return
	}

	// Get the payload
	headerLen := ipHeader.Len
	if len(packet) < headerLen {
		fmt.Printf("Interface %s received an IP packet with invalid header length\n", iface.Name)
		return
	}
	payload := packet[headerLen:]

	// Check if the packet is for the local host
	dstIP := ipHeader.Dst
	isForUs := false
	for _, i := range ipStack.Interfaces {
		if (i.IPAddr == dstIP && i.IsUp) || dstIP == netip.MustParseAddr("255.255.255.255") {
			isForUs = true
			break
		}
	}

	if isForUs {
		// Call the function to process the local packet
		ipStack.processLocalPacket(&ipHeader, payload)
	} else {
		// **Forward the packet**
		err = ipStack.forwardPacket(&ipHeader, packet)
		if err != nil {
			fmt.Printf("Error forwarding packet: %v\n", err)
		}
	}
}

func (ipStack *IPStack) forwardPacket(ipHeader *ipv4header.IPv4Header, packet []byte) error {
	// Decrement TTL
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

// processLocalPacket processes a packet destined for the local host.
func (ipStack *IPStack) processLocalPacket(ipHeader *ipv4header.IPv4Header, payload []byte) {
	handler := ipStack.getHandler(uint8(ipHeader.Protocol))
	if handler != nil {
		handler(&IPHeader{Header: *ipHeader}, payload)
	} else {
		fmt.Printf("no handler registered for protocol number %d\n", ipHeader.Protocol)
	}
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
