package tcp

import (
	"fmt"
	"time"

	"github.com/google/netstack/tcpip/header"
)

type Segment struct {
	SeqNum          uint32
	Payload         []byte
	SentTime        time.Time
	Retransmissions int
	Flags           uint8
}

func absDuration(a time.Duration) time.Duration {
	if a < 0 {
		return -a
	}
	return a
}

func maxDuration(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}

func (socket *TCPSocket) startRTO() {
	socket.RTOActive = true
	socket.rtoTimer = time.NewTimer(socket.RTO)
	go func() {
		<-socket.rtoTimer.C
		socket.handleRTOTimeout()
	}()
}

func (socket *TCPSocket) handleRTOTimeout() {
	socket.mu.Lock()
	if len(socket.RetransmissionQueue) == 0 {
		socket.RTOActive = false
		socket.mu.Unlock()
		return
	}

	// Get a pointer to the first unacknowledged segment
	segment := &socket.RetransmissionQueue[0]
	segment.Retransmissions++
	if segment.Retransmissions > socket.MaxRetransmissions {
		// Exceeded max retransmissions, close the connection
		socket.State = StateClosed
		socket.manager.RemoveSocket(socket.ID)
		fmt.Printf("Connection closed due to max retransmissions on socket %d\n", socket.ID)
		socket.mu.Unlock()
		return
	}

	// Copy necessary fields before releasing the lock
	seqNum := segment.SeqNum
	flags := segment.Flags
	payload := segment.Payload
	socket.mu.Unlock()

	// Retransmit the segment without holding the lock
	err := socket.tcpProto.sendTCPPacketWithoutAddingToRetransmissionQueue(socket, flags, payload, seqNum)
	if err != nil {
		fmt.Printf("Failed to retransmit segment: %v\n", err)
	} else {
		fmt.Printf("Retransmitted segment with SeqNum=%d\n", seqNum)
	}

	socket.mu.Lock()
	// RTO exponential backoff
	socket.RTO *= 2
	if socket.RTO > socket.RTOMax {
		socket.RTO = socket.RTOMax
	}

	// Restart RTO timer
	socket.rtoTimer = time.NewTimer(socket.RTO)
	go func() {
		<-socket.rtoTimer.C
		socket.handleRTOTimeout()
	}()
	socket.mu.Unlock()
}

func (tcpProto *TCPProtocol) sendTCPPacketWithoutAddingToRetransmissionQueue(socket *TCPSocket, flags uint8, payload []byte, seqNum uint32) error {
	// Build TCP header
	tcpHdr := header.TCPFields{
		SrcPort:       socket.LocalPort,
		DstPort:       socket.RemotePort,
		SeqNum:        seqNum,
		AckNum:        socket.AckNum,
		DataOffset:    TcpHeaderLen,
		Flags:         flags,
		WindowSize:    socket.RecvWindowSize,
		Checksum:      0, // Will compute later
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

	fmt.Printf("sendTCPPacketWithoutAddingToRetransmissionQueue: Sending packet with SeqNum=%d, AckNum=%d, Flags=%s, Payload=%s\n",
		tcpHdr.SeqNum, tcpHdr.AckNum, TCPFlagsAsString(tcpHdr.Flags), string(payload))

	return nil
}
