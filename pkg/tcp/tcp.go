package tcp

import (
	"encoding/binary"
	"fmt"
	host_protocol "ip-team-26-love-and-peace/pkg/host-protocol"
	"net/netip"
	"os"
	"sync"
	"time"
)

// TCPStack stands for TCP protocol stack.
type TCPStack struct {
	ipStack *host_protocol.IPStack

	sockets      map[int]*TCPSocket
	socketsMutex sync.Mutex
	nextSocketID int
}

// TCPSocket stands for TCP socket.
type TCPSocket struct {
	ID         int
	LocalAddr  netip.Addr
	LocalPort  uint16
	RemoteAddr netip.Addr
	RemotePort uint16
	Status     string

	// use channel to simulate data receiving and sending
	sendChan    chan []byte
	receiveChan chan []byte
}

// NewTCPStack creates a new TCP protocol stack.
func NewTCPStack(ipStack *host_protocol.IPStack) *TCPStack {
	return &TCPStack{
		ipStack:      ipStack,
		sockets:      make(map[int]*TCPSocket),
		nextSocketID: 1,
	}
}

// HandleTCPPacket handles received TCP packets.
func (tcpStack *TCPStack) HandleTCPPacket(header *host_protocol.IPHeader, payload []byte) {
	// Parse TCP header
	if len(payload) < 20 {
		fmt.Println("Received TCP packet with insufficient length")
		return
	}

	// Parse TCP header
	srcPort := binary.BigEndian.Uint16(payload[0:2])
	dstPort := binary.BigEndian.Uint16(payload[2:4])

	// Find the corresponding socket based on source IP, destination IP, source port, and destination port
	tcpStack.socketsMutex.Lock()
	for _, socket := range tcpStack.sockets {
		if socket.LocalPort == dstPort && socket.RemotePort == srcPort &&
			socket.LocalAddr == header.Header.Dst && socket.RemoteAddr == header.Header.Src {
			// Send data to the corresponding socket
			socket.receiveChan <- payload[20:] // Assume no TCP options, 20 bytes header
			break
		}
	}
	tcpStack.socketsMutex.Unlock()
}

// Connect initiates a TCP connection.
func (tcpStack *TCPStack) Connect(vip netip.Addr, port uint16) (int, error) {
	tcpStack.socketsMutex.Lock()
	defer tcpStack.socketsMutex.Unlock()

	sid := tcpStack.nextSocketID
	tcpStack.nextSocketID++

	localAddr := tcpStack.ipStack.Interfaces[0].IPAddr
	localPort := uint16(10000 + sid)

	socket := &TCPSocket{
		ID:          sid,
		LocalAddr:   localAddr,
		LocalPort:   localPort,
		RemoteAddr:  vip,
		RemotePort:  port,
		Status:      "ESTABLISHED",
		sendChan:    make(chan []byte),
		receiveChan: make(chan []byte),
	}
	tcpStack.sockets[sid] = socket

	go tcpStack.handleSocketSend(socket)

	return sid, nil
}

// ListenAndAccept listens for and accepts connections.
func (tcpStack *TCPStack) ListenAndAccept(port uint16) error {
	sid := tcpStack.nextSocketID
	tcpStack.nextSocketID++

	socket := &TCPSocket{
		ID:          sid,
		LocalAddr:   netip.MustParseAddr("0.0.0.0"),
		LocalPort:   port,
		RemoteAddr:  netip.MustParseAddr("0.0.0.0"),
		RemotePort:  0,
		Status:      "LISTEN",
		sendChan:    make(chan []byte),
		receiveChan: make(chan []byte),
	}
	tcpStack.socketsMutex.Lock()
	tcpStack.sockets[sid] = socket
	tcpStack.socketsMutex.Unlock()

	go func() {
		time.Sleep(1 * time.Second)
		tcpStack.socketsMutex.Lock()
		newSID := tcpStack.nextSocketID
		tcpStack.nextSocketID++
		newSocket := &TCPSocket{
			ID:          newSID,
			LocalAddr:   tcpStack.ipStack.Interfaces[0].IPAddr,
			LocalPort:   port,
			RemoteAddr:  netip.MustParseAddr("10.0.0.2"),
			RemotePort:  uint16(50000 + newSID),
			Status:      "ESTABLISHED",
			sendChan:    make(chan []byte),
			receiveChan: make(chan []byte),
		}
		tcpStack.sockets[newSID] = newSocket
		tcpStack.socketsMutex.Unlock()

		go tcpStack.handleSocketSend(newSocket)
	}()
	return nil
}

