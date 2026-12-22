import { build } from 'esbuild';

// Mattermost hands plugins its own React; bundling a second copy breaks hooks.
const shared = { name: 'shared-react', setup(b) {
  b.onResolve({ filter: /^react$/ }, () => ({ path: 'react', namespace: 'shared' }));
  b.onLoad({ filter: /.*/, namespace: 'shared' }, () => ({ contents: 'module.exports = window.React', loader: 'js' }));
} };
await build({ entryPoints: ['src/index.tsx'], bundle: true, minify: true, format: 'iife', target: 'es2022', outfile: process.argv[2] || 'dist/main.js', plugins: [shared] });
