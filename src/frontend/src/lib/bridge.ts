// Typed wrapper around the native API. The renderer never accesses Node;
// every native operation goes through window.api.

export interface DumpStatus {
  state: string;
  players?: number;
  staff?: number;
  at?: string;
  progress?: number;
  phase?: string;
  error?: string;
}

export type AppApi = Window['api'];

export const api = (typeof window !== 'undefined' ? window.api : undefined) as AppApi | undefined;
