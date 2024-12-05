package tcp

import (
	"fmt"
	"io"
	"math/rand"
	"net/netip"
	"sync"
	"time"

	"github.com/google/netstack/tcpip/header"
)

// SocketState represents the state of a TCP connection.
type SocketState string

const (
	StateClosed      SocketState = "CLOSED"
	StateListen      SocketState = "LISTEN"
	StateSynSent     SocketState = "SYN_SENT"
	StateSynReceived SocketState = "SYN_RECEIVED"
	StateEstablished SocketState = "ESTABLISHED"

	StateFinWait1  SocketState = "FIN_WAIT_1"
	StateFinWait2  SocketState = "FIN_WAIT_2"
	StateClosing   SocketState = "CLOSING"
	StateTimeWait  SocketState = "TIME_WAIT"
	StateCloseWait SocketState = "CLOSE_WAIT"
	StateLastAck   SocketState = "LAST_ACK"
)

// TCPSocket represents a TCP socket.
type TCPSocket struct {
	manager               *TCPManager     // Reference to the socket manager.
	tcpProto              *TCPProtocol    // Reference to the TCP protocol handler.
	ID                    int             // Unique identifier for the socket.
	LocalIP               netip.Addr      // Local IP address.
	LocalPort             uint16          // Local port number.
	RemoteIP              netip.Addr      // Remote IP address.
	RemotePort            uint16          // Remote port number.
	State                 SocketState     // Current state of the socket.
	AckNum                uint32          // Acknowledgment number.
	SendBuffer            []byte          // Buffer for data to be sent.
	ReceiveBuffer         []byte          // Buffer for data received.
	SendWindowSize        uint16          // Size of the send window.
	RecvWindowSize        uint16          // Size of the receive window.
	NextSeqNum            uint32          // Next sequence number for sending data.
	Unacknowledged        uint32          // Oldest unacknowledged sequence number.
	mu                    sync.Mutex      // Mutex to protect socket state.
	sendChan              chan bool       // Channel to signal the send thread.
	acceptChan            chan *TCPSocket // Channel to signal a new connection.
	dataAvailable         chan struct{}   // Channel to signal data availability.
	spaceAvailable        chan struct{}   // Channel to signal space availability in the send buffer.
	zeroWindowProbing     bool            // Indicates if zero window probing is active.
	zeroWindowProbeTicker *time.Ticker    // Ticker for zero window probing.
	zeroWindowProbeDone   chan struct{}   // Channel to signal the end of zero window probing.

	retransmissionQueue []RetransmissionSegment // Queue of segments pending retransmission.
	earlyArrivalQueue   []ReceivedSegment       // Queue of segments that have arrived out of order.
	estimatedRTT        time.Duration           // Estimated round-trip time.
	devRTT              time.Duration           // Deviation of the RTT.
	RTO                 time.Duration           // Retransmission timeout.
	retransmissionTimer *time.Timer             // Timer for retransmissions.
}

// TCPManager manages all TCP sockets.
type TCPManager struct {
	sockets   map[int]*TCPSocket // Map of socket ID to TCPSocket.
	nextID    int                // Next available socket ID.
	mu        sync.Mutex         // Mutex to protect the manager's state.
	tcpProto  *TCPProtocol       // Reference to the TCP protocol handler.
	portInUse map[uint16]bool    // Map to track ports currently in use.
}

// NewTCPManager creates a new TCPManager instance.
func NewTCPManager() *TCPManager {
	return &TCPManager{
		sockets:   make(map[int]*TCPSocket),
		portInUse: make(map[uint16]bool), // Initialize port tracker.
		nextID:    0,
	}
}

// VTCPConn represents a virtual TCP connection.
type VTCPConn struct {
	socket *TCPSocket // Reference to the underlying TCPSocket.
}

// VTCPListener represents a virtual TCP listener.
type VTCPListener struct {
	socket *TCPSocket // Reference to the underlying TCPSocket.
}

