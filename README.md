# TostaBoard

**A read-only, always-on dashboard for a self-hosted home server, built to run on an old Android phone.**

TostaBoard turns a spare phone into a small status panel that sits next to the server: system load with live charts, the state of every Docker container, Pi-hole statistics, and a clock with the local weather. It is designed around tight constraints (2 GB of RAM, a 720×1520 screen used in landscape, a slow Wi-Fi link), so the backend does the heavy lifting and the phone only draws what is on screen.

The name comes from *tostasito* + *dashboard*.

---

## Table of contents

- [Highlights](#highlights)
- [The four tabs](#the-four-tabs)
- [Architecture](#architecture)
- [Design principles](#design-principles)
- [API](#api)
- [Repository layout](#repository-layout)
- [Running it](#running-it)
- [Configuration](#configuration)
- [Adapting it to another server](#adapting-it-to-another-server)
- [The display: an old phone as a kiosk](#the-display-an-old-phone-as-a-kiosk)
- [Security notes](#security-notes)
- [Known limitations and ideas](#known-limitations-and-ideas)
- [Credits and license](#credits-and-license)

---

## Highlights

- **Go backend, standard library only.** No third-party modules: HTTP server, HTTP client, JSON and concurrency all come from Go's standard library.
- **Tiny image.** Multi-stage build into a `scratch` image: one static binary, the frontend files and the CA certificates. Runs as `nobody`.
- **Vanilla frontend.** Plain HTML, CSS and JavaScript, no framework and no build step. Charts are drawn with [uPlot](https://github.com/leeoniya/uPlot), vendored in the repository: the phone never needs the internet.
- **Only the visible tab works.** Tabs that are not on screen make no requests and redraw nothing.
- **Failures stay local.** If one data source is down, only its panel shows `-`; the rest of the dashboard keeps updating.
- **LAN only.** No reverse proxy, no public hostname: the service listens on a port of the server and is reached from the home network or a VPN.

---

## The four tabs

The UI is laid out for a phone in landscape (roughly 760×360 CSS pixels). A vertical navigation bar sits on the left; tabs can be switched with the buttons or by swiping. Apart from the Docker list, nothing ever scrolls vertically.

### System

```
┌─────────┬──────────────────────┬──────────────────────┬────────────────┐
│         │ CPU      36 °C   8 % │ RAM   5.2 / 15.4 GiB │ Root      5 %  │
│ system  │       (chart)        │       (chart)        │ ██░░░░░░░░░░░  │
│         │                      │                      │ Bulk     66 %  │
│ clock   ├──────────────────────┼──────────────────────┤ ██████████░░░  │
│         │ Network  ↑1.1 ↓12.3  │ Disk I/O   R0.4 W1.2 │ Backup   34 %  │
│ docker  │       (chart)        │       (chart)        │ █████░░░░░░░░  │
│         │                      │                      ├────────────────┤
│ pihole  │                      │                      │ Uptime 3d 4h…  │
└─────────┴──────────────────────┴──────────────────────┴────────────────┘
```

- Four live charts (CPU, RAM, network, disk I/O) covering the last 120 seconds. They start empty and fill from the right; a gap in the data shows up as a gap in the line, never as a fake zero.
- The CPU chart is fixed at 0–100 %, and the RAM chart at 0–total, so the height of the line reads as "how full". Network and I/O scale to their data.
- Disk usage per mount point as bars, green below 70 %, yellow up to 90 %, red above.
- CPU package temperature and system uptime (`2d 5h 3m 20s`, leading zero units omitted).

### Clock

```
┌────┬───────────────────────────────┬──────────────────────────────┐
│    │                               │      ⛅   6°                 │
│    │          02:50:09             │      Partly cloudy           │
│    │  Wednesday 16 December 2026   │      Feels like 3°           │
│    ├───────────────────────────────┴──────────────────────────────┤
│    │ 22   23   00   01   02   03   04   05                        │
│    │ ☁    ☁    🌧    🌧    ☁    ☁    🌫    🌫                   │
│    │ 6°   5°   5°   4°   4°   3°   3°   2°                        │
│    │      10%  60%  70%  20%                                      │
└────┴──────────────────────────────────────────────────────────────┘
```

- The time is computed on the phone, ticking on exact second boundaries (no drift from `setInterval`).
- Current weather and the next 8 hours from [Open-Meteo](https://open-meteo.com/), with the probability of rain. WMO weather codes are mapped to emoji icons, with a moon instead of a sun at night.
- The location comes from environment variables, so it never ends up in the repository.

### Docker

```
┌────┬──────────────────────────────────────────────────────────────────┐
│    │ 31 running · 0 stopped · 0 unhealthy  CPU 2.4%   [CPU][RAM][A-Z] │
│    ├──────────┬──────────┬──────────┬──────────┬──────────┬───────────┤
│    │ jellyfin │ photopr… │ crafty   │ ente     │ qbittor… │ radarr    │
│    │ 1.5% 529M│ 0.4% 1.2G│ 0.3% 2.1G│ 0.1% 240M│ 0.1% 180M│ 0.0% 310M │
│    ├──────────┼──────────┼──────────┼──────────┼──────────┼───────────┤
│    │   ...    │   ...    │   ...    │   ...    │   ...    │   ...     │
└────┴──────────┴──────────┴──────────┴──────────┴──────────┴───────────┘
```

- One tile per container with name, CPU (as a percentage of the **whole system**, comparable with the System tab) and RAM.
- State is shown as a thin stripe: green for healthy containers. Problems get a coloured stripe plus a soft gradient: yellow for paused, restarting or "health: starting"; red for stopped, dead or unhealthy. A screen full of healthy containers stays calm.
- Problems are always sorted first. The rest can be sorted by CPU, RAM or name from the bar (the default comes from an environment variable). CPU and RAM are compared in coarse steps (0.5 % and 50 MiB) with alphabetical tie-breaking, so tiles do not reshuffle on every refresh.
- This is the only tab that scrolls vertically, so no container is ever hidden; the summary bar stays pinned at the top.

### Pi-hole

```
┌────┬──────────────┬──────────────┬──────────────┬──────────────┐
│    │ Total queries│ Blocked      │ % blocked    │ Blocklist    │
│    │ 55,922       │ 2,671        │ 4.8 %        │ 87,718       │
│    ├──────────────┴──────────────┴──────────────┴──────────────┤
│    │ Queries · last 24h                                        │
│    │  ▂▃▅▇▆▅▃▂▁▁▁▁▂▃▅▆▇▇▆▅▄▃▃▄▅▆▇▆▅▄                           │
└────┴───────────────────────────────────────────────────────────┘
```

- The four headline numbers from Pi-hole's own dashboard.
- Query history for the last 24 hours in 10-minute slots. Total queries are drawn as grey bars and blocked queries as red bars on top of them, which looks like Pi-hole's stacked chart without any extra computation.

---

## Architecture

```
 Phone (kiosk browser, LAN or VPN)
        │  http://<server-ip>:8082
        ▼
 ┌──────────────────────────── tostaboard_net (10.88.0.0/24) ────────────────────┐
 │                                                                               │
 │  tostaboard (Go, scratch image)                    tostaboard-socket-proxy    │
 │   ├─ /            → static frontend (no-cache)      (read-only, no ports)     │
 │   ├─ /api/system  ─────────────┐                          ▲                   │
 │   ├─ /api/docker  ─────────────┼──── containers list ─────┘                   │
 │   ├─ /api/pihole  ──────┐      │                         /var/run/docker.sock │
 │   └─ /api/clock   ──┐   │      │                                              │
 └─────────────────────┼───┼──────┼──────────────────────────────────────────────┘
                       │   │      ▼
                       │   │   Netdata (host network, :19999)
                       │   │     system.*, disk_space.*, net.*, sensors.*, cgroup_*
                       │   ▼
                       │  Pi-hole v6 (host network, API on its web port)
                       ▼
                  Open-Meteo (HTTPS, internet)
```

The backend is a small aggregator. For each tab it queries the sources it needs, reduces the answers to the few numbers the phone displays, converts units, rounds values and sends one compact JSON document. The phone makes a single request per refresh to a single origin, so there is no CORS to deal with and no secret ever reaches the browser.

| Source | Used for | How |
|---|---|---|
| [Netdata](https://www.netdata.cloud/) agent | CPU, temperature, RAM, disks, I/O, network, uptime, per-container CPU/RAM | `/api/v1/data` (one chart per request, latest point) and `/api/v1/allmetrics` with a filter (all containers in one request) |
| Docker, through [LinuxServer's socket-proxy](https://docs.linuxserver.io/images/docker-socket-proxy/) | container list, state, healthcheck result | `GET /containers/json?all=1` |
| [Pi-hole v6](https://docs.pi-hole.net/api/) | query statistics and 24 h history | `/api/stats/summary`, `/api/history` with session authentication |
| [Open-Meteo](https://open-meteo.com/en/docs) | current weather and the next hours | `/v1/forecast`, cached for 15 minutes |

---

## Design principles

**Do the work where the resources are.** The server has an i7 and plenty of RAM; the phone has 2 GB and a slow radio. Unit conversion (MiB → GiB, KiB/s → MiB/s, kilobit/s → Mbit/s), rounding, sign fixing (Netdata stores outgoing traffic as negative values) and merging of sources all happen in Go. JSON responses are a few hundred bytes for most tabs.

**Only the visible tab is alive.** The frontend uses `IntersectionObserver` to know which tab is on screen. A single 1-second heartbeat checks whether the visible tab is due for a refresh; each tab has its own interval:

| Tab | Refresh | Why |
|---|---|---|
| System | 1 s | live charts |
| Docker | 5 s | fast enough to notice changes, slow enough to keep the grid still |
| Pi-hole | 10 s | the history comes in 10-minute slots |
| Clock (weather) | 60 s | the backend refreshes Open-Meteo every 15 minutes anyway |

Requests are skipped while the page is hidden (screen off) and never stacked: a new one is not sent until the previous one has finished.

**Parallel, bounded, isolated.** In the backend every Netdata query for the System tab runs in its own goroutine (`sync.WaitGroup`), each with a 3-second HTTP timeout. If Netdata hangs, a request takes about 3 seconds instead of the sum of all timeouts. Each value is a pointer in the response struct: a source that fails leaves its field `nil`, serialized as `null`, and the frontend shows `-` for that panel only.

**Errors are visible, never silent.** Missing columns are reported as errors instead of being read as zero. A failed weather fetch keeps serving the last good forecast and retries after one minute. A failed Pi-hole login waits one minute before trying again, so a wrong password can't hit Pi-hole's login rate limit.

**Smooth on old hardware.** Tab switching uses native CSS scroll snapping (`scroll-snap-type: x mandatory`), so swiping and inertia are handled by the browser. Charts are canvas-based (uPlot). Chart history is trimmed to the visible window, so memory use stays flat on a device that runs for weeks.

**Caching that doesn't get in the way.** Static files are served with `Cache-Control: no-cache` through a small middleware: the WebView may keep them, but must revalidate with the server (a cheap `304 Not Modified`). Frontend changes reach the phone on the next reload.

---

## API

All endpoints are `GET`, return JSON, and use `null` for anything that could not be read.

### `GET /api/system`

```json
{
  "cpu": 7.97,
  "cpuT": 36,
  "ram": { "used": 5.18, "total": 15.41 },
  "disks": [
    { "mount": "/", "space": { "used": 42.1, "total": 915.8 } },
    { "mount": "/srv/bulk", "space": null }
  ],
  "io": { "read": 0.4, "write": 1.2 },
  "net": { "download": 12.3, "upload": 1.1 },
  "uptime": 273600
}
```

| Field | Unit | Netdata chart |
|---|---|---|
| `cpu` | % of the whole system | `system.cpu` (sum of all dimensions) |
| `cpuT` | °C | CPU package sensor (`sensors.temperature_coretemp-…_Package_id_0_input`) |
| `ram.used`, `ram.total` | GiB | `system.ram` (`used` / sum of all dimensions) |
| `disks[].space` | GiB | `disk_space.<mount point>` |
| `io` | MiB/s | `system.io` (`reads`, `writes`) |
| `net` | Mbit/s | `net.<interface>` (`received`, `sent`) |
| `uptime` | seconds | `system.uptime` |

Disks are identified by mount point, not by device name: `/dev/sdX` letters may change at every boot, mount points don't.

### `GET /api/clock`

```json
{
  "weather": {
    "current": { "temp": 6.2, "feels": 3.1, "code": 2, "isDay": false },
    "hourly": [ { "time": 1797303600, "temp": 5.8, "code": 3, "rain": 10, "isDay": false } ]
  }
}
```

`code` is a [WMO weather code](https://open-meteo.com/en/docs) as returned by Open-Meteo, `rain` is the precipitation probability in %, `time` is Unix seconds. `hourly` holds the 8 hours after the current one.

### `GET /api/docker`

```json
{
  "sort": "cpu",
  "containers": [
    { "name": "jellyfin", "state": "running", "health": "healthy", "cpu": 1.52, "ram": 528.88 },
    { "name": "old-test", "state": "exited", "health": "", "cpu": null, "ram": null }
  ]
}
```

- `state` is Docker's container state (`running`, `exited`, `restarting`, `paused`, `created`, `dead`).
- `health` is `healthy`, `unhealthy`, `starting`, or an empty string when the container has no healthcheck. It is parsed from Docker's status text.
- `cpu` is a percentage of the whole system: Netdata reports cgroup CPU with 100 % = one core, so the value is divided by the number of CPUs.
- `ram` is in MiB.
- `containers` is `null` if the socket proxy can't be reached, and `[]` if there are no containers.

### `GET /api/pihole`

```json
{
  "stats":   { "total": 55922, "blocked": 2671, "percent": 4.78, "blocklist": 87718 },
  "history": [ { "time": 1797280500, "total": 471, "blocked": 14 } ]
}
```

`history` covers the last 24 hours in 10-minute slots (about 145 points; the last one is the slot in progress).

---

## Repository layout

```
tostaboard/
├── backend/
│   ├── go.mod
│   └── main.go             # HTTP server, data sources, aggregation
├── frontend/
│   ├── index.html          # the four tabs
│   ├── style.css
│   ├── app.js              # refresh loop, rendering, charts
│   └── vendor/
│       ├── uPlot.iife.min.js
│       └── uPlot.min.css
├── Dockerfile              # multi-stage: golang:alpine → scratch
├── compose.yml             # tostaboard + read-only Docker socket proxy
├── .dockerignore
├── .gitignore              # .env is never committed
└── LICENSE
```

---

## Running it

### Requirements

- Docker with the Compose plugin.
- A [Netdata](https://www.netdata.cloud/) agent on the same host, with cgroup (container) metrics enabled. In this setup it runs in `network_mode: host` on port 19999.
- [Pi-hole v6](https://docs.pi-hole.net/api/) with an **application password** (generated in Pi-hole's settings), used instead of the admin password.
- A browser on the LAN to display it. Any device works; the layout is tuned for a phone in landscape.

### 1. Secrets and location

Create a `.env` next to `compose.yml`. Docker Compose reads it automatically, and `.gitignore` keeps it out of the repository:

```dotenv
LATITUDE=XX.0000
LONGITUDE=XX.0000
PIHOLE_PASSWORD=your-pihole-app-password
```

To find the coordinates of a place, Open-Meteo's geocoding API helps:

```bash
curl -s 'https://geocoding-api.open-meteo.com/v1/search?name=<town>&count=3' \
  | jq '.results[] | {name, admin1, latitude, longitude}'
```

### 2. Compose

The relevant parts of `compose.yml`:

```yaml
services:
  tostaboard:
    container_name: tostaboard
    build: .
    image: tostaboard:latest
    pull_policy: build            # never look for this image on a registry
    environment:
      - PORT=8082
      - FRONTEND_DIR=/frontend
      - NETDATA_URL=http://<server-ip>:19999
      - DOCKER_URL=http://socket-proxy:2375
      - DOCKER_SORT=cpu
      - PIHOLE_URL=http://<server-ip>:<pihole-web-port>
      - PIHOLE_PASSWORD=${PIHOLE_PASSWORD}
      - LATITUDE=${LATITUDE}
      - LONGITUDE=${LONGITUDE}
    ports:
      - "8082:8082"
    volumes:
      - ./frontend:/frontend:ro   # live-edit the frontend without rebuilding
    networks:
      - tostaboard_net
    depends_on:
      - socket-proxy
    restart: unless-stopped

  socket-proxy:
    container_name: tostaboard-socket-proxy
    image: lscr.io/linuxserver/socket-proxy:latest
    environment:
      - CONTAINERS=1              # allow GET /containers/json, nothing else
      - POST=0                    # read-only
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
    read_only: true
    tmpfs:
      - /run
    networks:
      - tostaboard_net
    restart: unless-stopped

networks:
  tostaboard_net:
    ipam:
      config:
        - subnet: 10.88.0.0/24    # fixed, so the firewall rules below stay valid
```

### 3. Firewall (if the host runs ufw)

Netdata and Pi-hole run with host networking here, so their ports are protected by the host firewall. Traffic coming from a Docker network reaches them with a source address from that network, and a default-deny firewall drops it silently: the result is a timeout, not a refused connection.

TostaBoard's network has a fixed subnet precisely so it can be allowed explicitly, and nothing else:

```bash
sudo ufw allow from 10.88.0.0/24 to any port 19999 proto tcp comment 'Netdata API from TostaBoard'
sudo ufw allow from 10.88.0.0/24 to any port <pihole-web-port> proto tcp comment 'Pi-hole API from TostaBoard'
```

A fixed subnet also protects against a less obvious problem. Docker's default address pools hand out a `/16` per network from `172.17.0.0`–`172.31.0.0`; once those 15 are used, new networks get addresses from `192.168.0.0/16`, outside any rule written for `172.16.0.0/12`.

### 4. Build and start

```bash
docker compose up -d --build
curl -s http://<server-ip>:8082/api/system | jq
```

Then point the kiosk browser at `http://<server-ip>:8082`.

### Development loop

- **Frontend:** the `frontend/` folder is mounted into the container, so HTML/CSS/JS changes only need a page reload.
- **Backend:** `docker compose up -d --build` rebuilds the binary. For quick experiments the Go toolchain can also run in a throwaway container:

  ```bash
  docker run --rm -it -u "$(id -u):$(id -g)" -e HOME=/tmp \
    -v "$PWD/backend":/src -w /src -p 8083:8082 golang:alpine go run .
  ```

- **Formatting and static checks**, without installing Go on the host:

  ```bash
  docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -v "$PWD/backend":/src -w /src golang:alpine gofmt -l -w .
  docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -v "$PWD/backend":/src -w /src golang:alpine go vet ./...
  ```

---

## Configuration

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8082` | Port the backend listens on |
| `FRONTEND_DIR` | `./frontend` | Folder with the static files (`/frontend` in the image) |
| `NETDATA_URL` | — | Base URL of the Netdata agent |
| `DOCKER_URL` | `http://socket-proxy:2375` | Base URL of the Docker socket proxy |
| `DOCKER_SORT` | `cpu` | Default sort of the Docker tab: `cpu`, `ram` or `name`. Anything else falls back to `cpu` |
| `PIHOLE_URL` | — | Base URL of Pi-hole's web server / API |
| `PIHOLE_PASSWORD` | — | Pi-hole **application** password |
| `LATITUDE`, `LONGITUDE` | — | Location for the weather forecast |

---

## Adapting it to another server

A few values describe the author's hardware and are currently constants in the code:

| What | Where | Value in this setup |
|---|---|---|
| Mount points shown in the System tab | `backend/main.go` (`mounts` in the System handler) | `/`, `/srv/bulk`, `/srv/backup` |
| Friendly names for those mount points | `frontend/app.js` (`DISK_NAMES`) | Root, Bulk, Backup |
| Network interface | `backend/main.go` (`fetchNet`) | `net.eno1` |
| CPU temperature sensor | `backend/main.go` (`cpuTempSens`) | Intel `coretemp` package sensor |

To find the right chart names on another machine, list what Netdata collects:

```bash
curl -s http://<server-ip>:19999/api/v1/charts | jq -r '.charts | keys[]' \
  | grep -E '^(disk_space\.|net\.|sensors\.)'
```

Two details are easy to miss:

- **Verify column names with the same endpoint the code uses.** `/api/v1/chart` lists dimension IDs, while `/api/v1/data` labels columns by dimension *name*, and the two can differ (`system.io` has IDs `in`/`out` but names `reads`/`writes`).
- **Pick the physical interface.** `system.net` counts IP traffic on every interface, so on a host with Docker bridges, VPNs or VMs the same traffic can be counted more than once. `net.<physical-interface>` is what actually crosses the wire.

---

## The display: an old phone as a kiosk

TostaBoard was built for a **Samsung Galaxy A10** from 2019 (Exynos 7884, 2 GB of RAM, 32 GB of storage, 720×1520 screen) that had been sitting in a drawer. Nothing in the project depends on that phone, but the setup is a useful reference for giving any old Android device a second life as a wall or desk panel.

What was done, in short:

- **Health check first.** Battery health, temperature under sustained load, and a visual check for swelling. A seven-year-old battery is the main risk for a device that stays plugged in forever.
- **A lighter OS.** The stock firmware left about 375 MB of free RAM at idle. The phone now runs **crDroid 10 (Android 14)** without Google apps, installed through TWRP after unlocking the bootloader (flashed from Linux with Odin4). Samsung-specific notes from the process: the bootloader revision prevents downgrades; the "OEM unlocking" toggle can be hidden for 7 days after setup ("Prenormal" KG state); and a disabled `vbmeta` image is required for a custom recovery to boot.
- **Debloat.** Unneeded system apps removed for the user with `adb shell pm uninstall --user 0 <package>` (reversible with `pm install-existing`).
- **A kiosk browser as the launcher.** [kiFOSSk](https://f-droid.org/packages/com.shinydiscoballsdev.kifossk/), an open-source kiosk browser, set as the default home app and locked to landscape. The stock launcher is disabled, which alone frees close to 200 MB of RAM.
- **Charge control.** crDroid's built-in charge limit keeps the battery between 50 % and 60 %, the least stressful range for lithium cells. The phone is powered from the server's USB port: when the server is off the dashboard has nothing to show anyway.
- **Network.** A DHCP reservation in Pi-hole gives the phone a fixed address. MAC randomization is disabled for the home Wi-Fi, otherwise the reservation would not match.
- **Always on.** No lock screen, screen kept on while charging, low brightness.

---

## Security notes

- **The Docker socket is never exposed directly.** Mounting `/var/run/docker.sock` into a container is equivalent to giving it root on the host. TostaBoard reaches Docker only through a socket proxy that allows a single read-only endpoint (`CONTAINERS=1`, `POST=0`), mounts the socket read-only, runs with a read-only filesystem and publishes no ports. Any other request (for example `/images/json`) gets `403 Forbidden`.
- **Secrets stay on the server.** The Pi-hole password lives in `.env` and in the backend; the browser never sees it. The backend logs in once, keeps a single session alive by reusing it, logs in again only when Pi-hole answers `401`, and never writes the session ID to the logs.
- **Least privilege in the container.** `scratch` base image (no shell, no package manager), static binary, non-root user (`65534`).
- **LAN only.** The port is published on the host but not forwarded by the router, and Docker-published ports bypass `ufw`. Don't put TostaBoard behind a public reverse proxy: the dashboard has no authentication and reveals a lot about the server.
- **Narrow firewall rules.** Netdata and Pi-hole are opened only to TostaBoard's own `/24`, not to every Docker network.

---

## Known limitations and ideas

- **Netdata API version.** The backend uses `/api/v1/data` and `/api/v1/allmetrics`. Netdata's current OpenAPI specification marks the v1 endpoints as deprecated in favour of v3; they still work, but a future Netdata release may require a migration.
- **Host-specific constants.** Mount points, interface and temperature sensor are in the code (see [Adapting it to another server](#adapting-it-to-another-server)); they could move to environment variables.
- **Chart history is not persisted.** After a page reload, the System charts start empty and fill up again. This is intentional: the kiosk rarely reloads, and it keeps the backend stateless.
- **Logs are in UTC.** The `scratch` image has no time zone database. Embedding it (`import _ "time/tzdata"`) and setting `TZ` would fix that.
- **Possible additions:** load average in the System tab, persisting the chosen Docker sort order on the device, a small "weather data by Open-Meteo" credit in the Clock tab.

---

## Credits and license

TostaBoard is released under the [MIT License](LICENSE). Copyright © Stefano Carletti.

It builds on:

- [uPlot](https://github.com/leeoniya/uPlot) by Leon Sorokin, MIT License, vendored in `frontend/vendor/`.
- [Netdata](https://www.netdata.cloud/) for every system and container metric.
- [Pi-hole](https://pi-hole.net/) and its v6 REST API.
- [LinuxServer.io socket-proxy](https://docs.linuxserver.io/images/docker-socket-proxy/).
- Weather data by [Open-Meteo.com](https://open-meteo.com/), licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The free API is for non-commercial use.
- [kiFOSSk](https://f-droid.org/packages/com.shinydiscoballsdev.kifossk/) and [crDroid](https://crdroid.net/) on the display side.
