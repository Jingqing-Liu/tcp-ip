package protocol

import (
	"fmt"
	"ip-team-26-love-and-peace/pkg/lnxconfig"
	"ip-team-26-love-and-peace/pkg/tcp"
	"net"
	"net/netip"
)

var _ tcp.IPHandler = (*IPStack)(nil)

func (ipStack *IPStack) GetLocalIP() netip.Addr {
	return ipStack.Interfaces[0].IPAddr
}

// Initialize initializes the IP protocol stack.
func Initialize(cfg *lnxconfig.IPConfig) (*IPStack, error) {
	// fmt.Println("Initializing IP protocol stack")
	ipStack := &IPStack{
		handlers:   make(map[uint8]HandlerFunc),
		packetChan: make(chan Packet, 100),
	}

	// Create interfaces
	for _, ifaceConfig := range cfg.Interfaces {
		// fmt.Printf("Creating interface %s\n", ifaceConfig.Name)
		iface, err := createInterface(ifaceConfig, cfg.Neighbors)
		if err != nil {
			return nil, err
		}
		ipStack.Interfaces = append(ipStack.Interfaces, iface)

		// Add local route
		route := Route{
			Prefix:        ifaceConfig.AssignedPrefix.Masked(),
			NextHop:       netip.Addr{},
			Type:          RouteTypeLocal,
			InterfaceName: iface.Name,
		}
		ipStack.routes = append(ipStack.routes, route)
		// fmt.Printf("Interface %s created\n", iface.Name)
	}

	// Add static routes
	for prefix, nextHop := range cfg.StaticRoutes {
		// fmt.Printf("Adding static route %s via %s\n", prefix, nextHop)
		route := Route{
			Prefix:  prefix.Masked(),
			NextHop: nextHop,
			Type:    RouteTypeStatic,
		}
		ipStack.routes = append(ipStack.routes, route)
	}

	// Start Goroutine to receive packets
	for _, iface := range ipStack.Interfaces {
		go ipStack.receivePackets(iface)
	}

	// Start Goroutine to process packets
	go ipStack.processPackets()

	// fmt.Println("IP protocol stack initialized")
	return ipStack, nil
}

// ******************** END PUBLIC *********************************************

// createInterface creates a network interface.
func createInterface(ifaceConfig lnxconfig.InterfaceConfig, neighborsConfig []lnxconfig.NeighborConfig) (*Interface, error) {
	// fmt.Printf("Starting to create interface %s, bound to UDP address %s\n", ifaceConfig.Name, ifaceConfig.UDPAddr)

	// Convert netip.AddrPort to *net.UDPAddr
	udpAddr := &net.UDPAddr{
		IP:   net.ParseIP(ifaceConfig.UDPAddr.Addr().String()),
		Port: int(ifaceConfig.UDPAddr.Port()),
	}

	// Create UDP connection
	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to listen on UDP address %s: %v", udpAddr.String(), err)
	}

	iface := &Interface{
		Name:     ifaceConfig.Name,
		IPAddr:   ifaceConfig.AssignedIP,
		IPPrefix: ifaceConfig.AssignedPrefix,
		UDPAddr:  udpAddr,
		UDPConn:  conn,
		IsUp:     true,
	}

	// Add neighbors
	for _, neighborConfig := range neighborsConfig {
		if neighborConfig.InterfaceName == iface.Name {
			neighborUDPAddr := &net.UDPAddr{
				IP:   net.ParseIP(neighborConfig.UDPAddr.Addr().String()),
				Port: int(neighborConfig.UDPAddr.Port()),
			}
			neighbor := Neighbor{
				IPAddr:  neighborConfig.DestAddr,
				UDPAddr: neighborUDPAddr,
			}
			iface.Neighbors = append(iface.Neighbors, neighbor)
			// fmt.Printf("Added neighbor %s to interface %s\n", neighbor.IPAddr, iface.Name)
		}
	}

	// fmt.Printf("Interface %s created\n", iface.Name)
	return iface, nil
}

// RegisterRecvHandler registers a protocol handler.
func (ipStack *IPStack) RegisterRecvHandler(protocolNum uint8, handler HandlerFunc) {
	ipStack.handlers[protocolNum] = handler
}

// getHandler gets the protocol handler.
func (ipStack *IPStack) getHandler(protocolNum uint8) HandlerFunc {
	return ipStack.handlers[protocolNum]
}

// SetInterfaceState sets the interface state.
func (ipStack *IPStack) SetInterfaceState(ifname string, state bool) error {
	for _, iface := range ipStack.Interfaces {
		if iface.Name == ifname {
			iface.IsUp = state
			return nil
		}
	}
	return fmt.Errorf("interface %s not found", ifname)
}

// GetRoutes gets all routes.
func (ipStack *IPStack) GetRoutes() []Route {
	routesCopy := make([]Route, len(ipStack.routes))
	copy(routesCopy, ipStack.routes)
	return routesCopy
}
