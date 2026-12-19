import './tauri';
import { createApp } from 'vue';
import App from './App.vue';
import { initPresets } from './lib/presets';
import './style.css';
import { router } from './router';

initPresets();
createApp(App).use(router).mount('#app');

// Load the small local icon subset after mounting so it does not delay first paint.
void import('./lib/icons');
