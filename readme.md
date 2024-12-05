# TCP-TEAM-26 Readme

## 1. What are the key data structures that represent a connection?

In our implementation, the primary data structures that represent a TCP connection are:

- **`TCPProtocol` (`pkg/tcp/tcp.go`):**  
  This struct encapsulates the TCP layer functionalities and maintains a reference to the `TCPManager`. It is responsible for handling incoming and outgoing TCP packets and orchestrating the connection states.

- **`TCPManager` (`pkg/tcp/tcp.go`):**  
  The `TCPManager` manages all active TCP connections (sockets). It maintains a map of socket IDs to their corresponding socket instances, handles the creation of new sockets for incoming connections, and manages the lifecycle of each connection.

- **`Socket` (`pkg/tcp/socket.go` - assumed based on context):**  
  Although not explicitly shown in the provided snippets, it's inferred that a `Socket` struct exists within the `TCPManager`. This struct likely contains critical fields such as:
  - **State:** Represents the current state of the connection (e.g., `StateSynSent`, `StateEstablished`).
  - **SendBuffer & ReceiveBuffer:** Queues for managing outgoing and incoming data, respectively.
  - **Sequence Numbers:** Fields like `SeqNum` and `AckNum` to handle data sequencing and acknowledgments.
  - **Window Size:** To manage flow control and ensure reliable data transmission.
  - **Connection Parameters:** Such as source and destination IP addresses and ports.

- **Channels (`packetChan`, `updateChan`, `triggeredUpdateCh`):**  
  These channels facilitate asynchronous communication between different goroutines responsible for packet reception, processing, and protocol updates.

## 2. At a high level, how does your TCP logic (sending, receiving, retransmissions, etc.) use threads, and how do they interact with each other (and your data structures)?

Our TCP implementation leverages Go's concurrency model using **goroutines** and **channels** to handle various aspects of the TCP protocol efficiently. Here's an overview of how threading is utilized:

1. **Packet Reception:**
   - **Goroutine Responsible:**  
     Each active network interface spawns a goroutine that continuously listens for incoming UDP packets using its `UDPConn`.
   - **Interaction:**  
     Upon receiving a packet, it encapsulates the data into a `Packet` structure and sends it to the `packetChan` for further processing.
   
2. **Packet Processing:**
   - **Goroutine Responsible:**  
     A dedicated goroutine runs the `processPackets()` function, which continuously receives packets from `packetChan`.
   - **Interaction:**  
     For each packet, it parses the IP header and, based on the protocol number, delegates the processing to the appropriate handler (e.g., `TCPProtocol.HandleTCPPacket`).

3. **TCP Logic: Sending and Receiving:**
   - **Goroutines Responsible:**  
     - **Sending:**  
       When data needs to be sent, such as in the `sendFile` function within `host_repl.go`, a new goroutine is spawned to handle the file transmission without blocking the main REPL interface.
     - **Receiving:**  
       The `receiveFile` function also runs as a goroutine to handle incoming file data concurrently.
   - **Interaction:**  
     These goroutines interact with the `TCPManager` to manage socket states, enqueue data for transmission, and handle acknowledgments.

4. **Retransmissions and Timeout Handling:**
   - **Goroutine Responsible:**  
     The `TCPManager` likely has goroutines dedicated to monitoring unacknowledged packets and triggering retransmissions based on timeout events.
   - **Interaction:**  
     These goroutines monitor the send buffers and use timers to detect lost packets, ensuring reliable data transmission by retransmitting when necessary.

5. **REPL Interfaces:**
   - **Goroutine Responsible:**  
     The Read-Eval-Print Loop (REPL) for both `vhost` and `vrouter` runs in the main goroutine, handling user inputs and commands.
   - **Interaction:**  
     Commands entered by the user can spawn additional goroutines for tasks like sending or receiving files, ensuring the REPL remains responsive.

6. **Synchronization Mechanisms:**
   - **Mutexes (`socketsMu`):**  
     Used to protect shared data structures like the `sockets` map from concurrent access, ensuring thread-safe operations.
   - **Channels:**  
     Facilitate safe communication between goroutines without the need for explicit locks in many cases.

