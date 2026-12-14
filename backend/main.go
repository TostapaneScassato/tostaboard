package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"time"
)

type systemUsage struct {
	CPU     *float64   `json:"cpu"`  // percent
	CPUTemp *float64   `json:"cpuT"` // degreed celsius
	RAM     *usageInfo `json:"ram"`
	Disks   []diskInfo `json:"disks"`
}
type diskInfo struct {
	Mount string     `json:"mount"`
	Space *usageInfo `json:"space"`
}
type usageInfo struct {
	Used  float64 `json:"used"`  //Gib
	Total float64 `json:"total"` //Gib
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

func handleSystem(w http.ResponseWriter, r *http.Request) {
	var stats systemUsage

	cpu, err := fetchCPU()
	if err != nil {
		log.Println("cpu:", err)
	}
	stats.CPU = cpu

	cpuT, err := fetchCPUTemp()
	if err != nil {
		log.Println("cpuT:", err)
	}
	stats.CPUTemp = cpuT

	ram, err := fetchRAM()
	if err != nil {
		log.Println("ram:", err)
	}
	stats.RAM = ram

	mounts := []string{"/", "/srv/bulk", "/srv/backup"}
	for _, mount := range mounts {
		space, err := fetchDisk(mount)
		if err != nil {
			log.Println("disk", mount+":", err)
		}
		stats.Disks = append(stats.Disks, diskInfo{Mount: mount, Space: space})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/system", handleSystem)

	port := getEnv("PORT", "8082")
	log.Println("listening on :" + port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
