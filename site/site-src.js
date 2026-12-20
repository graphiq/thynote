import { inject } from '@vercel/analytics';

// Initialize Vercel Analytics
inject();

document.documentElement.classList.add('js');

// Animated figures play only while on screen; without JS they simply run.
const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
const io = new IntersectionObserver(
  (entries) =>
    entries.forEach((e) => {
      e.target.classList.toggle('play', e.isIntersecting);
      // The demo video plays only while it's on screen (and never by itself
      // for people who asked for less motion).
      const v = e.target.querySelector('video');
      if (v && !calm) e.isIntersecting ? v.play().catch(() => {}) : v.pause();
    }),
  { threshold: 0.25 },
);
if (calm) document.querySelectorAll('.demo video').forEach((v) => { v.removeAttribute('autoplay'); v.pause(); v.controls = true; });
document.querySelectorAll('.fig').forEach((f) => io.observe(f));

// The film plays silently by itself; this starts it again with its music,
// and a second click turns the music off.
document.querySelectorAll('[data-sound]').forEach((b) => {
  const v = b.closest('figure').querySelector('video');
  b.hidden = false;
  b.addEventListener('click', () => {
    v.muted = !v.muted;
    if (!v.muted) v.currentTime = 0;
    v.play();
  });
  v.addEventListener('volumechange', () => (b.textContent = v.muted ? 'Play with sound' : 'Turn sound off'));
});

// Download buttons go straight to this visitor's build in the latest
// release (the file names are fixed by .github/workflows/build.yml).
// Without JS, or on a phone, they open the releases page instead.
const files = {
  windows: { name: 'Windows', file: 'thynote-windows-amd64.exe' },
  macos: { name: 'macOS', file: 'thynote-macos-universal.zip' },
  linux: { name: 'Linux', file: 'thynote-linux-amd64.tar.gz' },
};
const platform = (() => {
  const ua = (navigator.userAgentData?.platform || navigator.platform || navigator.userAgent).toLowerCase();
  if (/iphone|ipad|android/.test(navigator.userAgent.toLowerCase())) return null;
  if (ua.includes('win')) return 'windows';
  if (ua.includes('mac')) return 'macos';
  if (ua.includes('linux') || ua.includes('x11')) return 'linux';
  return null;
})();
if (platform) {
  const { name, file } = files[platform];
  const url = `https://github.com/graphiq/thynote/releases/latest/download/${file}`;
  document.querySelectorAll('[data-download]').forEach((a) => (a.href = url));
  document.querySelectorAll('[data-download-label]').forEach((l) => (l.textContent = `Download for ${name}`));
  // In the "available for" line, this visitor's platform stands out.
  document.querySelectorAll(`.platforms [data-os="${platform}"]`).forEach((a) => a.classList.add('this-os'));
}
