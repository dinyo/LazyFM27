// Streaming dump parser shared by the Web Worker and the Node tests.
// One source of truth: the worker only decodes bytes and feeds text into this parser.
//
// The dump is untrusted input. We scan one character at a time so a single top-level
// field never has to be held as a giant string before it is parsed. Repeated strings
// are interned to keep peak memory down on large saves.

const INTERN_KEYS = ['club', 'ownerClub', 'div', 'pos', 'foot', 'expires', 'dob', 'job', 'contractType'];

function internStrings(obj, pool) {
  for (const k of INTERN_KEYS) {
    const v = obj[k];
    if (typeof v === 'string') {
      const canonical = pool.get(v);
      if (canonical !== undefined) obj[k] = canonical;
      else pool.set(v, v);
    }
  }
  for (const arrKey of ['nat', 'posArr']) {
    const arr = obj[arrKey];
    if (Array.isArray(arr)) {
      for (let i = 0; i < arr.length; i++) {
        const canonical = pool.get(arr[i]);
        if (canonical !== undefined) arr[i] = canonical;
        else pool.set(arr[i], arr[i]);
      }
    }
  }
}

function internClub(obj, pool) {
  for (const k of ['name', 'shortName', 'nation', 'div']) {
    const v = obj[k];
    if (typeof v === 'string') {
      const canonical = pool.get(v);
      if (canonical !== undefined) obj[k] = canonical;
      else pool.set(v, v);
    }
  }
}

/**
 * Create an incremental parser. Call push(text) for each decoded chunk, then
 * finish() once the stream has ended. finish() reports `complete: false` when the
 * dump was cut off, so callers can reject a partially written file.
 */
export function createDumpParser() {
  const data = { meta: {}, players: [], staff: [], clubs: [] };
  const pool = new Map();
  let buf = '';
  let pos = 0; // scan position in the unprocessed tail
  let depth = 0;
  let inStr = false;
  let esc = false;
  let key = '';
  let keyStart = -1; // top-level key (depth 1)
  let curKey = null; // active section: meta | players | staff | clubs
  let elemStart = -1;
  let elemDepth = 0;
  let got = 0;

  function scan() {
    for (; pos < buf.length; pos++) {
      const c = buf.charCodeAt(pos);
      if (inStr) {
        if (esc) esc = false;
        else if (c === 92) esc = true;
        else if (c === 34) {
          inStr = false;
          if (keyStart >= 0) {
            key = buf.slice(keyStart, pos);
            keyStart = -1;
          }
        }
      } else if (c === 34) {
        inStr = true;
        if (depth === 1 && elemStart < 0) keyStart = pos + 1;
      } else if (c === 58) {
        if (depth === 1 && key) {
          curKey = key;
          key = '';
        }
      } else if (c === 123 || c === 91) {
        depth++;
        if (
          elemStart < 0 &&
          c === 123 &&
          ((curKey === 'meta' && depth === 2) ||
            ((curKey === 'players' || curKey === 'staff' || curKey === 'clubs') && depth === 3))
        ) {
          elemStart = pos;
          elemDepth = depth;
        }
      } else if (c === 125 || c === 93) {
        if (elemStart >= 0 && depth === elemDepth) {
          const obj = JSON.parse(buf.slice(elemStart, pos + 1));
          if (curKey === 'meta') data.meta = obj;
          else if (curKey === 'clubs') {
            internClub(obj, pool);
            data.clubs.push(obj);
          } else {
            internStrings(obj, pool);
            data[curKey].push(obj);
          }
          elemStart = -1;
        }
        depth--;
      }
    }
    // Keep any incomplete value or key for the next chunk.
    const cut = Math.min(
      elemStart >= 0 ? elemStart : buf.length,
      keyStart >= 0 ? keyStart - 1 : buf.length,
      pos,
    );
    if (cut > 0) {
      buf = buf.slice(cut);
      pos -= cut;
      if (elemStart >= 0) elemStart -= cut;
      if (keyStart >= 0) keyStart -= cut;
    }
  }

  return {
    push(text) {
      if (!text) return;
      got += text.length;
      buf += text;
      scan();
    },
    finish() {
      return { ...data, complete: depth === 0 && !inStr && got > 0 };
    },
  };
}

