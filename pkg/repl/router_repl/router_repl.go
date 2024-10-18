package router_repl

import (
	"bufio"
	"fmt"
	"ip-team-26-love-and-peace/pkg/router_protocol"
	"net/netip"
	"os"
	"strings"
)

func StartREPL(r *router_protocol.Router) {
	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Print("> ")
		line, err := reader.ReadString('\n')
		if err != nil {
			fmt.Printf("Read input error: %v\n", err)
			continue
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		args := strings.Fields(line)
		switch args[0] {
		case "li":
			// li: List interfaces
			handleListInterfaces(r)
		case "ln":
			// ln: List neighbors
			// Lists IP addresses of reachable neighbors. For interfaces that are up, lists each neighbor specified for that interface in the lnx file.
			handleListNeighbors(r)
		case "lr":
			// lr: List routes
			// List each node’s routes and cost information. The cost of each route depends on the route’s type, as described below.
			handleListRoutes(r)
		case "down":
			// down: Disable interface
			// Disable an interface. When disabled, no packets may be sent or received on this interface–this is equivalent to unplugging a cable from a port on the router.
			// When an interface is disabled, any UDP packets received on that interface MUST be dropped.
			if len(args) != 2 {
				fmt.Println("Usage: down <ifname>")
				continue
			}
			handleInterfaceDown(r, args[1])
		case "up":
			// up: Enable interface
			// Enable an interface. When enabled, a disabled interface returns to its enabled state and can now be used to send/receive packets.
			if len(args) != 2 {
				fmt.Println("Usage: up <ifname>")
				continue
			}
			handleInterfaceUp(r, args[1])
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
			err = r.IpStack.SendIPPacket(destIP, 0, []byte(message))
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

func handleListInterfaces(r *router_protocol.Router) {
	fmt.Println("Name  Addr/Prefix State")
	for _, iface := range r.IpStack.Interfaces {
		state := "up"
		if !iface.IsUp {
			state = "down"
		}
		addrPrefix := netip.PrefixFrom(iface.IPAddr, iface.IPPrefix.Bits())
		fmt.Printf(" %s  %s  %s\n", iface.Name, addrPrefix, state)
	}
}

func handleListNeighbors(r *router_protocol.Router) {
	fmt.Println("Iface          VIP          UDPAddr")
	for _, iface := range r.IpStack.Interfaces {
		if !iface.IsUp {
			continue
		}
		for _, neighbor := range iface.Neighbors {
			fmt.Printf(" %s     %s   %s\n", iface.Name, neighbor.IPAddr, neighbor.UDPAddr)
		}
	}
}

func handleListRoutes(r *router_protocol.Router) {
	fmt.Println("T       Prefix   Next hop   Cost")
	for _, entry := range r.Routes {
		var t string
		var nextHop string
		if entry.Cost == 0 {
			t = "L"
			nextHop = fmt.Sprintf("LOCAL:%s", entry.Interface)
		} else {
			t = "R"
			nextHop = entry.NextHop.String()
		}
		fmt.Printf("%s  %s   %s      %d\n", t, entry.Prefix, nextHop, entry.Cost)
	}
}

func handleInterfaceDown(r *router_protocol.Router, ifname string) {
	err := r.IpStack.SetInterfaceState(ifname, false)
	if err != nil {
		fmt.Printf("Error setting interface down: %v\n", err)
	}
}

func handleInterfaceUp(r *router_protocol.Router, ifname string) {
	err := r.IpStack.SetInterfaceState(ifname, true)
	if err != nil {
		fmt.Printf("Error setting interface up: %v\n", err)
	}
}
