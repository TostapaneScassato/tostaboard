const tabs = document.querySelectorAll(".tab");
const buttons = document.querySelectorAll("#nav button");

let activeTab = null;

buttons.forEach((button) => {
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

         buttons.forEach((b) => {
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
tabs.forEach((tab) => observer.observe(tab));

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