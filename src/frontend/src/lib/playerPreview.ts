import { ref, watch } from 'vue';
import { state } from '../stores/state';

const key = 'lazyfm.autoPlayerPreview';
const allMetaKey = 'lazyfm.displayAllMeta';
export const autoPreview = ref(localStorage.getItem(key) === 'true');
export const displayAllMeta = ref(localStorage.getItem(allMetaKey) === 'true');
export const previewOpen = ref(false);

watch(displayAllMeta, enabled => localStorage.setItem(allMetaKey, String(enabled)));

watch(autoPreview, enabled => {
  previewOpen.value = enabled && !!state.selected;
  localStorage.setItem(key, String(enabled));
});

watch(() => state.selected, player => {
  if (!player) previewOpen.value = false;
}, { flush: 'sync' });
