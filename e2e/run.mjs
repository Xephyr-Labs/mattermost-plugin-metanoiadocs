// Walks the integration in a real browser: Amy connects, previews, opens and edits a
// page in the side panel, makes a task and a page from a message, and gets a DM; Bob,
// who has not connected, sees none of it. Usage: node run.mjs  (after compose up)
import { execFileSync } from 'node:child_process';
import { createRequire } from 'node:module';
import { mkdirSync } from 'node:fs';
const { chromium } = createRequire(`${process.env.MDOCS_DIR}/e2e/package.json`)('playwright');

const MM = 'http://chat.localhost:18075'; const DOCS = 'http://docs.localhost:8112';
const mmApi = 'http://127.0.0.1:18075'; const docsApi = 'http://127.0.0.1:8112';
const ID = 'com.metanoiadocs.mattermost'; const secret = 'e2e-secret-'.padEnd(40, 'x');
const shots = process.env.SHOTS || 'shots'; mkdirSync(shots, { recursive: true });
const docker = (...a) => execFileSync('docker', a, { encoding: 'utf8' });
let bad = 0;
const check = (name, ok, extra = '') => { if (!ok) bad++; console.log(`${ok ? 'PASS' : 'FAIL'}  ${name}${ok ? '' : `  ${extra}`}`); };
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
async function json(url, { method = 'GET', body, headers = {} } = {}) {
  const r = await fetch(url, { method, headers: { 'Content-Type': 'application/json', ...headers }, body: body && JSON.stringify(body) });
  const t = await r.text(); let d; try { d = JSON.parse(t); } catch { d = t; }
  return { status: r.status, d, r };
}

// ── setup: people, a channel, a page, a project ──
const mmLogin = async (u) => {
  const { r, d } = await json(`${mmApi}/api/v4/users/login`, { method: 'POST', body: { login_id: u, password: 'Passw0rd!test' } });
  return { id: d.id, h: { Authorization: `Bearer ${r.headers.get('token')}` } };
};
for (const u of ['admin', 'amy', 'bob']) await json(`${mmApi}/api/v4/users`, { method: 'POST', body: { email: `${u}@example.com`, username: u, password: 'Passw0rd!test', first_name: u } });
const mm = { admin: await mmLogin('admin'), amy: await mmLogin('amy'), bob: await mmLogin('bob') };
let team = (await json(`${mmApi}/api/v4/teams/name/team`, { headers: mm.admin.h })).d;
if (!team.id || team.status_code) team = (await json(`${mmApi}/api/v4/teams`, { method: 'POST', headers: mm.admin.h, body: { name: 'team', display_name: 'Team', type: 'O' } })).d;
for (const u of ['amy', 'bob']) await json(`${mmApi}/api/v4/teams/${team.id}/members`, { method: 'POST', headers: mm.admin.h, body: { team_id: team.id, user_id: mm[u].id } });
for (const u of ['admin', 'amy', 'bob']) await json(`${mmApi}/api/v4/users/${mm[u].id}/preferences`, { method: 'PUT', headers: mm[u].h, body: [
  { user_id: mm[u].id, category: 'tutorial_step', name: mm[u].id, value: '999' }, { user_id: mm[u].id, category: 'recommended_next_steps', name: 'hide', value: 'true' }] });
const stamp = Date.now().toString(36);
const channel = (await json(`${mmApi}/api/v4/channels`, { method: 'POST', headers: mm.amy.h, body: { team_id: team.id, name: `launch-${stamp}`, display_name: `Launch ${stamp}`, type: 'P' } })).d;

