const TABS = document.querySelectorAll(".tab");
const BUTTONS = document.querySelectorAll("#nav button");
const WINDOW = 120; // seconds of history
const GREEN  = {stroke: "#4caf50", width: 1.5, fill: "rgba( 76, 175,  80, 0.15)" }; 
const BLUE   = {stroke: "#42a5f5", width: 1.5, fill: "rgba( 66, 165, 245, 0.15)" };
const ORANGE = {stroke: "#ffa726", width: 1.5, fill: "rgba(255, 167,  38, 0.15)" };
const DISK_NAMES = {
   "/": "Root",
   "/srv/bulk": "Bulk",
   "/srv/backup": "Backup",
};
const history = {
   cpu: [[], []],    // time, usage %
   ram: [[], []],    // time, usage GiB
   net: [[], [], []],// time, download, upload
   io:  [[], [], []],// time, read, write
}

let activeTab = null;
let ramTotal = null;

const charts = {
   cpu: makeChart("chart-cpu", [GREEN],        ()            => [0, 100]),
   ram: makeChart("chart-ram", [GREEN],        (u, min, max) => [0, ramTotal ?? max]),
   net: makeChart("chart-net", [BLUE, ORANGE], (u, min, max) => [0, Math.max(max, 1)]),
   io:  makeChart("chart-io",  [BLUE, ORANGE], (u, min, max) => [0, Math.max(max, 1)]),
}

BUTTONS.forEach((button) => {
   button.addEventListener("click", () => {
      const target = document.getElementById(button.dataset.target);
      target.scrollIntoView({ behavior: "smooth" });
   });
});

const observer = new IntersectionObserver(
   (entries) => {
      entries.forEach((entry) => {
         if (!entry.isIntersecting) return;

         activeTab = entry.target.dataset.tab;
         refresh();
         tickClock();

         BUTTONS.forEach((b) => {
            b.classList.toggle("active", b.dataset.target === entry.target.id);
         });

         console.log("visible tab:", activeTab);
      });
   },
   {
      root: document.getElementById("tabs"),
      threshold: 0.6,
   }
);
TABS.forEach((tab) => observer.observe(tab));

function show(id, value, unit = "") {
   document.getElementById(id).textContent=
      value === null || value === undefined? "-" : value + unit;
}

function push(series, t, ...values) {
   series[0].push(t);
   values.forEach((v, i) => series[i + 1].push(v ?? null));

   while (series[0].length > 0 && series[0][0] < t - WINDOW) {
      series.forEach((column) => column.shift());
   }
}

function makeChart(elementId, lines, yRange) {
   const elem = document.getElementById(elementId);
   const chart = new uPlot(
      {
         width: elem.clientWidth,
         height: elem.clientHeight,
         legend: { show: false },
         cursor: { show: false },
         scales: {
            x: {
               time: true,

               range: () => {
                  const now = Date.now() / 1000;
                  return [now - WINDOW, now];
               },
            },
            y: { range: yRange },
         },
         axes: [
            { show: false },
            { stroke: "#999", grid: { stroke: "#2a2a2a" }, size: 34 },
         ],
         series: [{}, ...lines],
      },
      [[], ...lines.map(() => [])],
      elem
   );

   new ResizeObserver(() => {
      chart.setSize({ width: elem.clientWidth, height: elem.clientHeight });
   }).observe(elem);

   return chart;
}

