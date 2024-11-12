package main

import (
	"flag"
	"fmt"
	"ip-team-26-love-and-peace/pkg/lnxconfig"
	"ip-team-26-love-and-peace/pkg/protocol"
	"ip-team-26-love-and-peace/pkg/repl/host_repl"
	"ip-team-26-love-and-peace/pkg/tcp"
	"os"
)

func main() {
	// Parse command line arguments
	configPath := flag.String("config", "", "config file path")
	flag.Parse()

	if *configPath == "" {
		fmt.Println("Please use -config <path> to specify the config file path")
		os.Exit(1)
	}
	// fmt.Println("Config file path:", *configPath)

	// Load config
	cfg, err := lnxconfig.ParseConfig(*configPath)
	if err != nil {
		fmt.Printf("Failed to load config: %v\n", err)
		os.Exit(1)
	}
	// fmt.Println("Config file loaded successfully")

	// fmt.Println("Starting to initialize IP protocol stack")
	// Initialize IP protocol stack
	ipStack, err := protocol.Initialize(cfg)
	if err != nil {
		fmt.Printf("Initialize IP stack failed: %v\n", err)
		os.Exit(1)
	}
	// fmt.Println("IP protocol stack initialized successfully")

	// Register protocol handlers
	ipStack.RegisterRecvHandler(0, protocol.HandleReceiveProtocol)
	// fmt.Println("Protocol handlers registered successfully")

	// Initialize TCPManager and TCPProtocol
	tcpManager := tcp.NewTCPManager()
	tcpProto := tcp.NewTCPProtocol(ipStack, tcpManager)

	// Set the tcpProto reference in tcpManager
	tcpManager.SetTCPProtocol(tcpProto)

	// Register TCP handler in IP stack for protocol number of TCP
	ipStack.RegisterRecvHandler(uint8(tcp.IpProtoTcp), func(ipHeader *protocol.IPHeader, payload []byte) {
		// Call tcpProto's ReceiveIPPacket method
		tcpProto.ReceiveIPPacket(ipHeader.Header, payload)
	})

	// Start command line interface (REPL)
	host_repl.StartREPL(ipStack, tcpManager, tcpProto)
}
