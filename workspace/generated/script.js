// ===== 顶部导航：滚动状态 + 移动端抽屉菜单 =====
const header = document.querySelector('.site-header');
const navToggle = document.getElementById('navToggle');
const navLinks = document.getElementById('navLinks');

window.addEventListener('scroll', () => {
  header.classList.toggle('scrolled', window.scrollY > 40);
});

navToggle.addEventListener('click', () => {
  const open = navLinks.classList.toggle('open');
  navToggle.setAttribute('aria-expanded', open);
});

// 点击链接后收起抽屉
navLinks.querySelectorAll('a').forEach(link => {
  link.addEventListener('click', () => {
    navLinks.classList.remove('open');
    navToggle.setAttribute('aria-expanded', 'false');
  });
});

// ===== 滚动显现 =====
const revealEls = document.querySelectorAll('.about__text, .about__visual, .dish, .chef__text, .chef__visual, .menu__col, .reserve__text, .reserve__form');
revealEls.forEach(el => el.classList.add('reveal'));

const io = new IntersectionObserver((entries) => {
  entries.forEach(entry => {
    if (!entry.isIntersecting) return;
    entry.target.classList.add('visible');
    io.unobserve(entry.target);
  });
}, { threshold: 0.15 });
revealEls.forEach(el => io.observe(el));

// ===== 预订表单 =====
const form = document.getElementById('reserveForm');
form.addEventListener('submit', (e) => {
  e.preventDefault();
  const name = document.getElementById('name').value.trim();
  const date = document.getElementById('date').value;
  const time = document.getElementById('time').value;
  const guests = document.getElementById('guests').value;

  // 简单校验
  if (!name || !date || !time) {
    alert('请完整填写姓名、日期和时间哦～');
    return;
  }

  const msg = `🎉 预订成功，${name}！\n\n日期：${date}\n时间：${time}\n人数：${guests} 位\n\n我们已收到您的预订，稍后将电话与您确认。期待在拾味餐厅与您相见！`;
  alert(msg);
  form.reset();
});

// ===== 页脚年份 =====
document.getElementById('year').textContent = new Date().getFullYear();
