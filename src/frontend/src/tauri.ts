// Keep the existing scouting views independent of the desktop transport.
import { beginOperation } from './lib/activity';
const invoke = (window as unknown as {
  __TAURI__?: { core: { invoke<T>(command: string, args?: Record<string, unknown>): Promise<T> } };
}).__TAURI__?.core.invoke;
const wails = (window as unknown as {
  go?: { main?: { App?: Record<string, (...args: any[]) => Promise<any>> } };
}).go?.main?.App;

if (invoke || wails) {
  const unsupported = () => Promise.reject(new Error('This action requires a live game integration.'));
  const call = async <T>(method: string, args: unknown[], command: string, legacyArgs?: Record<string, unknown>): Promise<T> => {
    const finish = ['Status', 'FMStatus', 'Dashboard', 'PrepareSnapshot',
      'QueryRows', 'PlayersById', 'LoadShortlist', 'SaveShortlist', 'LoadDomainClubs',
      'WindowFacets', 'SyncSnapshotHistory', 'RecordSnapshotHistory'].includes(method) ? () => {} : beginOperation();
    try {
      if (wails?.[method]) return await wails[method](...args);
      return await (invoke ? invoke<T>(command, legacyArgs) : unsupported());
    } finally {
      finish();
    }
  };
  let domainPresetReady: Promise<unknown> = Promise.resolve();
  const afterDomainPreset = <T>(method: string, args: unknown[], command: string, legacyArgs?: Record<string, unknown>) =>
    Promise.resolve().then(() => domainPresetReady).then(() => call<T>(method, args, command, legacyArgs));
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
    prepareSnapshot: preset => call('PrepareSnapshot', [preset || {}], 'prepare_snapshot', { preset }),
    queryRows: request => call('QueryRows', [request], 'query_rows', { request }),
    playersById: ids => call('PlayersById', [ids], 'players_by_id', { ids }),
    loadDomainClubs: () => call('LoadDomainClubs', [], 'load_domain_clubs'),
    clubPlayers: () => call('WindowClubPlayers', [], 'window_club_players'),
    calculateClubMeta: request => call('CalculateClubMeta', [request], 'calculate_club_meta', { request }),
    windowFacets: mode => call('WindowFacets', [mode], 'window_facets', { mode }),
    loadShortlist: () => call('LoadShortlist', [], 'load_shortlist'),
    saveShortlist: ids => call('SaveShortlist', [ids], 'save_shortlist', { ids }),
    syncSnapshotHistory: request => call('SyncSnapshotHistory', [request], 'sync_snapshot_history', { request }),
    recordSnapshotHistory: () => call('RecordSnapshotHistory', [], 'record_snapshot_history'),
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
