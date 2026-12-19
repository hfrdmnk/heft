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
        proxy: { '/api': server, '/oauth': server, '/up': server },
    },
}));
