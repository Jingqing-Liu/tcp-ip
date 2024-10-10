package protocol

import (
	"fmt"
	"net/netip"
)

func (ipStack *IPStack) SendIPPacket(dst netip.Addr, protocolNum uint8, data []byte) error {
	route, err := ipStack.findRoute(dst)
	if err != nil {
		return err
	}

	iface, err := ipStack.findInterface(route.NextHop)
	if err != nil {
		return err
	}

	ipHeaderBytes, err := buildIPHeader(iface, dst, protocolNum, data)
	if err != nil {
		return err
	}

	packet := append(ipHeaderBytes, data...)

	err = iface.sendPacket(route.NextHop, packet)
	if err != nil {
		return err
	}

	fmt.Printf("Send packet to %s via interface %s, destination %s\n",
		iface.Name, route.NextHop, dst)
	return nil
}
