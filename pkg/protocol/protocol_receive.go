package protocol

import (
	"fmt"
	"net/netip"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
)

// Reads data from the interface's UDP connection.
// If the interface is down (iface.IsUp == false), the packet is ignored.
// Copies the received data into a new slice (packet) to avoid data corruption due to buffer multiplexing.
// Sends the packet and interface information to the ipStack.packetChan channel for subsequent processing.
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
		// Parse the IP header
		var ipHeader ipv4header.IPv4Header
		err := ipHeader.Parse(pkt.packet)
		if err != nil {
			fmt.Printf("Interface %s received an invalid IP packet\n", pkt.iface.Name)
			return
		}

		// Get the payload
		headerLen := ipHeader.Len
		if len(pkt.packet) < headerLen {
			fmt.Printf("Interface %s received an IP packet with invalid header length\n", pkt.iface.Name)
			return
		}
		payload := pkt.packet[headerLen:]

		// Check if the packet is for the local host
		dstIP := ipHeader.Dst
		isLocal := false
		for _, i := range ipStack.Interfaces {
			if (i.IPAddr == dstIP && i.IsUp) || dstIP == netip.MustParseAddr("255.255.255.255") {
				isLocal = true
				break
			}
		}

		if isLocal {
			// Call the function to process the local packet
			ipStack.processLocalPacket(&ipHeader, payload)
		} else {
			// check if the node is a router
			if len(ipStack.Interfaces) == 1 {
				fmt.Printf("This is a host, cannot do forwarding.")
				continue
			}
			// **Forward the packet**
			err = ipStack.forwardPacket(&ipHeader, pkt.packet)
			if err != nil {
				fmt.Printf("Error forwarding packet: %v\n", err)
			}
		}
	}
}

// processLocalPacket processes a packet destined for the local host.
func (ipStack *IPStack) processLocalPacket(ipHeader *ipv4header.IPv4Header, payload []byte) {
	handler := ipStack.getHandler(uint8(ipHeader.Protocol))
	if handler != nil {
		handler(&IPHeader{Header: *ipHeader}, payload)
	} else {
		fmt.Printf("Received test packet: Src: %s, Dst: %s, TTL: %d, Data: %s\n",
			ipHeader.Src.String(), ipHeader.Dst.String(), ipHeader.TTL, string(payload))
	}
}

// handleReceiveProtocol handles packets of the protocol.
func HandleReceiveProtocol(header *IPHeader, payload []byte) {
	fmt.Printf("Received test packet: Src: %s, Dst: %s, TTL: %d, Data: %s\n",
		header.Header.Src.String(), header.Header.Dst.String(), header.Header.TTL, string(payload))
}

// TCP
func (ipStack *IPStack) ReceivePacket(remoteAddr netip.Addr, protocolNumber uint8, data []byte) {
	// Parse the IP header
	var ipHeader ipv4header.IPv4Header
	err := ipHeader.Parse(data)
	if err != nil {
		fmt.Printf("Error parsing IP header: %v\n", err)
		return
	}

	// Get the payload
	headerLen := ipHeader.Len
	if len(data) < headerLen {
		fmt.Printf("Received an IP packet with invalid header length\n")
		return
	}
	payload := data[headerLen:]

	// Process the packet
	ipStack.processLocalPacket(&ipHeader, payload)
}