function renderSystem(data) {
   const t = Date.now() / 1000;

   show("sys-cpu", data.cpu, " %");
   show("sys-cputemp", data.cpuT, " °C");

   if (data.ram) {
      ramTotal = data.ram.total;
      show("sys-ram", data.ram.used + " / " + data.ram.total, " GiB");
   } else {
      show("sys-ram", null);
   }

   renderDisks(data.disks);

   if (data.net) {
      show("sys-net", "↑" + data.net.upload + " Mbit/s  ", "  ↓" + data.net.download + " Mbit/s")
   } else {
      show("sys-net", null);
   }

   if (data.io) {
      show("sys-io", "R. " + data.io.read + " MiB/s  ", "  W. " + data.io.write + " MiB/s")
   } else {
      show("sys-io", null);
   }

   show("sys-uptime", formatUptime(data.uptime));

   push(history.cpu, t, data.cpu);
   push(history.ram, t, data.ram?.used);
   push(history.net, t, data.net?.download, data.net?.upload);
   push(history.io,  t, data.io?.read, data.io?.write);

   charts.cpu.setData(history.cpu);
   charts.ram.setData(history.ram);
   charts.net.setData(history.net);
   charts.io.setData(history.io);
}

function formatSize(gib) {
   return gib >=1024 ? (gib/1024).toFixed(2) + " TiB" : gib.toFixed(2) + " GiB";
}

function renderDisks(disks) {
   const container = document.getElementById("sys-disks");
   container.innerHTML = "";

   for (const disk of disks ?? []) {
      const name = DISK_NAMES[disk.mount] ?? disk.mount;
      const row = document.createElement("div");
      row.className = "disks";

      if (!disk.space) {
         row.innerHTML = `<div class="card"><span class="label">${name}</span><span class="value">—</span></div>`
      } else {
         const { used, total } = disk.space;
         const perc = Math.round((used / total) * 100);
         const level = perc >= 90? "crit" : perc >= 70? "warn" : ""

         row.innerHTML = `
         <div class="card">
            <div class="panel-head">
               <span class="label">${name}</span>
               <span class="value">${perc}%</span>
            </div>
            <div class="bar"><div class="${level}" style="width: ${perc}%"></div></div>
            <span class="value">Used: ${formatSize(used)}</span>
            <span class="value"> Total: ${formatSize(total)}</span>
         </div>
         `;
      }
      container.appendChild(row)
   }
}

function formatUptime(seconds) {
   if (seconds === null || seconds === undefined) return null;

   const units = [
      ["d", 86400],
      ["h", 3600],
      ["m", 60],
      ["s", 1],
   ];
   const parts = [];
   let rest = seconds;

   for (const [suffix, size] of units) {
      const amount = Math.floor(rest / size);
      rest = rest % size;

      if (amount > 0 || parts.length > 0) {
         parts.push(amount + suffix);
      }
   }
   return parts.length > 0 ? parts.join(" ") : "0s";
}

const TIME_FORMAT = new Intl.DateTimeFormat("en-GB", {
   hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false,
});
const DATE_FORMAT = new Intl.DateTimeFormat("en-GB", {
   weekday: "long", day: "numeric", month: "long", year: "numeric",
});
const HOUR_FORMAT = new Intl.DateTimeFormat("en-GB", { hour: "2-digit", hour12: false, });

const WEATHER = {
  0: ["☀️", "Clear sky"],         1: ["🌤️", "Mainly clear"],
  2: ["⛅", "Partly cloudy"],     3: ["☁️", "Overcast"],
  45: ["🌫️", "Fog"],              48: ["🌫️", "Rime fog"],
  51: ["🌦️", "Light drizzle"],    53: ["🌦️", "Drizzle"],         55: ["🌧️", "Dense drizzle"],
  56: ["🌧️", "Freezing drizzle"], 57: ["🌧️", "Freezing drizzle"],
  61: ["🌧️", "Light rain"],       63: ["🌧️", "Rain"],            65: ["🌧️", "Heavy rain"],
  66: ["🌧️", "Freezing rain"],    67: ["🌧️", "Freezing rain"],
  71: ["🌨️", "Light snow"],       73: ["🌨️", "Snow"],            75: ["❄️", "Heavy snow"],
  77: ["🌨️", "Snow grains"],
  80: ["🌦️", "Light showers"],    81: ["🌧️", "Showers"],         82: ["⛈️", "Violent showers"],
  85: ["🌨️", "Snow showers"],     86: ["❄️", "Heavy snow showers"],
  95: ["⛈️", "Thunderstorm"],     96: ["⛈️", "Thunderstorm, hail"],
  97: ["⛈️", "Heavy thunderstorm"], 99: ["⛈️", "Thunderstorm, heavy hail"],
};

