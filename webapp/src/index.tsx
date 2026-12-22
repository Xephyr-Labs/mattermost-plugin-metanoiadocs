import React, { useEffect, useState } from 'react';
import { NotConnected, PLUGIN, connectUrl, forgetPreviews, newPage, open, preview, runCommand, status, type Preview } from './api';
import { docsPath } from './links';

// What the panel shows, shared by the panel, the previews and the click handler.
let docsUrl = '';
let panelPath = '/';
let version = 0; // moves when the same path is asked for again, or the account changes
const listeners = new Set<() => void>();
const changed = () => { version++; listeners.forEach((f) => f()); };
function useShared() {
  const [, tick] = useState(0);
  useEffect(() => { const f = () => tick((n) => n + 1); listeners.add(f); return () => { listeners.delete(f); }; }, []);
  return { docsUrl, panelPath, version };
}
let showPanel = () => {};
const openInPanel = (path: string) => { panelPath = path; changed(); showPanel(); };

/** Makes a blank page, visible only to this person, and opens it in the panel. */
const startPage = async (title: string) => openInPanel(docsPath((await newPage(title)).url, docsUrl) ?? '/');

const Connect = ({ children }: { children?: React.ReactNode }) => (
  <div className="mdocs-empty">
    <p>{children ?? 'Connect your account to open your pages and tasks here.'}</p>
    <a className="btn btn-primary" href={connectUrl} target="_blank" rel="noopener noreferrer">Connect MetanoiaDocs</a>
  </div>
);

function Panel() {
  const { panelPath: path, version: v, docsUrl: base } = useShared();
  const [frame, setFrame] = useState<{ url?: string; error?: string; connect?: boolean }>({});
  const [tries, setTries] = useState(0);
  const [making, setMaking] = useState(false);
  const make = () => {
    setMaking(true);
    startPage('').catch((e) => setFrame(e instanceof NotConnected ? { connect: true } : { error: e.message })).finally(() => setMaking(false));
  };
  useEffect(() => {
    let live = true;
    setFrame({});
    open(path).then(({ url }) => live && setFrame({ url }))
      .catch((e) => live && setFrame(e instanceof NotConnected ? { connect: true } : { error: e.message }));
    return () => { live = false; };
  }, [path, v, tries]);
  if (frame.connect) return <Connect />;
  if (frame.error) return <div className="mdocs-empty" role="alert"><p>{frame.error}</p><button className="btn btn-tertiary" onClick={() => setTries(tries + 1)}>Try again</button></div>;
  return (
    <div className="mdocs-panel">
      <div className="mdocs-bar">
        <button type="button" className="btn btn-tertiary btn-xs" disabled={making} onClick={make}>New page</button>
        <a href={base + path} target="_blank" rel="noopener noreferrer" data-mdocs-out="">Open in a new tab</a>
      </div>
      {frame.url ? <iframe key={frame.url} src={frame.url} title="MetanoiaDocs" allow="clipboard-write; fullscreen" /> : <p className="mdocs-empty" role="status">Loading…</p>}
    </div>
  );
}

const STATUS: Record<string, string> = { todo: 'To do', doing: 'In progress', in_progress: 'In progress', review: 'In review', approved: 'Approved', blocked: 'Blocked', done: 'Done', discarded: 'Discarded', backlog: 'Backlog' };
const words = (s: string) => STATUS[s] ?? s.replace(/[_-]+/g, ' ').replace(/^./, (c) => c.toUpperCase());
function details(p: Preview): string {
  const day = (s: string) => new Date(s).toLocaleDateString(undefined, { day: 'numeric', month: 'short' });
  if (p.type === 'task') return [p.project, p.status && words(p.status), p.assignees || 'Nobody assigned', p.due && `Due ${day(`${p.due}T12:00:00`)}`].filter(Boolean).join(' · ');
  if (p.type === 'page') return [p.folder, p.updatedAt && `Edited ${day(p.updatedAt)}${p.updatedBy ? ` by ${p.updatedBy}` : ''}`].filter(Boolean).join(' · ');
  return 'Project';
}

function Card({ url }: { url: string }) {
  const { version: v } = useShared();
  const [got, setGot] = useState<Preview | 'connect' | null>(null);
  useEffect(() => {
    let live = true;
    preview(url).then((p) => live && setGot(p)).catch((e) => live && setGot(e instanceof NotConnected ? 'connect' : null));
    return () => { live = false; };
  }, [url, v]);
  if (!got) return null; // not theirs to see, or gone: the plain link is still there
  if (got === 'connect') return <div className="mdocs-card"><a href={connectUrl} target="_blank" rel="noopener noreferrer">Connect MetanoiaDocs</a> to see a preview.</div>;
  return (
    <button type="button" className="mdocs-card" onClick={() => openInPanel(docsPath(url, docsUrl) ?? '/')}>
      <span className="mdocs-title">{got.icon ? `${got.icon} ` : ''}{got.title || 'Untitled'}</span>
      <span className="mdocs-meta">{details(got)}</span>
      {got.type === 'page' && got.excerpt?.trim() && <span className="mdocs-text">{got.excerpt.trim()}</span>}
    </button>
  );
}
const Embed = ({ embed }: { embed: { url: string } }) => <Card url={embed.url} />;
const Tooltip = ({ href, show }: { href: string; show?: boolean }) => (show !== false && docsPath(href, docsUrl) ? <div className="mdocs-tip"><Card url={href} /></div> : null);

