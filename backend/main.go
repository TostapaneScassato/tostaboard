package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"
)

type systemUsage struct {
	CPU     *float64   `json:"cpu"`  // percent
	CPUTemp *float64   `json:"cpuT"` // degreed celsius
	RAM     *usageInfo `json:"ram"`
	Disks   []diskInfo `json:"disks"`
	IO      *ioInfo    `json:"io"`
	Net     *netInfo   `json:"net"`
	Uptime  *int64     `json:"uptime"`
}
type diskInfo struct {
	Mount string     `json:"mount"`
	Space *usageInfo `json:"space"`
}
type usageInfo struct {
	Used  float64 `json:"used"`  //Gib
	Total float64 `json:"total"` //Gib
}
type ioInfo struct {
	Read  float64 `json:"read"`  //Mib/s
	Write float64 `json:"write"` //Mib/s
}
type netInfo struct {
	Download float64 `json:"download"`
	Upload   float64 `json:"upload"`
}

type netdataResponse struct {
	Labels []string    `json:"labels"`
	Data   [][]float64 `json:"data"`
}

var httpClient = &http.Client{Timeout: 3 * time.Second}
var netdataURL = getEnv("NETDATA_URL", "http://192.168.1.3:19999")
var cpuTempSens = "sensors.temperature_coretemp-isa-0000_temp1_Package_id_0_input"

// rounds 'x' to the second decimal place
func round2(x float64) float64 {
	return math.Round(x*100) / 100
}
func getEnv(key, fallback string) string {
	value := os.Getenv(key)

	if len(value) == 0 {
		return fallback
	} else {
		return value
	}
}

func fetchChart(chart string) (map[string]float64, error) {
	requestURL := netdataURL + "/api/v1/data?chart=" + url.QueryEscape(chart) + "&after=-1&points=1&format=json"

	resp, err := httpClient.Get(requestURL)
	if err != nil {
		return nil, fmt.Errorf("request for '%s' failed: %w", chart, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("netdata returned status %d for '%s'", resp.StatusCode, chart)
	}

	var body netdataResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("invalid json for '%s': %w", chart, err)
	}

	if len(body.Data) == 0 {
		return nil, fmt.Errorf("no data received for '%s'", chart)
	}

	row := body.Data[0]
	values := make(map[string]float64)
	for i, label := range body.Labels {
		if label == "time" || i >= len(row) {
			continue
		}
		values[label] = row[i]
	}

	return values, nil
}

func fetchCPU() (*float64, error) {
	values, err := fetchChart("system.cpu")
	if err != nil {
		return nil, err
	}

	total := 0.0
	for _, v := range values {
		total += v
	}

	total = round2(total)
	return &total, nil
}
func fetchCPUTemp() (*float64, error) {
	values, err := fetchChart(cpuTempSens)
	if err != nil {
		return nil, err
	}

	stats, ok := values["input"]
	if !ok {
		return nil, fmt.Errorf("column 'input' missing in %s", cpuTempSens)
	}

	stats = round2(stats)
	return &stats, nil
}
func fetchRAM() (*usageInfo, error) {
	values, err := fetchChart("system.ram")
	if err != nil {
		return nil, err
	}

	used, ok := values["used"]
	if !ok {
		return nil, fmt.Errorf("column 'used' missing in system.ram")
	}

	total := 0.0
	for _, v := range values {
		total += v
	}

	var stats usageInfo
	stats.Used = round2(used / 1024)
	stats.Total = round2(total / 1024)

	return &stats, nil
}
func fetchDisk(mount string) (*usageInfo, error) {
	values, err := fetchChart("disk_space." + mount)
	if err != nil {
		return nil, err
	}

	used, ok := values["used"]
	if !ok {
		return nil, fmt.Errorf("column 'used' missing in disk_space.%s", mount)
	}

	total := 0.0
	for _, v := range values {
		total += v
	}

	var stats usageInfo
	stats.Used = round2(used)
	stats.Total = round2(total)

	return &stats, nil
}
func fetchIO() (*ioInfo, error) {
	values, err := fetchChart("system.io")
	if err != nil {
		return nil, err
	}

	read, ok := values["reads"]
	if !ok {
		return nil, fmt.Errorf("column 'reads' missing in system.io")
	}
	write, ok := values["writes"]
	if !ok {
		return nil, fmt.Errorf("column 'writes' missing in system.io")
	}

	return &ioInfo{
		Read:  round2(math.Abs(read) / 1024),
		Write: round2(math.Abs(write) / 1024),
	}, nil
}
func fetchNet() (*netInfo, error) {
	values, err := fetchChart("net.eno1")
	if err != nil {
		return nil, err
	}

	download, ok := values["received"]
	if !ok {
		return nil, fmt.Errorf("column 'received' missing in net.eno1")
	}
	upload, ok := values["sent"]
	if !ok {
		return nil, fmt.Errorf("column 'sent' missing in net.eno1")
	}

	return &netInfo{
		Download: round2(math.Abs(download / 1000)),
		Upload:   round2(math.Abs(upload / 1000)),
	}, nil
}
func fetchUptime() (*int64, error) {
	values, err := fetchChart("system.uptime")
	if err != nil {
		return nil, err
	}

	v, ok := values["uptime"]
	if !ok {
		return nil, fmt.Errorf("column 'uptime' missing in system.uptime")
	}

	secs := int64(v)
	return &secs, nil
}

func handleSystem(w http.ResponseWriter, r *http.Request) {
	var stats systemUsage
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()

		cpu, err := fetchCPU()
		if err != nil {
			log.Println("cpu:", err)
		}
		stats.CPU = cpu
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()

		cpuT, err := fetchCPUTemp()
		if err != nil {
			log.Println("cpuT:", err)
		}
		stats.CPUTemp = cpuT
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()

		ram, err := fetchRAM()
		if err != nil {
			log.Println("ram:", err)
		}
		stats.RAM = ram
	}()

	mounts := []string{"/", "/srv/bulk", "/srv/backup"}
	stats.Disks = make([]diskInfo, len(mounts))

	for i, mount := range mounts {
		wg.Add(1)
		go func() {
			defer wg.Done()

			space, err := fetchDisk(mount)
			if err != nil {
				log.Println("disk", mount+":", err)
			}
			stats.Disks[i] = diskInfo{Mount: mount, Space: space}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()

		io, err := fetchIO()
		if err != nil {
			log.Println("io:", err)
		}
		stats.IO = io
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()

		net, err := fetchNet()
		if err != nil {
			log.Println("net:", err)
		}
		stats.Net = net
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()

		secs, err := fetchUptime()
		if err != nil {
			log.Println("uptime:", err)
		}
		stats.Uptime = secs
	}()

	wg.Wait()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/system", handleSystem)

	port := getEnv("PORT", "8082")
	
	frontendDir := getEnv("FRONTEND_DIR", "./frontend")
	mux.Handle("/", http.FileServer(http.Dir(frontendDir)))

	log.Println("listening on :" + port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
