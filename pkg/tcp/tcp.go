package tcp

import (
	"fmt"
	"net/netip"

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
			socket.AckNum = tcpHeader.SeqNum + 1
			socket.State = StateEstablished
			socket.SendWindowSize = tcpHeader.WindowSize
			// Send ACK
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
			// Received ACK, connection established
			socket.State = StateEstablished
			socket.AckNum = tcpHeader.SeqNum
			socket.SendWindowSize = tcpHeader.WindowSize // Update SendWindowSize
			fmt.Printf("Connection established on socket %d\n", socket.ID)
		} else {
			fmt.Printf("Unexpected packet flags during SYN_RECEIVED state on socket %d\n", socket.ID)
		}
	case StateEstablished:
		if len(tcpPayload) > 0 {
			// Append data to receive buffer
			socket.ReceiveBuffer = append(socket.ReceiveBuffer, tcpPayload...)
			fmt.Printf("HandleTCPPacket: Appended data to ReceiveBuffer, current buffer: %s\n", string(socket.ReceiveBuffer))

			// Signal data availability
			select {
			case socket.dataAvailable <- struct{}{}:
				fmt.Println("HandleTCPPacket: Signaled dataAvailable channel.")
			default:
				fmt.Println("HandleTCPPacket: dataAvailable channel is already full.")
			}
			// Send ACK
			socket.AckNum = tcpHeader.SeqNum + uint32(len(tcpPayload))
			err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send ACK: %v\n", err)
			}
			fmt.Printf("Received data: %s\n", string(tcpPayload))
		}
		// Handle FIN
		if tcpHeader.Flags&header.TCPFlagFin != 0 {
			socket.State = StateClosed
			socket.AckNum = tcpHeader.SeqNum + 1
			err := tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
			if err != nil {
				fmt.Printf("Failed to send ACK for FIN: %v\n", err)
			}
			fmt.Printf("Connection closed on socket %d\n", socket.ID)
		}

		// Handle ACKs
		if tcpHeader.Flags&header.TCPFlagAck != 0 {
			if tcpHeader.AckNum > socket.Unacknowledged {
				socket.Unacknowledged = tcpHeader.AckNum
				// Update SendWindowSize based on the receiver's advertised window
				socket.SendWindowSize = tcpHeader.WindowSize

				// If there's more data to send, signal SendThread
				socket.mu.Unlock()
				select {
				case socket.sendChan <- true:
				default:
					// Do nothing if the channel is already full
				}
				socket.mu.Lock()
			}
		}
		fmt.Printf("HandleTCPPacket: Received packet with SeqNum=%d, AckNum=%d, Flags=%s, Payload=%s\n",
			tcpHeader.SeqNum, tcpHeader.AckNum, TCPFlagsAsString(tcpHeader.Flags), string(tcpPayload))
	default:
		fmt.Printf("Unhandled state %s on socket %d\n", socket.State, socket.ID)
	}
}
