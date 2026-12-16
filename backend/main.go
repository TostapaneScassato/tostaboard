package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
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

type openMeteoResponse struct {
	Current struct {
		Temperature float64 `json:"temperature_2m"`
		Apparent    float64 `json:"apparent_temperature"`
		WeatherCode int     `json:"weather_code"`
		IsDay       int     `json:"is_day"`
	} `json:"current"`
	Hourly struct {
		Time          []int64   `json:"time"`
		Temperature   []float64 `json:"temperature_2m"`
		WeatherCode   []int     `json:"weather_code"`
		Precipitation []int     `json:"precipitation_probability"`
		IsDay         []int     `json:"is_day"`
	} `json:"hourly"`
}
type clockResponse struct {
	Weather *weatherInfo `json:"weather"`
}
type weatherInfo struct {
	Current currentWeather `json:"current"`
	Hourly  []hourWeather  `json:"hourly"`
}
type currentWeather struct {
	Temp  float64 `json:"temp"`
	Feels float64 `json:"feels"`
	Code  int     `json:"code"`
	IsDay bool    `json:"isDay"`
}
type hourWeather struct {
	Time  int64   `json:"time"`
	Temp  float64 `json:"temp"`
	Code  int     `json:"code"`
	Rain  int     `json:"rain"`
	IsDay bool    `json:"isDay"`
}

type dockerContainer struct {
	Names  []string `json:"Names"`
	State  string   `json:"State"`
	Status string   `json:"Status"`
}
type allmetricsChart struct {
	Dimensions map[string]struct {
		Value float64 `json:"value"`
	} `json:"dimensions"`
}
type containerUsage struct {
	CPU *float64
	RAM *float64
}
type dockerResponse struct {
	Sort       string          `json:"sort"`
	Containers []containerInfo `json:"containers"`
}
type containerInfo struct {
	Name   string   `json:"name"`
	State  string   `json:"state"`
	Health string   `json:"health"`
	CPU    *float64 `json:"cpu"`
	RAM    *float64 `json:"ram"`
}

var httpClient = &http.Client{Timeout: 3 * time.Second}
var netdataURL = getEnv("NETDATA_URL", "http://192.168.1.3:19999")
var cpuTempSens = "sensors.temperature_coretemp-isa-0000_temp1_Package_id_0_input"

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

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

/* weather */
const weatherTTL = 15 * time.Minute

var latitude = getEnv("LATITUDE", "")
var longitude = getEnv("LONGITUDE", "")
var (
	weatherMu      sync.Mutex
	weatherCache   *weatherInfo
	weatherNextTry time.Time
)

func fetchWeather() (*weatherInfo, error) {
	if latitude == "" || longitude == "" {
		return nil, fmt.Errorf("LATITUDE and LONGITUDE must be set")
	}

	params := url.Values{}
	params.Set("latitude", latitude)
	params.Set("longitude", longitude)
	params.Set("current", "temperature_2m,apparent_temperature,weather_code,is_day")
	params.Set("hourly", "temperature_2m,weather_code,precipitation_probability,is_day")
	params.Set("forecast_hours", "9")
	params.Set("timezone", "auto")
	params.Set("timeformat", "unixtime")
	requestURL := "https://api.open-meteo.com/v1/forecast?" + params.Encode()

	resp, err := httpClient.Get(requestURL)
	if err != nil {
		return nil, fmt.Errorf("request to open-meteo failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("open-meteo returned status %d", resp.StatusCode)
	}

	var body openMeteoResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("invalid json received from open-meteo: %w", err)
	}

	info := weatherInfo{
		Current: currentWeather{
			Temp:  body.Current.Temperature,
			Feels: body.Current.Apparent,
			Code:  body.Current.WeatherCode,
			IsDay: body.Current.IsDay == 1,
		},
	}

	h := body.Hourly
	n := min(len(h.Time), len(h.Temperature), len(h.WeatherCode), len(h.Precipitation), len(h.IsDay))

	for i := 1; i < n; i++ {
		info.Hourly = append(info.Hourly, hourWeather{
			Time:  h.Time[i],
			Temp:  h.Temperature[i],
			Code:  h.WeatherCode[i],
			Rain:  h.Precipitation[i],
			IsDay: h.IsDay[i] == 1,
		})
	}

	return &info, nil
}