// LocalAddr returns the local network address of the connection.
func (conn *VTCPConn) LocalAddr() netip.AddrPort {
	return netip.AddrPortFrom(conn.socket.LocalIP, conn.socket.LocalPort)
}

// LocalAddr returns the local network address of the listener.
func (listener *VTCPListener) LocalAddr() netip.AddrPort {
	return netip.AddrPortFrom(listener.socket.LocalIP, listener.socket.LocalPort)
}

// RemoteAddr returns the remote network address of the connection.
func (conn *VTCPConn) RemoteAddr() netip.AddrPort {
	return netip.AddrPortFrom(conn.socket.RemoteIP, conn.socket.RemotePort)
}

// State returns the current state of the connection.
func (conn *VTCPConn) State() SocketState {
	return conn.socket.State
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

/*
VListen
func VListen(port uint16) (*VTCPListener, error)

VListen creates a new listening socket bound to the specified port. After binding, this socket moves into the LISTEN state—this is known as “passive open” in the RFC.

VListen returns a TCPListener on success. On failure, it returns an error describing the failure.
*/
func (tcpProto *TCPProtocol) VListen(port uint16) (*VTCPListener, error) {
	localIP := tcpProto.ipHandler.GetLocalIP()
	if tcpProto.manager.FindListeningSocket(localIP, port) != nil {
		return nil, fmt.Errorf("port %d is already in use", port)
	}

	socketID := tcpProto.manager.CreateListenSocket(localIP, port)
	socket := tcpProto.manager.sockets[socketID]
	fmt.Printf("Listening on IP %s and port %d, socket ID %d\n", localIP, port, socketID)

	return &VTCPListener{socket: socket}, nil
}

// CreateListenSocket creates a listening socket.
func (tm *TCPManager) CreateListenSocket(localIP netip.Addr, localPort uint16) int {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	socket := &TCPSocket{
		ID:             tm.nextID,
		LocalIP:        localIP,
		LocalPort:      localPort,
		State:          StateListen, // Set initial state to LISTEN.
		sendChan:       make(chan bool, 1),
		acceptChan:     make(chan *TCPSocket, 1), // Initialize acceptChan for new connections.
		dataAvailable:  make(chan struct{}, 1),
		spaceAvailable: make(chan struct{}, 1), // Initialize spaceAvailable channel.
	}
	socket.manager = tm
	tm.sockets[tm.nextID] = socket
	tm.nextID++
	return socket.ID
}

// FindListeningSocket finds a listening socket based on local IP and port.
func (tm *TCPManager) FindListeningSocket(localIP netip.Addr, localPort uint16) *TCPSocket {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	for _, s := range tm.sockets {
		if s.LocalIP == localIP && s.LocalPort == localPort && s.State == StateListen {
			return s
		}
	}
	return nil
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

/*
VAccept
Example:

func (*VTCPListener) VAccept() (*VTCPConn, error)

VAccept waits for new TCP connections on the given listening socket. If no new clients have connected, this function MUST block until a new connection occurs.

When a new client connects, VAccept returns a new normal-type socket to represent the new connection. In our example, it returns a new VTCPConn struct for this socket.

On failure, this method should return nil for the socket and a non-nil error value describing the failure.
*/
func (listener *VTCPListener) VAccept() (*VTCPConn, error) {
	newConn, ok := <-listener.socket.acceptChan
	if !ok {
		return nil, fmt.Errorf("listener is closed")
	}
	return &VTCPConn{socket: newConn}, nil
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

/*
VClose (for listen sockets)
func (*VTCPListener) VClose() error

Closes this listening socket, removing it from the socket table. No new connection may be made on this socket. Any pending requests to create new connections should be deleted.

This method should return an error if the close process fails (e.g., if the socket is already closed).
*/
func (listener *VTCPListener) VClose() error {
	listener.socket.mu.Lock()
	defer listener.socket.mu.Unlock()

	if listener.socket.State != StateListen {
		return fmt.Errorf("socket is not in LISTEN state, cannot close")
	}

	listener.socket.State = StateClosed
	close(listener.socket.acceptChan) // Close the accept channel to stop accepting new connections.

	// Remove the socket from the manager.
	tm := listener.socket.manager
	tm.RemoveSocket(listener.socket.ID)

	fmt.Printf("Closed listening socket on IP %s and port %d, socket ID %d\n", listener.socket.LocalIP, listener.socket.LocalPort, listener.socket.ID)
	return nil
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

/*
VConnect
func VConnect(addr netip.Addr, port int16) (VTCPConn, error)

This function creates a new socket that connects to the specified virtual IP address and port—this corresponds to an “active OPEN” in the RFC. VConnect MUST block until the connection is established, or an error occurs.

# Notes

How to choose a source port when connecting?

	We recommend picking a random, unused, high-numbered TCP port (e.g., 20000 or higher), similar to a real TCP stack.
	Starting with a random number will also ensure that Wireshark can analyze your TCP connections properly.

If the destination fails to respond to your initial connection attempt,

	you should retransmit your SYN until a maximum number of retries is reached.
	A good metric is to retry after 3 retransmitted SYNs fail to be ACKed.
	To implement this, you may use a constant multi-second timeout, e.g., 3 seconds. Alternatively, you can start with 2 seconds and double the time with each SYN you retransmit.
*/
func (tm *TCPManager) allocatePort() (uint16, error) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	for attempts := 0; attempts < 1000; attempts++ {
		port := uint16(rand.Intn(45535) + 20000) // Choose a random port between 20000 and 65535.
		if !tm.portInUse[port] {
			tm.portInUse[port] = true
			return port, nil
		}
	}
	return 0, fmt.Errorf("could not allocate a free port")
}

// VConnect initiates a connection to a remote address and port.
func (tcpProto *TCPProtocol) VConnect(remoteIP netip.Addr, remotePort uint16) (*VTCPConn, error) {
	// Allocate local port.
	localIP := tcpProto.ipHandler.GetLocalIP()
	localPort, err := tcpProto.manager.allocatePort()
	if err != nil {
		return nil, err
	}
	// Create socket with StateSynSent.
	socketID := tcpProto.manager.CreateConnectionSocket(localIP, localPort, remoteIP, remotePort, StateSynSent, tcpProto)

	socket := tcpProto.manager.sockets[socketID]

	// Send SYN to initiate connection.
	err = tcpProto.sendTCPPacketConnect(socket, header.TCPFlagSyn, nil)
	if err != nil {
		return nil, err
	}

	// Wait for the connection to be established with a retry mechanism.
	retries := 3
	timeout := time.Second * 2
	for retries > 0 {
		for i := 0; i < int(timeout/time.Millisecond/100); i++ { // Wait in steps of 100ms.
			socket.mu.Lock()
			if socket.State == StateEstablished {
				socket.mu.Unlock()
				return &VTCPConn{socket: socket}, nil
			}
			socket.mu.Unlock()
			time.Sleep(100 * time.Millisecond)
		}
		fmt.Printf("Retrying SYN for socket ID %d\n", socket.ID)
		err = tcpProto.sendTCPPacket(socket, header.TCPFlagSyn, nil)
		if err != nil {
			return nil, err
		}
		retries--
		timeout *= 2 // Exponential backoff.
	}

	return &VTCPConn{socket: socket}, nil
}

// CreateConnectionSocket creates a connection socket with the specified initial state.
func (tm *TCPManager) CreateConnectionSocket(localIP netip.Addr, localPort uint16,
	remoteIP netip.Addr, remotePort uint16, initialState SocketState, tcpProto *TCPProtocol) int {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	initialSeqNum := rand.Uint32()
	socket := &TCPSocket{
		ID:             tm.nextID,
		LocalIP:        localIP,
		LocalPort:      localPort,
		RemoteIP:       remoteIP,
		RemotePort:     remotePort,
		State:          initialState, // Set initial state based on connection type.
		SendBuffer:     make([]byte, 0),
		ReceiveBuffer:  make([]byte, 0),
		sendChan:       make(chan bool, 1),     // Initialize send channel.
		dataAvailable:  make(chan struct{}, 1), // Initialize data available channel.
		tcpProto:       tcpProto,               // Reference to TCPProtocol.
		RecvWindowSize: 65535,                  // Initialize receive window size.
		SendWindowSize: 65535,                  // Initialize send window size to maximum.
		NextSeqNum:     initialSeqNum,          // Set initial sequence number.
		Unacknowledged: initialSeqNum,          // Set initial unacknowledged sequence number.
		AckNum:         0,                      // Will be set upon receiving data.
		spaceAvailable: make(chan struct{}, 1), // Initialize space available channel.
	}

	socket.RTO = RTO_min
	socket.estimatedRTT = 0
	socket.devRTT = 0

	socket.manager = tm
	tm.sockets[tm.nextID] = socket
	tm.portInUse[localPort] = true
	tm.nextID++
	go socket.SendThread() // Start the send thread.
	return socket.ID
}

// SendThread is responsible for sending data from the send buffer.
func (socket *TCPSocket) SendThread() {
	for {
		<-socket.sendChan // Wait for a signal to send data.
		for {
			socket.mu.Lock()
			if len(socket.SendBuffer) == 0 || socket.State != StateEstablished {
				socket.mu.Unlock()
				break
			}

			// Calculate the available window for sending data.
			availableWindow := int32(socket.SendWindowSize) - int32(socket.NextSeqNum-socket.Unacknowledged)
			if availableWindow <= 0 {
				// No available window, start zero window probing.
				if !socket.zeroWindowProbing {
					socket.zeroWindowProbing = true
					socket.zeroWindowProbeDone = make(chan struct{})
					socket.zeroWindowProbeTicker = time.NewTicker(1 * time.Millisecond)
					go socket.zeroWindowProbeLoop()
				}
				socket.mu.Unlock()
				break
			} else {
				// Available window, stop zero window probing if active.
				if socket.zeroWindowProbing {
					close(socket.zeroWindowProbeDone)
					socket.zeroWindowProbeTicker.Stop()
					socket.zeroWindowProbing = false
				}

				// Determine the maximum segment size to send.
				maxSegmentSize := min(int(availableWindow), 1360) // MSS = 1360 bytes.
				dataLen := min(len(socket.SendBuffer), maxSegmentSize)
				payload := socket.SendBuffer[:dataLen]

				// Send the data packet.
				err := socket.tcpProto.sendTCPPacket(socket, header.TCPFlagAck, payload)
				if err != nil {
					fmt.Printf("Error sending data: %v\n", err)
					socket.mu.Unlock()
					break
				}

				// Remove the sent data from the send buffer.
				socket.SendBuffer = socket.SendBuffer[dataLen:]
				// fmt.Printf("Sending data: %s\n", string(payload))

				// Signal that space is available in the send buffer.
				if len(socket.spaceAvailable) == 0 {
					socket.spaceAvailable <- struct{}{}
				}

				socket.mu.Unlock()
			}
		}
		// fmt.Printf("SendThread waiting for next send signal.\n")
	}
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

/*
VRead

func (*VTCPConn) VRead(buf []byte) (int, error)

This method reads data from the TCP socket (equivalent to RECEIVE in RFC). In this version, data is read into a slice (buf) passed as an argument.

VRead MUST block when there is no available data to read. All reads should return at least one byte, unless a failure or EOF occurs.

VRead MUST return the number of bytes read into the buffer. The returned error is nil on success, io.EOF if the other side of the connection has finished, or another error describing other failure cases.
*/
func (conn *VTCPConn) VRead(buf []byte) (int, error) {
	conn.socket.mu.Lock()
	defer conn.socket.mu.Unlock()

	for {
		if len(conn.socket.ReceiveBuffer) > 0 {
			break
		}
		if conn.socket.State == StateClosed {
			return 0, io.EOF
		}
		if conn.socket.State == StateCloseWait {
			// Connection has received FIN, but there may still be data to read.
			if len(conn.socket.ReceiveBuffer) == 0 {
				fmt.Println("VRead: Connection is in CLOSE_WAIT and buffer is empty, returning EOF")
				return 0, io.EOF
			}
			break
		}
		// Wait for data to become available.
		conn.socket.mu.Unlock()
		<-conn.socket.dataAvailable
		conn.socket.mu.Lock()
	}

	// Copy data from the receive buffer to the provided buffer.
	n := copy(buf, conn.socket.ReceiveBuffer)
	conn.socket.ReceiveBuffer = conn.socket.ReceiveBuffer[n:]
	conn.socket.RecvWindowSize += uint16(n) // Update the receive window size.

	// After reading, check if we're in CLOSE_WAIT and buffer is empty
	if conn.socket.State == StateCloseWait && len(conn.socket.ReceiveBuffer) == 0 {
		fmt.Println("VRead: Connection is in CLOSE_WAIT and buffer is empty after reading, returning EOF")
		return n, io.EOF
	}

	return n, nil
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
/*
VWrite
func (*VTCPConn) VWrite(data []byte) (int, error)

This method writes data to the TCP socket (equivalent to SEND in the RFC). In this version, data to write is passed as a byte slice (data).

This method MUST block until all bytes are in the send buffer. If the send buffer becomes full, VWrite should block until space is available.

On success, returns the number of bytes written to the connection. On failure, it should return a non-nil error if the connection is closed or on other failures.
*/
const MaxSendBufferSize = 65535 // Maximum size of the send buffer.

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// VWrite writes data to the TCP connection.
func (conn *VTCPConn) VWrite(data []byte) (int, error) {
	totalWritten := 0
	dataLen := len(data)

	for totalWritten < dataLen {
		conn.socket.mu.Lock()

		if conn.socket.State != StateEstablished {
			conn.socket.mu.Unlock()
			return totalWritten, fmt.Errorf("connection is not in an established state")
		}

		availableSpace := MaxSendBufferSize - len(conn.socket.SendBuffer)
		if availableSpace == 0 {
			// Send buffer is full, wait for space to become available.
			conn.socket.mu.Unlock()
			<-conn.socket.spaceAvailable
			continue
		}

		// Determine how much data can be written.
		writeLen := min(dataLen-totalWritten, availableSpace)
		conn.socket.SendBuffer = append(conn.socket.SendBuffer, data[totalWritten:totalWritten+writeLen]...)
		totalWritten += writeLen

		// Signal the send thread that there is data to send.
		if len(conn.socket.sendChan) == 0 {
			conn.socket.sendChan <- true
		}

		conn.socket.mu.Unlock()
	}

	return totalWritten, nil
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

/*
VClose
func (*VTCPConn) VClose() error

Initiates the connection termination process for this socket (equivalent to CLOSE in the RFC). This method should be used to indicate that the user is done sending/receiving on this socket.

Calling VClose should send a FIN, and all subsequent calls to VRead and VWrite on this socket should return an error. Any data not yet ACKed should still be retransmitted as normal.

VClose only initiates the close process—it MUST NOT block. Consequently, VClose does not delete sockets. The socket MUST NOT be deleted from the socket table until it has reached the CLOSED state (i.e., after the other side closes the connection, or an error occurs).
*/
func (conn *VTCPConn) VClose() error {
	conn.socket.mu.Lock()
	defer conn.socket.mu.Unlock()
	fmt.Printf("VClose: Called on socket %d\n", conn.socket.ID)

	switch conn.socket.State {
	case StateEstablished, StateCloseWait:
		// Ensure all data has been acknowledged before closing.
		for conn.socket.Unacknowledged != conn.socket.NextSeqNum {
			conn.socket.mu.Unlock()
			time.Sleep(100 * time.Millisecond) // Use a shorter wait time.
			conn.socket.mu.Lock()
		}

		// Send FIN packet to initiate connection termination.
		err := conn.socket.tcpProto.sendTCPPacketConnect(conn.socket, header.TCPFlagFin|header.TCPFlagAck, nil)
		if err != nil {
			return err
		}

		// Update the socket state based on current state.
		if conn.socket.State == StateEstablished {
			conn.socket.State = StateFinWait1
			fmt.Printf("Socket %d transitioned to FIN_WAIT_1\n", conn.socket.ID)
		} else if conn.socket.State == StateCloseWait {
			conn.socket.State = StateLastAck
			fmt.Printf("Socket %d transitioned to LAST_ACK\n", conn.socket.ID)
		}
	default:
		return fmt.Errorf("socket is not in a state that can be closed")
	}
	return nil
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
// FindSocket finds a socket based on the four-tuple: local IP, local port, remote IP, and remote port.
func (tm *TCPManager) FindSocket(localIP netip.Addr, localPort uint16, remoteIP netip.Addr, remotePort uint16) *TCPSocket {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	for _, s := range tm.sockets {
		if s.LocalIP == localIP && s.LocalPort == localPort &&
			s.RemoteIP == remoteIP && s.RemotePort == remotePort {
			return s
		}
	}
	return nil
}

// RemoveSocket removes a socket from the manager based on its ID.
func (tm *TCPManager) RemoveSocket(socketID int) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	socket, exists := tm.sockets[socketID]
	if exists {
		delete(tm.portInUse, socket.LocalPort)
		delete(tm.sockets, socketID)
	}
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

// zeroWindowProbeLoop handles zero window probing for the socket.
// It periodically sends zero window probes until the receive window is updated or probing is stopped.
func (socket *TCPSocket) zeroWindowProbeLoop() {
	for {
		select {
		// Triggered periodically based on zeroWindowProbeTicker to send probes
		case <-socket.zeroWindowProbeTicker.C:
			socket.mu.Lock()
			// Check if the socket is still in the ESTABLISHED state
			if socket.State != StateEstablished {
				socket.mu.Unlock()
				return
			}
			if len(socket.SendBuffer) > 0 {
				// Extract the next byte from the send buffer to send as payload
				payload := socket.SendBuffer[:1]
				// Attempt to send a TCP packet with the ACK flag and the payload
				err := socket.tcpProto.sendTCPPacket(socket, header.TCPFlagAck, payload)
				if err != nil {
					// Log an error if the probe fails to send
					fmt.Printf("Error sending zero-window probe: %v\n", err)
				} else {
					// Optionally log successful sending of a probe with data
					// fmt.Printf("Sent zero-window probe with data\n")
					// Update the send buffer by removing the sent byte
					socket.SendBuffer = socket.SendBuffer[1:]
				}
			} else {
				// No data to send; send an empty ACK packet as a probe
				err := socket.tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
				if err != nil {
					// Log an error if the probe fails to send
					fmt.Printf("Error sending zero-window probe: %v\n", err)
				} else {
					// Optionally log successful sending of a probe without data
					// fmt.Printf("Sent zero-window probe with no data\n")
				}
			}
			socket.mu.Unlock()
		// Triggered when the probe loop is signaled to terminate
		case <-socket.zeroWindowProbeDone:
			return
		}
	}
}

// RemoveSocketByID removes a socket from the sockets map by its ID.
func (tm *TCPManager) RemoveSocketByID(socketID int) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	delete(tm.sockets, socketID)
}
