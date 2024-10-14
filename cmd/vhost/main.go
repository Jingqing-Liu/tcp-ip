package main

import (
	"bufio"
	"flag"
	"fmt"
	host_protocol "ip-team-26-love-and-peace/pkg/host-protocol"
	"ip-team-26-love-and-peace/pkg/lnxconfig"
	"ip-team-26-love-and-peace/pkg/tcp"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

func main() {
	// Parse command line arguments
	configPath := flag.String("config", "", "config file path")
	flag.Parse()

	if *configPath == "" {
		fmt.Println("Please use --config parameter to specify the config file path")
		os.Exit(1)
	}

	fmt.Println("Config file path:", *configPath)

	// Load config
	cfg, err := lnxconfig.ParseConfig(*configPath)
	if err != nil {
		fmt.Printf("Failed to load config: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Config file loaded successfully")

	fmt.Println("Starting to initialize IP protocol stack")
	// Initialize IP protocol stack
	ipStack, err := host_protocol.Initialize(cfg)
	if err != nil {
		fmt.Printf("Failed to initialize IP protocol stack: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("IP protocol stack initialized successfully")

	// Initialize TCP protocol stack
	tcpStack := tcp.NewTCPStack(ipStack)
	fmt.Println("TCP protocol stack initialized successfully")

	// Register protocol handlers
	ipStack.RegisterRecvHandler(0x7F, handleCustomProtocol)
	ipStack.RegisterRecvHandler(6, tcpStack.HandleTCPPacket)
	fmt.Println("Protocol handlers registered successfully")

	// Start command line interface (REPL)
	StartREPL(ipStack, tcpStack)
}

// handleCustomProtocol handles packets of the custom protocol.
func handleCustomProtocol(header *host_protocol.IPHeader, payload []byte) {
	fmt.Printf("Received message from %s: %s\n", header.Header.Src.String(), string(payload))
}

// StartREPL starts the command line interface (REPL).
func StartREPL(ipStack *host_protocol.IPStack, tcpStack *tcp.TCPStack) {
	reader := bufio.NewReader(os.Stdin)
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
			handleListInterfaces(ipStack)
		case "ln":
			handleListNeighbors(ipStack)
		case "lr":
			handleListRoutes(ipStack)
		case "down":
			if len(args) != 2 {
				fmt.Println("Usage: down <ifname>")
				continue
			}
			handleInterfaceDown(ipStack, args[1])
		case "up":
			if len(args) != 2 {
				fmt.Println("Usage: up <ifname>")
				continue
			}
			handleInterfaceUp(ipStack, args[1])
		case "send":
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
			err = ipStack.SendIPPacket(destIP, 0x7F, []byte(message))
			if err != nil {
				fmt.Printf("Failed to send packet: %v\n", err)
			}
		// TCP 命令
		case "c":
			if len(args) != 3 {
				fmt.Println("Usage: c <vip> <port>")
				continue
			}
			handleTCPConnect(tcpStack, args[1], args[2])
		case "a":
			if len(args) != 2 {
				fmt.Println("Usage: a <port>")
				continue
			}
			handleTCPAccept(tcpStack, args[1])
		case "s":
			if len(args) != 3 {
				fmt.Println("Usage: s <socket ID> <message>")
				continue
			}
			handleTCPSend(tcpStack, args[1], args[2])
		case "r":
			if len(args) != 3 {
				fmt.Println("Usage: r <socket ID> <numbytes>")
				continue
			}
			handleTCPReceive(tcpStack, args[1], args[2])
		case "cl":
			if len(args) != 2 {
				fmt.Println("Usage: cl <socket ID>")
				continue
			}
			handleTCPClose(tcpStack, args[1])
		case "ls":
			handleListSockets(tcpStack)
		case "sf":
			if len(args) != 4 {
				fmt.Println("Usage: sf <file path> <addr> <port>")
				continue
			}
			handleSendFile(tcpStack, args[1], args[2], args[3])
		case "rf":
			if len(args) != 3 {
				fmt.Println("Usage: rf <dest file> <port>")
				continue
			}
			handleReceiveFile(tcpStack, args[1], args[2])
		case "exit":
			fmt.Println("Exiting program")
			os.Exit(0)
		default:
			fmt.Println("Unknown command")
		}
	}
}

func handleListInterfaces(ipStack *host_protocol.IPStack) {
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

func handleListNeighbors(ipStack *host_protocol.IPStack) {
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

func handleListRoutes(ipStack *host_protocol.IPStack) {
	fmt.Println("T       Prefix   Next hop   Cost")
	routes := ipStack.GetRoutes()
	for _, route := range routes {
		var t string
		var cost string
		switch route.Type {
		case host_protocol.RouteTypeLocal:
			t = "L"
			cost = "0"
			fmt.Printf("%s  %s   LOCAL:%s     %s\n", t, route.Prefix, route.InterfaceName, cost)
		case host_protocol.RouteTypeStatic:
			t = "S"
			cost = "-"
			fmt.Printf("%s  %s   %s      %s\n", t, route.Prefix, route.NextHop, cost)
		default:
			// Host does not handle other types of routes
		}
	}
}

func handleInterfaceDown(ipStack *host_protocol.IPStack, ifname string) {
	err := ipStack.SetInterfaceState(ifname, false)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
	}
}

func handleInterfaceUp(ipStack *host_protocol.IPStack, ifname string) {
	err := ipStack.SetInterfaceState(ifname, true)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
	}
}

func handleTCPConnect(tcpStack *tcp.TCPStack, vipStr, portStr string) {
	vip, err := netip.ParseAddr(vipStr)
	if err != nil {
		fmt.Printf("Invalid IP address: %v\n", err)
		return
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		fmt.Printf("Invalid port number: %v\n", err)
		return
	}
	_, err = tcpStack.Connect(vip, uint16(port))
	if err != nil {
		fmt.Printf("Connection failed: %v\n", err)
		return
	}
}

func handleTCPAccept(tcpStack *tcp.TCPStack, portStr string) {
	port, err := strconv.Atoi(portStr)
	if err != nil {
		fmt.Printf("Invalid port number: %v\n", err)
		return
	}
	err = tcpStack.ListenAndAccept(uint16(port))
	if err != nil {
		fmt.Printf("Failed to listen: %v\n", err)
	}
}

func handleTCPSend(tcpStack *tcp.TCPStack, sidStr, message string) {
	sid, err := strconv.Atoi(sidStr)
	if err != nil {
		fmt.Printf("Invalid Socket ID: %v\n", err)
		return
	}
	n, err := tcpStack.Send(sid, []byte(message))
	if err != nil {
		fmt.Printf("Failed to send: %v\n", err)
		return
	}
	fmt.Printf("Sent %d bytes\n", n)
}

func handleTCPReceive(tcpStack *tcp.TCPStack, sidStr, numBytesStr string) {
	sid, err := strconv.Atoi(sidStr)
	if err != nil {
		fmt.Printf("Invalid Socket ID: %v\n", err)
		return
	}
	numBytes, err := strconv.Atoi(numBytesStr)
	if err != nil {
		fmt.Printf("Invalid number of bytes: %v\n", err)
		return
	}
	data, err := tcpStack.Receive(sid, numBytes)
	if err != nil {
		fmt.Printf("Failed to receive: %v\n", err)
		return
	}
	fmt.Printf("Read %d bytes: %s\n", len(data), string(data))
}

func handleTCPClose(tcpStack *tcp.TCPStack, sidStr string) {
	sid, err := strconv.Atoi(sidStr)
	if err != nil {
		fmt.Printf("Invalid Socket ID: %v\n", err)
		return
	}
	err = tcpStack.Close(sid)
	if err != nil {
		fmt.Printf("Failed to close: %v\n", err)
		return
	}
}

func handleListSockets(tcpStack *tcp.TCPStack) {
	fmt.Println("SID      LAddr LPort      RAddr RPort       Status")
	sockets := tcpStack.ListSockets()
	for _, s := range sockets {
		fmt.Printf("  %d   %s  %d   %s %d  %s\n",
			s.ID, s.LocalAddr, s.LocalPort, s.RemoteAddr, s.RemotePort, s.Status)
	}
}

func handleSendFile(tcpStack *tcp.TCPStack, filePath, addrStr, portStr string) {
	vip, err := netip.ParseAddr(addrStr)
	if err != nil {
		fmt.Printf("Invalid IP address: %v\n", err)
		return
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		fmt.Printf("Invalid port number: %v\n", err)
		return
	}
	go func() {
		totalBytes, err := tcpStack.SendFile(filePath, vip, uint16(port))
		if err != nil {
			fmt.Printf("Failed to send file: %v\n", err)
			return
		}
		fmt.Printf("Sent %d total bytes\n", totalBytes)
	}()
}

func handleReceiveFile(tcpStack *tcp.TCPStack, destFile, portStr string) {
	port, err := strconv.Atoi(portStr)
	if err != nil {
		fmt.Printf("Invalid port number: %v\n", err)
		return
	}
	go func() {
		totalBytes, err := tcpStack.ReceiveFile(destFile, uint16(port))
		if err != nil {
			fmt.Printf("Failed to receive file: %v\n", err)
			return
		}
		fmt.Printf("Received %d total bytes\n", totalBytes)
	}()
}
