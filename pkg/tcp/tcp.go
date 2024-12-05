package tcp

import (
	"fmt"
	"net/netip"
	"time"

	ipv4header "github.com/brown-csci1680/iptcp-headers"
	"github.com/google/netstack/tcpip/header"
)

// IPHandler defines the interface for handling IP packets.
type IPHandler interface {
	SendIPPacket(destIP netip.Addr, protocolNumber uint8, payload []byte) error
	GetLocalIP() netip.Addr
	ReceivePacket(remoteAddr netip.Addr, protocolNumber uint8, data []byte)
}

// IPPacket represents an IP packet with header and payload.
type IPPacket struct {
	IPHeader ipv4header.IPv4Header
	Payload  []byte
}

// TCPProtocol represents the TCP layer.
type TCPProtocol struct {
	manager   *TCPManager
	ipHandler IPHandler
}

// NewTCPProtocol creates a new TCPProtocol instance.
func NewTCPProtocol(ipHandler IPHandler, manager *TCPManager) *TCPProtocol {
	return &TCPProtocol{
		manager:   manager,
		ipHandler: ipHandler,
	}
}

// SetTCPProtocol sets the TCPProtocol for the TCPManager.
func (tm *TCPManager) SetTCPProtocol(tcpProto *TCPProtocol) {
	tm.tcpProto = tcpProto
}

