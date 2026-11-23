// ============ 顶部导航：滚动变色 ============
const header = document.getElementById("siteHeader");
const onScroll = () => {
  header.classList.toggle("scrolled", window.scrollY > 30);
};
onScroll();
window.addEventListener("scroll", onScroll, { passive: true });

// ============ 移动端菜单 ============
const toggle = document.getElementById("navToggle");
const navLinks = document.getElementById("navLinks");
toggle.addEventListener("click", () => {
  const open = navLinks.classList.toggle("open");
  toggle.classList.toggle("open", open);
  toggle.setAttribute("aria-expanded", String(open));
  document.body.style.overflow = open ? "hidden" : "";
});
navLinks.querySelectorAll("a").forEach((link) =>
  link.addEventListener("click", () => {
    navLinks.classList.remove("open");
    toggle.classList.remove("open");
    toggle.setAttribute("aria-expanded", "false");
    document.body.style.overflow = "";
  })
);

// ============ 打字机效果 ============
(function typeEffect() {
  const el = document.getElementById("typed");
  const words = ["UI 设计师", "前端工程师", "数字产品爱好者", "界面创造者"];
  let wi = 0, ci = words[0].length, deleting = false;
  function tick() {
    const word = words[wi];
    el.textContent = word.slice(0, ci);
    let delay = deleting ? 65 : 150;
    if (!deleting && ci === word.length) {
      delay = 1600;
      deleting = true;
    } else if (deleting && ci === 0) {
      deleting = false;
      wi = (wi + 1) % words.length;
      delay = 350;
    } else {
      ci += deleting ? -1 : 1;
    }
    setTimeout(tick, delay);
  }
  tick();
})();

// ============ 滚动入场动画 ============
const revealEls = document.querySelectorAll(".reveal");
const io = new IntersectionObserver(
  (entries) => {
    entries.forEach((entry) => {
      if (entry.isIntersecting) {
        entry.target.classList.add("visible");
        io.unobserve(entry.target);
      }
    });
  },
  { threshold: 0.15, rootMargin: "0px 0px -40px 0px" }
);
revealEls.forEach((el) => io.observe(el));

// ============ 技能进度条填充 ============
const bars = document.querySelectorAll(".bar");
const barObserver = new IntersectionObserver(
  (entries) => {
    entries.forEach((entry) => {
      if (entry.isIntersecting) {
        const target = entry.target.querySelector("i");
        target.style.width = getComputedStyle(entry.target).getPropertyValue("--w") || target.style.getPropertyValue("--w") || "0";
        barObserver.unobserve(entry.target);
      }
    });
  },
  { threshold: 0.4 }
);
bars.forEach((bar) => {
  bar.dataset.w = bar.querySelector("i").style.getPropertyValue("--w");
  barObserver.observe(bar);
});

// ============ 导航高亮当前区块 ============
const sections = document.querySelectorAll("section[id]");
const linkMap = [...document.querySelectorAll(".nav-link")].reduce((map, a) => {
  map[a.getAttribute("href").slice(1)] = a;
  return map;
}, {});
const spy = new IntersectionObserver(
  (entries) => {
    entries.forEach((entry) => {
      const link = linkMap[entry.target.id];
      if (!link) return;
      if (entry.isIntersecting) {
        Object.values(linkMap).forEach((l) => l.classList.remove("active"));
        link.classList.add("active");
      }
    });
  },
  { threshold: 0.5 }
);
sections.forEach((s) => spy.observe(s));

// ============ 联系表单（前端演示校验） ============
const form = document.getElementById("contactForm");
const tip = document.getElementById("formTip");
form.addEventListener("submit", (e) => {
  e.preventDefault();
  tip.classList.remove("error");
  const name = form.name.value.trim();
  const email = form.email.value.trim();
  const msg = form.msg.value.trim();
  if (!name || !email || !msg) {
    tip.textContent = "请填写完整的三个字段后再发送～";
    tip.classList.add("error");
    return;
  }
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    tip.textContent = "邮箱格式好像不太对，麻烦检查一下。";
    tip.classList.add("error");
    return;
  }
  tip.classList.remove("error");
  tip.textContent = `谢谢你，${name}！消息已发送（演示），我会尽快回复。`;
  form.reset();
});