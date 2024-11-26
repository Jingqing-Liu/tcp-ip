package tcp

import (
	"fmt"
	"time"

	"github.com/google/netstack/tcpip/header"
)

// sendTCPPacket sends a TCP packet with the specified flags and payload.
func (tcpProto *TCPProtocol) sendTCPPacket(socket *TCPSocket, flags uint8, payload []byte) error {
	// Build TCP header
	tcpHdr := header.TCPFields{
		SrcPort:       socket.LocalPort,
		DstPort:       socket.RemotePort,
		SeqNum:        socket.NextSeqNum,
		AckNum:        socket.AckNum,
		DataOffset:    TcpHeaderLen,
		Flags:         flags,
		WindowSize:    socket.RecvWindowSize,
		Checksum:      0, // Will be set during checksum calculation
		UrgentPointer: 0,
	}

	// Compute checksum
	tcpHdr.Checksum = ComputeTCPChecksum(&tcpHdr, socket.LocalIP, socket.RemoteIP, payload)

	// Serialize TCP header and payload
	tcpHeaderBytes := make(header.TCP, TcpHeaderLen)
	tcpHeaderBytes.Encode(&tcpHdr)
	tcpPacket := append(tcpHeaderBytes, payload...)

	// Send TCP packet via ipHandler
	err := tcpProto.ipHandler.SendIPPacket(socket.RemoteIP, uint8(IpProtoTcp), tcpPacket)
	if err != nil {
		fmt.Printf("Failed to send TCP packet: %v\n", err)
		return err
	}

	// Uncomment the following line for debugging purposes
	// fmt.Printf("sendTCPPacket: Sending packet with SeqNum=%d, AckNum=%d, Flags=%s, Payload=%s\n",
	// 	tcpHdr.SeqNum, tcpHdr.AckNum, TCPFlagsAsString(tcpHdr.Flags), string(payload))

	// After sending the packet, enqueue it for retransmission if necessary
	if shouldRetransmit(flags, len(payload)) {
		segment := RetransmissionSegment{
			seqNum:          tcpHdr.SeqNum,
			data:            payload,
			sendTime:        time.Now(),
			retransmitCount: 0,
			RTO:             socket.RTO,
		}

		socket.retransmissionQueue = append(socket.retransmissionQueue, segment)

		// Start the retransmission timer if it's not already running
		if socket.retransmissionTimer == nil {
			socket.startRetransmissionTimer()
		}
	}

	// After sending, update NextSeqNum
	increment := uint32(len(payload))
	if flags&header.TCPFlagSyn != 0 || flags&header.TCPFlagFin != 0 {
		increment++
	}
	socket.NextSeqNum += increment

	return nil
}

// shouldRetransmit determines whether a packet should be retransmitted based on flags and payload length.
func shouldRetransmit(flags uint8, payloadLen int) bool {
	// Conditions for retransmission:
	// 1. Contains data
	// 2. Contains SYN or FIN flags
	// 3. Can be adjusted based on specific implementation to include SYN-ACK flags

	if payloadLen > 0 {
		return true
	}
	if flags&header.TCPFlagSyn != 0 || flags&header.TCPFlagFin != 0 {
		return true
	}
	return false
}

// sendTCPPacketConnect sends a TCP packet during connection establishment.
func (tcpProto *TCPProtocol) sendTCPPacketConnect(socket *TCPSocket, flags uint8, payload []byte) error {
	// Build TCP header
	tcpHdr := header.TCPFields{
		SrcPort:       socket.LocalPort,
		DstPort:       socket.RemotePort,
		SeqNum:        socket.NextSeqNum,
		AckNum:        socket.AckNum,
		DataOffset:    TcpHeaderLen,
		Flags:         flags,
		WindowSize:    socket.RecvWindowSize,
		Checksum:      0, // Will be set during checksum calculation
		UrgentPointer: 0,
	}

	// Compute checksum
	tcpHdr.Checksum = ComputeTCPChecksum(&tcpHdr, socket.LocalIP, socket.RemoteIP, payload)

	// Serialize TCP header and payload
	tcpHeaderBytes := make(header.TCP, TcpHeaderLen)
	tcpHeaderBytes.Encode(&tcpHdr)
	tcpPacket := append(tcpHeaderBytes, payload...)

	// Send TCP packet via ipHandler
	err := tcpProto.ipHandler.SendIPPacket(socket.RemoteIP, uint8(IpProtoTcp), tcpPacket)
	if err != nil {
		fmt.Printf("Failed to send TCP packet: %v\n", err)
		return err
	}

	// Uncomment the following line for debugging purposes
	// fmt.Printf("sendTCPPacketConnect: Sending packet with SeqNum=%d, AckNum=%d, Flags=%s, Payload=%s\n",
	// 	tcpHdr.SeqNum, tcpHdr.AckNum, TCPFlagsAsString(tcpHdr.Flags), string(payload))

	// After sending, update NextSeqNum
	increment := uint32(len(payload))
	if flags&header.TCPFlagSyn != 0 || flags&header.TCPFlagFin != 0 {
		increment++
	}
	socket.NextSeqNum += increment

	return nil
}

// sendTCPPacketWithSeqNum sends a TCP packet with the specified sequence number and payload.
func (tcpProto *TCPProtocol) sendTCPPacketWithSeqNum(socket *TCPSocket, seqNum uint32, payload []byte) error {
	tcpHdr := header.TCPFields{
		SrcPort:       socket.LocalPort,
		DstPort:       socket.RemotePort,
		SeqNum:        seqNum,
		AckNum:        socket.AckNum,
		DataOffset:    TcpHeaderLen,
		Flags:         header.TCPFlagAck,
		WindowSize:    socket.RecvWindowSize,
		Checksum:      0,
		UrgentPointer: 0,
	}

	// Compute the TCP checksum for the header and payload.
	tcpHdr.Checksum = ComputeTCPChecksum(&tcpHdr, socket.LocalIP, socket.RemoteIP, payload)

	// Encode the TCP header into bytes.
	tcpHeaderBytes := make(header.TCP, TcpHeaderLen)
	tcpHeaderBytes.Encode(&tcpHdr)
	// Combine the header and payload to form the TCP packet.
	tcpPacket := append(tcpHeaderBytes, payload...)

	// Send the TCP packet via the IP handler.
	err := tcpProto.ipHandler.SendIPPacket(socket.RemoteIP, uint8(IpProtoTcp), tcpPacket)
	if err != nil {
		fmt.Printf("Failed to send TCP packet: %v\n", err)
		return err
	}

	return nil
}
