package protocol

import (
	"fmt"
	"net/netip"
)

func (ipStack *IPStack) SendIPPacket(dst netip.Addr, protocolNum uint8, data []byte) error {
	// TODO: build findRoute
	route, err := ipStack.findRoute()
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
