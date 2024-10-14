package main

import (
	"flag"
	"fmt"
	"ip-team-26-love-and-peace/pkg/host_protocol"
	"ip-team-26-love-and-peace/pkg/host_repl"
	"ip-team-26-love-and-peace/pkg/lnxconfig"
	"ip-team-26-love-and-peace/pkg/tcp"
	"os"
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
	host_repl.StartREPL(ipStack, tcpStack)
}

// handleCustomProtocol handles packets of the custom protocol.
func handleCustomProtocol(header *host_protocol.IPHeader, payload []byte) {
	fmt.Printf("Received message from %s: %s\n", header.Header.Src.String(), string(payload))
}
