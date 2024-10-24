package router_protocol

import (
	"encoding/binary"
	"fmt"
	"ip-team-26-love-and-peace/pkg/protocol"
	"net"
	"net/netip"
	"time"
)

// Create a new RIPProtocol instance
func NewRIPProtocol(router *Router) *RIPProtocol {
	rip := &RIPProtocol{
		router:            router,
		updateChan:        make(chan *RIPMessage, 100),
		triggeredUpdateCh: make(chan struct{}, 1),
	}
	return rip
}

// Start RIP Protocol
func (rip *RIPProtocol) Start() {
	// register handler
	rip.router.IpStack.RegisterRecvHandler(RIPProtocolNumber, rip.handleRIPPacket)

	// send RIP request
	rip.sendRIPRequest()

	// start periodic update
	go rip.periodicUpdate()

	// process updates
	go rip.processUpdates()
}

// ******************** END PUBLIC *********************************************

// handleRIPPacket handles RIP packets
func (rip *RIPProtocol) handleRIPPacket(header *protocol.IPHeader, payload []byte) {
	// parse RIP message
	msg, err := parseRIPMessage(payload)
	if err != nil {
		fmt.Printf("parseRIPMessage failed: %v\n", err)
		return
	}
	msg.From = header.Header.Src

	// send to updateChan
	rip.updateChan <- msg
}

// parseRIPMessage
func parseRIPMessage(data []byte) (*RIPMessage, error) {
	if len(data) < 4 {
		return nil, fmt.Errorf("RIP message length is less than 4")
	}

	msg := &RIPMessage{}
	msg.Command = binary.BigEndian.Uint16(data[0:2])
	msg.NumEntries = binary.BigEndian.Uint16(data[2:4])

	offset := 4
	for i := 0; i < int(msg.NumEntries); i++ {
		if len(data) < offset+12 {
			return nil, fmt.Errorf("RIP message entry length is less than 12")
		}
		entry := RIPEntity{
			Cost:    binary.BigEndian.Uint32(data[offset : offset+4]),
			Address: binary.BigEndian.Uint32(data[offset+4 : offset+8]),
			Mask:    binary.BigEndian.Uint32(data[offset+8 : offset+12]),
		}
		msg.Entries = append(msg.Entries, entry)
		offset += 12
	}

	return msg, nil
}

// processUpdates
func (rip *RIPProtocol) processUpdates() {
	for msg := range rip.updateChan {
		// process update
		switch msg.Command {
		case RIPRequest:
			// send RIP response
			rip.sendRIPResponseTo(msg.From, false)
		case RIPResponse:
			// receive RIP response
			rip.updateRoutingTable(msg)
		default:
			fmt.Printf("received unknown RIP command: %d\n", msg.Command)
		}
	}
}

// updateRoutingTable
func (rip *RIPProtocol) updateRoutingTable(msg *RIPMessage) {
	for _, entry := range msg.Entries {
		addrBytes := make([]byte, 4)
		binary.BigEndian.PutUint32(addrBytes, entry.Address)
		ipAddr, _ := netip.AddrFromSlice(addrBytes)

		maskBytes := make([]byte, 4)
		binary.BigEndian.PutUint32(maskBytes, entry.Mask)
		maskIP := net.IP(maskBytes)
		prefixLen, _ := net.IPMask(maskIP.To4()).Size()

		prefix := netip.PrefixFrom(ipAddr, prefixLen)
		key := prefix.String()
		cost := entry.Cost

		if cost >= RIPInfinity {
			continue
		}

		existingEntry, exists := rip.router.Routes[key]
		newCost := cost + 1

		if newCost > RIPInfinity {
			newCost = RIPInfinity
		}

		if !exists || newCost < existingEntry.Cost {
			// update route
			rip.router.AddRoute(prefix, msg.From, newCost, "")
			// reset route timer
			rip.resetRouteTimer(key)
			// trigger update
			rip.triggeredUpdate()

		} else if exists && existingEntry.NextHop == msg.From {
			if existingEntry.Cost != newCost {
				existingEntry.Cost = newCost
				// trigger update
				rip.triggeredUpdate()
			}
			// reset route timer
			rip.resetRouteTimer(key)
		}
	}
}

// startGarbageCollection
func (rip *RIPProtocol) startGarbageCollection(key string) {
	// rip.router.mu.Lock()
	entry := rip.router.Routes[key]
	// rip.router.mu.Unlock()
	select {
	case <-time.After(2 * rip.router.Cfg.RipTimeoutThreshold):
		// delete route
		rip.router.RemoveRoute(entry.Prefix)
	case _, ok := <-entry.Timer.GarbageChan:
		if !ok {
			return
		}
		// reset route timer, stop
	}
}

