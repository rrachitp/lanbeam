// Package discovery finds other lanbeam devices on the local network.
//
// Two mechanisms run side by side: mDNS (_lanbeam._tcp) and a UDP broadcast beacon for networks where
// multicast is filtered. Announcements are hints only; a device's identity is proven by its key during the
// encrypted handshake, so a spoofed announcement cannot impersonate a paired device.
package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/libp2p/zeroconf/v2"

	"github.com/rrachitp/lanbeam/internal/proto"
	"github.com/rrachitp/lanbeam/internal/trust"
)

// Service is the mDNS service type.
const Service = "_lanbeam._tcp"

// BeaconPort is the UDP port used by the broadcast beacon.
const BeaconPort = 47614

// Peer is an announced device.
type Peer struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Port  int      `json:"port"`
	Addrs []string `json:"addrs"`
}

// Valid reports whether an announcement has a plausible ID and port.
func (p Peer) Valid() bool {
	if len(p.ID) != 16 || p.Port < 1 || p.Port > 65535 {
		return false
	}
	for _, r := range p.ID {
		if !strings.ContainsRune("ABCDEFGHJKLMNPQRSTUVWXYZ23456789", r) {
			return false
		}
	}
	return true
}

// Run announces self and reports peers until ctx is done.
func Run(ctx context.Context, self Peer, found func(Peer)) {
	go runMDNS(ctx, self, found)
	go runBeacon(ctx, self, found)
	<-ctx.Done()
}

func txt(self Peer) []string {
	return []string{"id=" + self.ID, "name=" + self.Name, "v=" + strconv.Itoa(proto.Version)}
}

// ParseTXT reads a peer from mDNS TXT records.
func ParseTXT(records []string, port int) Peer {
	p := Peer{Port: port}
	for _, r := range records {
		k, v, ok := strings.Cut(r, "=")
		if !ok {
			continue
		}
		switch k {
		case "id":
			p.ID = v
		case "name":
			p.Name = trust.CleanName(v)
		}
	}
	return p
}

func runMDNS(ctx context.Context, self Peer, found func(Peer)) {
	server, err := zeroconf.Register(self.ID, Service, "local.", self.Port, txt(self), nil)
	if err == nil {
		defer server.Shutdown()
	}
	for ctx.Err() == nil {
		entries := make(chan *zeroconf.ServiceEntry, 16)
		bctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		go func() {
			for e := range entries {
				p := ParseTXT(e.Text, e.Port)
				for _, ip := range e.AddrIPv4 {
					p.Addrs = append(p.Addrs, ip.String())
				}
				for _, ip := range e.AddrIPv6 {
					if ip.IsLinkLocalUnicast() {
						continue
					}
					p.Addrs = append(p.Addrs, ip.String())
				}
				if p.ID != self.ID && p.Valid() && len(p.Addrs) > 0 {
					found(p)
				}
			}
		}()
		_ = zeroconf.Browse(bctx, Service, "local.", entries)
		<-bctx.Done()
		cancel()
		sleep(ctx, 3*time.Second)
	}
}

type beacon struct {
	Magic string `json:"lanbeam"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Port  int    `json:"port"`
}

// EncodeBeacon builds a beacon packet.
func EncodeBeacon(self Peer) []byte {
	b, _ := json.Marshal(beacon{Magic: "1", ID: self.ID, Name: self.Name, Port: self.Port})
	return b
}

// DecodeBeacon parses a beacon packet received from addr.
func DecodeBeacon(data []byte, from net.IP) (Peer, error) {
	if len(data) > 1024 {
		return Peer{}, errors.New("beacon too large")
	}
	var b beacon
	if err := json.Unmarshal(data, &b); err != nil || b.Magic != "1" {
		return Peer{}, errors.New("not a lanbeam beacon")
	}
	p := Peer{ID: b.ID, Name: trust.CleanName(b.Name), Port: b.Port, Addrs: []string{from.String()}}
	if !p.Valid() {
		return Peer{}, errors.New("invalid beacon")
	}
	return p, nil
}

func runBeacon(ctx context.Context, self Peer, found func(Peer)) {
	conn, err := listenBeacon(ctx)
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := conn.ReadFromUDP(buf)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				continue
			}
			if p, err := DecodeBeacon(buf[:n], addr.IP); err == nil && p.ID != self.ID {
				found(p)
			}
		}
	}()
	packet := EncodeBeacon(self)
	for ctx.Err() == nil {
		for _, dst := range broadcastAddrs() {
			_, _ = conn.WriteToUDP(packet, &net.UDPAddr{IP: dst, Port: BeaconPort})
		}
		sleep(ctx, 3*time.Second)
	}
}

func broadcastAddrs() []net.IP {
	out := []net.IP{net.IPv4bcast}
	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagBroadcast == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil {
				continue
			}
			ip := ipn.IP.To4()
			mask := net.IP(ipn.Mask).To4()
			if mask == nil {
				continue
			}
			bc := make(net.IP, 4)
			for i := range bc {
				bc[i] = ip[i] | ^mask[i]
			}
			out = append(out, bc)
		}
	}
	return out
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