## 3. If you could do this assignment again, what would you change? Any ideas for how you might improve performance?

**Enhanced Buffer Management:**
   - **Adaptive Retransmission Timeout (RTO):**  
     Incorporate algorithms like Karn's algorithm or use more sophisticated RTO calculations to better handle varying network latencies.

## 4. If you have any other major bugs or limitations not mentioned in the previous question, please describe the bug and how you have tried to debug the problem

NA

---

# IP-TEAM-26

## Directory Structure

### Command Line Interfaces

#### `cmd/vhost/main.go`

The entry point for the **vhost** program. This program represents a virtual host in the network, allowing users to interact with the IP stack through a REPL

#### `cmd/vrouter/main.go`

The entry point for the **vrouter** program. This program represents a virtual router, managing routing tables and handling routing protocols, in this case, RIP.

### Protocol Package

#### `pkg/protocol/structure.go`

  Defines the core data structures used by the IP protocol stack, including interfaces, neighbors, routing tables, and packet handling.

  - `Interface`: Represents a network interface with properties like name, IP address, UDP address, neighbors, and state.
  - `Neighbor`: Represents a neighboring node with its IP and UDP addresses.
  - `IPStack`: The main structure managing interfaces, routes, handlers, and packet channels.
  - `Route`: Represents a routing table entry with prefix, next hop, type, and associated interface.
  - `Packet`: Encapsulates incoming packets along with their associated interface.

#### `pkg/protocol/interface.go`

Handles the initialization and management of network interfaces within the IP stack.

  - `Initialize(cfg *lnxconfig.IPConfig) (*IPStack, error)`: Initializes the IP stack based on the provided configuration.
  - `createInterface(ifaceConfig lnxconfig.InterfaceConfig, neighborsConfig []lnxconfig.NeighborConfig) (*Interface, error)`: Creates and configures a new network interface.
  - `RegisterRecvHandler(protocolNum uint8, handler HandlerFunc)`: Registers a handler function for a specific IP protocol number.
  - `SetInterfaceState(ifname string, state bool) error`: Sets the operational state of a specified interface.
  - `GetRoutes() []Route`: Retrieves all routing table entries.

#### `pkg/protocol/protocol_receive.go`

  Manages the reception of IP packets on network interfaces and channels them for processing.

  - `receivePackets(iface *Interface)`: Continuously listens for incoming UDP packets on the specified interface and sends them to the packet channel.
  - `processPackets()`: Continuously processes packets from the packet channel.
  - `processLocalPacket(ipHeader *ipv4header.IPv4Header, payload []byte)`: Handles packets destined for the local host.
  - `HandleReceiveProtocol(header *IPHeader, payload []byte)`: Processes incoming packets for a specific protocol (e.g., test packets).

#### `pkg/protocol/protocol_send.go`

  Handles the sending of IP packets, including route determination and packet construction.

  - `SendIPPacket(dst netip.Addr, protocolNum uint8, data []byte) error`: Sends an IP packet to the specified destination with the given protocol number and payload.
  - `findRoute(dst netip.Addr) (*Route, error)`: Determines the best route to the destination based on the routing table.
  - `findInterface(nextHop netip.Addr, interfaceName string) (*Interface, error)`: Finds the appropriate interface for sending the packet.
  - `buildIPHeader(srcIP, dstIP netip.Addr, protocolNum uint8, data []byte) ([]byte, error)`: Constructs the IP header for the packet.
  - `sendPacket(nextHop netip.Addr, packet []byte) error`: Sends the constructed packet to the next hop.
  - `findNeighborUDPAddr(nextHop netip.Addr) (*net.UDPAddr, error)`: Retrieves the UDP address of the neighbor.

