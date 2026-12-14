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

const sources = {
   system: { url: "/api/system", render: renderSystem },
};

let busy = false;

async function refresh() {
   const source = sources[activeTab];
   if (!source)         return;
   if (busy)            return;
   if (document.hidden) return;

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