function tickClock() {
   if (activeTab !== "clock" || document.hidden) return;

   const now = new Date();
   document.getElementById("clock-time").textContent = TIME_FORMAT.format(now);
   document.getElementById("clock-date").textContent = DATE_FORMAT.format(now);
}

function scheduleClock() {
   tickClock();
   setTimeout(scheduleClock, 1000 - (Date.now() % 1000));
}
scheduleClock();

function describeWeather(code, isDay) {
   const [icon, text] = WEATHER[code] ?? ["?", "Unknown"];
   if (!isDay && (code === 0 || code === 1)) return ["🌙", text];
   return [icon, text];
}

function renderClock(data) {
   const w = data.weather;
   const strip = document.getElementById("panel-hours");
   strip.innerHTML = "";

   if (!w) {
      for (const id of ["weather-icon", "weather-temp", "weather-desc", "weather-feels"]) show(id, null);
      return;
   }

   const [icon, text] = describeWeather(w.current.code, w.current.isDay);
   show("weather-icon", icon);
   show("weather-temp", Math.round(w.current.temp), "°");
   show("weather-desc", text);
   show("weather-feels", "Feels like " + Math.round(w.current.feels), "°");

   for (const hour of w.hourly) {
      const [hourIcon] = describeWeather(hour.code, hour.isDay);
      const label = HOUR_FORMAT.format(new Date(hour.time * 1000));
      const rain = hour.rain > 0? hour.rain + "%" : "";

      strip.insertAdjacentHTML("beforeend", `
         <div class="hour">
            <span class="label">${label}</span>
            <span class="hour-icon">${hourIcon}</span>   
            <span class="value">${Math.round(hour.temp)}°</span>
            <span class="hour-rain">${rain}</span>
         </div>
      `);
   }
}

let dockerData = null;
let dockerSortMode = null;
const LEVEL_RANK = { crit: 0, warn: 1, "": 2 };

function levelOf(c) {
   if (c.health === "unhealthy") return "crit";
   if (c.state === "restarting" || c.state === "paused" || c.health === "starting") return "warn";
   if (c.state !== "running") return "crit";
   return "";
}
function formatMiB(mib) {
   return mib >= 1024 ? (mib / 1024).toFixed(1) + "G" : Math.round(mib) + "M";
}
function sortContainers(list, mode) {
   return [...list].sort((a, b) => {
      const byLevel = LEVEL_RANK[levelOf(a)] - LEVEL_RANK[levelOf(b)];
      if (byLevel !== 0) return byLevel;

      if (mode === "name") return a.name.localeCompare(b.name);

      const key = mode === "ram" ? "ram" : "cpu";
      const step = mode === "ram" ? 50 : 0.5;
      const diff = Math.round((b[key] ?? 0) / step) - Math.round((a[key] ?? 0) / step);

      return diff !== 0 ? diff : a.name.localeCompare(b.name);
   });
}

