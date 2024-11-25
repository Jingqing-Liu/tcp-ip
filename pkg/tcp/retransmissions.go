package tcp

import (
	"fmt"
	"time"

	"github.com/google/netstack/tcpip/header"
)

type RetransmissionSegment struct {
	seqNum          uint32
	data            []byte
	sendTime        time.Time
	retransmitCount int
	RTO             time.Duration
}

type ReceivedSegment struct {
	seqNum uint32
	data   []byte
}

func (socket *TCPSocket) startRetransmissionTimer() {
	socket.retransmissionTimer = time.AfterFunc(socket.RTO, func() {
		socket.handleRetransmissionTimeout()
	})
}

const MaxRetransmissions = 5
const MaxRTO = 60 * time.Second
const RTO_min = 100 * time.Millisecond

func (socket *TCPSocket) handleRetransmissionTimeout() {
	socket.mu.Lock()
	defer socket.mu.Unlock()

	if len(socket.retransmissionQueue) == 0 {
		return
	}

	// fmt.Printf("13")
	segment := &socket.retransmissionQueue[0]
	segment.retransmitCount++
	if segment.retransmitCount > MaxRetransmissions {
		// fmt.Printf("Exceeded max retransmissions, closing socket %d\n", socket.ID)
		socket.State = StateClosed
		socket.manager.RemoveSocket(socket.ID)
		return
	}

	// 检查接收窗口是否足够
	if socket.SendWindowSize < uint16(len(segment.data)) {
		// 窗口不足，等待窗口更新后重传
		fmt.Printf("Socket %d: Receiver window (%d) too small for retransmission (%d). Waiting...\n",
			socket.ID, socket.SendWindowSize, len(segment.data))
		// 重新启动定时器，以便稍后再次尝试
		socket.startRetransmissionTimer()
		return
	}

	// Double RTO up to MaxRTO
	socket.RTO *= 2
	if socket.RTO > MaxRTO {
		socket.RTO = MaxRTO
	}
	// fmt.Printf("14")
	// Retransmit segment
	err := socket.tcpProto.sendTCPPacketWithSeqNum(socket, segment.seqNum, segment.data)
	if err != nil {
		fmt.Printf("Failed to retransmit segment: %v\n", err)
	}

	// Update sendTime to now
	segment.sendTime = time.Now()

	// Restart the timer
	socket.startRetransmissionTimer()
}

func (socket *TCPSocket) removeAcknowledgedSegments(ackNum uint32) {
	newQueue := []RetransmissionSegment{}
	for _, segment := range socket.retransmissionQueue {
		segmentEndSeqNum := segment.seqNum + uint32(len(segment.data))
		if segmentEndSeqNum <= ackNum {
			// Segment acknowledged
			sampleRTT := time.Since(segment.sendTime)
			socket.updateRTT(sampleRTT)
		} else {
			newQueue = append(newQueue, segment)
		}
	}
	socket.retransmissionQueue = newQueue
}

func (socket *TCPSocket) updateRTT(sampleRTT time.Duration) {
	alpha := 0.125
	beta := 0.25

	if socket.estimatedRTT == 0 {
		socket.estimatedRTT = sampleRTT
		socket.devRTT = sampleRTT / 2
	} else {
		socket.estimatedRTT = time.Duration((1-alpha)*float64(socket.estimatedRTT) + alpha*float64(sampleRTT))
		socket.devRTT = time.Duration((1-beta)*float64(socket.devRTT) + beta*float64(absDuration(sampleRTT-socket.estimatedRTT)))
	}

	socket.RTO = socket.estimatedRTT + 4*socket.devRTT
	if socket.RTO < RTO_min {
		socket.RTO = RTO_min
	} else if socket.RTO > MaxRTO {
		socket.RTO = MaxRTO
	}
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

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

	tcpHdr.Checksum = ComputeTCPChecksum(&tcpHdr, socket.LocalIP, socket.RemoteIP, payload)

	tcpHeaderBytes := make(header.TCP, TcpHeaderLen)
	tcpHeaderBytes.Encode(&tcpHdr)
	tcpPacket := append(tcpHeaderBytes, payload...)

	err := tcpProto.ipHandler.SendIPPacket(socket.RemoteIP, uint8(IpProtoTcp), tcpPacket)
	if err != nil {
		fmt.Printf("Failed to send TCP packet: %v\n", err)
		return err
	}

	// fmt.Printf("Retransmitted packet with SeqNum=%d\n", seqNum)
	return nil
}

func (socket *TCPSocket) processEarlyArrivals() {
	expectedSeqNum := socket.AckNum

	for {
		found := false
		var index int
		var segment ReceivedSegment

		for i, seg := range socket.earlyArrivalQueue {
			if seg.seqNum == expectedSeqNum {
				found = true
				index = i
				segment = seg
				break
			}
		}

		if found {
			socket.earlyArrivalQueue = append(socket.earlyArrivalQueue[:index], socket.earlyArrivalQueue[index+1:]...)

			socket.ReceiveBuffer = append(socket.ReceiveBuffer, segment.data...)
			socket.AckNum += uint32(len(segment.data))
			socket.RecvWindowSize -= uint16(len(segment.data))

			// Signal data availability
			select {
			case socket.dataAvailable <- struct{}{}:
			default:
			}

			expectedSeqNum = socket.AckNum
		} else {
			break
		}
	}
}