const cookieOf = (x) => ({ Cookie: x.r.headers.get('set-cookie')?.split(';')[0] });
const account = (n) => ({ name: n, username: n, email: `${n}@example.com`, password: 'Passw0rd!test' });
let boss = await json(`${docsApi}/api/setup`, { method: 'POST', body: account('admin') });
if (boss.status !== 200) boss = await json(`${docsApi}/api/auth/login`, { method: 'POST', body: account('admin') });
const adm = cookieOf(boss);
await json(`${docsApi}/api/invites`, { method: 'POST', headers: adm, body: { email: 'amy@example.com' } });
let am = await json(`${docsApi}/api/auth/register`, { method: 'POST', body: account('amy') });
if (am.status !== 200) am = await json(`${docsApi}/api/auth/login`, { method: 'POST', body: account('amy') });
const amy = cookieOf(am); const amyId = am.d.user?.id;
const doc = (await json(`${docsApi}/api/docs`, { method: 'POST', headers: adm, body: { title: `Launch plan ${stamp}`, content: 'Ship on Friday.', visibility: 'team' } })).d;
const hidden = (await json(`${docsApi}/api/docs`, { method: 'POST', headers: adm, body: { title: `Salaries ${stamp}`, content: 'secret', visibility: 'private' } })).d;
const project = (await json(`${docsApi}/api/projects`, { method: 'POST', headers: adm, body: { name: `Website ${stamp}` } })).d;
check('setup: accounts, page and project exist', !!(amyId && doc.id && project.id && channel.id), JSON.stringify([am.d, doc, project, channel]).slice(0, 400));

// ── install and join the two halves ──
const box = 'mdocs-chat-e2e-mm-1';
docker('cp', new URL(`../dist/${ID}.tar.gz`, import.meta.url).pathname, `${box}:/tmp/p.tar.gz`);
docker('exec', box, 'mmctl', '--local', 'plugin', 'add', '--force', '/tmp/p.tar.gz');
await json(`${mmApi}/api/v4/config/patch`, { method: 'PUT', headers: mm.admin.h, body: { PluginSettings: { Plugins: { [ID]: { docsurl: DOCS, secret } } } } });
docker('exec', box, 'mmctl', '--local', 'plugin', 'enable', ID);
await json(`${docsApi}/api/settings/chat`, { method: 'PUT', headers: adm, body: { enabled: true, name: 'Mattermost', url: `${MM}/plugins/${ID}`, secret } });
check('collaborator cannot read the chat settings', (await json(`${docsApi}/api/settings/chat`, { headers: amy })).status === 403);
let up; for (let i = 0; i < 30 && up !== 401; i++) { up = (await json(`${mmApi}/plugins/${ID}/api/status`)).status; if (up !== 401) await wait(500); }
check('plugin runs and refuses a signed-out caller', up === 401, up);

await json(`${mmApi}/api/v4/commands/execute`, { method: 'POST', headers: mm.amy.h, body: { command: '/docs disconnect', channel_id: channel.id, team_id: team.id } }); // a rerun starts clean
const post = async (who, message, root_id = '') => (await json(`${mmApi}/api/v4/posts`, { method: 'POST', headers: mm[who].h, body: { channel_id: channel.id, message, root_id } })).d;
const linkPost = await post('amy', `See ${DOCS}/d/${doc.id}`);
await post('amy', `And ${DOCS}/d/${hidden.id}`);
const ask = await post('amy', 'The refund button is broken');
await post('amy', 'It fails on Safari', ask.id);