function renderDocker(data) {
   dockerData = data;
   if (dockerSortMode === null) dockerSortMode = data.sort;
   drawDocker();
}
function drawDocker() {
   const grid = document.getElementById("docker-grid");
   const list = dockerData?.containers;

   document.querySelectorAll("#docker-sort button").forEach((b) => {
      b.classList.toggle("active", b.dataset.sort === dockerSortMode);
   });

   if (!list) {
      show("docker-summary", null);
      show("docker-totals", null);
      grid.innerHTML = "";
      return;
   }

   const running = list.filter((c) => c.state === "running").length;
   const unhealthy = list.filter((c) => c.health === "unhealthy").length;
   const cpu = list.reduce((sum, c) => sum + (c.cpu ?? 0), 0);
   const ram = list.reduce((sum, c) => sum + (c.ram ?? 0), 0);
   show("docker-summary", `${running} running - ${list.length - running} stopped - ${unhealthy} unhealthy`);
   show("docker-totals", `CPU ${cpu.toFixed(1)}% - RAM ${formatMiB(ram)}`);

   grid.innerHTML = "";
   for (const c of sortContainers(list, dockerSortMode)) {
      const cpuText = c.cpu === null ? "-" : c.cpu.toFixed(1) + "%";
      const ramText = c.ram === null ? "-" : formatMiB(c.ram);
      grid.insertAdjacentHTML("beforeend", `
         <div class="ctr ${levelOf(c)}">
            <div class="ctr-name">${c.name}</div>
            <div class="ctr-stats">
               <span>${cpuText}</span>
               <span>${ramText}</span>
            </div>
         </div>
      `);
   }
}
document.querySelectorAll("#docker-sort button").forEach((b) => {
   b.addEventListener("click", () => {
      dockerSortMode = b.dataset.sort;
      drawDocker();
   });
});

const BARS = uPlot.paths.bars({ size: [0.9, Infinity] });
const piholeChart = makePiholeChart();
const NUMBER_FORMAT = new Intl.NumberFormat("en-GB");

function makePiholeChart() {
   const elem = document.getElementById("chart-pihole");
   const chart = new uPlot(
      {
         width: elem.clientWidth,
         height: elem.clientHeight,
         legend: { show: false },
         cursor: { show: false },
         scales: {
            x: { time: true },
            y: { range: (u, min, max) => [0, Math.max(max, 1)] },
         },
         axes: [
            { stroke: '#999', grid: { show: false }, size: 24 },
            { stroke: '#999', grid: { stroke: "#2a2a2a" }, size: 40 }, 
         ],
         series: [
            {},
            { fill: '#555',    stroke: "transparent", paths: BARS, points: { show: false } },
            { fill: '#e53935', stroke: "transparent", paths: BARS, points: { show: false } },
         ],
      },
      [[], [], []],
      elem
   );

   new ResizeObserver(() => {
      chart.setSize({ width: elem.clientWidth, height: elem.clientHeight });
   }).observe(elem);

   return chart;
}

function renderPihole(data) {
   const s = data.stats;
   show("ph-total",     s ? NUMBER_FORMAT.format(s.total) : null);
   show("ph-blocked",   s ? NUMBER_FORMAT.format(s.blocked) : null);
   show("ph-percent",   s ? s.percent.toFixed(1) : null, "%");
   show("ph-blocklist", s ? NUMBER_FORMAT.format(s.blocklist) : null);

   const h = data.history ?? [];
   piholeChart.setData([
      h.map((p) => p.time),
      h.map((p) => p.total),
      h.map((p) => p.blocked),
   ]);
}

const sources = {
   system: { url: "/api/system", render: renderSystem, every:  1000, last: 0 },
   clock:  { url: "/api/clock",  render: renderClock,  every: 60000, last: 0 },
   docker: { url: "/api/docker", render: renderDocker, every:  5000, last: 0 },
   pihole: { url: "/api/pihole", render: renderPihole, every: 10000, last: 0 },
};

let busy = false;
async function refresh() {
   const source = sources[activeTab];
   const now = Date.now();

   if (!source)         return;
   if (busy)            return;
   if (document.hidden) return;
   if (now - source.last < source.every) return;

   source.last = now;
   busy = true;
   try {
      const response = await fetch(source.url);
      if (!response.ok) throw new Error("HTTP " + response.status);

      const data = await response.json();
      source.render(data);
   } catch (err) {
      console.error(activeTab + ":", err);
   } finally {
      busy = false;
   }
}
setInterval(refresh, 1000);