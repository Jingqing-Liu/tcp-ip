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

	// fmt.Printf("sendTCPPacket: Sending packet with SeqNum=%d, AckNum=%d, Flags=%s, Payload=%s\n",
	// 	tcpHdr.SeqNum, tcpHdr.AckNum, TCPFlagsAsString(tcpHdr.Flags), string(payload))

	// After sending the packet
	// 仅在需要重传时，将包加入重传队列
	if shouldRetransmit(flags, len(payload)) {
		segment := RetransmissionSegment{
			seqNum:          tcpHdr.SeqNum,
			data:            payload,
			sendTime:        time.Now(),
			retransmitCount: 0,
			RTO:             socket.RTO,
		}

		socket.retransmissionQueue = append(socket.retransmissionQueue, segment)
		// 启动重传定时器（如果未运行）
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

func shouldRetransmit(flags uint8, payloadLen int) bool {
	// 需要重传的条件：
	// 1. 包含数据
	// 2. 包含 SYN 或 FIN 标志
	// 3. 包含 SYN-ACK 标志（可以根据具体实现调整）
	if payloadLen > 0 {
		return true
	}
	if flags&header.TCPFlagSyn != 0 || flags&header.TCPFlagFin != 0 {
		return true
	}
	return false
}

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

	// fmt.Printf("sendTCPPacket: Sending packet with SeqNum=%d, AckNum=%d, Flags=%s, Payload=%s\n",
	// 	tcpHdr.SeqNum, tcpHdr.AckNum, TCPFlagsAsString(tcpHdr.Flags), string(payload))

	// After sending, update NextSeqNum
	increment := uint32(len(payload))
	if flags&header.TCPFlagSyn != 0 || flags&header.TCPFlagFin != 0 {
		increment++
	}
	socket.NextSeqNum += increment

	return nil
}
