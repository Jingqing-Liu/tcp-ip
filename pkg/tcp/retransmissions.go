package tcp

import (
	"fmt"
	"time"
)

// RetransmissionSegment represents a segment that needs to be retransmitted.
type RetransmissionSegment struct {
	seqNum          uint32
	data            []byte
	sendTime        time.Time
	retransmitCount int
	RTO             time.Duration
}

// ReceivedSegment represents a segment that has been received.
type ReceivedSegment struct {
	seqNum uint32
	data   []byte
}

// startRetransmissionTimer initializes the retransmission timer with the current RTO.
func (socket *TCPSocket) startRetransmissionTimer() {
	socket.retransmissionTimer = time.AfterFunc(socket.RTO, func() {
		socket.handleRetransmissionTimeout()
	})
}

const (
	MaxRetransmissions = 5
	MaxRTO             = 60 * time.Second
	RTO_min            = 100 * time.Millisecond
)

// handleRetransmissionTimeout handles the timeout event for retransmissions.
func (socket *TCPSocket) handleRetransmissionTimeout() {
	socket.mu.Lock()
	defer socket.mu.Unlock()

	if len(socket.retransmissionQueue) == 0 {
		return
	}

	segment := &socket.retransmissionQueue[0]
	segment.retransmitCount++
	if segment.retransmitCount > MaxRetransmissions {
		// Exceeded maximum retransmissions, closing the socket.
		socket.State = StateClosed
		socket.manager.RemoveSocket(socket.ID)
		return
	}

	// Check if the send window is sufficient for retransmission.
	if socket.SendWindowSize < uint16(len(segment.data)) {
		// Window is too small, wait for window update before retransmitting.
		fmt.Printf("Socket %d: Receiver window (%d) too small for retransmission (%d). Waiting...\n",
			socket.ID, socket.SendWindowSize, len(segment.data))
		// Restart the timer to attempt retransmission later.
		socket.startRetransmissionTimer()
		return
	}

	// Double RTO up to the maximum RTO.
	socket.RTO *= 2
	if socket.RTO > MaxRTO {
		socket.RTO = MaxRTO
	}

	// Retransmit the segment.
	err := socket.tcpProto.sendTCPPacketWithSeqNum(socket, segment.seqNum, segment.data)
	if err != nil {
		fmt.Printf("Failed to retransmit segment: %v\n", err)
	}

	// Update sendTime to the current time.
	segment.sendTime = time.Now()

	// Restart the retransmission timer.
	socket.startRetransmissionTimer()
}

// removeAcknowledgedSegments removes segments from the retransmission queue that have been acknowledged.
func (socket *TCPSocket) removeAcknowledgedSegments(ackNum uint32) {
	newQueue := []RetransmissionSegment{}
	for _, segment := range socket.retransmissionQueue {
		segmentEndSeqNum := segment.seqNum + uint32(len(segment.data))
		if segmentEndSeqNum <= ackNum {
			// Segment has been acknowledged.
			sampleRTT := time.Since(segment.sendTime)
			socket.updateRTT(sampleRTT)
		} else {
			newQueue = append(newQueue, segment)
		}
	}
	socket.retransmissionQueue = newQueue
}

// updateRTT updates the estimated RTT and deviation based on the sample RTT.
func (socket *TCPSocket) updateRTT(sampleRTT time.Duration) {
	alpha := 0.125
	beta := 0.25

	if socket.estimatedRTT == 0 {
		// Initialize RTT estimations if they haven't been set yet.
		socket.estimatedRTT = sampleRTT
		socket.devRTT = sampleRTT / 2
	} else {
		// Update the estimated RTT using the exponential weighted moving average.
		socket.estimatedRTT = time.Duration((1-alpha)*float64(socket.estimatedRTT) + alpha*float64(sampleRTT))
		// Update the RTT deviation.
		socket.devRTT = time.Duration((1-beta)*float64(socket.devRTT) + beta*float64(absDuration(sampleRTT-socket.estimatedRTT)))
	}

	// Calculate the new RTO based on the updated RTT estimations.
	socket.RTO = socket.estimatedRTT + 4*socket.devRTT
	if socket.RTO < RTO_min {
		socket.RTO = RTO_min
	} else if socket.RTO > MaxRTO {
		socket.RTO = MaxRTO
	}
}

// absDuration returns the absolute value of a time.Duration.
func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// processEarlyArrivals processes segments that have arrived out of order.
func (socket *TCPSocket) processEarlyArrivals() {
	expectedSeqNum := socket.AckNum

	for {
		found := false
		var index int
		var segment ReceivedSegment

		// Search for the segment that matches the expected sequence number.
		for i, seg := range socket.earlyArrivalQueue {
			if seg.seqNum == expectedSeqNum {
				found = true
				index = i
				segment = seg
				break
			}
		}

		if found {
			// Remove the segment from the early arrival queue.
			socket.earlyArrivalQueue = append(socket.earlyArrivalQueue[:index], socket.earlyArrivalQueue[index+1:]...)

			// Append the data to the receive buffer.
			socket.ReceiveBuffer = append(socket.ReceiveBuffer, segment.data...)
			// Update the acknowledgment number.
			socket.AckNum += uint32(len(segment.data))
			// Decrease the receive window size.
			socket.RecvWindowSize -= uint16(len(segment.data))

			// Signal that data is available for processing.
			select {
			case socket.dataAvailable <- struct{}{}:
			default:
			}

			// Update the expected sequence number for the next segment.
			expectedSeqNum = socket.AckNum
		} else {
			// No matching segment found; exit the loop.
			break
		}
	}
}
