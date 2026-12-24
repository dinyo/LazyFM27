import { ref, watch } from 'vue';
import { state } from '../stores/state';

const key = 'lazyfm.autoPlayerPreview';
export const autoPreview = ref(localStorage.getItem(key) === 'true');
export const previewOpen = ref(false);

watch(autoPreview, enabled => {
  previewOpen.value = enabled && !!state.selected;
  localStorage.setItem(key, String(enabled));
});

watch(() => state.selected, player => {
  if (!player) previewOpen.value = false;
}, { flush: 'sync' });
