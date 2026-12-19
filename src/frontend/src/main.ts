import './tauri';
import { createApp } from 'vue';
import App from './App.vue';
import { initPresets } from './lib/presets';
import './style.css';
import { router } from './router';

initPresets();
createApp(App).use(router).mount('#app');

// The complete local Tabler collection is large. Load it after the shell has
// mounted so the first paint is not blocked by icon metadata that is not needed
// to parse the dump or render the initial layout.
void import('./lib/icons');