const Icon = () => (
  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" role="img" aria-label="MetanoiaDocs">
    <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" /><path d="M14 3v5h5M9 13h6M9 17h4" />
  </svg>
);

const CSS = `
.mdocs-panel{display:flex;flex-direction:column;height:100%}
.mdocs-panel iframe{flex:1;width:100%;min-height:0;border:0;background:var(--center-channel-bg)}
.mdocs-bar{display:flex;align-items:center;justify-content:space-between;padding:6px 12px;font-size:12px}
.mdocs-empty{padding:32px 20px;text-align:center}
.mdocs-card{display:flex;flex-direction:column;align-items:flex-start;gap:2px;max-width:480px;width:100%;margin:4px 0;padding:10px 12px;text-align:left;color:var(--center-channel-color);background:var(--center-channel-bg);border:1px solid rgba(var(--center-channel-color-rgb),.16);border-radius:4px}
button.mdocs-card:hover{border-color:rgba(var(--center-channel-color-rgb),.32)}
button.mdocs-card:focus-visible{outline:2px solid var(--button-bg);outline-offset:1px}
.mdocs-title{font-weight:600;overflow-wrap:anywhere}
.mdocs-meta{font-size:12px;color:rgba(var(--center-channel-color-rgb),.75)}
.mdocs-text{font-size:13px;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden}
.mdocs-tip{width:360px;max-width:90vw}
`;

/* eslint-disable @typescript-eslint/no-explicit-any -- Mattermost publishes no types for these two objects that match every supported server */
class Plugin {
  private stop: (() => void)[] = [];

  async initialize(registry: any, store: any) {
    const style = document.head.appendChild(Object.assign(document.createElement('style'), { textContent: CSS }));
    this.stop.push(() => style.remove());

    const { showRHSPlugin } = registry.registerRightHandSidebarComponent(Panel, 'MetanoiaDocs');
    showPanel = () => store.dispatch(showRHSPlugin);
    registry.registerChannelHeaderButtonAction(<Icon />, () => openInPanel(panelPath), 'MetanoiaDocs', 'Open MetanoiaDocs');
    registry.registerLinkTooltipComponent(Tooltip);
    registry.registerPostWillRenderEmbedComponent((e: { url?: string }) => !!docsPath(e?.url ?? '', docsUrl), Embed, false);

    const menu = (label: string, verb: string) => registry.registerPostDropdownMenuAction(label, (postId: string) => {
      const { entities } = store.getState();
      const post = entities.posts.posts[postId];
      const team = entities.channels.channels[post.channel_id]?.team_id || entities.teams.currentTeamId;
      runCommand(`/docs ${verb} ${postId}`, post.channel_id, team, post.root_id || '')
        // Mattermost shows a form only to the window that holds its trigger id.
        .then((data) => store.dispatch({ type: 'RECEIVED_DIALOG_TRIGGER_ID', data }))
        .catch((e) => window.alert(e.message));
    }, (postId: string) => {
      const type = store.getState().entities.posts.posts[postId]?.type;
      return !type || !String(type).startsWith('system_');
    });
    menu('Make a task in MetanoiaDocs', 'task');
    menu('Save to MetanoiaDocs', 'page');

    // `/docs new` typed here opens the page beside the chat. Phones, and anyone not
    // connected yet, get the server's answer to the same command.
    registry.registerSlashCommandWillBePostedHook(async (message: string, args: unknown) => {
      const m = /^\/docs\s+new(?:\s+(.*))?$/is.exec(message.trim());
      if (!m) return { message, args };
      try { await startPage(m[1] ?? ''); return {}; } catch (e) {
        return e instanceof NotConnected ? { message, args } : { error: { message: (e as Error).message } };
      }
    });

    // A plain click on a MetanoiaDocs link opens it beside the conversation. Ctrl,
    // Cmd, Shift and middle clicks keep doing what they do everywhere else.
    const click = (e: MouseEvent) => {
      if (e.defaultPrevented || e.button || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
      const a = (e.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null;
      if (!a || 'mdocsOut' in a.dataset) return;
      const path = docsPath(a.href, docsUrl);
      if (!path) return;
      e.preventDefault();
      e.stopPropagation();
      openInPanel(path);
    };
    document.addEventListener('click', click, true);
    this.stop.push(() => document.removeEventListener('click', click, true));

    const load = () => status().then((s) => { docsUrl = s.docsUrl; forgetPreviews(); changed(); }).catch(() => {});
    registry.registerWebSocketEventHandler(`custom_${PLUGIN}_connected`, load);
    await load();
  }

  uninitialize() { this.stop.forEach((f) => f()); }
}
(window as any).registerPlugin(PLUGIN, new Plugin());
