package analyzer

import (
	"sort"
	"strings"

	"tejonmap/internal/storage"
)

// SessionBridge represents a client application/host actively connected to two or more servers.
type SessionBridge struct {
	ClientHost    string   `json:"client_host"`
	ClientIP      string   `json:"client_ip"`
	AppName       string   `json:"app_name"`
	ServerIDs     []string `json:"server_ids"`
	TotalSessions int      `json:"total_sessions"`
}

type bridgeAccum struct {
	clientHost    string
	clientIP      string
	appName       string
	servers       map[string]struct{}
	totalSessions int
}

// CorrelateSessionBridges groups session snapshots by client machine and application name,
// returning bridges that span at least two distinct servers.
func CorrelateSessionBridges(servers []storage.ServerRecord, snapshots []storage.SessionSnapshotRecord) []SessionBridge {
	knownServers := make(map[string]struct{}, len(servers))
	for _, srv := range servers {
		knownServers[srv.ID] = struct{}{}
	}

	groups := make(map[string]*bridgeAccum)
	for _, snap := range snapshots {
		if snap.ServerID == "" {
			continue
		}
		if len(knownServers) > 0 {
			if _, ok := knownServers[snap.ServerID]; !ok {
				continue
			}
		}

		host := strings.TrimSpace(snap.ClientHost)
		ip := strings.TrimSpace(snap.ClientIP)
		app := strings.TrimSpace(snap.AppName)

		var machineKey string
		switch {
		case ip != "":
			machineKey = "ip:" + strings.ToLower(ip)
		case host != "":
			machineKey = "host:" + strings.ToLower(host)
		default:
			continue
		}

		groupKey := machineKey + "|" + strings.ToLower(app)
		acc, exists := groups[groupKey]
		if !exists {
			acc = &bridgeAccum{
				clientHost: host,
				clientIP:   ip,
				appName:    app,
				servers:    make(map[string]struct{}),
			}
			groups[groupKey] = acc
		}
		if acc.clientHost == "" && host != "" {
			acc.clientHost = host
		}
		if acc.clientIP == "" && ip != "" {
			acc.clientIP = ip
		}
		acc.servers[snap.ServerID] = struct{}{}

		count := snap.SessionCount
		if count <= 0 {
			count = 1
		}
		acc.totalSessions += count
	}

	var bridges []SessionBridge
	for _, acc := range groups {
		if len(acc.servers) < 2 {
			continue
		}
		serverIDs := make([]string, 0, len(acc.servers))
		for id := range acc.servers {
			serverIDs = append(serverIDs, id)
		}
		sort.Strings(serverIDs)

		bridges = append(bridges, SessionBridge{
			ClientHost:    acc.clientHost,
			ClientIP:      acc.clientIP,
			AppName:       acc.appName,
			ServerIDs:     serverIDs,
			TotalSessions: acc.totalSessions,
		})
	}

	sort.Slice(bridges, func(i, j int) bool {
		if bridges[i].TotalSessions != bridges[j].TotalSessions {
			return bridges[i].TotalSessions > bridges[j].TotalSessions
		}
		if bridges[i].ClientHost != bridges[j].ClientHost {
			return bridges[i].ClientHost < bridges[j].ClientHost
		}
		if bridges[i].ClientIP != bridges[j].ClientIP {
			return bridges[i].ClientIP < bridges[j].ClientIP
		}
		return bridges[i].AppName < bridges[j].AppName
	})

	return bridges
}
