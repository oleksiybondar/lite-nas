package main

import (
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"

	contract "lite-nas/shared/contracts/dockermanager"
)

// hostInterfaces reports hardware-backed links, Docker bridges and configured Docker parents.
// Docker Manager runs in the host network namespace, so no namespace switch is needed.
func hostInterfaces(networks []contract.Network) []contract.HostInterface {
	links, err := net.Interfaces()
	if err != nil {
		slog.Warn("Docker host interfaces unavailable", "error", err)
		return nil
	}
	dockerInterfaces := make(map[string]bool)
	for _, network := range networks {
		if network.HostInterface != "" {
			dockerInterfaces[network.HostInterface] = true
		}
	}
	var result []contract.HostInterface
	for _, link := range links {
		path := filepath.Join("/sys/class/net", link.Name)
		target, _ := os.Readlink(path)
		target = filepath.Clean(filepath.Join(filepath.Dir(path), target))
		physical := strings.HasPrefix(target, "/sys/devices/") && !strings.HasPrefix(target, "/sys/devices/virtual/")
		if !physical && !dockerInterfaces[link.Name] {
			continue
		}
		item := contract.HostInterface{Name: link.Name}
		if master, err := os.Readlink(filepath.Join(path, "master")); err == nil {
			item.Master = filepath.Base(master)
		}
		addresses, err := link.Addrs()
		if err != nil {
			slog.Warn("Docker host interface addresses unavailable", "interface", link.Name, "error", err)
		}
		for _, address := range addresses {
			item.Addresses = append(item.Addresses, address.String())
		}
		sort.Strings(item.Addresses)
		result = append(result, item)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}