func getWeather() (*weatherInfo, error) {
	weatherMu.Lock()
	defer weatherMu.Unlock()

	if time.Now().Before(weatherNextTry) {
		return weatherCache, nil
	}

	fresh, err := fetchWeather()
	if err != nil {
		weatherNextTry = time.Now().Add(time.Minute)
		return weatherCache, err
	}

	weatherCache = fresh
	weatherNextTry = time.Now().Add(weatherTTL)
	return fresh, nil
}

func handleClock(w http.ResponseWriter, r *http.Request) {
	var resp clockResponse
	weather, err := getWeather()
	if err != nil {
		log.Println("weather:", err)
	}
	resp.Weather = weather

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

/* docker */
const cgroupFilter = "cgroup_*.cpu%20cgroup_*.mem_usage"

var dockerURL = getEnv("DOCKER_URL", "http://socket-proxy:2375")
var dockerSort = validSort(getEnv("DOCKER_SORT", "cpu"))

func validSort(s string) string {
	switch s {
	case "cpu", "ram", "name":
		return s
	default:
		return "cpu"
	}
}
func healthOf(status string) string {
	switch {
	case strings.Contains(status, "(unhealthy)"):
		return "unhealthy"
	case strings.Contains(status, "(healthy)"):
		return "healthy"
	case strings.Contains(status, "(health: starting)"):
		return "starting"
	default:
		return ""
	}
}

func fetchContainers() ([]dockerContainer, error) {
	resp, err := httpClient.Get(dockerURL + "/containers/json?all=1")
	if err != nil {
		return nil, fmt.Errorf("request to docker proxy failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("docker proxy returned status %d", resp.StatusCode)
	}

	var containers []dockerContainer
	if err := json.NewDecoder(resp.Body).Decode(&containers); err != nil {
		return nil, fmt.Errorf("invalid json from docker proxy: %w", err)
	}
	return containers, nil
}

func fetchContainerUsage() (map[string]containerUsage, error) {
	resp, err := httpClient.Get(netdataURL + "/api/v1/allmetrics?format=json&filter=" + cgroupFilter)
	if err != nil {
		return nil, fmt.Errorf("request for container usage failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("netdata returned status %d for allmetrics", resp.StatusCode)
	}

	var charts map[string]allmetricsChart
	if err := json.NewDecoder(resp.Body).Decode(&charts); err != nil {
		return nil, fmt.Errorf("invalid json for allmetrics: %w", err)
	}

	cores := float64(runtime.NumCPU())
	usage := make(map[string]containerUsage)

	for key, chart := range charts {
		rest, ok := strings.CutPrefix(key, "cgroup_")
		if !ok {
			continue
		}

		if name, ok := strings.CutSuffix(rest, ".cpu"); ok {
			total := 0.0
			for _, dim := range chart.Dimensions {
				total += dim.Value
			}
			cpu := round2(total / cores)
			u := usage[name]
			u.CPU = &cpu
			usage[name] = u
		} else if name, ok := strings.CutSuffix(rest, ".mem_usage"); ok {
			ram := round2(chart.Dimensions["ram"].Value)
			u := usage[name]
			u.RAM = &ram
			usage[name] = u
		}
	}
	return usage, nil
}

func handleDocker(w http.ResponseWriter, r *http.Request) {
	resp := dockerResponse{Sort: dockerSort}
	var (
		wg         sync.WaitGroup
		containers []dockerContainer
		usage      map[string]containerUsage
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		var err error
		containers, err = fetchContainers()
		if err != nil {
			log.Println("docker:", err)
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		var err error
		usage, err = fetchContainerUsage()
		if err != nil {
			log.Println("docker usage:", err)
		}
	}()

	wg.Wait()

	if containers != nil {
		resp.Containers = []containerInfo{}
		for _, c := range containers {
			if len(c.Names) == 0 {
				continue
			}
			info := containerInfo{
				Name:   strings.TrimPrefix(c.Names[0], "/"),
				State:  c.State,
				Health: healthOf(c.Status),
			}

			if u, ok := usage[info.Name]; ok {
				info.CPU = u.CPU
				info.RAM = u.RAM
			}
			resp.Containers = append(resp.Containers, info)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

/* pihole */
type piholeSummary struct {
	Queries struct {
		Total 			int 	  `json:"total"`
		Blocked 		   int 	  `json:"blocked"`
		PercentBlocked float64 `json:"percent_blocked"`
	} `json:"queries"`
	Gravity struct {
		DomainsBeingBlocked int `json:"domains_being_blocked"`
	} `json:"gravity"`
}
type piholeHistory struct {
	History []struct {
		Timestamp int64 `json:"timestamp"`
		Total		 int   `json:"total"`
		Blocked   int   `json:"blocked"`
	} `json:"history"`
}

type piholeResponse struct {
	Stats    *piholeStats `json:"stats"`
	History []piholePoint `json:"history"`
}
type piholeStats struct {
	Total 	 int 		`json:"total"`
	Blocked 	 int 		`json:"blocked"`
	Percent 	 float64 `json:"percent"`
	Blocklist int 		`json:"blocklist"`
}
type piholePoint struct {
	Time 	  int64 `json:"time"`
	Total   int   `json:"total"`
	Blocked int   `json:"blocked"`
}

var piholeURL = getEnv("PIHOLE_URL", "192.168.1.3:8053")
var piholePassword = getEnv("PIHOLE_PASSWORD", "")
var (
	piholeMu 		 sync.Mutex
	piholeSID 		 string
	piholeNextLogin time.Time
)

func piholeLogin() (string, error) {
	if piholePassword == "" {
		return "", fmt.Errorf("PIHOLE_PASSWORD must be set")
	}

	body, err := json.Marshal(map[string]string{"password": piholePassword})
	if err != nil {
		return "", err
	}

	resp, err := httpClient.Post(piholeURL+"/api/auth", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("pi-hole login request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("pi-hole login returned status %d", resp.StatusCode)
	}

	var auth struct {
		Session struct {
			Valid bool 	 `json:"valid"`
			SID 	string `json:"sid"`
		} `json:"session"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&auth); err != nil {
		return "", fmt.Errorf("invalid json from pi-hole login: %w", err)
	}
	if !auth.Session.Valid || auth.Session.SID == "" {
		return "", fmt.Errorf("pi-hole login returned no valid session")
	}
	return auth.Session.SID, nil
}

func piholeRequest(path, sid string, target any) (int, error) {
	req, err := http.NewRequest(http.MethodGet, piholeURL+path, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-FTL-SID", sid)

	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("request to pi-hole failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil
	}
	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return 0, fmt.Errorf("invalid json from pi-hole for %s: %w", path, err)
	}
	return http.StatusOK, nil
}

func piholeGet(path string, target any) error {
	piholeMu.Lock()
	defer piholeMu.Unlock()

	for attempt := 1; attempt <= 2; attempt++ {
		if piholeSID == "" {
			if time.Now().Before(piholeNextLogin) {
				return fmt.Errorf("waiting before retrying the pi-hole login")
			}
			sid, err := piholeLogin()
			if err != nil {
				piholeNextLogin = time.Now().Add(time.Minute)
				return err
			}
			piholeSID = sid
		}

		status, err := piholeRequest(path, piholeSID, target)
		if err != nil {
			return err
		}
		if status == http.StatusUnauthorized {
			piholeSID = ""
			continue
		}
		if status != http.StatusOK {
			return fmt.Errorf("pi-hole returned status %d for %s", status, path)
		}
		return nil
	}
	return fmt.Errorf("pi-hole rejected a fresh session for %s", path)
}

func handlePihole(w http.ResponseWriter, r *http.Request) {
	var resp piholeResponse
	var summary piholeSummary

	if err := piholeGet("/api/stats/summary", &summary); err != nil {
		log.Println("pihole summary:", err)
	} else {
		resp.Stats = &piholeStats{
			Total: summary.Queries.Total,
			Blocked: summary.Queries.Blocked,
			Percent: round2(summary.Queries.PercentBlocked),
			Blocklist: summary.Gravity.DomainsBeingBlocked,
		}
	}

	var history piholeHistory
	if err := piholeGet("/api/history", &history); err != nil {
		log.Println("pihole history:", err)
	} else {
		resp.History = []piholePoint{}
		for _, p := range history.History {
			resp.History = append(resp.History, piholePoint{Time: p.Timestamp, Total: p.Total, Blocked: p.Blocked})
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

/* main */
func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/system", handleSystem)
	mux.HandleFunc("GET /api/clock", handleClock)
	mux.HandleFunc("GET /api/docker", handleDocker)
	mux.HandleFunc("GET /api/pihole", handlePihole)

	port := getEnv("PORT", "8082")

	frontendDir := getEnv("FRONTEND_DIR", "./frontend")
	mux.Handle("/", noCache(http.FileServer(http.Dir(frontendDir))))

	log.Println("listening on :" + port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
