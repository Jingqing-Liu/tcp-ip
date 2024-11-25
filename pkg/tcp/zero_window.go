package tcp

import (
	"fmt"

	"github.com/google/netstack/tcpip/header"
)

func (socket *TCPSocket) zeroWindowProbeLoop() {
	for {
		select {
		case <-socket.zeroWindowProbeTicker.C:
			socket.mu.Lock()
			if socket.State != StateEstablished {
				socket.mu.Unlock()
				return
			}
			if len(socket.SendBuffer) > 0 {
				// 发送发送缓冲区中的下一个字节
				payload := socket.SendBuffer[:1]
				err := socket.tcpProto.sendTCPPacket(socket, header.TCPFlagAck, payload)
				if err != nil {
					fmt.Printf("Error sending zero-window probe: %v\n", err)
				} else {
					// fmt.Printf("Sent zero-window probe with data\n")
					// 更新发送序列号和发送缓冲区
					socket.SendBuffer = socket.SendBuffer[1:]
				}
			} else {
				// 没有数据可发送，发送一个空的ACK包
				err := socket.tcpProto.sendTCPPacket(socket, header.TCPFlagAck, nil)
				if err != nil {
					fmt.Printf("Error sending zero-window probe: %v\n", err)
				} else {
					// fmt.Printf("Sent zero-window probe with no data\n")
				}
			}
			socket.mu.Unlock()
		case <-socket.zeroWindowProbeDone:
			return
		}
	}
}
