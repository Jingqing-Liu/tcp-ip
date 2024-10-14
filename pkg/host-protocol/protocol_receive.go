package host_protocol

import (
	"fmt"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
)

func (ipStack *IPStack) handlePacket(iface *Interface, packet []byte) {
	// Determine whether the length of the received packet is less than the minimum length of the IPv4 header.
	if len(packet) < 20 {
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
	headerLen := int(ipHeader.Len)

	if len(packet) < headerLen {
		fmt.Printf("interface %s received an IP packet with invalid header length\n", iface.Name)
		return
	}

	// Get the payload
	payload := packet[headerLen:]

	// Find the handler for the protocol
	handler := ipStack.getHandler(uint8(ipHeader.Protocol))
	if handler != nil {
		handler(&IPHeader{Header: ipHeader}, payload)
	} else {
		fmt.Printf("No handler registered for protocol number %d\n", ipHeader.Protocol)
	}

	dstIP := ipHeader.Dst
	isLocal := false

	for _, iface := range ipStack.Interfaces {
		if iface.IPPrefix.Contains(dstIP) {
			isLocal = true
			break
		}
	}

	if isLocal {
		ipStack.processLocalPacket(&ipHeader, packet)
	} else {
		fmt.Printf("interface %s received a packet destined for %s, but it is not local\n", iface.Name, dstIP)
	}
}

// getHandler gets the handler for the given protocol number.
func (ipStack *IPStack) getHandler(protocolNum uint8) HandlerFunc {
	replyChan := make(chan HandlerResponse)
	handlerReq := HandlerRequest{
		Operation: "get",
		Protocol:  protocolNum,
		ReplyChan: replyChan,
	}
	ipStack.handlerRequests <- handlerReq
	handlerResp := <-replyChan
	if handlerResp.Err != nil {
		return nil
	}
	return handlerResp.Handler
}

// processLocalPacket processes a packet destined for the local host.
func (ipStack *IPStack) processLocalPacket(ipHeader *ipv4header.IPv4Header, packet []byte) {
	// Get the header length
	headerLen := ipHeader.Len
	if headerLen > len(packet) {
		fmt.Println("IP header length exceeds packet length, discard packet")
		return
	}

	// Get the payload
	payload := packet[headerLen:]

	// Get the handler for the protocol
	handler := ipStack.getHandler(uint8(ipHeader.Protocol))
	if handler != nil {
		handler(&IPHeader{Header: *ipHeader}, payload)
	} else {
		fmt.Printf("No handler registered for protocol number %d\n", ipHeader.Protocol)
	}
}
