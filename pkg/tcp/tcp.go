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
			err := tcpProto.sendTCPPacket(newSocket, header.TCPFlagSyn|header.TCPFlagAck, nil)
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
		if tcpHeader.Flags&(header.TCPFlagSyn|header.TCPFlagAck) == (header.TCPFlagSyn | header.TCPFlagAck) {
			fmt.Printf("Received SYN+ACK on socket %d\n", socket.ID)
			socket.AckNum = tcpHeader.SeqNum + 1
			socket.ExpectedSeqNum = tcpHeader.SeqNum + 1
			socket.State = StateEstablished
			socket.SendWindowSize = tcpHeader.WindowSize

			// **Update Unacknowledged and Remove Acknowledged Segments**
			if tcpHeader.AckNum > socket.Unacknowledged {
				socket.Unacknowledged = tcpHeader.AckNum

				// Remove acknowledged segments and update RTT estimation
				var newQueue []Segment
				for _, seg := range socket.RetransmissionQueue {
					segEnd := seg.SeqNum + uint32(len(seg.Payload))
					if seg.Flags&header.TCPFlagSyn != 0 || seg.Flags&header.TCPFlagFin != 0 {
						segEnd++
					}
					if segEnd <= tcpHeader.AckNum {
						// Segment has been acknowledged
						sentTime, ok := socket.RTTMeasureTime[seg.SeqNum]
						if ok {
							RTTMeasured := time.Since(sentTime)
							// Update SRTT and RTO using RFC 6298
							if socket.SRTT == 0 {
								socket.SRTT = RTTMeasured
								socket.RTTVar = RTTMeasured / 2
							} else {
								socket.RTTVar = time.Duration((1-socket.beta)*float64(socket.RTTVar) + socket.beta*float64(absDuration(socket.SRTT-RTTMeasured)))
								socket.SRTT = time.Duration((1-socket.alpha)*float64(socket.SRTT) + socket.alpha*float64(RTTMeasured))
							}
							// Update RTO
							socket.RTO = socket.SRTT + maxDuration(socket.RTOMin, 4*socket.RTTVar)
							if socket.RTO < socket.RTOMin {
								socket.RTO = socket.RTOMin
							} else if socket.RTO > socket.RTOMax {
								socket.RTO = socket.RTOMax
							}
							fmt.Printf("Updated SRTT to %v, RTO to %v\n", socket.SRTT, socket.RTO)
						}
						// Remove from RTTMeasureTime
						delete(socket.RTTMeasureTime, seg.SeqNum)
					} else {
						// Segment not yet acknowledged; keep it in the queue
						newQueue = append(newQueue, seg)
					}
				}
				socket.RetransmissionQueue = newQueue

				// Reset RTO timer
				if socket.rtoTimer != nil {
					socket.rtoTimer.Stop()
				}
				if len(socket.RetransmissionQueue) > 0 {
					socket.startRTO()
				} else {
					socket.RTOActive = false
				}
			}

			// Send ACK
			err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send ACK: %v\n", err)
			} else {
				fmt.Printf("Sent ACK in response to SYN+ACK on socket %d\n", socket.ID)
			}
			fmt.Printf("Connection established on socket %d\n", socket.ID)
		} else {
			fmt.Printf("Unexpected packet flags during SYN-ACK handling on socket %d\n", socket.ID)
		}

	case StateSynReceived:
		if tcpHeader.Flags&header.TCPFlagAck != 0 {
			fmt.Printf("Received ACK for SYN+ACK on socket %d\n", socket.ID)
			socket.AckNum = tcpHeader.SeqNum
			socket.ExpectedSeqNum = tcpHeader.SeqNum // Update ExpectedSeqNum if necessary
			socket.State = StateEstablished
			socket.SendWindowSize = tcpHeader.WindowSize // Update SendWindowSize

			// **Update Unacknowledged and Remove Acknowledged Segments**
			if tcpHeader.AckNum > socket.Unacknowledged {
				socket.Unacknowledged = tcpHeader.AckNum

				// Remove acknowledged segments and update RTT estimation
				var newQueue []Segment
				for _, seg := range socket.RetransmissionQueue {
					segEnd := seg.SeqNum + uint32(len(seg.Payload))
					if seg.Flags&header.TCPFlagSyn != 0 || seg.Flags&header.TCPFlagFin != 0 {
						segEnd++
					}
					if segEnd <= tcpHeader.AckNum {
						// Segment has been acknowledged
						sentTime, ok := socket.RTTMeasureTime[seg.SeqNum]
						if ok {
							RTTMeasured := time.Since(sentTime)
							// Update SRTT and RTO using RFC 6298
							if socket.SRTT == 0 {
								socket.SRTT = RTTMeasured
								socket.RTTVar = RTTMeasured / 2
							} else {
								socket.RTTVar = time.Duration((1-socket.beta)*float64(socket.RTTVar) + socket.beta*float64(absDuration(socket.SRTT-RTTMeasured)))
								socket.SRTT = time.Duration((1-socket.alpha)*float64(socket.SRTT) + socket.alpha*float64(RTTMeasured))
							}
							// Update RTO
							socket.RTO = socket.SRTT + maxDuration(socket.RTOMin, 4*socket.RTTVar)
							if socket.RTO < socket.RTOMin {
								socket.RTO = socket.RTOMin
							} else if socket.RTO > socket.RTOMax {
								socket.RTO = socket.RTOMax
							}
							fmt.Printf("Updated SRTT to %v, RTO to %v\n", socket.SRTT, socket.RTO)
						}
						// Remove from RTTMeasureTime
						delete(socket.RTTMeasureTime, seg.SeqNum)
					} else {
						// Segment not yet acknowledged; keep it in the queue
						newQueue = append(newQueue, seg)
					}
				}
				socket.RetransmissionQueue = newQueue

				// Reset RTO timer
				if socket.rtoTimer != nil {
					socket.rtoTimer.Stop()
				}
				if len(socket.RetransmissionQueue) > 0 {
					socket.startRTO()
				} else {
					socket.RTOActive = false
				}
			}

			fmt.Printf("Connection established on socket %d\n", socket.ID)
		} else {
			fmt.Printf("Unexpected packet flags during SYN_RECEIVED state on socket %d\n", socket.ID)
		}

	case StateEstablished:
		if len(tcpPayload) > 0 {
			if tcpHeader.SeqNum == socket.ExpectedSeqNum {
				// 正常顺序的段
				socket.ReceiveBuffer = append(socket.ReceiveBuffer, tcpPayload...)
				socket.ExpectedSeqNum += uint32(len(tcpPayload))
				socket.RecvWindowSize -= uint16(len(tcpPayload))

				// 检查乱序队列中是否有下一个期望的段
				for {
					payload, ok := socket.OutOfOrderSegments[socket.ExpectedSeqNum]
					if ok {
						socket.ReceiveBuffer = append(socket.ReceiveBuffer, payload...)
						socket.ExpectedSeqNum += uint32(len(payload))
						socket.RecvWindowSize -= uint16(len(payload))
						delete(socket.OutOfOrderSegments, socket.ExpectedSeqNum)
					} else {
						break
					}
				}

				// 通知数据可用
				select {
				case socket.dataAvailable <- struct{}{}:
				default:
				}
			} else if tcpHeader.SeqNum > socket.ExpectedSeqNum {
				// 乱序段，存储到乱序队列
				socket.OutOfOrderSegments[tcpHeader.SeqNum] = tcpPayload
				fmt.Printf("Received out-of-order segment SeqNum=%d, ExpectedSeqNum=%d\n", tcpHeader.SeqNum, socket.ExpectedSeqNum)
			} else {
				// 重复或旧的段，忽略
				fmt.Printf("Received duplicate or old segment SeqNum=%d, ExpectedSeqNum=%d\n", tcpHeader.SeqNum, socket.ExpectedSeqNum)
			}

			// 发送 ACK，确认到目前为止收到的所有数据
			socket.AckNum = socket.ExpectedSeqNum
			err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send ACK: %v\n", err)
			}
			fmt.Printf("Received data: %s\n", string(tcpPayload))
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
				// 更新 Unacknowledged
				socket.Unacknowledged = tcpHeader.AckNum

				// 移除已确认的段并更新 RTT 估计
				var newQueue []Segment
				for _, seg := range socket.RetransmissionQueue {
					segEnd := seg.SeqNum + uint32(len(seg.Payload))
					if seg.Flags&header.TCPFlagSyn != 0 || seg.Flags&header.TCPFlagFin != 0 {
						segEnd++
					}
					if segEnd <= tcpHeader.AckNum {
						// 段已被确认，计算 RTT
						sentTime, ok := socket.RTTMeasureTime[seg.SeqNum]
						if ok {
							RTTMeasured := time.Since(sentTime)
							// 更新 SRTT 和 RTTVar，使用 RFC6298 算法
							if socket.SRTT == 0 {
								socket.SRTT = RTTMeasured
								socket.RTTVar = RTTMeasured / 2
							} else {
								socket.RTTVar = time.Duration((1-socket.beta)*float64(socket.RTTVar) + socket.beta*float64(absDuration(socket.SRTT-RTTMeasured)))
								socket.SRTT = time.Duration((1-socket.alpha)*float64(socket.SRTT) + socket.alpha*float64(RTTMeasured))
							}
							// 更新 RTO
							socket.RTO = socket.SRTT + maxDuration(socket.RTOMin, 4*socket.RTTVar)
							if socket.RTO < socket.RTOMin {
								socket.RTO = socket.RTOMin
							} else if socket.RTO > socket.RTOMax {
								socket.RTO = socket.RTOMax
							}
							fmt.Printf("Updated SRTT to %v, RTO to %v\n", socket.SRTT, socket.RTO)
						}
						// 从 RTTMeasureTime 中移除
						delete(socket.RTTMeasureTime, seg.SeqNum)
					} else {
						// 段尚未被确认，保留在队列中
						newQueue = append(newQueue, seg)
					}
				}
				socket.RetransmissionQueue = newQueue

				// 重置 RTO 计时器
				if socket.rtoTimer != nil {
					socket.rtoTimer.Stop()
				}
				if len(socket.RetransmissionQueue) > 0 {
					// 按照新的 RTO 重启计时器
					socket.startRTO()
				} else {
					socket.RTOActive = false
				}

				// 通知发送线程可能可以发送更多数据
				if len(socket.sendChan) == 0 {
					socket.sendChan <- true
				}
			}

			if tcpHeader.Flags&header.TCPFlagAck != 0 {
				// 更新发送窗口大小
				socket.SendWindowSize = tcpHeader.WindowSize

				// 如果发送窗口大小非零，停止零窗口探测
				if socket.SendWindowSize > 0 && socket.zeroWindowProbing {
					close(socket.zeroWindowProbeDone)
					socket.zeroWindowProbeTicker.Stop()
					socket.zeroWindowProbing = false
				}

				// 通知发送线程可能可以发送更多数据
				if len(socket.sendChan) == 0 {
					socket.sendChan <- true
				}
			}
		}

		fmt.Printf("HandleTCPPacket: Received packet with SeqNum=%d, AckNum=%d, Flags=%s, Payload=%s\n",
			tcpHeader.SeqNum, tcpHeader.AckNum, TCPFlagsAsString(tcpHeader.Flags), string(tcpPayload))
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
				time.Sleep(2 * 60) // MSL 为最大报文段生存时间，通常为 30 秒或 60 秒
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
				time.Sleep(2 * 60)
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
