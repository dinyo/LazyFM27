// Structured snapshot cache for the desktop webview. JSON parsing the enriched
// snapshot (hundreds of MB on a full save) is the slow part of a cold reopen;
// IndexedDB returns the parsed objects directly instead. Records are chunked so
// one giant value is never cloned through the browser process at once.

const DB_NAME = 'lazyfm27-snapshot-v1';
const STORE = 'snapshots';
const META_SECTION = '__manifest__';
const ARRAY_SECTIONS = new Set(['players', 'staff', 'clubs']);
const CHUNK_ROWS = 1500;

let dbPromise: Promise<IDBDatabase> | null = null;
let writeToken = 0;
let writeQueue: Promise<void> = Promise.resolve();

function canUseIndexedDb(): boolean {
  return typeof indexedDB !== 'undefined';
}

function openDb(): Promise<IDBDatabase> {
  if (!dbPromise) {
    dbPromise = new Promise<IDBDatabase>((resolve, reject) => {
      const request = indexedDB.open(DB_NAME, 1);
      request.onupgradeneeded = () => {
        if (!request.result.objectStoreNames.contains(STORE)) {
          request.result.createObjectStore(STORE);
        }
      };
      request.onsuccess = () => resolve(request.result);
      request.onerror = () => reject(request.error || new Error('IndexedDB unavailable'));
      request.onblocked = () => reject(new Error('IndexedDB blocked'));
    }).catch((err) => {
      dbPromise = null;
      throw err;
    });
  }
  return dbPromise;
}

function transactionDone(tx: IDBTransaction): Promise<void> {
  return new Promise((resolve, reject) => {
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error || new Error('IndexedDB transaction failed'));
    tx.onabort = () => reject(tx.error || new Error('IndexedDB transaction aborted'));
  });
}

function putRecord(db: IDBDatabase, key: IDBValidKey, value: unknown): Promise<void> {
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE, 'readwrite');
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error || new Error('IndexedDB write failed'));
    tx.onabort = () => reject(tx.error || new Error('IndexedDB write aborted'));
    tx.objectStore(STORE).put(value, key);
  });
}

function yieldToBrowser(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 0));
}

/** Cancel any in-flight background persistence (for example on a preset change). */
export function cancelSnapshotCacheWrite(): void {
  writeToken++;
}

/** Read the structured snapshot for a cache key, or null when absent/corrupt. */
export async function readStoredSnapshot(key: string): Promise<any | null> {
  if (!key || !canUseIndexedDb()) return null;
  try {
    const db = await openDb();
    return await new Promise<any | null>((resolve) => {
      let settled = false;
      const finish = (value: any | null) => {
        if (settled) return;
        settled = true;
        resolve(value);
      };
      const tx = db.transaction(STORE, 'readonly');
      const store = tx.objectStore(STORE);
      const range = IDBKeyRange.bound(
        [key, '', 0],
        [key, '\uffff', Number.MAX_SAFE_INTEGER],
      );
      const request = store.openCursor(range);
      let manifest: { counts?: Record<string, number> } | null = null;
      const counts: Record<string, number> = {};
      const out: Record<string, any> = {};
      request.onerror = () => finish(null);
      tx.onabort = () => finish(null);
      tx.onerror = () => finish(null);
      request.onsuccess = () => {
        const cursor = request.result;
        if (!cursor) {
          if (!manifest?.counts) {
            finish(null);
            return;
          }
          for (const [section, expected] of Object.entries(manifest.counts)) {
            if ((counts[section] || 0) !== expected) {
              finish(null);
              return;
            }
          }
          // History-dependent fields are re-applied by the live history call.
          // Never trust copies that may have been written after those updates.
          if (Array.isArray(out.players)) {
            for (const player of out.players) {
              const domain = player?._domain;
              if (domain && typeof domain === 'object') {
                delete domain.growth;
                delete domain.valueBefore;
              }
            }
          }
          finish(out);
          return;
        }
        const record = cursor.value as {
          section: string;
          array?: boolean;
          data: any;
        };
        if (record.section === META_SECTION) {
          manifest = record.data;
        } else if (record.section) {
          counts[record.section] = (counts[record.section] || 0) + 1;
          if (record.array) {
            const existing = out[record.section];
            if (Array.isArray(existing)) {
              const chunk = record.data as any[];
              for (let i = 0; i < chunk.length; i++) existing.push(chunk[i]);
            } else {
              out[record.section] = record.data;
            }
          } else {
            out[record.section] = record.data;
          }
        }
        cursor.continue();
      };
    });
  } catch {
    return null;
  }
}

/** Persist a parsed snapshot in the background so the next launch is instant. */
export function storeSnapshotInBackground(key: string, data: any): void {
  if (!key || !data || typeof data !== 'object' || !canUseIndexedDb()) return;
  const token = ++writeToken;
  writeQueue = writeQueue.then(async () => {
    if (token !== writeToken) return;
    try {
      const db = await openDb();
      if (token !== writeToken) return;
      const clearTx = db.transaction(STORE, 'readwrite');
      clearTx.objectStore(STORE).clear();
      await transactionDone(clearTx);
      if (token !== writeToken) return;

      const counts: Record<string, number> = {};
      for (const section of Object.keys(data)) {
        const value = data[section];
        if (Array.isArray(value) && ARRAY_SECTIONS.has(section)) {
          let chunkIndex = 0;
          for (let offset = 0; offset < value.length; offset += CHUNK_ROWS) {
            if (token !== writeToken) return;
            const chunk = value.slice(offset, offset + CHUNK_ROWS);
            await putRecord(db, [key, section, chunkIndex], {
              section,
              index: chunkIndex,
              array: true,
              data: chunk,
            });
            counts[section] = (counts[section] || 0) + 1;
            chunkIndex++;
            await yieldToBrowser();
          }
          if (value.length === 0) counts[section] = 0;
        } else {
          if (token !== writeToken) return;
          await putRecord(db, [key, section, 0], {
            section,
            index: 0,
            array: false,
            data: value,
          });
          counts[section] = 1;
        }
      }
      if (token !== writeToken) return;
      await putRecord(db, [key, META_SECTION, 0], {
        section: META_SECTION,
        index: 0,
        array: false,
        data: { counts, savedAt: Date.now() },
      });
    } catch {
      // Storage may be unavailable, full or blocked. The Go cache remains the
      // fallback, so a failed browser cache write must never affect the app.
    }
  });
}
