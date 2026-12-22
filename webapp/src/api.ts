export const PLUGIN = 'com.metanoiadocs.mattermost';
const base = `${(window as { basename?: string }).basename ?? ''}/plugins/${PLUGIN}`;
export const connectUrl = `${base}/connect`;

export class NotConnected extends Error {}

const csrf = () => /(?:^|;\s*)MMCSRF=([^;]+)/.exec(document.cookie)?.[1] ?? '';

async function call<T>(path: string, body?: unknown): Promise<T> {
  const res = await fetch(base + path, body === undefined ? undefined : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'XMLHttpRequest', 'X-CSRF-Token': csrf() },
    body: JSON.stringify(body),
  });
  if (res.status === 428) throw new NotConnected();
  const data = await res.json().catch(() => null);
  if (!res.ok) throw new Error(data?.error || 'MetanoiaDocs did not answer. Try again in a moment.');
  return data;
}

export interface Preview {
  type: 'page' | 'task' | 'project';
  title: string; icon?: string;
  excerpt?: string; folder?: string; updatedAt?: string; updatedBy?: string;
  status?: string; due?: string | null; assignees?: string | null; project?: string;
}
export const status = () => call<{ docsUrl: string; connected: boolean }>('/api/status');
export const newPage = (title: string) => call<{ url: string }>('/api/new', { title });
export const open = (path: string) => call<{ url: string }>('/api/open', { path });

// One request per link however many times it is on screen; a failure is asked again next time.
const seen = new Map<string, { at: number; got: Promise<Preview> }>();
export function preview(url: string): Promise<Preview> {
  const hit = seen.get(url);
  if (hit && Date.now() - hit.at < 60_000) return hit.got;
  const got = call<Preview>(`/api/preview?url=${encodeURIComponent(url)}`);
  seen.set(url, { at: Date.now(), got });
  got.catch(() => seen.delete(url));
  return got;
}
export const forgetPreviews = () => seen.clear();

/** Runs a slash command, which is what lets the server open a form for this person. */
export async function runCommand(command: string, channelId: string, teamId: string, rootId: string): Promise<string> {
  const res = await fetch(`${(window as { basename?: string }).basename ?? ''}/api/v4/commands/execute`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'XMLHttpRequest', 'X-CSRF-Token': csrf() },
    body: JSON.stringify({ command, channel_id: channelId, team_id: teamId, root_id: rootId }),
  });
  if (!res.ok) throw new Error('Could not open the form.');
  return (await res.json()).trigger_id ?? '';
}
