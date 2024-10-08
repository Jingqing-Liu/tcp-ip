package main

import (
	"fmt"
	"log"
	"net"
)

const (
	MaxMessageSize = 1400
)

func main() {

	bindAddr := "127.0.0.1"
	bindPort := 5001

	// if len(os.Args) != 2 {
	// 	fmt.Printf("Usage:  %s <port>\n", os.Args[0])
	// 	os.Exit(1)
	// }

	// port := os.Args[1]

	// To read from a UDP socket, we need to bind it to the port
	// on which we want to receive data

	// Get the address structure for the address on which we want to listen
	bindAddrString := fmt.Sprintf("%s:%s", bindAddr, bindPort)
	bindLocalAddr, err := net.ResolveUDPAddr("udp4", bindAddrString)
	if err != nil {
		log.Panicln("Error resolving address:  ", err)
	}

	// Create a socket and bind it to the port on which we want to receive data
	_, err = net.ListenUDP("udp4", bindLocalAddr)
	if err != nil {
		log.Panicln("Could not bind to UDP port: ", err)
	}

}
