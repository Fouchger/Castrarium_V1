// Types and formatting shared by the Indexers pages, which follow Prowlarr's
// frontend (https://github.com/Prowlarr/Prowlarr, GPL-3.0 -- see
// THIRD_PARTY_LICENSES/prowlarr/NOTICE.md).
import { useCallback, useEffect, useState } from 'react';
import useSWR from 'swr';

export interface Category {
  id: number;
  name: string;
  subCategories?: Category[];
}

export type Protocol = 'torrent' | 'usenet';

export interface Indexer {
  id: number;
  name: string;
  enabled: boolean;
  protocol: Protocol;
  implementation: 'torznab' | 'cardigann';
  baseUrl: string;
  apiPath: string;
  apiKey?: string;
  categories: number[];
  priority: number;
  tags: string[];
  // Per-indexer seed ratio/time overrides (#349), applied to qbittorrent
  // at grab time; undefined means "no override".
  seedRatio?: number;
  seedTime?: number;
  // Per-indexer minimum seeders (#528): never grab a release from this
  // indexer with fewer; undefined means the project default (5) applies.
  minimumSeeders?: number;
  createdAt: string;
  settings?: {
    catalogId?: string;
    useCfsolver?: boolean;
    config?: Record<string, string>;
  };
  description: string;
  language: string;
  privacy: string;
  siteUrl: string;
  encoding: string;
  searchModes: Record<string, string[]>;
  categoryTree: Category[];
  // The catalog definition's credential/option fields (#383), e.g. a
  // private tracker's username/password -- present when editing an
  // already-saved indexer (see CatalogEntry.settings for Add Indexer).
  settingFields?: SettingField[];
  // Whether this definition's login mechanism accepts a cookie obtained by
  // any means, including the interactive browser-solve flow (#481/#439),
  // rather than one Castrarium itself drives (form/post/get).
  supportsInteractiveLogin?: boolean;
  status: {
    initialFailure: string;
    mostRecentFailure: string;
    message: string;
  } | null;
}

// SettingField is one credential/option the catalog definition's `login:`
// (or search behavior) needs, e.g. a private tracker's username/password
// (#383). type is 'text' or 'password' for a credential, or (#531)
// 'checkbox'/'select' for a site option like TorrentLeech's own Sort/Order
// requested from the site, matching Prowlarr's add/edit dialog for it.
export interface SettingField {
  name: string;
  type: string;
  label: string;
  required?: boolean;
  help?: string;
  default?: string;
  options?: { value: string; label: string }[];
}

export interface CatalogEntry {
  id: string;
  name: string;
  description: string;
  language: string;
  privacy: string;
  protocol: Protocol;
  categories: string[];
  kind: 'cardigann' | 'generic';
  settings?: SettingField[];
  supportsInteractiveLogin?: boolean;
}

export interface HistoryEntry {
  id: number;
  indexerId: number;
  indexerName: string;
  eventType: 'indexerQuery' | 'releaseGrabbed';
  query?: string;
  categories: number[];
  success: boolean;
  errorMessage?: string;
  elapsedMs: number;
  source?: string;
  host?: string;
  userAgent?: string;
  title?: string;
  results: number;
  createdAt: string;
}

export interface HistoryResponse {
  pageInfo: { page: number; pages: number; results: number };
  results: HistoryEntry[];
}

// The body POST/PUT /api/v1/indexer take, rebuilt from a stored indexer.
export const indexerBody = (ix: Indexer) => ({
  name: ix.name,
  enabled: ix.enabled,
  protocol: ix.protocol,
  implementation: ix.implementation,
  baseUrl: ix.baseUrl,
  apiPath: ix.apiPath,
  apiKey: ix.apiKey ?? '',
  catalogId: ix.settings?.catalogId ?? '',
  useCfsolver: ix.settings?.useCfsolver ?? false,
  config: ix.settings?.config ?? {},
  categories: ix.categories,
  priority: ix.priority,
  tags: ix.tags,
  seedRatio: ix.seedRatio,
  seedTime: ix.seedTime,
  minimumSeeders: ix.minimumSeeders,
});

export const feedUrl = (id: number) =>
  `${window.location.origin}/api/v1/indexer/${id}/newznab`;

export const errorText = (e: unknown) => {
  const err = e as {
    response?: { data?: { message?: string; error?: string } };
    message?: string;
  };
  return (
    err?.response?.data?.message ??
    err?.response?.data?.error ??
    err?.message ??
    'unknown error'
  );
};

export const formatSize = (bytes: number) => {
  if (!bytes) {
    return '';
  }
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${value.toFixed(unit ? 1 : 0)} ${units[unit]}`;
};

// Prowlarr shows an unknown date as blank; Go sends it as year 1.
export const knownDate = (date?: string) =>
  !!date && !date.startsWith('0001-');

export const formatDay = (date: string) =>
  new Date(date)
    .toLocaleDateString('en-US', {
      month: 'short',
      day: 'numeric',
      year: 'numeric',
    })
    .replace(',', '');

export const formatDateTime = (date: string) =>
  `${formatDay(date)} ${new Date(date).toLocaleTimeString()}`;

export const formatAge = (date: string) => {
  const minutes = Math.max(0, (Date.now() - Date.parse(date)) / 60000);
  if (minutes < 120) {
    return `${Math.round(minutes)} minutes`;
  }
  if (minutes < 48 * 60) {
    return `${Math.round(minutes / 60)} hours`;
  }
  return `${Math.round(minutes / 1440)} days`;
};

export const flattenCategories = (tree: Category[]): Category[] =>
  tree.flatMap((c) => [c, ...(c.subCategories ?? [])]);

export const categoryName = (id: number, all: Category[]) =>
  flattenCategories(all).find((c) => c.id === id)?.name ?? `${id}`;

export const useCategories = () =>
  useSWR<Category[]>('/api/v1/indexer/categories').data ?? [];

// useStored keeps a table preference (sort, columns, filter) in this browser,
// as Prowlarr does.
export function useStored<T>(key: string, initial: T) {
  const [value, setValue] = useState<T>(initial);
  useEffect(() => {
    try {
      const saved = window.localStorage.getItem(`indexers.${key}`);
      if (saved !== null) {
        setValue(JSON.parse(saved) as T);
      }
    } catch {
      // Private browsing or a stale value: keep the default.
    }
  }, [key]);
  const store = useCallback(
    (next: T) => {
      setValue(next);
      try {
        window.localStorage.setItem(`indexers.${key}`, JSON.stringify(next));
      } catch {
        // As above.
      }
    },
    [key]
  );
  return [value, store] as const;
}

export interface Column {
  name: string;
  visible: boolean;
}

// mergeColumns keeps the saved order and visibility while picking up columns
// added since they were saved.
export const mergeColumns = (saved: Column[], defaults: Column[]) => {
  const known = saved.filter((c) => defaults.some((d) => d.name === c.name));
  return [
    ...known,
    ...defaults.filter((d) => !known.some((c) => c.name === d.name)),
  ];
};

export interface Sort {
  key: string;
  ascending: boolean;
}

export const compare = (a: unknown, b: unknown) => {
  if (typeof a === 'number' && typeof b === 'number') {
    return a - b;
  }
  return String(a ?? '').localeCompare(String(b ?? ''), undefined, {
    numeric: true,
    sensitivity: 'base',
  });
};

export const jumpCharacter = (name: string) => {
  const c = name.charAt(0).toUpperCase();
  return c >= '0' && c <= '9' ? '#' : c;
};
