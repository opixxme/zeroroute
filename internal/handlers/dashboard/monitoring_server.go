// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"os"
	"runtime"
	"time"
)

// monitoringBootTime is stamped when this package loads — within
// milliseconds of the server boot — so the Monitoring page can report the
// gateway's uptime without a global start-time plumbing change.
var monitoringBootTime = time.Now()

// MonitoringServer is the "VPS specs" card of the Monitoring page: the host
// the gateway actually runs on. Memory is the gateway process itself
// (heap in use + total obtained from the OS); disk is the filesystem of the
// gateway's working directory, named in DiskPath so the number is never
// mistaken for another volume. A zero disk value means the platform does
// not report it (Windows builds), not a full disk.
type MonitoringServer struct {
	CPUCores      int     `json:"cpuCores"`
	GoVersion     string  `json:"goVersion"`
	MemAllocMB    float64 `json:"memAllocMB"`
	MemSysMB      float64 `json:"memSysMB"`
	DiskTotalGB   float64 `json:"diskTotalGB"`
	DiskFreeGB    float64 `json:"diskFreeGB"`
	DiskPath      string  `json:"diskPath"`
	UptimeSeconds int64   `json:"uptimeSeconds"`
}

// monitoringServerInfo reads the live host numbers for the Monitoring page.
func monitoringServerInfo() MonitoringServer {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	wd, _ := os.Getwd()
	total, free := diskStats(wd)
	return MonitoringServer{
		CPUCores:      runtime.NumCPU(),
		GoVersion:     runtime.Version(),
		MemAllocMB:    float64(mem.Alloc) / (1024 * 1024),
		MemSysMB:      float64(mem.Sys) / (1024 * 1024),
		DiskTotalGB:   float64(total) / (1024 * 1024 * 1024),
		DiskFreeGB:    float64(free) / (1024 * 1024 * 1024),
		DiskPath:      wd,
		UptimeSeconds: int64(time.Since(monitoringBootTime).Seconds()),
	}
}