// ── Amy, in a browser ──
const browser = await chromium.launch();
const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
await ctx.addCookies([{ name: 'md_session', value: amy.Cookie.split('=')[1], domain: 'docs.localhost', path: '/', httpOnly: true, sameSite: 'Lax' }]);
const p = await ctx.newPage(); p.setDefaultTimeout(15_000);
const errors = []; p.on('pageerror', (e) => errors.push(e.message));
const signIn = async (page, u) => {
  await page.goto(`${MM}/login`);
  const inBrowser = page.getByText('View in Browser'); await inBrowser.click({ timeout: 3000 }).catch(() => {});
  await page.locator('#input_loginId').fill(u); await page.locator('#input_password-input').fill('Passw0rd!test');
  await page.locator('#saveSetting').click(); await page.waitForURL((x) => !x.pathname.includes('login'));
  await page.goto(`${MM}/team/channels/launch-${stamp}`); await page.getByText('The refund button is broken').first().waitFor();
};
try {
  await signIn(p, 'amy');
  await p.getByText('Connect MetanoiaDocs').first().waitFor();
  check('before connecting: the preview offers to connect', true);
  await p.screenshot({ path: `${shots}/1-before.png` });

  const [tab] = await Promise.all([ctx.waitForEvent('page'), p.getByRole('link', { name: 'Connect MetanoiaDocs' }).first().click()]);
  await tab.getByRole('button', { name: 'Connect' }).waitFor(); await tab.screenshot({ path: `${shots}/2-connect.png` });
  await tab.getByRole('button', { name: 'Connect' }).click();
  await tab.getByRole('heading', { name: 'Connected' }).waitFor(); check('account connects in one click', true); await tab.close();

  const card = p.locator('button.mdocs-card').first(); await card.waitFor();
  check('preview shows the page without a reload', (await card.innerText()).includes(`Launch plan ${stamp}`), await card.innerText());
  check('no preview for a page Amy cannot open', !(await p.locator('body').innerText()).includes('Salaries'));

  const frame = p.frameLocator('iframe[title="MetanoiaDocs"]');
  await p.getByTestId('app-bar').getByRole('button', { name: 'MetanoiaDocs' }).click();
  await frame.getByRole('heading', { name: 'All documents' }).waitFor(); await frame.getByText(`Launch plan ${stamp}`).first().waitFor();
  check('the page icon opens the list of documents', true); await p.screenshot({ path: `${shots}/2b-documents.png` });
  await frame.getByText(`Launch plan ${stamp}`).first().click(); await frame.locator('affine-paragraph').getByText('Ship on Friday.').waitFor(); check('a document opens from the list', true);
  await frame.getByRole('button', { name: 'Docs', exact: true }).click(); await frame.getByRole('heading', { name: 'All documents' }).waitFor(); check('the Docs tab leads back to the list', true);
  await p.locator(`#post_${linkPost.id} a[href*="/d/${doc.id}"]`).first().click();
  await frame.locator('affine-paragraph').getByText('Ship on Friday.').waitFor();
  check('clicking the link opens the page beside the chat, signed in, on another site', p.url().includes(`launch-${stamp}`) && ctx.pages().length === 1);
  await p.screenshot({ path: `${shots}/3-panel.png` });

  await frame.locator('affine-paragraph').getByText('Ship on Friday.').click(); await p.keyboard.press('End'); await p.keyboard.type(' Tell support.');
  let saved = ''; for (let i = 0; i < 24 && !saved.includes('Tell support'); i++) { await wait(500); saved = JSON.stringify((await json(`${docsApi}/api/docs/${doc.id}/markdown`, { headers: adm })).d); }
  check('an edit in the panel is saved', saved.includes('Tell support'), saved.slice(0, 200));

  // message menu → form → task
  const menu = async (id, item) => { await p.locator(`#post_${id}`).hover(); await p.locator(`#post_${id}`).getByRole('button', { name: /^(message )?actions$/i }).click(); await p.getByText(item, { exact: true }).click(); };
  await menu(ask.id, 'Make a task in MetanoiaDocs');
  const dlg = p.getByRole('dialog'); await dlg.getByText('Make a task').first().waitFor();
  check('the task form does not copy the private message', !(await dlg.innerText()).includes('refund') && (await dlg.locator('input').first().inputValue()) === '');
  await p.screenshot({ path: `${shots}/4-task-form.png` });
  await dlg.locator('input').first().fill(`Fix refunds ${stamp}`);
  await dlg.locator('input').nth(1).click(); await p.keyboard.type(`Website ${stamp}`); await wait(600); await p.keyboard.press('Enter'); await wait(300);
  await dlg.getByRole('button', { name: 'Create task' }).click(); await dlg.waitFor({ state: 'hidden' });
  const tasks = (await json(`${docsApi}/api/tasks?projectId=${project.id}`, { headers: adm })).d; const task = (Array.isArray(tasks) ? tasks : tasks.tasks ?? []).find((t) => t.title.includes(`Fix refunds ${stamp}`));
  check('the task exists in the chosen project', !!task, JSON.stringify(tasks).slice(0, 200));
  const taskPage = task?.doc_id ? JSON.stringify((await json(`${docsApi}/api/docs/${task.doc_id}/markdown`, { headers: adm })).d) : '';
  check('the task links back to the message, and does not contain it', taskPage.includes(ask.id) && !taskPage.includes('refund button'), taskPage.slice(0, 300));
  await p.getByText(`Fix refunds ${stamp}`).first().waitFor(); check('Amy is told, with a link', true);
  await p.goto(`${MM}/_redirect/pl/${ask.id}`); await p.getByText('The refund button is broken').first().waitFor(); check('the link back opens the conversation', p.url().includes(`launch-${stamp}`), p.url());

  // message menu → page, private unless told otherwise
  await p.goto(`${MM}/team/channels/launch-${stamp}`); await p.locator(`#post_${ask.id}`).waitFor();
  await menu(ask.id, 'Save to MetanoiaDocs'); await dlg.getByText('Save to MetanoiaDocs').first().waitFor();
  await p.screenshot({ path: `${shots}/5-page-form.png` });
  await dlg.locator('input').first().fill(`Refund thread ${stamp}`); await dlg.getByRole('button', { name: 'Save page' }).click(); await dlg.waitFor({ state: 'hidden' });
  const mine = (await json(`${docsApi}/api/docs`, { headers: amy })).d.find((d) => d.title === `Refund thread ${stamp}`);
  const body = mine ? JSON.stringify((await json(`${docsApi}/api/docs/${mine.id}/markdown`, { headers: amy })).d) : '';
  check('the whole thread is saved, in order', body.indexOf('refund button') > -1 && body.indexOf('Safari') > body.indexOf('refund button'), body.slice(0, 300));
  check('and only Amy can see it', mine?.visibility === 'private' && !(await json(`${docsApi}/api/docs`, { headers: adm })).d.some((d) => d.id === mine.id));

  // a blank page, from the command and from the panel
  const pages = async () => (await json(`${docsApi}/api/docs`, { headers: amy })).d;
  const typeCmd = async (t) => { await p.locator('#post_textbox').fill(t); await p.locator('#post_textbox').press('Enter'); await p.keyboard.press('Escape').catch(() => {}); };
  await typeCmd(`/docs new Offsite notes ${stamp}`);
  await frame.locator('affine-paragraph').first().waitFor(); await frame.getByText(`Offsite notes ${stamp}`).first().waitFor();
  await p.screenshot({ path: `${shots}/6-new.png` });
  let fresh = (await pages()).filter((d) => d.title === `Offsite notes ${stamp}`);
  check('/docs new opens one blank page beside the chat, only for Amy', fresh.length === 1 && fresh[0].visibility === 'private' && fresh[0].icon === '📄', JSON.stringify(fresh).slice(0, 300));
  await frame.locator('affine-paragraph').first().click(); await p.keyboard.type('Bring snacks');
  let typed = ''; for (let i = 0; i < 24 && !typed.includes('snacks'); i++) { await wait(500); typed = JSON.stringify((await json(`${docsApi}/api/docs/${fresh[0]?.id}/markdown`, { headers: amy })).d); }
  check('and it can be typed in straight away', typed.includes('Bring snacks'), typed.slice(0, 200));
  const before = (await pages()).length; await p.getByRole('button', { name: 'New page', exact: true }).click();
  await frame.getByText('Untitled').first().waitFor(); check('New page in the panel makes one', (await pages()).length === before + 1);
  const phone = await json(`${mmApi}/api/v4/commands/execute`, { method: 'POST', headers: mm.amy.h, body: { command: `/docs new From a phone ${stamp}`, channel_id: channel.id, team_id: team.id } });
  check('without the panel, the command answers with a link', /Created \[From a phone .*\/d\//.test(phone.d.text ?? ''), JSON.stringify(phone.d));

  // DM
  await json(`${docsApi}/api/tasks`, { method: 'POST', headers: adm, body: { projectId: project.id, title: `Call the bank ${stamp}`, assigneeIds: [amyId] } });
  const bot = (await json(`${mmApi}/api/v4/users/username/metanoiadocs`, { headers: mm.amy.h })).d;
  const dm = (await json(`${mmApi}/api/v4/channels/direct`, { method: 'POST', headers: mm.amy.h, body: [mm.amy.id, bot.id] })).d;
  const dms = async () => Object.values((await json(`${mmApi}/api/v4/channels/${dm.id}/posts`, { headers: mm.amy.h })).d.posts).filter((x) => x.message.includes(`Call the bank ${stamp}`) || x.message.includes(`Mute me ${stamp}`)).map((x) => x.message);
  let got = []; for (let i = 0; i < 20 && !got.length; i++) { await wait(300); got = await dms(); }
  check('an assignment arrives as one DM with a link', got.length === 1 && got[0].includes(`${DOCS}/db/${project.id}`), JSON.stringify(got));
  const cmd = (command) => json(`${mmApi}/api/v4/commands/execute`, { method: 'POST', headers: mm.amy.h, body: { command, channel_id: channel.id, team_id: team.id } });
  await cmd('/docs notifications off');
  await json(`${docsApi}/api/tasks`, { method: 'POST', headers: adm, body: { projectId: project.id, title: `Mute me ${stamp}`, assigneeIds: [amyId] } });
  await wait(2000); check('notifications off stops them', !(await dms()).some((m) => m.includes('Mute me')));

  // Bob: same server, not connected, not in the private channel
  const bob = (path) => json(`${mmApi}/plugins/${ID}${path}`, { headers: mm.bob.h });
  check('Bob is asked to connect and gets nothing', (await bob(`/api/preview?url=${encodeURIComponent(`${DOCS}/d/${doc.id}`)}`)).status === 428);
  const forged = await json(`${mmApi}/plugins/${ID}/dialog/page`, { method: 'POST', headers: { ...mm.bob.h, 'X-Requested-With': 'XMLHttpRequest' }, body: { state: ask.id, submission: { title: 'steal' }, user_id: mm.amy.id } });
  check('Bob cannot save a message from a channel he is not in', /no longer read/.test(JSON.stringify(forged.d)), JSON.stringify(forged.d));

  // disconnect ends the open panel's session too
  await cmd('/docs disconnect');
  check('after disconnecting, previews stop', (await json(`${mmApi}/plugins/${ID}/api/preview?url=${encodeURIComponent(`${DOCS}/d/${doc.id}`)}`, { headers: mm.amy.h })).status === 428);
  const left = docker('exec', 'mdocs-chat-e2e-db-1', 'psql', '-U', 'postgres', '-d', 'docs', '-Atc', `select (select count(*) from sessions where via='embed' and user_id='${amyId}')+(select count(*) from api_tokens where scope='chat' and user_id='${amyId}')`).trim();
  check('and MetanoiaDocs keeps no session or token for it', left === '0', left);
  check('no script errors in Mattermost', !errors.length, errors.join(' | ').slice(0, 300));
} catch (e) { check("ran to the end", false, e.message.slice(0, 600)); console.log(await p.locator(".post-menu button").evaluateAll((x) => x.map((y) => y.getAttribute("aria-label")).slice(-8)).catch(() => "")); await p.screenshot({ path: `${shots}/fail.png` }); }
await browser.close();
console.log(bad ? `${bad} FAILED` : 'ALL PASS'); process.exit(bad ? 1 : 0);
