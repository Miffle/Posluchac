package torrent

import (
	"encoding/json"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/dht/v2"
	"github.com/anacrolix/dht/v2/krpc"
	"github.com/anacrolix/torrent"
)

var defaultPublicTrackers = [][]string{
	{"udp://tracker.opentrackr.org:1337/announce"},
	{"http://tracker.opentrackr.org:1337/announce"},
	{"udp://open.stealth.si:80/announce"},
	{"udp://tracker.torrent.eu.org:451/announce"},
	{"udp://tracker.bittor.pw:1337/announce"},
	{"udp://public.popcorn-tracker.org:6969/announce"},
	{"udp://tracker.dler.org:6969/announce"},
	{"udp://exodus.desync.com:6969/announce"},
	{"udp://open.demonii.com:1337/announce"},
	{"udp://tracker.openbittorrent.com:6969/announce"},
}

var defaultDHTRouters = []string{
	"router.bittorrent.com:6881",
	"router.utorrent.com:6881",
	"dht.transmissionbt.com:6881",
	"dht.libtorrent.org:25401",
	"dht.aelitis.com:6881",
}

// injectPublicTrackers adds missing public trackers to a TorrentSpec without duplicates.
func injectPublicTrackers(spec *torrent.TorrentSpec) {
	if spec == nil {
		return
	}
	existing := make(map[string]bool, len(spec.Trackers)+len(defaultPublicTrackers))
	for _, tier := range spec.Trackers {
		for _, tr := range tier {
			existing[strings.ToLower(strings.TrimSpace(tr))] = true
		}
	}
	for _, tier := range defaultPublicTrackers {
		for _, tr := range tier {
			norm := strings.ToLower(strings.TrimSpace(tr))
			if !existing[norm] {
				spec.Trackers = append(spec.Trackers, []string{tr})
				existing[norm] = true
			}
		}
	}
}

// hasGlobalIPv6 reports whether any active non-loopback network interface holds
// a publicly routable IPv6 address. When false, disabling IPv6 avoids thousands of
// failing UDPv6 DHT/tracker packets on IPv4-only home networks.
func hasGlobalIPv6() bool {
	ifaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.To4() != nil {
				continue
			}
			if ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() {
				return true
			}
		}
	}
	return false
}

func loadDHTStartingNodes(path, network string) ([]dht.Addr, error) {
	var addrs []dht.Addr
	seen := make(map[string]bool)

	addHostPort := func(hp string) {
		if seen[hp] {
			return
		}
		seen[hp] = true
		if ua, err := net.ResolveUDPAddr(network, hp); err == nil && ua != nil {
			addrs = append(addrs, dht.NewAddr(ua))
		}
	}

	if data, err := os.ReadFile(path); err == nil {
		var saved []string
		if json.Unmarshal(data, &saved) == nil {
			for _, hp := range saved {
				addHostPort(hp)
			}
		}
	}
	for _, router := range defaultDHTRouters {
		addHostPort(router)
	}
	return addrs, nil
}

func dhtSaveLoop(stopCh <-chan struct{}, path string, client *torrent.Client, mu *sync.Mutex, nodes map[string]struct{}) {
	ticker := time.NewTicker(3 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			saveDHTNodes(path, client, mu, nodes)
		case <-stopCh:
			return
		}
	}
}

func saveDHTNodes(path string, client *torrent.Client, mu *sync.Mutex, nodes map[string]struct{}) {
	if client == nil || mu == nil || nodes == nil {
		return
	}
	mu.Lock()
	for _, srv := range client.DhtServers() {
		if np, ok := srv.(interface{ Nodes() []krpc.NodeInfo }); ok {
			for _, ni := range np.Nodes() {
				if len(nodes) >= 512 {
					break
				}
				nodes[ni.Addr.String()] = struct{}{}
			}
		}
	}
	list := make([]string, 0, len(nodes))
	for addr := range nodes {
		list = append(list, addr)
	}
	mu.Unlock()

	if len(list) == 0 {
		return
	}
	if len(list) > 512 {
		list = list[:512]
	}
	if data, err := json.Marshal(list); err == nil {
		_ = os.WriteFile(path, data, 0o644)
	}
}