// HandleTCPPacket handles received TCP packets.
func (tcpProto *TCPProtocol) HandleTCPPacket(ipHeader ipv4header.IPv4Header, tcpHeader *header.TCPFields, tcpPayload []byte) {
	// Find the corresponding socket based on destination and source addresses and ports.
	socket := tcpProto.manager.FindSocket(ipHeader.Dst, tcpHeader.DstPort, ipHeader.Src, tcpHeader.SrcPort)
	if socket == nil {
		// Check for a listening socket if no matching socket is found.
		listenSocket := tcpProto.manager.FindListeningSocket(ipHeader.Dst, tcpHeader.DstPort)
		if listenSocket == nil {
			fmt.Println("No matching socket found")
			return
		}

		if tcpHeader.Flags&header.TCPFlagSyn != 0 {
			// Create a new socket for the incoming connection.
			newSocketID := tcpProto.manager.CreateConnectionSocket(
				ipHeader.Dst, tcpHeader.DstPort,
				ipHeader.Src, tcpHeader.SrcPort,
				StateSynReceived, tcpProto)

			newSocket := tcpProto.manager.sockets[newSocketID]
			newSocket.AckNum = tcpHeader.SeqNum + 1

			// Send SYN-ACK to acknowledge the connection request.
			err := tcpProto.sendTCPPacketConnect(newSocket, header.TCPFlagSyn|header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send SYN-ACK: %v\n", err)
			}

			// Add the new socket to the accept channel of the listening socket.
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

	// Handle the packet based on the current state of the socket.
	switch socket.State {
	case StateSynSent:
		if tcpHeader.Flags&(header.TCPFlagSyn|header.TCPFlagAck) == (header.TCPFlagSyn | header.TCPFlagAck) {
			// Update acknowledgment number and transition to Established state.
			socket.AckNum = tcpHeader.SeqNum + 1
			socket.State = StateEstablished
			socket.SendWindowSize = tcpHeader.WindowSize
			// Send ACK to finalize the connection establishment.
			err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send ACK: %v\n", err)
			}
			fmt.Printf("Connection established on socket %d\n", socket.ID)
		} else {
			fmt.Printf("Unexpected packet flags during SYN-ACK handling on socket %d\n", socket.ID)
		}
	case StateSynReceived:
		if tcpHeader.Flags&header.TCPFlagAck != 0 {
			// Received ACK, transition to Established state.
			socket.State = StateEstablished
			socket.AckNum = tcpHeader.SeqNum
			socket.SendWindowSize = tcpHeader.WindowSize // Update SendWindowSize
			fmt.Printf("Connection established on socket %d\n", socket.ID)
		} else {
			fmt.Printf("Unexpected packet flags during SYN_RECEIVED state on socket %d\n", socket.ID)
		}
	case StateEstablished:
		if len(tcpPayload) > 0 {
			expectedSeqNum := socket.AckNum
			if tcpHeader.SeqNum == expectedSeqNum {
				// In-order segment received.
				socket.ReceiveBuffer = append(socket.ReceiveBuffer, tcpPayload...)
				socket.AckNum += uint32(len(tcpPayload))
				socket.RecvWindowSize -= uint16(len(tcpPayload))

				// Signal data availability to the application.
				select {
				case socket.dataAvailable <- struct{}{}:
				default:
				}

				// Process any buffered out-of-order segments.
				socket.processEarlyArrivals()

				// Send ACK to acknowledge received data.
				err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
				if err != nil {
					fmt.Printf("Failed to send ACK: %v\n", err)
				}
			} else if tcpHeader.SeqNum > expectedSeqNum {
				// Out-of-order segment received.
				segment := ReceivedSegment{
					seqNum: tcpHeader.SeqNum,
					data:   tcpPayload,
				}
				socket.earlyArrivalQueue = append(socket.earlyArrivalQueue, segment)

				// Send ACK for the last in-order segment.
				err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
				if err != nil {
					fmt.Printf("Failed to send ACK: %v\n", err)
				}
			} else {
				// Handle duplicate data segment.
				fmt.Printf("Duplicate segment received, sending duplicate ACK\n")

				// Send ACK to confirm the last in-order segment received.
				err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
				if err != nil {
					fmt.Printf("Failed to send duplicate ACK: %v\n", err)
				}
			}
		}

		// Handle FIN flag for connection termination.
		if tcpHeader.Flags&header.TCPFlagFin != 0 {
			fmt.Printf("HandleTCPPacket: Received FIN on socket %d, current state: %s\n", socket.ID, socket.State)
			socket.State = StateCloseWait
			fmt.Printf("HandleTCPPacket: State updated to CLOSE_WAIT on socket %d\n", socket.ID)
			socket.AckNum = tcpHeader.SeqNum + 1
			// Send ACK for FIN.
			err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send ACK for FIN: %v\n", err)
			}
			fmt.Printf("HandleTCPPacket: tcpHeader.State = %s\n", socket.State)
			// Signal data availability to unblock VRead
			select {
			case socket.dataAvailable <- struct{}{}:
			default:
			}
		}

		// Handle ACK flags.
		if tcpHeader.Flags&header.TCPFlagAck != 0 {
			if tcpHeader.AckNum > socket.Unacknowledged {
				// Remove acknowledged segments from the retransmission queue.
				socket.removeAcknowledgedSegments(tcpHeader.AckNum)
				socket.Unacknowledged = tcpHeader.AckNum

				// Update the send window size based on the received window.
				socket.SendWindowSize = tcpHeader.WindowSize

				// Restart or stop the retransmission timer based on the queue state.
				if len(socket.retransmissionQueue) > 0 {
					socket.retransmissionTimer.Reset(socket.RTO)
				} else {
					if socket.retransmissionTimer != nil {
						socket.retransmissionTimer.Stop()
						socket.retransmissionTimer = nil
					}
				}

				// Notify the send thread that it can send more data.
				if len(socket.sendChan) == 0 {
					socket.sendChan <- true
				}
			}
			// Update the send window size with the new value.
			socket.SendWindowSize = tcpHeader.WindowSize

			// If the send window size is non-zero, stop zero window probing.
			if socket.SendWindowSize > 0 && socket.zeroWindowProbing {
				close(socket.zeroWindowProbeDone)
				socket.zeroWindowProbeTicker.Stop()
				socket.zeroWindowProbing = false
			}
		}
	case StateFinWait1:
		if tcpHeader.Flags&header.TCPFlagAck != 0 {
			// Received ACK for FIN, transition to FIN_WAIT_2 state.
			socket.State = StateFinWait2
			fmt.Printf("Transition to FIN_WAIT_2 on socket %d\n", socket.ID)
		}
	case StateFinWait2:
		if tcpHeader.Flags&header.TCPFlagFin != 0 {
			// Received FIN from the other side, send ACK, transition to TIME_WAIT.
			socket.AckNum = tcpHeader.SeqNum + 1
			err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send ACK for FIN: %v\n", err)
			}
			socket.State = StateTimeWait
			fmt.Printf("Transition to TIME_WAIT on socket %d\n", socket.ID)
			// Start the TIME_WAIT timer to ensure all packets are processed before closing.
			go func() {
				time.Sleep(5 * time.Second)
				socket.mu.Lock()
				socket.State = StateClosed
				socket.mu.Unlock()
				fmt.Printf("Socket %d closed after TIME_WAIT\n", socket.ID)

				socket.manager.RemoveSocketByID(socket.ID)
			}()
		}
	case StateCloseWait:
		fmt.Printf("In CLOSE_WAIT state on socket %d\n", socket.ID)
	case StateLastAck:
		if tcpHeader.Flags&header.TCPFlagAck != 0 && tcpHeader.AckNum == socket.NextSeqNum {
			// Received ACK for FIN, close the connection.
			socket.State = StateClosed
			fmt.Printf("Connection closed on socket %d\n", socket.ID)
			// 从 sockets 映射中移除套接字
			socket.manager.RemoveSocketByID(socket.ID)
		}
	default:
		fmt.Printf("Unhandled state %s on socket %d\n", socket.State, socket.ID)
	}
}
