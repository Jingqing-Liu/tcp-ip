package host_repl

import (
	"bufio"
	"fmt"
	"ip-team-26-love-and-peace/pkg/protocol"
	"net/netip"
	"os"
	"strings"
)

// StartREPL starts the command line interface (REPL).
func StartREPL(ipStack *protocol.IPStack) {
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
