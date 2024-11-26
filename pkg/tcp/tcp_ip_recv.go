package tcp

import (
	"fmt"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
	"github.com/google/netstack/tcpip/header"
)

// ReceiveIPPacket handles incoming IP packets that contain TCP payloads.
// It parses the TCP header and delegates the processing to the TCP packet handler.
func (tcpProto *TCPProtocol) ReceiveIPPacket(ipHeader ipv4header.IPv4Header, payload []byte) {
	// Parse the TCP header from the payload
	tcpHeaderFields, tcpPayload, err := parseTCPHeader(payload)
	if err != nil {
		// Log an error message if TCP header parsing fails
		fmt.Println("Error parsing TCP header:", err)
		return
	}

	// Delegate the handling of the parsed TCP packet to the TCPProtocol handler
	tcpProto.HandleTCPPacket(ipHeader, tcpHeaderFields, tcpPayload)
}

// parseTCPHeader extracts the TCP header fields and payload from the raw data.
// It returns the parsed TCP fields, the TCP payload, and an error if parsing fails.
func parseTCPHeader(data []byte) (*header.TCPFields, []byte, error) {
	// Check if the data length is sufficient for a TCP header
	if len(data) < TcpHeaderLen {
		return nil, nil, fmt.Errorf("data too short for TCP header")
	}

	// Parse the TCP header from the data
	tcpHeader := ParseTCPHeader(data)

	// Calculate the data offset to determine where the payload begins
	dataOffset := int(tcpHeader.DataOffset) // DataOffset is specified in 32-bit words

	// Validate that the data offset does not exceed the total data length
	if dataOffset > len(data) {
		return nil, nil, fmt.Errorf("invalid TCP data offset")
	}

	// Extract the payload starting from the data offset
	tcpPayload := data[dataOffset:]

	return &tcpHeader, tcpPayload, nil
}
