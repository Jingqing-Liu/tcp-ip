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

// SocketState represents the state of a TCP connection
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

// TCPSocket represents a TCP socket
type TCPSocket struct {
	manager               *TCPManager // Reference to the socket manager
	tcpProto              *TCPProtocol
	ID                    int
	LocalIP               netip.Addr
	LocalPort             uint16
	RemoteIP              netip.Addr
	RemotePort            uint16
	State                 SocketState
	AckNum                uint32
	SendBuffer            []byte // Buffer for data to be sent
	ReceiveBuffer         []byte // Buffer for data received
	SendWindowSize        uint16 // Size of the send window
	RecvWindowSize        uint16 // Size of the receive window
	NextSeqNum            uint32 // Next sequence number for sending data
	Unacknowledged        uint32 // Oldest unacknowledged sequence number
	mu                    sync.Mutex
	sendChan              chan bool       // Channel to signal the send thread
	acceptChan            chan *TCPSocket // Channel to signal a new connection
	dataAvailable         chan struct{}
	spaceAvailable        chan struct{}
	zeroWindowProbing     bool
	zeroWindowProbeTicker *time.Ticker
	zeroWindowProbeDone   chan struct{}
	RetransmissionQueue   []Segment
	RTO                   time.Duration
	SRTT                  time.Duration
	RTTVar                time.Duration
	RTTMeasureTime        map[uint32]time.Time
	MaxRetransmissions    int
	RTOActive             bool
	rtoTimer              *time.Timer
	alpha                 float64
	beta                  float64
	RTOMin                time.Duration
	RTOMax                time.Duration
	OutOfOrderSegments    map[uint32][]byte
	ExpectedSeqNum        uint32
	SendBufferStartSeqNum uint32 // The sequence number of the first byte in the SendBuffer
}

// TCPManager manages all TCP sockets
type TCPManager struct {
	sockets   map[int]*TCPSocket
	nextID    int
	mu        sync.Mutex
	tcpProto  *TCPProtocol
	portInUse map[uint16]bool
}

func NewTCPManager() *TCPManager {
	return &TCPManager{
		sockets:   make(map[int]*TCPSocket),
		portInUse: make(map[uint16]bool), // 初始化 portInUse
		nextID:    0,
	}
}

type VTCPConn struct {
	socket *TCPSocket
}

type VTCPListener struct {
	socket *TCPSocket
}

func (conn *VTCPConn) LocalAddr() netip.AddrPort {
	return netip.AddrPortFrom(conn.socket.LocalIP, conn.socket.LocalPort)
}

func (listener *VTCPListener) LocalAddr() netip.AddrPort {
	return netip.AddrPortFrom(listener.socket.LocalIP, listener.socket.LocalPort)
}

func (conn *VTCPConn) RemoteAddr() netip.AddrPort {
	return netip.AddrPortFrom(conn.socket.RemoteIP, conn.socket.RemotePort)
}