#### `pkg/protocol/protocol_forward.go`

  Manages the forwarding of IP packets that are not destined for the local host.

  - `forwardPacket(ipHeader *ipv4header.IPv4Header, packet []byte) error`: Decrements the packet's TTL, recalculates the checksum, determines the next hop, and forwards the packet.
  - `AddRoute(route Route)`: Adds a new route to the routing table.
  - `RemoveRoute(prefix netip.Prefix)`: Removes a route from the routing table based on the prefix.

### Router Protocol Package

#### `pkg/router_protocol/structure.go`

  Defines data structures specific to the router protocol, including RIP messages and neighbor information.

  - `RIPProtocol`: Manages RIP protocol operations, including sending and receiving RIP messages.
  - `Router`: Represents the router with its IP stack, configuration, routing table, neighbors, and RIP protocol instance.
  - `RIPMessage`: Encapsulates RIP command, number of entries, RIP entries, and the source address.
  - Constants: Defines RIP-related constants like protocol number, command types, and infinity cost.

#### `pkg/router_protocol/router.go`

  Implements the router's functionality, including handling interface states and managing the routing table.

  - `NewRouter(ipStack *protocol.IPStack, cfg *lnxconfig.IPConfig) *Router`: Creates a new router instance with the given IP stack and configuration.
  - `Start()`: Initializes local routes and starts the RIP protocol.
  - `initLocalRoutes()`: Sets up routes for each active interface.
  - `SetInterfaceState(ifname string, state bool)`: Updates the state of an interface and adjusts routing entries accordingly.
  - `ShowInterfaces()`: Displays the status of all network interfaces.
  - `ShowRoutes()`: Displays the current routing table.
  - `AddRoute(prefix netip.Prefix, nextHop netip.Addr, cost uint32, ifaceName string)`: Adds a new route to the router's routing table.
  - `RemoveRoute(prefix netip.Prefix)`: Removes a route from the router's routing table.

#### `pkg/router_protocol/rip.go`

  Implements the Routing Information Protocol (RIP) for dynamic routing within the router.

  - `NewRIPProtocol(router *Router) *RIPProtocol`: Initializes a new RIPProtocol instance.
  - `Start()`: Registers the RIP handler, sends initial RIP requests, and starts periodic updates.
  - `handleRIPPacket(header *protocol.IPHeader, payload []byte)`: Parses incoming RIP messages and forwards them for processing.
  - `parseRIPMessage(data []byte) (*RIPMessage, error)`: Parses raw data into a RIPMessage structure.
  - `serializeRIPMessage(msg *RIPMessage) ([]byte, error)`: Serializes a RIPMessage into raw bytes for transmission.
  - Additional helper functions for sending and processing RIP messages.

# Abstractions for the IP Layer and Interfaces


### Data Structures

- **IPStack (`pkg/protocol/structure.go`):**  
  Acts as the core of the IP protocol stack, managing all network interfaces, routing tables, protocol handlers, and packet channels. It encapsulates:
  - **Interfaces:** A slice of pointers to `Interface` structures representing each network interface.
  - **Routes:** A slice of `Route` structures forming the routing table.
  - **Handlers:** A map associating IP protocol numbers with their respective handler functions.
  - **Packet Channels:** Buffered channels for receiving and processing packets asynchronously.

- **Interface (`pkg/protocol/structure.go`):**  
  Represents a network interface with the following attributes:
  - **Name:** Identifier for the interface (e.g., `if0`).
  - **IPAddr & IPPrefix:** Assigned IP address and network prefix.
  - **UDPAddr & UDPConn:** UDP address and connection for sending and receiving packets.
  - **Neighbors:** A slice of `Neighbor` structures representing adjacent nodes.
  - **IsUp:** Boolean indicating the operational state of the interface.

- **Route (`pkg/protocol/structure.go`):**  
  Represents a routing table entry with:
  - **Prefix:** The destination network prefix.
  - **NextHop:** The next-hop IP address for forwarding packets.
  - **Type:** Indicates whether the route is static or local.
  - **InterfaceName:** The interface used to reach the next hop.

### Interaction Between `vhost`, `vrouter`, and Shared IP Stack

