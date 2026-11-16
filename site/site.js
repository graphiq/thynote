document.documentElement.classList.add('js');

// Animated figures play only while on screen; without JS they simply run.
const io = new IntersectionObserver(
  (entries) => entries.forEach((e) => e.target.classList.toggle('play', e.isIntersecting)),
  { threshold: 0.25 },
);
document.querySelectorAll('.fig').forEach((f) => io.observe(f));
