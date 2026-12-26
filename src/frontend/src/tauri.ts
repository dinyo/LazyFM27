// Keep the existing scouting views independent of the desktop transport.
import { beginOperation } from './lib/activity';
import { readStoredSnapshot, storeSnapshotInBackground } from './lib/snapshotCache';
const invoke = (window as unknown as {
  __TAURI__?: { core: { invoke<T>(command: string, args?: Record<string, unknown>): Promise<T> } };
}).__TAURI__?.core.invoke;
const wails = (window as unknown as {
  go?: { main?: { App?: Record<string, (...args: any[]) => Promise<any>> } };
}).go?.main?.App;

if (invoke || wails) {
  const unsupported = () => Promise.reject(new Error('This action requires a live game integration.'));
  const call = async <T>(method: string, args: unknown[], command: string, legacyArgs?: Record<string, unknown>): Promise<T> => {
    const finish = ['Status', 'FMStatus', 'Dashboard', 'ReadDumpChunk'].includes(method) ? () => {} : beginOperation();
    try {
      if (wails?.[method]) return await wails[method](...args);
      return await (invoke ? invoke<T>(command, legacyArgs) : unsupported());
    } finally {
      finish();
    }
  };
  const begin = new Set<(id: number) => void>();
  const chunk = new Set<(data: ArrayBuffer, received: number, total: number, id: number) => void>();
  const end = new Set<(ok: boolean, id: number) => void>();
  let generation = 0;
  let domainPresetReady: Promise<unknown> = Promise.resolve();
  const afterDomainPreset = <T>(method: string, args: unknown[], command: string, legacyArgs?: Record<string, unknown>) =>
    Promise.resolve().then(() => domainPresetReady).then(() => call<T>(method, args, command, legacyArgs));
  function subscribe<T>(set: Set<T>, callback: T) {
    set.add(callback);
    return () => { set.delete(callback); };
  }
  function loadSnapshotInWorker(preset: unknown): Promise<any> {
    return new Promise((resolve, reject) => {
      const worker = new Worker(new URL('./workers/snapshot.worker.ts', import.meta.url), { type: 'module' });
      let settled = false;
      const finish = () => {
        if (settled) return;
        settled = true;
        worker.terminate();
      };
      worker.onmessage = (event: MessageEvent) => {
        const msg = event.data;
        if (msg?.type === 'done') {
          finish();
          resolve(msg.data);
        } else if (msg?.type === 'error') {
          finish();
          reject(new Error(String(msg.message || 'Snapshot parsing failed.')));
        }
      };
      worker.onerror = (event: ErrorEvent) => {
        finish();
        reject(new Error(event.message || 'The snapshot parser worker stopped unexpectedly.'));
      };
      worker.onmessageerror = () => {
        finish();
        reject(new Error('The snapshot parser could not receive the snapshot.'));
      };
      worker.postMessage({ type: 'load', preset: preset || {} });
    });
  }

  window.api = {
    host: wails ? 'wails' : 'tauri',
    holiday: {
      dashboard: () => call('Dashboard', [], 'dashboard'),
      browse: () => call('Browse', [], 'browse'),
      setCredit: enabled => call('SetCredit', [enabled], 'set_credit', { enabled }),
      setPressConferenceCredit: enabled => call('SetPressConferenceCredit', [enabled], 'set_press_conference_credit', { enabled }),
      trainingFixtures: () => call('TrainingFixtures', [], 'training_fixtures'),
      applyTraining: plan => call('ApplyTraining', [plan], 'apply_training'),
      installPlugin: () => call('Install', [false], 'install', { loader: false }),
      installLoader: () => call('Install', [true], 'install', { loader: true }),
    },
    status: () => call('Status', [], 'status'),
    async loadSnapshot(preset) {
      if (!wails) return call('LoadSnapshot', [], 'load_snapshot', { preset });
      let key = '';
      try {
        const prepared = await wails.PrepareSnapshot?.(preset);
        key = typeof prepared?.key === 'string' ? prepared.key : '';
        if (prepared?.hit && key) {
          const cached = await readStoredSnapshot(key);
          if (cached) return cached;
        }
      } catch {
        // A prepare failure falls through to the normal prepared snapshot path.
      }
      const data = await loadSnapshotInWorker(preset);
      if (key) storeSnapshotInBackground(key, data);
      return data;
    },
    setDomainPreset: preset => {
      const update = call<Record<string, any>>('SetDomainPreset', [preset], 'set_domain_preset', { preset });
      domainPresetReady = update.catch(() => undefined);
      return update;
    },
    setDomainHistory: history => call('SetDomainHistory', [history], 'set_domain_history', { history }),
    playerDomainDetails: ids => afterDomainPreset('PlayerDomainDetails', [ids], 'player_domain_details', { ids }),
    applyDomainFilters: request => afterDomainPreset('ApplyDomainFilters', [request], 'apply_domain_filters', { request }),
    calculateBestXI: request => afterDomainPreset('CalculateBestXI', [request], 'calculate_best_xi', { request }),
    pickBestXI: players => call('PickBestXI', [players], 'pick_best_xi'),
    domainRankValues: request => afterDomainPreset('DomainRankValues', [request], 'domain_rank_values', { request }),
    calculateSquadAnalysis: request => afterDomainPreset('CalculateSquadAnalysis', [request], 'calculate_squad_analysis', { request }),
    filterDomainClubs: request => call('FilterDomainClubs', [request], 'filter_domain_clubs', { request }),
    domainClubFacets: () => call('DomainClubFacets', [], 'domain_club_facets'),
    calculateComparisonRows: request => afterDomainPreset('CalculateComparisonRows', [request], 'calculate_comparison_rows', { request }),
    async loadDump() {
      const id = ++generation;
      begin.forEach(listener => listener(id));
      let ok = false;
      try {
        const { dumpSize: total, revision } = await window.api.status();
        if (!total) return { ok, id };
        for (let offset = 0; offset < total;) {
          const payload = await call<ArrayBuffer | string>('ReadDumpChunk', [offset, total, revision], 'read_dump_chunk', { offset, total });
          let data: ArrayBuffer;
          if (typeof payload === 'string') {
            const binary = atob(payload);
            const bytes = new Uint8Array(binary.length);
            for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
            data = bytes.buffer;
          } else data = payload;
          if (id !== generation || !data.byteLength) return { ok, id };
          offset += data.byteLength;
          chunk.forEach(listener => listener(data, offset, total, id));
        }
        ok = true;
        return { ok, id };
      } finally {
        end.forEach(listener => listener(ok, id));
      }
    },
    onDumpBegin: callback => subscribe(begin, callback),
    onDumpChunk: callback => subscribe(chunk, callback),
    onDumpEnd: callback => subscribe(end, callback),
    dumpAck: () => { /* Pull-based IPC already waits for each chunk. */ },
    scanGame: () => call('ScanGame', [], 'refresh'),
    loadGameShortlist: () => call('LoadGameShortlist', [], 'load_game_shortlist'),
    importGameTactic: () => call('ImportGameTactic', [], 'import_game_tactic'),
    checkAvailability: ids => call('CheckAvailability', [ids], 'check_availability'),
    goToPlayerScreen: id => call('GoToPlayerScreen', [id], 'go_to_player_screen', { id }),
    checkInterest: (ids, club) => call('CheckInterest', [ids, club], 'check_interest', { ids, club }),
    fmStatus: () => call('FMStatus', [], 'fm_status'),
    openDataFolder: () => call('OpenDataFolder', [], 'open_data_folder'),
    listDumps: () => call('ListDumps', [], 'list_dumps'),
    deleteDump: (name, stamp) => call('DeleteDump', [name, stamp], 'delete_dump', { name, stamp }),
    useDump: (name, stamp) => call('UseDump', [name, stamp], 'use_dump', { name, stamp }),
    clearData: () => call('ClearData', [], 'clear_data'),
    scanConfig: () => call('ScanConfig', [], 'scan_config'),
    setScanConfig: db => call('SetScanConfig', [db], 'set_scan_config', { db }),
    exportFmf: (name, ids) => call('ExportFmf', [name, ids], 'export_fmf', { name, ids }),
    importFmf: () => call('ImportFmf', [], 'import_fmf'),
    historyAdd: (saveName, manager, gameDate, players) => {
      // History only needs four fields; keep the full scouting dataset out of IPC.
      const points = players.map(({ id, ca, pa, value }) => ({ id, ca, pa, value }));
      return call('HistoryAdd', [saveName ?? '', manager ?? '', gameDate ?? '', points], 'history_add', { saveName, manager, gameDate, players: points });
    },
    historyDeltas: (saveName, manager, since) => call('HistoryDeltas', [saveName, manager, since ?? null], 'history_deltas', { saveName, manager, since }),
    historySeries: (uid, saveName, manager) => call('HistorySeries', [uid, saveName, manager], 'history_series', { uid, saveName, manager }),
    historyClear: (saveName, manager, gameDate) => call('HistoryClear', [saveName, manager, gameDate ?? ''], 'history_clear', { saveName, manager, gameDate }),
  };
}
