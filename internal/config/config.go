package config

import (
	"net"
	"os"
	"path/filepath"
	"time"
)

type Config struct {
	ListenAddr      string
	RuntimeDir      string
	StorageRoot     string
	RoomTTL         time.Duration
	RoomExpiryGrace time.Duration
	SessionTTL      time.Duration
	ChunkMaxBytes   int64
	LocalIP         string
	TOTPPeriod      uint
	TOTPSkew        uint
}

func Load() (Config, error) {
	wd, err := os.Getwd()
	if err != nil {
		return Config{}, err
	}

	return Config{
		ListenAddr:      ":8080",
		RuntimeDir:      filepath.Join(wd, "runtime"),
		StorageRoot:     filepath.Join(wd, "runtime", "storage", "rooms"),
		RoomTTL:         6 * time.Hour,
		RoomExpiryGrace: 2 * time.Minute,
		SessionTTL:      8 * time.Hour,
		ChunkMaxBytes:   64 << 20,
		LocalIP:         detectLocalIPv4(),
		TOTPPeriod:      30,
		TOTPSkew:        0,
	}, nil
}

func detectLocalIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipNet.IP.To4()
			if ip == nil {
				continue
			}
			if isPrivateIPv4(ip) {
				return ip.String()
			}
		}
	}

	return "127.0.0.1"
}

func isPrivateIPv4(ip net.IP) bool {
	switch {
	case ip[0] == 10:
		return true
	case ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31:
		return true
	case ip[0] == 192 && ip[1] == 168:
		return true
	default:
		return false
	}
}