// The reader writes club names as strings. Synthesize a stable numeric catalog
// so ID-based filters and club views can join on something consistent. Fields the
// reader cannot provide stay null instead of showing invented numbers.
const FM27_VALUE_SOURCE = 'fm27-guide-value-234';

// Job families of the reader's preference table (pero+0xD0), in table order. The
// reader emits scores as `jobPrefs[family]`; the card UI renders a role->score map.
const JOB_FAMILY_LABELS = [
  'Manager',
  'Assistant manager',
  'Coach',
  'Physio',
  'Scout',
  'Goalkeeping coach',
  'Fitness coach',
  'Set Piece Coach',
  'Board',
  'Director of football',
  'Head of youth development',
  'Loan manager',
  'Analyst',
  'Sports scientist',
  'Technical director',
];

function normalizeJobFamilyIds(value) {
  const values = Array.isArray(value) ? value : value == null ? [] : [value];
  return [...new Set(
    values
      .map(Number)
      .filter((id) => Number.isInteger(id) && id >= 0 && id < JOB_FAMILY_LABELS.length),
  )];
}

// Older reader builds emitted numeric `posNat` values aligned with `posArr`. The
// current FM27 reader emits `posNat` as position names for display, so only
// derive proficiency when the array is unambiguously numeric. Existing target
// fields always win.
function normalizePlayerFields(p) {
  let next = p;
  if (next.posProficiency === undefined && Array.isArray(next.posNat) && Array.isArray(next.posArr)) {
    const numericPosNat = next.posNat.every((value) => {
      if (typeof value === 'number') return Number.isFinite(value);
      if (typeof value !== 'string' || value.trim() === '') return false;
      return Number.isFinite(Number(value));
    });
    if (numericPosNat) {
      const proficiency = {};
      const n = Math.min(next.posArr.length, next.posNat.length);
      for (let i = 0; i < n; i++) {
        const pos = next.posArr[i];
        const value = Number(next.posNat[i]);
        if (pos && Number.isFinite(value) && value > 0) proficiency[pos] = value;
      }
      next = { ...next };
      next.posProficiency = proficiency;
    }
  }
  if (next.fee === undefined && next.listed && typeof next.askingPrice === 'number' && next.askingPrice > 0) {
    if (next === p) next = { ...next };
    next.fee = next.askingPrice;
  }
  return next;
}

function needsPlayerNormalization(p) {
  if (!p || typeof p !== 'object') return false;
  if (p.posProficiency === undefined && Array.isArray(p.posNat) && Array.isArray(p.posArr)) {
    const numericPosNat = p.posNat.every((value) => {
      if (typeof value === 'number') return Number.isFinite(value);
      if (typeof value !== 'string' || value.trim() === '') return false;
      return Number.isFinite(Number(value));
    });
    if (numericPosNat) return true;
  }
  return p.fee === undefined && p.listed && typeof p.askingPrice === 'number' && p.askingPrice > 0;
}

function normalizeStaffFields(s) {
  let next = s;
  if (next.preferredJobFamily === undefined && next.prefJob !== undefined) {
    next = { ...next };
    next.preferredJobFamily = normalizeJobFamilyIds(next.prefJob);
  }
  if (next.jobInterests === undefined && next.jobPrefs !== undefined) {
    if (next === s) next = { ...next };
    if (Array.isArray(next.jobPrefs)) {
      const interests = {};
      const n = Math.min(next.jobPrefs.length, JOB_FAMILY_LABELS.length);
      for (let i = 0; i < n; i++) {
        const value = Number(next.jobPrefs[i]);
        if (Number.isFinite(value) && value > 0) interests[JOB_FAMILY_LABELS[i]] = value;
      }
      next.jobInterests = interests;
    } else {
      // Unexpected shape: keep it visible for the UI instead of dropping it.
      next.jobInterests = next.jobPrefs;
    }
  }
  return next;
}

