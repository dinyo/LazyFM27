/// <reference types="vite/client" />

declare module '*.vue' {
  import type { DefineComponent } from 'vue';
  const component: DefineComponent<{}, {}, any>;
  export default component;
}

interface DumpStatus {
  state: string;
  players?: number;
  staff?: number;
  at?: string;
  progress?: number;
  phase?: string;
  error?: string;
}

interface HolidayDashboard {
  ready?: boolean;
  dllStatus?: string;
  dllPath?: string;
  configFound?: boolean;
  installer?: boolean;
  folder: string | null;
  credit: boolean;
  pressConferenceCredit: boolean;
  running: boolean;
  loaderInstalled: boolean;
  installedVersion: string | null;
  updateAvailable: boolean;
  payloadAvailable: boolean;
  startupError: string | null;
}

interface LocalDump {
  name: string; size: number; stamp: string; manager: string; club: string; date: string; generated: string;
}

interface AppApi {
  host: 'wails' | 'tauri';
  holiday: {
    dashboard(): Promise<HolidayDashboard>;
    browse(): Promise<string | null>;
    setCredit(enabled: boolean): Promise<string>;
    setPressConferenceCredit(enabled: boolean): Promise<string>;
    trainingFixtures(): Promise<{today: string; teams: {id: number; kind: number; group: string; dates: string[]; days: Record<string, number[]> | null}[]}>;
    applyTraining(plan: {team: number; today: string; end: string; dates: string[]; changes: {date: string; from: number[]; to: number[]}[]}): Promise<{verified?: number; days?: Record<string, number[]>}>;
    installPlugin(): Promise<string>;
    installLoader(): Promise<string>;
  };
  checkInterest(ids: number[], club: string): Promise<Record<number, { transfer: string; loan: string }>>;
  status(): Promise<{ dataDir: string; hasDump: boolean; dumpSize: number | null; reader: DumpStatus | null; revision?: number }>;
  prepareSnapshot?(preset?: Record<string, any>): Promise<{ key: string; hit: boolean; meta: Record<string, any>; counts: Record<string, number> }>;
  queryRows?(request: Record<string, any>): Promise<{ total: number; offset: number; rows: any[] }>;
  playersById?(ids: (number | string)[]): Promise<Record<string, any>>;
  loadDomainClubs?(): Promise<any[]>;
  clubPlayers?(): Promise<any[]>;
  calculateClubMeta?(request: Record<string, any>): Promise<Record<string, any>>;
  windowFacets?(mode: string): Promise<{ divisions: { name: string; playerCount: number; reputation: number }[]; activeDivisions: { name: string; playerCount: number; reputation: number }[]; staffRoles: string[] }>;
  loadShortlist?(): Promise<number[]>;
  saveShortlist?(ids: number[]): Promise<void>;
  syncSnapshotHistory?(request: Record<string, any>): Promise<{ dates: string[]; refIdx: number }>;
  recordSnapshotHistory?(): Promise<void>;
  setDomainPreset?(preset: Record<string, any>): Promise<Record<string, any>>;
  setDomainHistory?(history: Record<string, any>): Promise<Record<string, any>>;
  playerDomainDetails?(ids: (number | string)[]): Promise<Record<string, Record<string, any>>>;
  applyDomainFilters?(request: Record<string, any>): Promise<(number | string)[]>;
  calculateBestXI?(request: Record<string, any>): Promise<Record<string, any>>;
  pickBestXI?(players: { id: number; position: number }[]): Promise<void>;
  importGameTactic?(): Promise<number[]>;
  checkAvailability(ids: number[]): Promise<{ blocked: Record<string, string>; checked: number[] }>;
  domainRankValues?(request: Record<string, any>): Promise<number[]>;
  calculateSquadAnalysis?(request: Record<string, any>): Promise<Record<string, any>>;
  filterDomainClubs?(request: Record<string, any>): Promise<(number | string)[]>;
  domainClubFacets?(): Promise<Record<string, any>>;
  calculateComparisonRows?(request: Record<string, any>): Promise<Record<string, any>>;
  scanGame(): Promise<{ started: boolean }>;
  loadGameShortlist(): Promise<{ ok: boolean; ids?: number[]; gameVersion?: string | null; error?: string }>;
  goToPlayerScreen(id: number): Promise<{ ok: boolean }>;
  fmStatus(): Promise<{ running: boolean }>;
  openDataFolder(): Promise<void>;
  listDumps(): Promise<LocalDump[]>;
  deleteDump(name: string, stamp: string): Promise<void>;
  useDump(name: string, stamp: string): Promise<void>;
  clearData(): Promise<{ ok: boolean; removed?: string[]; error?: string }>;
  scanConfig(): Promise<{ db: string }>;
  setScanConfig(db: string): Promise<{ db: string }>;
  exportFmf(name: string, ids: number[]): Promise<number[]>;
  importFmf(): Promise<{ name: string; ids: number[] } | null>;
  historyAdd(saveName: string, manager: string, gameDate: string, players: any[]): Promise<any>;
  historyDeltas(saveName: string, manager: string, since?: string): Promise<any>;
  historySeries(uid: number, saveName: string, manager: string): Promise<any>;
  historyClear(saveName: string, manager: string, gameDate?: string): Promise<any>;
}

interface Window {
  api: AppApi;
  __lazyfmDomainPreset?: Record<string, any>;
}
