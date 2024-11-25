package host_repl

import (
	"bufio"
	"fmt"
	"io"
	"ip-team-26-love-and-peace/pkg/protocol"
	"ip-team-26-love-and-peace/pkg/tcp"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
)

// StartREPL starts the command line interface (REPL).
func StartREPL(ipStack *protocol.IPStack, tcpManager *tcp.TCPManager, tcpProto *tcp.TCPProtocol) {
	reader := bufio.NewReader(os.Stdin)

	// Map to keep track of sockets by ID
	sockets := make(map[int]interface{})
	var socketsMu sync.Mutex
	nextSocketID := 0
	for {
		fmt.Print("> ")
		line, err := reader.ReadString('\n')
		if err != nil {
			fmt.Printf("Error reading input: %v\n", err)
			continue
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		args := strings.Fields(line)
		switch args[0] {
		// IP commands
		case "li":
			// li: List interfaces
			// List all interfaces and their states.
			handleListInterfaces(ipStack)
		case "ln":
			// ln: List neighbors
			// Lists IP addresses of reachable neighbors. For interfaces that are up, lists each neighbor specified for that interface in the lnx file.
			handleListNeighbors(ipStack)
		case "lr":
			// lr: List routes
			// List each node’s routes and cost information. The cost of each route depends on the route’s type, as described below.
			handleListRoutes(ipStack)
		case "down":
			// down: Disable interface
			// Disable an interface. When disabled, no packets may be sent or received on this interface–this is equivalent to unplugging a cable from a port on the router.
			// When an interface is disabled, any UDP packets received on that interface MUST be dropped.
			if len(args) != 2 {
				fmt.Println("Usage: down <ifname>")
				continue
			}
			handleInterfaceDown(ipStack, args[1])
		case "up":
			// up: Enable interface
			// Enable an interface. When enabled, a disabled interface returns to its enabled state and can now be used to send/receive packets.
			if len(args) != 2 {
				fmt.Println("Usage: up <ifname>")
				continue
			}
			handleInterfaceUp(ipStack, args[1])
		case "send":
			// send: Send a test packet
			// Sends a test packet to a given IP address. Test packets are simply strings sent as the payload of an IP packet using protocol number zero (0).
			if len(args) < 3 {
				fmt.Println("Usage: send <ip> <message>")
				continue
			}
			destIP, err := netip.ParseAddr(args[1])
			if err != nil {
				fmt.Printf("Invalid IP address: %v\n", err)
				continue
			}
			message := strings.Join(args[2:], " ")
			err = ipStack.SendIPPacket(destIP, 0, []byte(message))
			if err != nil {
				fmt.Printf("Failed to send packet: %v\n", err)
			}
		case "exit":
			// exit: Exit the program
			fmt.Println("exiting...")
			os.Exit(0)

		case "a":
			// a <port>: Listen and accept incoming connections
			if len(args) != 2 {
				fmt.Println("Usage: a <port>")
				continue
			}
			port, err := strconv.Atoi(args[1])
			if err != nil {
				fmt.Printf("Invalid port: %v\n", err)
				continue
			}
			listener, err := tcpProto.VListen(uint16(port))
			if err != nil {
				fmt.Printf("Error: %v\n", err)
				continue
			}

			// Assign a socket ID
			socketsMu.Lock()
			socketID := nextSocketID
			nextSocketID++
			sockets[socketID] = listener
			socketsMu.Unlock()

			// No output expected on successful listen
			// Start a goroutine to accept connections
			go acceptLoop(socketID, listener, &socketsMu, sockets, &nextSocketID)

		case "c":
			// c <vip> <port>: Connect to a socket
			if len(args) != 3 {
				fmt.Println("Usage: c <ip> <port>")
				continue
			}
			destIP, err := netip.ParseAddr(args[1])
			if err != nil {
				fmt.Printf("Invalid IP address: %v\n", err)
				continue
			}
			port, err := strconv.Atoi(args[2])
			if err != nil {
				fmt.Printf("Invalid port: %v\n", err)
				continue
			}
			conn, err := tcpProto.VConnect(destIP, uint16(port))
			if err != nil {
				fmt.Printf("Error: %v\n", err)
				continue
			}

			// Assign a socket ID
			socketsMu.Lock()
			socketID := nextSocketID
			nextSocketID++
			sockets[socketID] = conn
			socketsMu.Unlock()

			// No output expected on successful connection
		case "s":
			// s <socket ID> <bytes>: Send data using a socket
			if len(args) < 3 {
				fmt.Println("Usage: s <socket ID> <bytes>")
				continue
			}
			socketID, err := strconv.Atoi(args[1])
			if err != nil {
				fmt.Printf("Invalid socket ID: %v\n", err)
				continue
			}
			message := args[2]

			socketsMu.Lock()
			s, ok := sockets[socketID]
			socketsMu.Unlock()
			if !ok {
				fmt.Printf("Socket ID %d not found\n", socketID)
				continue
			}
			conn, ok := s.(*tcp.VTCPConn)
			if !ok {
				fmt.Printf("Socket ID %d is not a connection socket\n", socketID)
				continue
			}

			n, err := conn.VWrite([]byte(message))
			if err != nil {
				fmt.Printf("Error: %v\n", err)
				continue
			}
			fmt.Printf("Sent %d bytes\n", n)
		case "r":
			// r <socket ID> <numbytes>: Receive data on a socket
			if len(args) != 3 {
				fmt.Println("Usage: r <socket ID> <numbytes>")
				continue
			}
			socketID, err := strconv.Atoi(args[1])
			if err != nil {
				fmt.Printf("Invalid socket ID: %v\n", err)
				continue
			}
			numbytes, err := strconv.Atoi(args[2])
			if err != nil {
				fmt.Printf("Invalid number of bytes: %v\n", err)
				continue
			}

			socketsMu.Lock()
			s, ok := sockets[socketID]
			socketsMu.Unlock()
			if !ok {
				fmt.Printf("Socket ID %d not found\n", socketID)
				continue
			}
			conn, ok := s.(*tcp.VTCPConn)
			if !ok {
				fmt.Printf("Socket ID %d is not a connection socket\n", socketID)
				continue
			}

			buf := make([]byte, numbytes)
			n, err := conn.VRead(buf)
			if err != nil {
				if err == io.EOF {
					fmt.Printf("Socket %d closed by remote\n", socketID)
				} else {
					fmt.Printf("Error: %v\n", err)
				}
				continue
			}
			data := string(buf[:n])
			fmt.Printf("Read %d bytes: %s\n", n, data)
		case "cl":
			// cl <socket ID>: Close a socket
			if len(args) != 2 {
				fmt.Println("Usage: cl <socket ID>")
				continue
			}
			socketID, err := strconv.Atoi(args[1])
			if err != nil {
				fmt.Printf("Invalid socket ID: %v\n", err)
				continue
			}

			socketsMu.Lock()
			s, ok := sockets[socketID]
			socketsMu.Unlock()
			if !ok {
				fmt.Printf("Socket ID %d not found\n", socketID)
				continue
			}
			switch sock := s.(type) {
			case *tcp.VTCPListener:
				err = sock.VClose()
				if err != nil {
					fmt.Printf("Error: %v\n", err)
				}
			case *tcp.VTCPConn:
				err = sock.VClose()
				if err != nil {
					fmt.Printf("Error: %v\n", err)
				}
			default:
				fmt.Printf("Unknown socket type for ID %d\n", socketID)
			}
			// Remove the socket from the map
			socketsMu.Lock()
			delete(sockets, socketID)
			socketsMu.Unlock()
			// No output expected on successful close
		case "ls":
			// ls: List all sockets
			fmt.Println("SID      LAddr LPort      RAddr RPort       Status")
			socketsMu.Lock()
			for id, s := range sockets {
				switch sock := s.(type) {
				case *tcp.VTCPListener:
					laddr := sock.LocalAddr()
					fmt.Printf("%3d %10s %5d %10s %5d %12s\n",
						id, laddr.Addr(), laddr.Port(), "0.0.0.0", 0, "LISTEN")
				case *tcp.VTCPConn:
					laddr := sock.LocalAddr()
					raddr := sock.RemoteAddr()
					fmt.Printf("%3d %10s %5d %10s %5d %12s\n",
						id, laddr.Addr(), laddr.Port(), raddr.Addr(), raddr.Port(), sock.State())
				default:
					fmt.Printf("%3d %10s %5s %10s %5s %12s\n",
						id, "-", "-", "-", "-", "UNKNOWN")
				}
			}
			socketsMu.Unlock()
		case "sf":
			// sf <file path> <addr> <port>: Send file
			if len(args) != 4 {
				fmt.Println("Usage: sf <file path> <addr> <port>")
				continue
			}
			filePath := args[1]
			destIP, err := netip.ParseAddr(args[2])
			if err != nil {
				fmt.Printf("Invalid IP address: %v\n", err)
				continue
			}
			port, err := strconv.Atoi(args[3])
			if err != nil {
				fmt.Printf("Invalid port: %v\n", err)
				continue
			}

			go sendFile(filePath, destIP, uint16(port), tcpProto)
		case "rf":
			// rf <dest file> <port>: Receive file
			if len(args) != 3 {
				fmt.Println("Usage: rf <dest file> <port>")
				continue
			}
			destFile := args[1]
			port, err := strconv.Atoi(args[2])
			if err != nil {
				fmt.Printf("Invalid port: %v\n", err)
				continue
			}

			go receiveFile(destFile, uint16(port), tcpProto, &socketsMu, sockets, &nextSocketID)

		default:
			fmt.Println("Unknown command")
		}
	}
}

// ******************** END PUBLIC *********************************************

func handleListInterfaces(ipStack *protocol.IPStack) {
	fmt.Println("Name  Addr/Prefix State")
	for _, iface := range ipStack.Interfaces {
		state := "up"
		if !iface.IsUp {
			state = "down"
		}
		// Construct the correct address/prefix
		addrPrefix := netip.PrefixFrom(iface.IPAddr, iface.IPPrefix.Bits())
		fmt.Printf(" %s  %s  %s\n", iface.Name, addrPrefix, state)
	}
}

func handleListNeighbors(ipStack *protocol.IPStack) {
	fmt.Println("Iface          VIP          UDPAddr")
	for _, iface := range ipStack.Interfaces {
		if !iface.IsUp {
			continue
		}
		for _, neighbor := range iface.Neighbors {
			fmt.Printf(" %s     %s   %s\n", iface.Name, neighbor.IPAddr, neighbor.UDPAddr)
		}
	}
}

func handleListRoutes(ipStack *protocol.IPStack) {
	fmt.Println("T       Prefix   Next hop   Cost")
	routes := ipStack.GetRoutes()
	for _, route := range routes {
		var t string
		var cost string
		switch route.Type {
		case protocol.RouteTypeLocal:
			t = "L"
			cost = "0"
			fmt.Printf("%s  %s   LOCAL:%s     %s\n", t, route.Prefix, route.InterfaceName, cost)
		case protocol.RouteTypeStatic:
			t = "S"
			cost = "-"
			fmt.Printf("%s  %s   %s      %s\n", t, route.Prefix, route.NextHop, cost)
		default:
			// Host does not handle other types of routes
		}
	}
}

func handleInterfaceDown(ipStack *protocol.IPStack, ifname string) {
	err := ipStack.SetInterfaceState(ifname, false)
	if err != nil {
		fmt.Printf("Error setting interface down: %v\n", err)
	}
}

func handleInterfaceUp(ipStack *protocol.IPStack, ifname string) {
	err := ipStack.SetInterfaceState(ifname, true)
	if err != nil {
		fmt.Printf("Error setting interface up: %v\n", err)
	}
}

// acceptLoop handles incoming connections on a listener socket
func acceptLoop(listenerID int, listener *tcp.VTCPListener, socketsMu *sync.Mutex, sockets map[int]interface{}, nextSocketID *int) {
	for {
		conn, err := listener.VAccept()
		if err != nil {
			fmt.Printf("Listener socket %d accept error: %v\n", listenerID, err)
			return
		}
		socketsMu.Lock()
		socketID := *nextSocketID
		*nextSocketID++
		sockets[socketID] = conn
		socketsMu.Unlock()
		fmt.Printf("Accepted new connection with socket ID %d\n", socketID)
	}
}

// sendFile sends a file to the specified address and port
func sendFile(filePath string, destIP netip.Addr, port uint16, tcpProto *tcp.TCPProtocol) {
	conn, err := tcpProto.VConnect(destIP, port)
	if err != nil {
		fmt.Printf("Error connecting to %s:%d: %v\n", destIP, port, err)
		return
	}
	defer conn.VClose()

	file, err := os.Open(filePath)
	if err != nil {
		fmt.Printf("Error opening file %s: %v\n", filePath, err)
		return
	}
	defer file.Close()

	totalBytes := 0
	buf := make([]byte, 1024)
	for {
		n, err := file.Read(buf)
		if err != nil && err != io.EOF {
			fmt.Printf("Error reading file: %v\n", err)
			return
		}
		if n == 0 {
			break
		}
		_, err = conn.VWrite(buf[:n])
		if err != nil {
			fmt.Printf("Error writing to connection: %v\n", err)
			return
		}
		totalBytes += n
	}

	fmt.Printf("Sent %d total bytes\n", totalBytes)
}

// receiveFile receives a file on the specified port and saves it to destFile
func receiveFile(destFile string, port uint16, tcpProto *tcp.TCPProtocol, socketsMu *sync.Mutex, sockets map[int]interface{}, nextSocketID *int) {
	listener, err := tcpProto.VListen(port)
	if err != nil {
		fmt.Printf("Error listening on port %d: %v\n", port, err)
		return
	}
	defer listener.VClose()

	// Assign a socket ID for the listener
	socketsMu.Lock()
	listenerID := *nextSocketID
	*nextSocketID++
	sockets[listenerID] = listener
	socketsMu.Unlock()

	conn, err := listener.VAccept()
	if err != nil {
		fmt.Printf("Error accepting connection: %v\n", err)
		return
	}
	defer conn.VClose()

	// Remove listener socket after accepting one connection
	socketsMu.Lock()
	delete(sockets, listenerID)
	socketsMu.Unlock()

	file, err := os.Create(destFile)
	defer file.Close()
	if err != nil {
		fmt.Printf("Error creating file %s: %v\n", destFile, err)
		return
	}

	totalBytes := 0
	buf := make([]byte, 1024)
	for {
		n, err := conn.VRead(buf)
		if err != nil {
			if err == io.EOF {
				break
			}
			fmt.Printf("Error reading from connection: %v\n", err)
			return
		}
		_, err = file.Write(buf[:n])
		if err != nil {
			fmt.Printf("Error writing to file: %v\n", err)
			return
		}
		// Ensure data is flushed to the file system
		if err := file.Sync(); err != nil {
			fmt.Printf("Error syncing file: %v\n", err)
			return
		}
		totalBytes += n
	}

	fmt.Printf("Received %d total bytes\n", totalBytes)
}