func (conn *VTCPConn) State() SocketState {
	return conn.socket.State
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
/*
VListen
func VListen(port uint16) (*VTCPListener, error)

VListen creates a new listening socket bound to the specified port. After binding, this socket moves into the LISTEN state—this is known as “passive open” in the RFC.

VListen returns a TCPListener on success. On failure, it should return an error describing the failure.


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

// CreateListenSocket creates a listening socket
func (tm *TCPManager) CreateListenSocket(localIP netip.Addr, localPort uint16) int {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	socket := &TCPSocket{
		ID:            tm.nextID,
		LocalIP:       localIP,
		LocalPort:     localPort,
		State:         StateListen,
		sendChan:      make(chan bool, 1),
		acceptChan:    make(chan *TCPSocket, 1), // Initialize acceptChan
		dataAvailable: make(chan struct{}, 1),
	}
	socket.manager = tm
	tm.sockets[tm.nextID] = socket
	tm.nextID++
	return socket.ID
}

// FindListeningSocket finds a listening socket based on local IP and port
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

This method should return an error if the close process fails (eg, if the socket is already closed.)
*/
func (listener *VTCPListener) VClose() error {
	listener.socket.mu.Lock()
	defer listener.socket.mu.Unlock()

	if listener.socket.State != StateListen {
		return fmt.Errorf("socket is not in LISTEN state, cannot close")
	}

	listener.socket.State = StateClosed
	close(listener.socket.acceptChan) // Close the accept channel to stop accepting new connections

	// Remove the socket from the manager
	tm := listener.socket.manager
	tm.RemoveSocket(listener.socket.ID)

	fmt.Printf("Closed listening socket on IP %s and port %d, socket ID %d\n", listener.socket.LocalIP, listener.socket.LocalPort, listener.socket.ID)
	return nil
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
/*
VConnect
func VConnect(addr netip.Addr, port int16) (VTCPConn, error)

This function creates a new socket that connects to the specified virtual IP address and port–this corresponds to an “active OPEN” in the RFC. VConnect MUST block until the connection is established, or an error occurs.

# Notes

How to choose a source port when connecting?

	We recommend picking a random, unused, high-numbered TCP port (eg. 20000 or higher), like a real TCP stack.
	Starting with a random number will also make sure that Wireshark can analyze your TCP connections properly.

If the destination fails to respond to your initial connection attempt,

	you should retransmit your SYN until a maximum number of retries is reached.
	A good metric is after 3 re-transmitted SYNs fail to be ACKed.
	To implement this, you may use a constant multi-second timeout,
	e.g. 3 seconds. Alternatively, you can start off at 2 seconds, and double the time with each SYN you retransmit.
*/

func (tm *TCPManager) allocatePort() (uint16, error) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	for attempts := 0; attempts < 1000; attempts++ {
		port := uint16(rand.Intn(45535) + 20000)
		if !tm.portInUse[port] {
			tm.portInUse[port] = true
			return port, nil
		}
	}
	return 0, fmt.Errorf("could not allocate a free port")
}

func (tcpProto *TCPProtocol) VConnect(remoteIP netip.Addr, remotePort uint16) (*VTCPConn, error) {
	// Allocate local port
	localIP := tcpProto.ipHandler.GetLocalIP()
	localPort, err := tcpProto.manager.allocatePort()
	if err != nil {
		return nil, err
	}
	// Create socket with StateSynSent
	socketID := tcpProto.manager.CreateConnectionSocket(localIP, localPort, remoteIP, remotePort, StateSynSent, tcpProto)

	socket := tcpProto.manager.sockets[socketID]

	// Send SYN
	err = tcpProto.sendTCPPacket(socket, header.TCPFlagSyn, nil)
	if err != nil {
		return nil, err
	}

	// Wait for the connection to be established
	timeout := time.Second * 75 // Adjust the timeout as needed
	startTime := time.Now()
	for {
		socket.mu.Lock()
		if socket.State == StateEstablished {
			socket.mu.Unlock()
			return &VTCPConn{socket: socket}, nil
		}
		socket.mu.Unlock()

		if time.Since(startTime) > timeout {
			return nil, fmt.Errorf("failed to establish connection after timeout")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// CreateConnectionSocket creates a connection socket with the specified initial state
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
		State:          initialState,
		SendBuffer:     make([]byte, 0),
		ReceiveBuffer:  make([]byte, 0),
		sendChan:       make(chan bool, 1),
		dataAvailable:  make(chan struct{}, 1),
		tcpProto:       tcpProto,
		RecvWindowSize: 65535, // Initialize receive window size
		SendWindowSize: 65535, // Initialize send window size to maximum
		NextSeqNum:     initialSeqNum,
		Unacknowledged: initialSeqNum,
		AckNum:         0, // Will be set upon receiving data
		spaceAvailable: make(chan struct{}, 1),
	}
	socket.NextSeqNum = rand.Uint32()
	socket.Unacknowledged = socket.NextSeqNum
	socket.SendBufferStartSeqNum = socket.Unacknowledged

	socket.RTTMeasureTime = make(map[uint32]time.Time)
	socket.MaxRetransmissions = 5
	socket.alpha = 0.125 // α = 0.125
	socket.beta = 0.25   // β = 0.25
	socket.RTOMin = 1 * time.Second
	socket.RTOMax = 60 * time.Second
	socket.SRTT = 0
	socket.RTTVar = 0
	socket.RTO = socket.RTOMin
	socket.OutOfOrderSegments = make(map[uint32][]byte)
	socket.ExpectedSeqNum = 0 // 将在握手时初始化

	socket.manager = tm
	tm.sockets[tm.nextID] = socket
	tm.portInUse[localPort] = true
	tm.nextID++

	go socket.SendThread()

	return socket.ID
}

func (socket *TCPSocket) SendThread() {
	for {
		<-socket.sendChan // 等待发送信号

		for {
			socket.mu.Lock()
			if len(socket.SendBuffer) == 0 || socket.State != StateEstablished {
				socket.mu.Unlock()
				break
			}

			// 计算可发送的数据量
			availableWindow := int32(socket.SendWindowSize) - int32(socket.NextSeqNum-socket.Unacknowledged)
			if availableWindow <= 0 {
				// 没有可用的窗口，启动零窗口探测
				fmt.Printf("test 1 %d\n", socket.ID)
				if !socket.zeroWindowProbing {
					socket.zeroWindowProbing = true
					socket.zeroWindowProbeDone = make(chan struct{})
					socket.zeroWindowProbeTicker = time.NewTicker(5 * time.Second)
					go socket.zeroWindowProbeLoop()
				}
				socket.mu.Unlock()
				break
			} else {
				// 有可用窗口，停止零窗口探测
				fmt.Printf("test 2 %d\n", socket.ID)
				if socket.zeroWindowProbing {
					close(socket.zeroWindowProbeDone)
					socket.zeroWindowProbeTicker.Stop()
					socket.zeroWindowProbing = false
				}
				fmt.Printf("test 3 %d\n", socket.ID)
				// 发送数据
				maxSegmentSize := min(int(availableWindow), 1024) // 假设MSS为1024字节
				dataLen := min(len(socket.SendBuffer), maxSegmentSize)
				payload := socket.SendBuffer[:dataLen]
				fmt.Printf("test 4 %d\n", socket.ID)
				// 发送数据包
				err := socket.tcpProto.sendTCPPacket(socket, header.TCPFlagAck, payload)
				if err != nil {
					fmt.Printf("Error sending data: %v\n", err)
					socket.mu.Unlock()
					break
				}
				fmt.Printf("test 5 %d\n", socket.ID)
				// 从发送缓冲区中移除已发送的数据
				socket.SendBuffer = socket.SendBuffer[dataLen:]
				fmt.Printf("Sending data: %s\n", string(payload))

				fmt.Printf("test 6 %d\n", socket.ID)
				// 通知可能等待空间的写入操作
				if len(socket.spaceAvailable) == 0 {
					socket.spaceAvailable <- struct{}{}
				}

				socket.mu.Unlock()
			}
		}
	}
}

func (socket *TCPSocket) zeroWindowProbeLoop() {
	for {
		select {
		case <-socket.zeroWindowProbeTicker.C:
			socket.mu.Lock()
			if socket.State != StateEstablished {
				socket.mu.Unlock()
				return
			}
			if len(socket.SendBuffer) > 0 {
				// 发送发送缓冲区中的下一个字节
				payload := socket.SendBuffer[:1]
				err := socket.tcpProto.sendTCPPacket(socket, header.TCPFlagAck, payload)
				if err != nil {
					fmt.Printf("Error sending zero-window probe: %v\n", err)
				} else {
					fmt.Printf("Sent zero-window probe with data\n")
					// 更新发送序列号和发送缓冲区
					socket.SendBuffer = socket.SendBuffer[1:]
				}
			} else {
				// 没有数据可发送，发送一个空的ACK包
				err := socket.tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
				if err != nil {
					fmt.Printf("Error sending zero-window probe: %v\n", err)
				} else {
					fmt.Printf("Sent zero-window probe with no data\n")
				}
			}
			socket.mu.Unlock()
		case <-socket.zeroWindowProbeDone:
			return
		}
	}
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

/*
VRead

func (*VTCPConn) VRead(buf []byte) (int, error)

This method reads data from the TCP socket (equivalent to RECEIVE in RFC). In this version, data is read into a slice (buf) passed as argument.

VRead MUST block when there is no available data to read. All reads should return at least one byte, unless a failure or EOF occurs.

VRead MUST return number of bytes read into the buffer. The returned error is nil on success, io.EOF if other side of connection has finished, or another error describing other failure cases.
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
			// 连接已收到 FIN，但可能还有数据未读取
			if len(conn.socket.ReceiveBuffer) == 0 {
				return 0, io.EOF
			}
			break
		}
		// 等待数据
		conn.socket.mu.Unlock()
		<-conn.socket.dataAvailable
		conn.socket.mu.Lock()
	}

	n := copy(buf, conn.socket.ReceiveBuffer)
	conn.socket.ReceiveBuffer = conn.socket.ReceiveBuffer[n:]
	conn.socket.RecvWindowSize += uint16(n) // 更新接收窗口大小

	// **在读取数据后，发送ACK，告知发送方窗口大小已更新**
	err := conn.socket.tcpProto.sendTCPPacket(conn.socket, header.TCPFlagAck, nil)
	if err != nil {
		fmt.Printf("Failed to send window update ACK: %v\n", err)
	}

	return n, nil
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
/*
VWrite
func (*VTCPConn) VWrite(data []byte) (int, error)

This method writes data to the TCP socket (equivalent to SEND in the RFC). In this version, data to write is passed as a byte slice (data).

This method MUST block until all bytes are in the send buffer. If the send buffer becomes full, VWrite should block until space is available.

On success, returns the number of bytes written to the connection. On failure, should return a non-nil error if the connection is closed or on other failures.
*/
const MaxSendBufferSize = 65535 // or any appropriate size

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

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
			// 发送缓冲区已满，等待空间
			conn.socket.mu.Unlock()
			<-conn.socket.spaceAvailable
			continue
		}

		// 计算可以写入的数据量
		writeLen := min(dataLen-totalWritten, availableSpace)
		conn.socket.SendBuffer = append(conn.socket.SendBuffer, data[totalWritten:totalWritten+writeLen]...)
		totalWritten += writeLen

		// 通知发送线程有数据要发送
		select {
		case conn.socket.sendChan <- true:
		default:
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

VClose only initiates the close process–it MUST NOT block. Consequently, VClose does not delete sockets, the socket MUST NOT be deleted from the socket table until it has reached the CLOSED state (ie, after the other side closes the connection, or an error occurs).
*/
func (conn *VTCPConn) VClose() error {
	conn.socket.mu.Lock()
	defer conn.socket.mu.Unlock()

	if conn.socket.State == StateEstablished {
		// 等待所有数据被确认
		for conn.socket.Unacknowledged != conn.socket.NextSeqNum {
			conn.socket.mu.Unlock()
			time.Sleep(100 * time.Millisecond) // 等待一段时间
			conn.socket.mu.Lock()
		}

		// 发送 FIN，进入 FIN_WAIT_1 状态
		err := conn.socket.tcpProto.sendTCPPacket(conn.socket, header.TCPFlagFin, nil)
		if err != nil {
			return err
		}
		conn.socket.State = StateFinWait1
	} else {
		return fmt.Errorf("socket is not in a state that can be closed")
	}
	return nil
}

// ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
// FindSocket finds a socket based on the four-tuple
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

func (tm *TCPManager) RemoveSocket(socketID int) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	socket, exists := tm.sockets[socketID]
	if exists {
		delete(tm.portInUse, socket.LocalPort)
		delete(tm.sockets, socketID)
	}
}
