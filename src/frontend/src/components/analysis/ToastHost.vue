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
      <Toast.Viewport class="pointer-events-none fixed left-1/2 top-4 z-[1000] flex w-[min(24rem,calc(100vw-2rem))] -translate-x-1/2 flex-col items-center gap-2">
        <Toast.Root v-for="item in items" :key="item.id" :toast="item"
                    class="pointer-events-auto w-full rounded-lg border border-sky-500/50 bg-sky-950/95 px-4 py-3 text-sm text-sky-100 shadow-xl">
          <Toast.Title class="font-medium">{{ item.title }}</Toast.Title>
        </Toast.Root>
      </Toast.Viewport>
    </Toast.Portal>
  </Toast.Provider>
</template>
