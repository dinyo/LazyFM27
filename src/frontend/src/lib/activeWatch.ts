import { onActivated, onDeactivated, type WatchHandle } from 'vue';

/** KeepAlive retains watchers too; resume only when their view is visible. */
export function activeWatch(handle: WatchHandle): void {
  onActivated(() => handle.resume());
  onDeactivated(() => handle.pause());
}
