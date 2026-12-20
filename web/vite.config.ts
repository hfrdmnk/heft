import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';

const server = 'http://localhost:8000';

export default defineConfig(({ command }) => ({
    base: command === 'build' ? '/build/' : '/',
    plugins: [svelte()],
    build: {
        outDir: '../server/public/build',
        emptyOutDir: true,
    },
    server: {
        // The engine's WebAssembly is built into engine/dist, outside the app.
        fs: { allow: ['.', '../engine/dist'] },
        proxy: { '/api': server, '/oauth': server, '/up': server },
    },
}));
