import { ref } from 'vue';

/** Only show the global indicator for requests long enough to notice. */
export const pendingOperations = ref(0);

export function beginOperation(): () => void {
  let visible = false;
  const timer = window.setTimeout(() => {
    visible = true;
    pendingOperations.value++;
  }, 150);
  return () => {
    window.clearTimeout(timer);
    if (visible) pendingOperations.value--;
  };
}
