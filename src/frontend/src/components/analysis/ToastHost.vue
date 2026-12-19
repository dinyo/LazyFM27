<script lang="ts">
import { Toast } from '@vase-ui/vue/toast';

// One shared manager so views can report results without wiring callbacks.
export const toastManager = Toast.createToastManager();

export function notify(title: string, type = 'info'): void {
  const id = toastManager.add({ title, type, timeout: 3200 });
  setTimeout(() => toastManager.close(id), 3400);
}
</script>

<script setup lang="ts">
import { onUnmounted, ref } from 'vue';
import type { ToastObject } from '@vase-ui/vue/toast';

// The provider owns the live state; this local list only feeds the roots.
const items = ref<ToastObject[]>([]);
const unsubscribe = toastManager[' subscribe']((event: { action: string; options: Record<string, any> }) => {
  const options = event.options;
  if (event.action === 'add') {
    const entry = { id: options.id, title: options.title, type: options.type, timeout: options.timeout } as ToastObject;
    const index = items.value.findIndex((item) => item.id === entry.id);
    if (index >= 0) items.value.splice(index, 1, entry);
    else items.value.unshift(entry);
  } else if (event.action === 'close') {
    items.value = items.value.filter((item) => item.id !== options.id);
  }
});
onUnmounted(unsubscribe);
</script>

<template>
  <Toast.Provider :toast-manager="toastManager" :timeout="3200" :limit="3">
    <slot />
    <Toast.Portal>
      <Toast.Viewport class="pointer-events-none fixed bottom-4 right-4 z-50 flex w-80 flex-col gap-2">
        <Toast.Root v-for="item in items" :key="item.id" :toast="item"
                    class="pointer-events-auto rounded-lg border border-slate-700 bg-slate-900 px-4 py-3 text-sm text-slate-100 shadow-lg">
          <Toast.Title class="font-medium">{{ item.title }}</Toast.Title>
        </Toast.Root>
      </Toast.Viewport>
    </Toast.Portal>
  </Toast.Provider>
</template>
