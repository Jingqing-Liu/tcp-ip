package host_protocol

import (
	"fmt"
	"net/netip"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
)

func (ipStack *IPStack) receivePackets(iface *Interface) {
	buf := make([]byte, 65535)
	for {
		n, _, err := iface.UDPConn.ReadFromUDP(buf)
		if err != nil {
			fmt.Printf("Error receiving data on interface %s: %v\n", iface.Name, err)
			continue
		}
		fmt.Printf("Interface %s received %d bytes\n", iface.Name, n)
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
	// Determine whether the length of the received packet is less than the minimum length of the IPv4 header.
	if len(packet) < ipv4header.HeaderLen {
		fmt.Printf("interface %s received an IP packet shorter than minimum length\n", iface.Name)
		return
	}

	// parse the IP header
	var ipHeader ipv4header.IPv4Header
	err := ipHeader.Parse(packet)
	if err != nil {
		fmt.Printf("interface %s received an invalid IP packet\n", iface.Name)
		return
	}

	// Get the header length
	headerLen := ipHeader.Len

	if len(packet) < headerLen {
		fmt.Printf("interface %s received an IP packet with invalid header length\n", iface.Name)
		return
	}

	// Get the payload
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
		fmt.Printf("Interface %s received a packet for %s, but it's not for us\n", iface.Name, dstIP)
	}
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
