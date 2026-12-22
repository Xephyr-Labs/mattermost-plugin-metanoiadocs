# MetanoiaDocs for Mattermost

Open [MetanoiaDocs](https://github.com/Xephyr-Labs/metanoiadocs) pages beside a conversation, turn messages into tasks and pages, and get mentions as direct messages.

![A MetanoiaDocs page open beside a Mattermost channel, with a preview card under the link](docs/images/page-beside-chat.png)

- **Side panel:** the page icon opens your documents, with search. Click a MetanoiaDocs link to read and edit that page without leaving the chat. Ctrl or Cmd click still opens a new tab.
- **New pages:** `/docs new <title>`, or **New page** at the top of the panel, starts a page only you can see and opens it beside the chat.
- **Previews:** links show the title and status, only to people who can open them.
- **Message actions menu (the grid icon):** *Make a task in MetanoiaDocs* and *Save to MetanoiaDocs*.
- **Direct messages:** mentions, comments, replies, suggestions and assignments. Due-date reminders are not sent.
- **Phones:** Mattermost's mobile apps do not show plugin screens. Direct messages work there, and so do `/docs new <title>`, `/docs task <message link>` and `/docs page <message link>`.

## Screenshots

| Your documents, one click away | Message actions |
|---|---|
| ![The panel listing all documents, with search and sorting](docs/images/documents.png) | ![The message actions menu with Make a task and Save to MetanoiaDocs](docs/images/message-actions.png) |
| **Make a task from a message** | **Mentions and assignments as direct messages** |
| ![The Make a task form](docs/images/make-a-task.png) | ![A direct message saying a task was assigned](docs/images/direct-message.png) |

## Set up

Needs Mattermost 11.7 or newer and a MetanoiaDocs version that has **Settings > Team chat**.

1. Run `./build.sh` (Go 1.26+, Node 22+) and upload `dist/com.metanoiadocs.mattermost.tar.gz` under **System Console > Plugins > Management**. Uploads need `PluginSettings.EnableUploads` set to `true` in Mattermost's `config.json`.
2. In the plugin's settings, enter the MetanoiaDocs address and press **Regenerate** to make a secret. Save and enable the plugin.
3. In MetanoiaDocs, open **Settings > Team chat**. Enter `https://<your Mattermost>/plugins/com.metanoiadocs.mattermost` and the same secret. Switch it on.
4. Each person types `/docs connect` once.

The two servers must be able to reach each other. Use https for both: browsers refuse the panel's sign-in cookie on plain http.

## Privacy

- Everything happens as the person who asked, with their own MetanoiaDocs access.
- Tasks are visible to everyone in MetanoiaDocs, so a task made from a message keeps only a link to it, never its text. The title starts empty.
- A saved page contains the messages. It is visible only to you unless you choose otherwise.
- `/docs disconnect` ends the panel's session and removes the access. Switching the integration off in MetanoiaDocs stops access for everyone, though a panel that is already open keeps its session for up to 12 hours.

## Test

`cd server && go test ./...` runs the unit tests. For the browser walk-through:

```sh
export MDOCS_DIR=/path/to/metanoiadocs   # with `npm ci` done in its e2e folder
./build.sh && docker compose -f e2e/compose.yml up -d --build && node e2e/run.mjs
docker compose -f e2e/compose.yml down -v
```
