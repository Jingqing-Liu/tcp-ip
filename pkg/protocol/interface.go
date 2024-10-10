package protocol

import (
	"ip-team-26-love-and-peace/pkg/lnxconfig"
	"net"
)

func CreateInterface(interfaceConfig lnxconfig.InterfaceConfig, neighbors []lnxconfig.NeighborConfig) (*Interface, error) {
	udpAddr := &net.UDPAddr{
		IP:   net.IP(interfaceConfig.UDPAddr.Addr().AsSlice()),
		Port: int(interfaceConfig.UDPAddr.Port()),
	}
	udpConn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, err
	}

	itf := &Interface{
		Name:     interfaceConfig.Name,
		IPPrefix: interfaceConfig.AssignedPrefix,
		UDPAddr:  udpAddr,
		UDPConn:  udpConn,
	}

	for _, neighborConfig := range neighbors {
		if neighborConfig.InterfaceName == interfaceConfig.Name {
			neighborUDPAddr := &net.UDPAddr{
				IP:   net.IP(neighborConfig.UDPAddr.Addr().AsSlice()),
				Port: int(neighborConfig.UDPAddr.Port()),
			}
			neighbor := Neighbor{
				IPAddr:  neighborConfig.DestAddr,
				UDPAddr: neighborUDPAddr,
			}
			itf.Neighbors = append(itf.Neighbors, neighbor)
		}
	}

	return itf, nil
}

func InitialInterface(interfaceConfig *lnxconfig.IPConfig) (*IPStack, error) {
	ipStack := &IPStack{
		Handlers: make(map[uint8]HandlerFunc),
	}

	for _, ifaceConfig := range interfaceConfig.Interfaces {
		itf, err := CreateInterface(ifaceConfig, interfaceConfig.Neighbors)
		if err != nil {
			return nil, err
		}
		ipStack.Interfaces = append(ipStack.Interfaces, itf)
	}

	for prefix, nextHop := range interfaceConfig.StaticRoutes {
		route := Route{
			Prefix:  prefix,
			NextHop: nextHop,
		}
		ipStack.Routes = append(ipStack.Routes, route)
	}

	//TODO: RIP

	//TODO: Implement receiving
	// ipStack.Receiving()

	return ipStack, nil
}
