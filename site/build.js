import * as esbuild from 'esbuild';

await esbuild.build({
  entryPoints: ['site-src.js'],
  bundle: true,
  minify: true,
  format: 'iife',
  outfile: 'site.js',
  platform: 'browser',
  target: ['es2020'],
});

await esbuild.build({
  entryPoints: ['arch-src.js'],
  bundle: true,
  minify: true,
  format: 'iife',
  outfile: 'arch.js',
  platform: 'browser',
  target: ['es2020'],
});

console.log('✓ Built site.js and arch.js with Vercel Analytics');
