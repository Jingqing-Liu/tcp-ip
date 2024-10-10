package protocol

import (
	"fmt"
	"net/netip"
)

func (ipStack *IPStack) SendIPPacket(dst netip.Addr, protocolNum uint8, data []byte) error {
	// TODO: build findRoute
	route, err := ipStack.findRoute(dst)
	if err != nil {
		return err
	}

	// TODO: build findInterface
	iface, err := ipStack.findInterface()
	if err != nil {
		return err
	}

	// TODO: build buildIPHeader
	ipHeaderBytes, err := buildIPHeader()
	if err != nil {
		return err
	}

	packet := append(...)

	// TODO: build sendPacket
	err = iface.sendPacket()
	if err != nil {
		return err
	}

	fmt.Printf("Send packet to %s via interface %s, destination %s\n",
		iface.Name, route.NextHop, dst)
	return nil
}

func (ipStack *IPStack) findRoute(dst netip.Addr) (*Route, error) {
	var selectedRoute *Route
	longestPrefixLen := -1
	for _, route := range ipStack.Routes {
		if route.Prefix.Contains(dst) {
			// selectedRoute is a pointer to a Route
			// route.Prefix.Bits() returns the number of bits in the prefix
			// if route.Prefix.Bits() > longestPrefixLen, then set selectedRoute to route
			// set longestPrefixLen to route.Prefix.Bits()
			if route.Prefix.Bits() > longestPrefixLen {
				selectedRoute = &route
				longestPrefixLen = route.Prefix.Bits()
			}
		}
	}
	// if no routes to host, return error
	if selectedRoute == nil {
		return nil, fmt.Errorf("no routes to host %s", dst)
	}
	return selectedRoute, nil
}