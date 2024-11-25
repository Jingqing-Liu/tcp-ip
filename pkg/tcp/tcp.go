package tcp

import (
	"fmt"
	"net/netip"
	"time"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
	"github.com/google/netstack/tcpip/header"
)

type IPHandler interface {
	SendIPPacket(destIP netip.Addr, protocolNumber uint8, payload []byte) error
	GetLocalIP() netip.Addr
	ReceivePacket(remoteAddr netip.Addr, protocolNumber uint8, data []byte)
}

// IPPacket represents an IP packet with header and payload
type IPPacket struct {
	IPHeader ipv4header.IPv4Header
	Payload  []byte
}

// TCPProtocol represents the TCP layer
type TCPProtocol struct {
	manager   *TCPManager
	ipHandler IPHandler
}

// NewTCPProtocol creates a new TCPProtocol instance
func NewTCPProtocol(ipHandler IPHandler, manager *TCPManager) *TCPProtocol {
	return &TCPProtocol{
		manager:   manager,
		ipHandler: ipHandler,
	}
}

func (tm *TCPManager) SetTCPProtocol(tcpProto *TCPProtocol) {
	tm.tcpProto = tcpProto
}

// HandleTCPPacket handles received TCP packets
func (tcpProto *TCPProtocol) HandleTCPPacket(ipHeader ipv4header.IPv4Header, tcpHeader *header.TCPFields, tcpPayload []byte) {
	// Find the corresponding socket
	socket := tcpProto.manager.FindSocket(ipHeader.Dst, tcpHeader.DstPort, ipHeader.Src, tcpHeader.SrcPort)
	if socket == nil {
		// Check for listening socket
		listenSocket := tcpProto.manager.FindListeningSocket(ipHeader.Dst, tcpHeader.DstPort)
		if listenSocket == nil {
			fmt.Println("No matching socket found")
			return
		}

		if tcpHeader.Flags&header.TCPFlagSyn != 0 {
			// Create a new socket for the connection
			newSocketID := tcpProto.manager.CreateConnectionSocket(
				ipHeader.Dst, tcpHeader.DstPort,
				ipHeader.Src, tcpHeader.SrcPort,
				StateSynReceived, tcpProto)

			newSocket := tcpProto.manager.sockets[newSocketID]
			newSocket.AckNum = tcpHeader.SeqNum + 1

			// Send SYN-ACK
			err := tcpProto.sendTCPPacketConnect(newSocket, header.TCPFlagSyn|header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send SYN-ACK: %v\n", err)
			}

			// Add new socket to acceptChan
			select {
			case listenSocket.acceptChan <- newSocket:
			default:
				fmt.Println("acceptChan is full, cannot accept new connection")
			}

			fmt.Printf("New connection on socket %d => created new socket %d\n", listenSocket.ID, newSocket.ID)
		}
		return
	}

	socket.mu.Lock()
	defer socket.mu.Unlock()

	// Handle based on current state
	switch socket.State {
	case StateSynSent:
		// fmt.Printf("8")
		if tcpHeader.Flags&(header.TCPFlagSyn|header.TCPFlagAck) == (header.TCPFlagSyn | header.TCPFlagAck) {
			// fmt.Printf("9")
			socket.AckNum = tcpHeader.SeqNum + 1
			socket.State = StateEstablished
			socket.SendWindowSize = tcpHeader.WindowSize
			// Send ACK
			err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send ACK: %v\n", err)
			}
			fmt.Printf("Connection established on socket %d\n", socket.ID)
			// fmt.Printf("10")
		} else {
			fmt.Printf("Unexpected packet flags during SYN-ACK handling on socket %d\n", socket.ID)
		}
	case StateSynReceived:
		// fmt.Printf("11")
		if tcpHeader.Flags&header.TCPFlagAck != 0 {
			// Received ACK, connection established
			socket.State = StateEstablished
			socket.AckNum = tcpHeader.SeqNum
			socket.SendWindowSize = tcpHeader.WindowSize // Update SendWindowSize
			fmt.Printf("Connection established on socket %d\n", socket.ID)
			// fmt.Printf("12")
		} else {
			fmt.Printf("Unexpected packet flags during SYN_RECEIVED state on socket %d\n", socket.ID)
		}
	case StateEstablished:
		if len(tcpPayload) > 0 {
			expectedSeqNum := socket.AckNum
			if tcpHeader.SeqNum == expectedSeqNum {
				// In-order segment
				socket.ReceiveBuffer = append(socket.ReceiveBuffer, tcpPayload...)
				socket.AckNum += uint32(len(tcpPayload))
				socket.RecvWindowSize -= uint16(len(tcpPayload))

				// Signal data availability
				select {
				case socket.dataAvailable <- struct{}{}:
				default:
				}

				// Process any buffered out-of-order segments
				socket.processEarlyArrivals()

				// Send ACK
				err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
				if err != nil {
					fmt.Printf("Failed to send ACK: %v\n", err)
				}
			} else if tcpHeader.SeqNum > expectedSeqNum {
				// Out-of-order segment
				segment := ReceivedSegment{
					seqNum: tcpHeader.SeqNum,
					data:   tcpPayload,
				}
				socket.earlyArrivalQueue = append(socket.earlyArrivalQueue, segment)

				// Send ACK for the last in-order segment
				err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
				if err != nil {
					fmt.Printf("Failed to send ACK: %v\n", err)
				}
			} else {
				// 处理重复的数据段
				fmt.Printf("Duplicate segment received, sending duplicate ACK\n")

				// 发送ACK，确认已接收的最后一个按序段
				err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
				if err != nil {
					fmt.Printf("Failed to send duplicate ACK: %v\n", err)
				}
			}
		}

		// Handle FIN
		if tcpHeader.Flags&header.TCPFlagFin != 0 {
			socket.State = StateCloseWait
			socket.AckNum = tcpHeader.SeqNum + 1
			err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send ACK for FIN: %v\n", err)
			}
			fmt.Printf("Received FIN, transitioning to CLOSE_WAIT on socket %d\n", socket.ID)
		}

		// Handle ACKs
		if tcpHeader.Flags&header.TCPFlagAck != 0 {
			if tcpHeader.AckNum > socket.Unacknowledged {
				socket.removeAcknowledgedSegments(tcpHeader.AckNum)
				socket.Unacknowledged = tcpHeader.AckNum

				// Update send window size
				socket.SendWindowSize = tcpHeader.WindowSize

				// Restart or stop retransmission timer
				if len(socket.retransmissionQueue) > 0 {
					socket.retransmissionTimer.Reset(socket.RTO)
				} else {
					if socket.retransmissionTimer != nil {
						socket.retransmissionTimer.Stop()
						socket.retransmissionTimer = nil
					}
				}

				// Notify send thread
				if len(socket.sendChan) == 0 {
					socket.sendChan <- true
				}

			}
			// 更新发送窗口大小
			socket.SendWindowSize = tcpHeader.WindowSize

			// 如果发送窗口大小非零，停止零窗口探测
			if socket.SendWindowSize > 0 && socket.zeroWindowProbing {
				close(socket.zeroWindowProbeDone)
				socket.zeroWindowProbeTicker.Stop()
				socket.zeroWindowProbing = false
			}

			// // Notify send thread
			// if len(socket.sendChan) == 0 {
			// 	socket.sendChan <- true
			// }
		}

		// fmt.Printf("HandleTCPPacket: Received packet with SeqNum=%d, AckNum=%d, Flags=%s, Payload=%s\n",
		// 	tcpHeader.SeqNum, tcpHeader.AckNum, TCPFlagsAsString(tcpHeader.Flags), string(tcpPayload))
	case StateFinWait1:
		if tcpHeader.Flags&header.TCPFlagAck != 0 {
			// 收到对 FIN 的 ACK，进入 FIN_WAIT_2 状态
			socket.State = StateFinWait2
			fmt.Printf("Transition to FIN_WAIT_2 on socket %d\n", socket.ID)
		}
		if tcpHeader.Flags&header.TCPFlagFin != 0 {
			// 收到对方的 FIN，发送 ACK，进入 TIME_WAIT 状态
			socket.AckNum = tcpHeader.SeqNum + 1
			err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send ACK for FIN: %v\n", err)
			}
			socket.State = StateTimeWait
			fmt.Printf("Transition to TIME_WAIT on socket %d\n", socket.ID)
			// 开始 TIME_WAIT 计时器，超时后关闭连接
			go func() {
				time.Sleep(2 * time.Minute)
				socket.mu.Lock()
				socket.State = StateClosed
				socket.mu.Unlock()
				tcpProto.manager.RemoveSocket(socket.ID)
				fmt.Printf("Socket %d closed after TIME_WAIT\n", socket.ID)
			}()
		}
	case StateFinWait2:
		if tcpHeader.Flags&header.TCPFlagFin != 0 {
			// 收到对方的 FIN，发送 ACK，进入 TIME_WAIT 状态
			socket.AckNum = tcpHeader.SeqNum + 1
			err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send ACK for FIN: %v\n", err)
			}
			socket.State = StateTimeWait
			fmt.Printf("Transition to TIME_WAIT on socket %d\n", socket.ID)
			// 开始 TIME_WAIT 计时器
			go func() {
				time.Sleep(2 * time.Minute)
				socket.mu.Lock()
				socket.State = StateClosed
				socket.mu.Unlock()
				tcpProto.manager.RemoveSocket(socket.ID)
				fmt.Printf("Socket %d closed after TIME_WAIT\n", socket.ID)
			}()
		}
	case StateCloseWait:
		// 应等待应用程序调用 VClose，发送 FIN，进入 LAST_ACK 状态
		fmt.Printf("In CLOSE_WAIT state on socket %d\n", socket.ID)
	case StateLastAck:
		if tcpHeader.Flags&header.TCPFlagAck != 0 && tcpHeader.AckNum == socket.NextSeqNum {
			// 收到对 FIN 的 ACK，关闭连接
			socket.State = StateClosed
			tcpProto.manager.RemoveSocket(socket.ID)
			fmt.Printf("Connection closed on socket %d\n", socket.ID)
		}
	default:
		fmt.Printf("Unhandled state %s on socket %d\n", socket.State, socket.ID)
	}
}
