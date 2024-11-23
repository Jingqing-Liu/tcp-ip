package tcp

import (
	"fmt"
	"time"

	"github.com/google/netstack/tcpip/header"
)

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

	fmt.Printf("sendTCPPacket: Sending packet with SeqNum=%d, AckNum=%d, Flags=%s, Payload=%s\n",
		tcpHdr.SeqNum, tcpHdr.AckNum, TCPFlagsAsString(tcpHdr.Flags), string(payload))
	fmt.Printf("test 7 %d\n", socket.ID)
	// Update NextSeqNum
	increment := uint32(len(payload))
	if flags&header.TCPFlagSyn != 0 || flags&header.TCPFlagFin != 0 {
		increment++
	}
	socket.NextSeqNum += increment

	fmt.Printf("test 8 %d\n", socket.ID)

	// Only add to retransmission queue if necessary
	if len(payload) > 0 || flags&(header.TCPFlagSyn|header.TCPFlagFin) != 0 {
		// Add to retransmission queue
		segment := Segment{
			SeqNum:          tcpHdr.SeqNum,
			Payload:         payload,
			SentTime:        time.Now(),
			Retransmissions: 0,
			Flags:           flags,
		}
		// socket.mu.Lock()
		socket.RetransmissionQueue = append(socket.RetransmissionQueue, segment)
		socket.RTTMeasureTime[segment.SeqNum] = segment.SentTime
		// If RTO timer not active, start it
		if !socket.RTOActive {
			socket.startRTO()
		}
		// socket.mu.Unlock()
	}
	fmt.Printf("test 9 %d\n", socket.ID)
	return nil
}
