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