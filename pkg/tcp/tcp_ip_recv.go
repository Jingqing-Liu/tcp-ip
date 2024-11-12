package tcp

import (
	"fmt"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
	"github.com/google/netstack/tcpip/header"
)

// ReceiveIPPacket handles received IP packets with TCP payload
func (tcpProto *TCPProtocol) ReceiveIPPacket(ipHeader ipv4header.IPv4Header, payload []byte) {
	// Parse TCP header
	tcpHeaderFields, tcpPayload, err := parseTCPHeader(payload)
	if err != nil {
		fmt.Println("Error parsing TCP header:", err)
		return
	}

	// Call handler
	tcpProto.HandleTCPPacket(ipHeader, tcpHeaderFields, tcpPayload)
}

// parseTCPHeader parses the TCP header

func parseTCPHeader(data []byte) (*header.TCPFields, []byte, error) {
	if len(data) < TcpHeaderLen {
		return nil, nil, fmt.Errorf("data too short for TCP header")
	}
	tcpHeader := ParseTCPHeader(data)
	dataOffset := int(tcpHeader.DataOffset) // DataOffset is in 32-bit words

	if dataOffset > len(data) {
		return nil, nil, fmt.Errorf("invalid TCP data offset")
	}
	tcpPayload := data[dataOffset:]
	return &tcpHeader, tcpPayload, nil
}
