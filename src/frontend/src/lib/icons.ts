import { addCollection } from '@iconify/vue';
import tabler from '@iconify-json/tabler/icons.json';
import { iconsReady } from './iconState';

// Keep the icon set local so the desktop build never depends on Iconify's API.
addCollection(tabler);
iconsReady.value = true;
