import { mount } from 'svelte';
import './app.css';
import App from './App.svelte';
import { loadEngine } from './lib/engine';
import { loadStore } from './lib/records';
import { startSync } from './lib/sync.svelte';

await Promise.all([loadEngine(), loadStore()]);
startSync();

mount(App, { target: document.getElementById('app')! });
