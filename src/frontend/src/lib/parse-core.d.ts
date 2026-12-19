// Type declarations for the shared plain-JS parser (see parse-core.js).
export interface ParsedDump {
  meta: Record<string, any>;
  players: any[];
  staff: any[];
  clubs: any[];
  complete: boolean;
}

export interface DumpParser {
  push(text: string): void;
  finish(): ParsedDump;
}

export function createDumpParser(): DumpParser;
export function adaptFmfDump(raw: any): any;
export function normalizeShortlistIds(values: Iterable<unknown>): Set<number>;