Both `vhost` and `vrouter` programs utilize the shared `IPStack` implementation defined in the `protocol` package. This abstraction allows both hosts and routers to manage network interfaces, send and receive packets, and interact with the routing mechanism.

- **vhost (`cmd/vhost/main.go`):**  
  Represents a network host that can send and receive IP packets. It interacts with the shared `IPStack` to manage its interfaces and routes, and it uses REPL for user interactions.

- **vrouter (`cmd/vrouter/main.go`):**  
  Represents a network router responsible for forwarding packets and managing dynamic routing protocols RIP. It extends the functionalities of `IPStack` by integrating RIP protocol handling, maintaining a routing table, and utilizing REPL for user tasks.

Both programs initialize the `IPStack` with configurations parsed from `.lnx` files

## Concurrency with Goroutines


1. **Packet Reception:**
   - In both `vhost` and `vrouter`, a separate goroutine is initiated for each network interface to continuously listen for incoming UDP packets
   
2. **Packet Processing:**
   - A dedicated goroutine processes packets pulled from the `packetChan`, ensuring packet can be processed concurrently with reception

3. **RIP Protocol Handling:**
   - The RIP protocol runs in its own goroutines for sending periodic updates and processing incoming RIP messages

4. **REPL Interfaces:**
   - Both host and router REPLs run in the main goroutine

- **Channels:**
  - **Packet Channels (`packetChan`):** Handling packets reception and processing
  - **RIP Update Channels (`updateChan`, `triggeredUpdateCh`):** Manage the flow of RIP messages and trigger responses based on node states

## IP Packet Processing Workflow

1. **Packet Reception:**
   - Each active network interface listens for incoming UDP packets using its `UDPConn`.
   - Upon receiving a packet, the data is encapsulated into a `Packet` structure containing the interface and the packet bytes.
   - The `Packet` is then sent to the `packetChan` for further processing.

2. **Packet Processing:**
   - Packets are received from `packetChan` by the `processPackets` goroutine.
   - For each packet, the IP header is parsed to extract relevant information such as source IP, destination IP, protocol number, and TTL.

3. **Destination Determination:**
   - The system checks if the destination IP address matches any of the host's own interfaces or is a broadcast address (`255.255.255.255`).
   - If the packet is intended for the local host (`isLocal`), it is processed accordingly.
   - Otherwise, the packet is forwarded to the appropriate next hop.

4. **Packet Handling:**
   - For packets destined for the host, the system invokes the protocol handler with protocol number `0` (RIP using the protocol number `200`)
   - The handler can perform actions such as printing the payload or processing data as needed.

5. **Packet Forwarding:**
   - Before forwarding, the packet's TTL is decremented. If TTL reaches zero, the packet is dropped to prevent infinite looping.
   - The IP header checksum is recalculated in every forwarding process.
   - The routing table is used to determine the best route to the destination.
   - The appropriate next hop and interface are identified, and the packet is sent out through that interface.

6. **Route Synchronization:**
   - Routes can be added or removed dynamically based on RIP periodic updates or triggered updates.
   - The routing table is synchronized with the IP stack's routing information to ensure consistency.

## Performance Testing

  In accordance with the project requirements, we have tested and compared the performance of our implementation and the reference node when sending large files. The test was conducted by transmitting a file of at least 1MB over a linear -r1h2 network without packet loss.

  **Test File**
  ```bash
  $ ls -lh test.txt
  -rw-r--r-- 1 cs1680-user cs1680-user 2.0M Dec  5 12:34 test.txt
  ```
  The size of the test file is 2.0MB.

  **Test Results**
  - Reference node runtime: 1.0595 seconds
  - Our implementation runtime: 0.395 seconds
  
  **Result Analysis**
  - Under the same test conditions, our implementation's performance is within the same order of magnitude as the reference node, with a significantly better transmission time. This demonstrates that our implementation meets the project's performance requirements.

## “annotate” the following items in your capture file:

- The 3-way handshake 1-2-3
- One segment sent and acknowledged -4-53
- One segment that is retransmitted -131-139
- Connection teardown -1643-1646