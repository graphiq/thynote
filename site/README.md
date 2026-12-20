# thynote Website

Marketing website for thynote.

## Build

The site uses Vercel Web Analytics. To build the JavaScript files with analytics:

```bash
npm install
npm run build
```

This bundles `site-src.js` → `site.js` and `arch-src.js` → `arch.js` with the `@vercel/analytics` package.

## Source Files

- `site-src.js` - Source for main page (index.html)
- `arch-src.js` - Source for architecture page (architecture.html)
- `site.js` - Built output (committed to repo)
- `arch.js` - Built output (committed to repo)

## Deployment

The site is deployed to Vercel. Web Analytics will automatically track page views and visitor data once deployed.
