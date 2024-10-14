package main

import (
	"flag"
	"fmt"
	"ip-team-26-love-and-peace/pkg/host_protocol"
	"ip-team-26-love-and-peace/pkg/lnxconfig"
	"ip-team-26-love-and-peace/pkg/router_protocol"
	"ip-team-26-love-and-peace/pkg/router_repl"
	"os"
)

func main() {
	// Parse command line arguments
	configPath := flag.String("config", "", "Config file path")
	flag.Parse()

	if *configPath == "" {
		fmt.Println("Please specify the config file path using -config <path>")
		os.Exit(1)
	}

	// Load config
	cfg, err := lnxconfig.ParseConfig(*configPath)
	if err != nil {
		fmt.Printf("Parse config failed: %v\n", err)
		os.Exit(1)
	}

	// Initialize IP protocol stack
	ipStack, err := host_protocol.Initialize(cfg)
	if err != nil {
		fmt.Printf("Initialize IP stack failed: %v\n", err)
		os.Exit(1)
	}

	// initialize router
	router := router_protocol.NewRouter(ipStack, cfg)

	// start router
	router.Start()

	// start router repl
	router_repl.StartREPL(router)
}