// resetRouteTimer
func (rip *RIPProtocol) resetRouteTimer(key string) {
	entry := rip.router.Routes[key]
	if entry == nil {
		fmt.Printf("resetRouteTimer: route entry for key %s not found\n", key)
		return
	}
	if entry.Timer == nil {
		entry.Timer = &TimerEntry{}
	}
	if entry.Timer.Timer != nil {
		entry.Timer.Timer.Stop()
	}

	// close garbage collection channel *************************
	if entry.Timer.GarbageChan != nil {
		close(entry.Timer.GarbageChan)
		entry.Timer.GarbageChan = nil
	}

	entry.Timer.Timer = time.AfterFunc(rip.router.Cfg.RipTimeoutThreshold, func() {
		// router time out
		rip.routeTimeout(key)
	})
}

// routeTimeout
func (rip *RIPProtocol) routeTimeout(key string) {
	entry, exists := rip.router.Routes[key]
	if !exists {
		return
	}
	// make cost infinity
	entry.Cost = RIPInfinity
	// trigger update
	rip.triggeredUpdate()
	// start garbage collection timer
	entry.Timer.GarbageChan = make(chan struct{})
	if entry.Timer.GarbageChan == nil {
		entry.Timer.GarbageChan = make(chan struct{})
		go rip.startGarbageCollection(key)
	}
}

// triggeredUpdate
func (rip *RIPProtocol) triggeredUpdate() {
	select {
	case rip.triggeredUpdateCh <- struct{}{}:
	default:
	}
}

// periodicUpdate
func (rip *RIPProtocol) periodicUpdate() {
	ticker := time.NewTicker(rip.router.Cfg.RipPeriodicUpdateRate)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			rip.sendRIPResponse(false)
		case <-rip.triggeredUpdateCh:
			rip.sendRIPResponse(true)
		}
	}
}

// sendRIPRequest
func (rip *RIPProtocol) sendRIPRequest() {
	message := &RIPMessage{
		Command:    RIPRequest,
		NumEntries: 0,
		Entries:    nil,
	}

	for _, neighbor := range rip.router.Neighbors {

		rip.sendRIPMessage(neighbor.Addr, message)
	}
}

// sendRIPResponse
func (rip *RIPProtocol) sendRIPResponse(triggered bool) {
	for _, neighbor := range rip.router.Neighbors {
		rip.sendRIPResponseTo(neighbor.Addr, triggered)
	}
}

// sendRIPResponseTo neighbor
func (rip *RIPProtocol) sendRIPResponseTo(dest netip.Addr, _ bool) {
	message := &RIPMessage{
		Command:    RIPResponse,
		NumEntries: 0,
		Entries:    make([]RIPEntity, 0),
	}

	// make RIP message
	for _, entry := range rip.router.Routes {
		// implement Split Horizon with Poison Reverse
		routeCost := entry.Cost

		if entry.NextHop == dest && entry.NextHop.IsValid() {
			routeCost = RIPInfinity
		}

		if routeCost >= RIPInfinity {
			routeCost = RIPInfinity
		}

		addrBytes := entry.Prefix.Addr().As4()
		mask := prefixLenToMask(entry.Prefix.Bits())
		message.Entries = append(message.Entries, RIPEntity{
			Cost:    routeCost,
			Address: binary.BigEndian.Uint32(addrBytes[:]),
			Mask:    mask,
		})
	}
	message.NumEntries = uint16(len(message.Entries))

	// send RIP message
	rip.sendRIPMessage(dest, message)
}

// Converting prefix lengths to subnet masks
func prefixLenToMask(prefixLen int) uint32 {
	mask := uint32(0xFFFFFFFF) << (32 - prefixLen)
	return mask
}

// sendRIPMessage
func (rip *RIPProtocol) sendRIPMessage(dest netip.Addr, msg *RIPMessage) {
	// serialize RIP message
	data, err := serializeRIPMessage(msg)
	if err != nil {
		fmt.Printf("serializeRIPMessage failed: %v\n", err)
		return
	}

	// Sending messages through the IP stack
	_ = rip.router.IpStack.SendIPPacket(dest, RIPProtocolNumber, data)
	// if err != nil {
	// 	fmt.Printf("sendRIPMessage failed: %v\n", err)
	// }
}

// serializeRIPMessage
func serializeRIPMessage(msg *RIPMessage) ([]byte, error) {
	buf := make([]byte, 4+len(msg.Entries)*12)
	binary.BigEndian.PutUint16(buf[0:2], msg.Command)
	binary.BigEndian.PutUint16(buf[2:4], msg.NumEntries)

	offset := 4
	for _, entry := range msg.Entries {
		binary.BigEndian.PutUint32(buf[offset:offset+4], entry.Cost)
		binary.BigEndian.PutUint32(buf[offset+4:offset+8], entry.Address)
		binary.BigEndian.PutUint32(buf[offset+8:offset+12], entry.Mask)
		offset += 12
	}
	return buf, nil
}
