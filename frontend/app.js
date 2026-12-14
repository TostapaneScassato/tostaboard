const TABS = document.querySelectorAll(".tab");
const BUTTONS = document.querySelectorAll("#nav button");
const DISK_NAMES = {
   "/": "Root",
   "/srv/bulk": "Bulk",
   "/srv/backup": "Backup",
};

let activeTab = null;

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

function renderSystem(data) {
   show("sys-cpu", data.cpu, " %");
   show("sys-cputemp", data.cpuT, " °C");

   if (data.ram) {
      show("sys-ram", data.ram.used + " / " + data.ram.total, " GiB");
   } else {
      show("sys-ram", null);
   }

   renderDisks(data.disks);
}

function formatSize(gib) {
   return gib >=1024 ? (gib/1024).toFixed(2) + " Tib" : gib.toFixed(2) + " GiB";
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