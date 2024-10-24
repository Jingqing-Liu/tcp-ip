package router_protocol

import (
	"fmt"
	"ip-team-26-love-and-peace/pkg/lnxconfig"
	"ip-team-26-love-and-peace/pkg/protocol"
	"net/netip"
)

// Create a new router instance
func NewRouter(ipStack *protocol.IPStack, cfg *lnxconfig.IPConfig) *Router {
	router := &Router{
		IpStack:   ipStack,
		Cfg:       cfg,
		Routes:    make(map[string]*RouteEntry),
		Neighbors: make([]RIPNeighbor, 0),
	}

	// Initializing the Neighborhood List
	for _, neighborIP := range cfg.RipNeighbors {
		router.Neighbors = append(router.Neighbors, RIPNeighbor{
			Addr: neighborIP,
		})
	}

	// Initialize the RIP protocol instance
	router.Rip = NewRIPProtocol(router)

	return router
}

// Start the router
func (r *Router) Start() {
	// Initialize local direct routes
	r.initLocalRoutes()

	// Start RIP protocol
	r.Rip.Start()
}

// Set the interface state
func (r *Router) SetInterfaceState(ifname string, state bool) {
	err := r.IpStack.SetInterfaceState(ifname, state)
	if err != nil {
		fmt.Printf("Set interface state failed: %v\n", err)
		return
	}
	// Update local directly connected routes after an interface state change
	if state {
		// Interface enabled, add local direct routing
		for _, iface := range r.IpStack.Interfaces {
			if iface.Name == ifname {
				routeKey := iface.IPPrefix.String()
				r.Routes[routeKey] = &RouteEntry{
					Prefix:    iface.IPPrefix,
					NextHop:   netip.Addr{},
					Cost:      0,
					Interface: iface.Name,
				}
				// Synchronize updates to ipStack.routes
				r.IpStack.AddRoute(protocol.Route{
					Prefix:        iface.IPPrefix,
					NextHop:       netip.Addr{},
					InterfaceName: iface.Name,
				})
				break
			}
		}
	} else {
		// Interface disabled, local directly connected routes removed
		for _, iface := range r.IpStack.Interfaces {
			if iface.Name == ifname {
				routeKey := iface.IPPrefix.String()
				delete(r.Routes, routeKey)
				// Removing routes from ipStack.routes
				r.IpStack.RemoveRoute(iface.IPPrefix)
				break
			}
		}
	}
}

// Displaying Interface Information
func (r *Router) ShowInterfaces() {
	fmt.Println("Name  Addr/Prefix State")
	for _, iface := range r.IpStack.Interfaces {
		state := "up"
		if !iface.IsUp {
			state = "down"
		}
		addrPrefix := iface.IPPrefix
		fmt.Printf(" %s  %s  %s\n", iface.Name, addrPrefix, state)
	}
}

// Display routing table
func (r *Router) ShowRoutes() {
	fmt.Println("T       Prefix           Next hop     Cost")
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

func (r *Router) AddRoute(prefix netip.Prefix, nextHop netip.Addr, cost uint32, ifaceName string) {
	routeKey := prefix.String()
	r.mu.Lock()
	r.Routes[routeKey] = &RouteEntry{
		Prefix:    prefix,
		NextHop:   nextHop,
		Cost:      cost,
		Interface: ifaceName,
		Timer:     &TimerEntry{}, // Initialize Timer
	}
	r.mu.Unlock()
	// Synchronize updates to ipStack.routes
	r.IpStack.AddRoute(protocol.Route{
		Prefix:        prefix,
		NextHop:       nextHop,
		InterfaceName: ifaceName,
	})
}

// Remove routes from the router's routing table and ipStack.routes
func (r *Router) RemoveRoute(prefix netip.Prefix) {
	routeKey := prefix.String()
	r.mu.Lock()
	delete(r.Routes, routeKey)
	r.mu.Unlock()
	// Remove routes from ipStack.routes
	r.IpStack.RemoveRoute(prefix)
}

// ******************** END PUBLIC *********************************************

// Initialize local direct routes
func (r *Router) initLocalRoutes() {
	for _, iface := range r.IpStack.Interfaces {
		if iface.IsUp {
			routeKey := iface.IPPrefix.String()
			r.Routes[routeKey] = &RouteEntry{
				Prefix:    iface.IPPrefix,
				NextHop:   netip.Addr{}, // Local direct connection, no next hop
				Cost:      0,
				Interface: iface.Name,
				Timer:     &TimerEntry{}, // Initialize Timer
			}
			// Synchronized update ipStack.routes
			r.IpStack.AddRoute(protocol.Route{
				Prefix:        iface.IPPrefix,
				NextHop:       netip.Addr{},
				InterfaceName: iface.Name,
			})
		}
	}
}
