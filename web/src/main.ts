import { mount } from 'svelte';
import './app.css';
import App from './App.svelte';
import { loadEngine } from './lib/engine';
import { loadStore } from './lib/records';

await Promise.all([loadEngine(), loadStore()]);

mount(App, { target: document.getElementById('app')! });