function needsStaffNormalization(s) {
  if (!s || typeof s !== 'object') return false;
  return (
    (s.preferredJobFamily === undefined && s.prefJob !== undefined) ||
    (s.jobInterests === undefined && s.jobPrefs !== undefined)
  );
}

export function adaptFmfDump(raw) {
  if (!raw || !raw.meta) return raw;

  const players = Array.isArray(raw.players) ? raw.players : [];
  const staff = Array.isArray(raw.staff) ? raw.staff : [];
  // Most current dumps are already in the normalized shape. Avoid cloning
  // every player/staff record just to discover that nothing needs changing.
  const playersChanged = players.some(needsPlayerNormalization);
  const staffChanged = staff.some(needsStaffNormalization);
  const normalizedPlayers = playersChanged ? players.map(normalizePlayerFields) : players;
  const normalizedStaff = staffChanged ? staff.map(normalizeStaffFields) : staff;

  // A few older dumps were marked as adapted even though their club catalog
  // was empty. Keep normalizing those dumps instead of returning them with an
  // empty Clubs view; the catalog below can be rebuilt from player records.
  if (Array.isArray(raw.clubs) && raw.clubs.length) {
    if (!playersChanged && !staffChanged) return raw;
    return {
      ...raw,
      players: playersChanged ? normalizedPlayers : raw.players,
      staff: staffChanged ? normalizedStaff : raw.staff,
    };
  }
  const meta = { ...raw.meta, playerValueSource: FM27_VALUE_SOURCE };
  const clubs = [];
  const clubIdByName = new Map();

  const addClub = (name, div, rep) => {
    if (!name) return null;
    let club = clubIdByName.get(name);
    if (!club) {
      club = {
        id: clubs.length + 1,
        name,
        shortName: name,
        nation: null,
        div: div || null,
        divisionId: null,
        reputation: 0,
        transferBudget: null,
        remainingTransfer: null,
        wageBudget: null,
        wageUsed: null,
        remainingWage: null,
        balance: null,
        trainingFacilities: null,
        youthTrainingFacilities: null,
        youthRecruitment: null,
        juniorCoaching: null,
        _fm27Synthetic: true,
      };
      clubIdByName.set(name, club);
      clubs.push(club);
    }
    if (div && !club.div) club.div = div;
    if (Number(rep) > Number(club.reputation) || 0) club.reputation = Number(rep);
    return club;
  };

  const adaptedPlayers = normalizedPlayers.map((p) => {
    addClub(p.club, p.div, p.clubRep);
    addClub(p.ownerClub, p.div, p.clubRep);
    return {
      ...p,
      clubId: p.club ? clubIdByName.get(p.club)?.id ?? null : null,
      ownerClubId: p.ownerClub ? clubIdByName.get(p.ownerClub)?.id ?? null : null,
      divisionId: null,
      nationalTeamId: null,
      playingTimeHappiness: p.playingTimeHappiness ?? null,
      playingTimeHappinessStatus: p.playingTimeHappinessStatus ?? 'unavailable',
      playingTimeHappinessSource: p.playingTimeHappinessSource ?? null,
    };
  });

  const adaptedStaff = normalizedStaff.map((s) => ({
    ...s,
    preferredJobId: s.preferredJobId ?? null,
    preferredJobFamily: s.preferredJobFamily ?? null,
    jobInterests: s.jobInterests ?? null,
    nationalTeamId: s.nationalTeamId ?? null,
  }));

  const myClub = clubIdByName.get(meta.myClub);
  meta.myClubId = myClub ? myClub.id : null;

  return { ...raw, meta, players: adaptedPlayers, staff: adaptedStaff, clubs };
}

// Ghost players are generated in game memory before they exist in the world. They
// have no club and use the 0xFFFF reputation sentinel. Saved shortlist IDs keep
// real (but clubless) players visible.
export function normalizeShortlistIds(values) {
  const arr = Array.isArray(values) ? values : [...(values || [])];
  return new Set(
    arr
      .map(Number)
      .filter(Number.isSafeInteger)
      .filter((id) => id > 0 && id <= 0xffffffff),
  );
}