// Send sends data.
func (tcpStack *TCPStack) Send(sid int, data []byte) (int, error) {
	tcpStack.socketsMutex.Lock()
	socket, exists := tcpStack.sockets[sid]
	tcpStack.socketsMutex.Unlock()
	if !exists {
		return 0, fmt.Errorf("无效的 Socket ID")
	}

	socket.sendChan <- data
	return len(data), nil
}

// Receive receives data.
func (tcpStack *TCPStack) Receive(sid int, numBytes int) ([]byte, error) {
	tcpStack.socketsMutex.Lock()
	socket, exists := tcpStack.sockets[sid]
	tcpStack.socketsMutex.Unlock()
	if !exists {
		return nil, fmt.Errorf("无效的 Socket ID")
	}

	data := <-socket.receiveChan
	if len(data) > numBytes {
		data = data[:numBytes]
	}
	return data, nil
}

// Close a connection.
func (tcpStack *TCPStack) Close(sid int) error {
	tcpStack.socketsMutex.Lock()
	socket, exists := tcpStack.sockets[sid]
	if exists {
		socket.Status = "CLOSED"
		close(socket.sendChan)
		close(socket.receiveChan)
		delete(tcpStack.sockets, sid)
	}
	tcpStack.socketsMutex.Unlock()
	return nil
}

// ListSockets lists all sockets.
func (tcpStack *TCPStack) ListSockets() []*TCPSocket {
	tcpStack.socketsMutex.Lock()
	defer tcpStack.socketsMutex.Unlock()
	sockets := make([]*TCPSocket, 0, len(tcpStack.sockets))
	for _, s := range tcpStack.sockets {
		sockets = append(sockets, s)
	}
	return sockets
}

// SendFile sends a file.
func (tcpStack *TCPStack) SendFile(filePath string, vip netip.Addr, port uint16) (int, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	sid, err := tcpStack.Connect(vip, port)
	if err != nil {
		return 0, err
	}

	totalBytes := 0
	buffer := make([]byte, 1024)
	for {
		n, err := file.Read(buffer)
		if err != nil {
			break
		}
		_, err = tcpStack.Send(sid, buffer[:n])
		if err != nil {
			return totalBytes, err
		}
		totalBytes += n
	}

	tcpStack.Close(sid)
	return totalBytes, nil
}

// ReceiveFile receives a file.
func (tcpStack *TCPStack) ReceiveFile(destFile string, port uint16) (int, error) {
	file, err := os.Create(destFile)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	err = tcpStack.ListenAndAccept(port)
	if err != nil {
		return 0, err
	}

	tcpStack.socketsMutex.Lock()
	var sid int
	for id, socket := range tcpStack.sockets {
		if socket.LocalPort == port && socket.Status == "ESTABLISHED" {
			sid = id
			break
		}
	}
	tcpStack.socketsMutex.Unlock()

	totalBytes := 0
	buffer := make([]byte, 1024)
	for {
		data, err := tcpStack.Receive(sid, len(buffer))
		if err != nil {
			break
		}
		n, err := file.Write(data)
		if err != nil {
			return totalBytes, err
		}
		totalBytes += n
	}

	tcpStack.Close(sid)
	return totalBytes, nil
}

func (tcpStack *TCPStack) handleSocketSend(socket *TCPSocket) {
	for data := range socket.sendChan {
		// Construct TCP header
		tcpHeader := make([]byte, 20) // Assume no options field
		// Set source port and destination port
		binary.BigEndian.PutUint16(tcpHeader[0:2], socket.LocalPort)
		binary.BigEndian.PutUint16(tcpHeader[2:4], socket.RemotePort)
		// Set Data Offset field (upper 4 bits of byte 12)
		tcpHeader[12] = (5 << 4) // Data Offset is 5 (20 bytes)
		// Other fields are simplified

		// Combine TCP header and data
		tcpPacket := append(tcpHeader, data...)

		// Send TCP packet via IP stack
		err := tcpStack.ipStack.SendIPPacket(socket.RemoteAddr, 6, tcpPacket)
		if err != nil {
			fmt.Printf("Socket %d failed to send data: %v\n", socket.ID, err)
		}
	}
}
