package tcp

import (
	"fmt"

	"github.com/google/netstack/tcpip/header"
)

// sendTCPPacket constructs and sends a TCP packet
func (tcpProto *TCPProtocol) sendTCPPacket(socket *TCPSocket, flags uint8, payload []byte) error {
	// Build TCP header
	tcpHdr := header.TCPFields{
		SrcPort:       socket.LocalPort,
		DstPort:       socket.RemotePort,
		SeqNum:        socket.SeqNum,
		AckNum:        socket.AckNum,
		DataOffset:    TcpHeaderLen,
		Flags:         flags,
		WindowSize:    65535,
		Checksum:      0, // Will be set during checksum calculation
		UrgentPointer: 0,
	}

	// Compute checksum
	tcpHdr.Checksum = ComputeTCPChecksum(&tcpHdr, socket.LocalIP, socket.RemoteIP, payload)

	// Serialize TCP header
	tcpHeaderBytes := make(header.TCP, TcpHeaderLen)
	tcpHeaderBytes.Encode(&tcpHdr)
	// tcpHeaderBytes[12] = (tcpHdr.DataOffset << 4) | (tcpHeaderBytes[12] & 0x0F)
	// Combine TCP header and payload
	tcpPacket := append(tcpHeaderBytes, payload...)

	// Send TCP packet via ipHandler
	err := tcpProto.ipHandler.SendIPPacket(socket.RemoteIP, uint8(IpProtoTcp), tcpPacket)
	if err != nil {
		fmt.Printf("Failed to send TCP packet: %v\n", err)
		return err
	}

	if len(payload) > 0 || flags&(header.TCPFlagSyn|header.TCPFlagFin) != 0 {
		socket.SeqNum += uint32(len(payload))
		if flags&header.TCPFlagSyn != 0 || flags&header.TCPFlagFin != 0 {
			socket.SeqNum++ // SYN 和 FIN 消耗一个序列号
		}
	}
	// } else {
	// 	fmt.Printf("Successfully sent TCP packet: SeqNum=%d, AckNum=%d, Flags=%s\n", tcpHdr.SeqNum, tcpHdr.AckNum, TCPFlagsAsString(tcpHdr.Flags))
	// }
	// fmt.Printf("TcpHeaderLen: %d\n", TcpHeaderLen)
	// fmt.Printf("DataOffset: %d\n", tcpHdr.DataOffset)
	// fmt.Printf("TCP Header Bytes: % x\n", tcpHeaderBytes)

	// dataOffsetByte := tcpHeaderBytes[12]
	// dataOffsetValue := dataOffsetByte >> 4
	// fmt.Printf("Encoded DataOffset Value: %d\n", dataOffsetValue)
	// fmt.Printf("DataOffset: %d\n", tcpHdr.DataOffset)
	return nil
}
