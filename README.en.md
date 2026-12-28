# zavtrachat_bot

[Русский](README.md) | **English**

A Go Telegram bot for one specific chat. It works through the Bot API (long polling or webhook,
self-hosted Bot API server supported) and additionally uses an MTProto client for a few commands.
State is kept in PostgreSQL.

- 121 commands including aliases. See [registration and menus](main.go).
- [GitHub Actions](https://github.com/NexonSU/zavtrachat_bot/actions/workflows/deploy.yml) runs tests on Ubuntu and deploys to a self-hosted runner. Each run reports test counts and coverage.
- License — MIT
- The project has used AI models since October 16, 2026, including local Strata models.
  See [Development](#development) for details.

## Birthdays

The bot stores the day and month in PostgreSQL and uses Telegram user IDs to keep
birthdays linked across username changes. The initial import loads 90 dates from
[`assets/birthdays.json`](assets/birthdays.json). Imported usernames are linked when
the bot knows the user's ID. Deleted birthdays stay deleted after a restart.

- `/addbirthday DD.MM` — add your birthday, for example `/addbirthday 23.06`. To change
  an existing date, delete it first.
- `/delbirthday` — remove your birthday.
- `/whenyourbirthday @username` — look up a participant's birthday.
- `/birthdays` — show the next ten birthdays, including today.
- `/testbirthday` — send a public test greeting to `@nakxwest` in the main chat. Only main-chat
  administrators, configured bot admins and the sysadmin can use it. The test leaves the
  scheduled annual greeting available.

Birthday lookups and edits reply privately and work in direct messages. From 10:00
Moscow time the bot checks that the birthday person still belongs to the main chat,
then posts a card with their avatar or initials. After a late restart it catches up
on today's greetings and retries API errors on the next check. February 29 birthdays
are celebrated on February 28 in non-leap years. PostgreSQL tracks delivery across
restarts. A crash between Telegram delivery and the database commit can still
produce a duplicate.

## Commands

### Help

- `/zbhelp` — participant commands with descriptions, examples and aliases (in Russian).
- `/zbadminhelp` — administrative commands; available to main-chat Telegram administrators/owner and configured admins, moderators and sysadmin.

Both group commands and their responses are ephemeral and visible only to the caller,
including access denials. Private chats receive ordinary private replies. Failed ephemeral
delivery never falls back to a public response. `/zbhelp` appears in group and private menus;
`/zbadminhelp` appears in the main-chat administrator menu and can also be typed manually
in private chats.

Telegram shows administrators of the main chat a separate menu. For example,
`/save` and `/savetopm` appear in both group menus, and `/giveme` can be typed
manually. The bot checks permissions when a command runs.

### Participants' channels

These commands work in the main chat. Only the requester can see the reply.

- `/chatchannels` — browse the participants' channel directory.
- `/addchatchannel @your_username link` — add your channel using a public Telegram link
  or a `t.me` invite link.
- `/delmychatchannel [link]` — remove your channel. The link is optional if you have one channel.
- `/delchatchannel link` — remove any channel. Available to main-chat administrators,
  users in `ZAVTRA_ADMINS` and the sysadmin.

### Moderation
| Command | What it does |
|---|---|
| `/ban`, `/unban` | ban / unban, optional duration in seconds (`/ban @user 3600`) |
| `/mute`, `/unmute` | mute / unmute, optional duration in seconds |
| `/muted` | current mutes, origin, initiator and time remaining; an ephemeral response to the requesting admin |
| `/kick` | kick (ban + unban, so the user can come back through an invite link) |
| `/warn`, `/mywarns` | warn somebody / how many warnings I have |
| `/remove` | delete the message the command was sent in reply to |
| `/debug`, `/debuguser` | send message or member data as JSON in a private chat |
| `/finduserinmessage` | find a user in the replied-to message and show a text summary only to the caller |

`/ban`, `/unban`, `/mute`, `/unmute`, `/kick`, `/warn`, `/remove` and the debugging commands require an ID in `ZAVTRA_ADMINS` or `ZAVTRA_MODERS`. Telegram administrator or sysadmin status alone is insufficient. Everyone can use `/mywarns`. See below for `/muted` access.

Successful `/unmute`, `/unban`, `/revive` and `/resurrect` commands post a public announcement in the original topic even when the command was ephemeral.

For `/ban` and `/mute`, select one person by @username, ID, text mention or reply.
Add an optional duration after the name or after the command in a reply, e.g.
`/mute 600`. The duration ranges from 60 seconds to 366 days (31,622,400 seconds)
and defaults to one day. An ambiguous target or invalid duration cancels the action.
The confirmation shows both the deadline and the duration.

`/muted` runs in the main chat. Telegram administrators/owner and configured
`ZAVTRA_ADMINS`, `ZAVTRA_MODERS`, `ZAVTRA_SYSADMIN` can use it. The command is advertised
in the chat administrator menu; configured moderators can invoke it by name.
Both the menu command and its response are ephemeral. Refresh/pagination edits only
the requester's ephemeral message and rechecks permissions. End times use Moscow time.

The full live list is fetched over MTProto, including manual and pre-existing restrictions.
If MTProto is unavailable, Bot API checks the bot's known active restrictions and the report
explicitly warns that it is partial; failed checks are counted separately.
Lifted/expired restrictions, departed users and media-only restrictions are excluded.
The new `mute_events` table records successful restrictions/lifts, initiator and origin:
self-bless, ricochet, kill, duel, shotgun, admin mute or three warnings. Manual changes
are observed via `chat_member` (the bot must be an administrator and `chat_member` must
be in `ZAVTRA_ALLOWED_UPDATES`, as it is by default). Missing/mismatched origins are
shown as unknown. Existing game counters and restriction rules are unchanged.

### Games and "social"
| Command | What it does |
|---|---|
| `/duel`, `/russianroulette` | challenge somebody to a duel (Russian roulette), accept/deny buttons |
| `/mexicanstandoff [title]` | opt-in group standoff with a live story, scorecards and game mutes |
| `/duelstats` | your own duel statistics |
| `/kill` and aliases `bite`, `kilobite`, `kilomlem`, `megabite`, `bless` | apply a game mute and show its duration in minutes |
| `/revive`, `/resurrect`, `/redemption`, `/massrevive`, `/megarevive` | revive one user / all recent ones |
| `/shotgun`, `gigabite`, `gigakill`, `ultrakill` | shoot the whole chat |
| `/megamlem` | the same permissions and restrictions as `/shotgun`, with a giant black cat picture |
| `/isekai`, `suicide`, `blessing`, `/isekaitop`, `/blessingtop` | "get hired by Roskomnadzor" and the chat leaderboard |
| `/addbless`, `/addnope` | add a blessing reason / a text shown when the duel button is declined |
| `/addsalvation` | add a salvation phrase (up to 200 characters), as command text or a reply |
| `/salvationlist` | manage the separate salvation phrase pool in PM, with pages and confirmed deletion |
| `/salvationlistfull` | show every salvation phrase as plain text in PM |
| `/blesslist` | manage the shared blessing phrases in PM: pages, selection and deletion confirmation |
| `/blesslistfull` | show every blessing phrase as plain text in PM |
| `/gendercheck @username`, `/genderswap @username` | check or change a participant's in-game gender in the main chat or in PM |
| `/importphraseforms` | import blessing and salvation phrase forms by replying to a JSON file in PM |
| `/pidor`, `/pidoreg`, `/pidorlist`, `/pidorme`, `/pidorstats`, `/pidorall`, `/pidorules`, `/pidordel`, `/pidorremovetoday` | the "Pidor of the Day!" game |
| `/slap`, `/hug`, `/bonk`, `/marco`, `/shrug`, `/me` | stickers/meme actions and the IRC-style `/me` |

**Daily draw.** After a new `/pidor` draw, the bot mentions the winner in a separate message in the same topic. Repeat calls that day show the result only to the caller. The player list and rankings use the latest known names.

**Mexican standoff.** Use `/mexicanstandoff Happy holidays` in the main group.
The title is optional. The host joins automatically. Everyone can join or leave for
one minute, with no player cap. At least two players are required. The next minute
shows one shot per participant in one of 12 settings. The full log includes every
shot. There is no winner.

Each player gets six shots, or twelve with the “арсенал” bonus. Base accuracy is 50%. Players have a 5% chance of aiming one
shot at themselves. Special events can change the odds. Ricochets can strike the
scenery or another unprotected player, including the shooter. The base mute durations
for 1 through 6+ wounds are 1, 3, 5, 10, 20 and 60 minutes. Existing restrictions are
preserved.

Results are appended to the story in one message. Above 3,000 UTF-16 units the public
message switches to results. Buttons open recipient-only pages with the full log
and personal scorecards. See `/duelstats` for separate lifetime totals. Finished games
persist in `standoff_results` and `standoff_hits`. Restarts interrupt games in progress.

Salvation phrase commands use the configured admin/moderator roles (`ZAVTRA_ADMINS`, `ZAVTRA_MODERS`). This separate pool does not change blessing probability or statistics. The last phrase cannot be deleted.

`/blessing`, `/suicide` and `/isekai` have a 33% salvation chance: the user name and a random salvation phrase, followed by “Живи. Пока что.”. Salvation adds no death, mute time or blessing burst event. Admin ricochets always bless; an empty salvation pool falls back to blessing. Salvation counts appear in `/duelstats` and `/stats saves [day|week]`.

`/megabite` and the other `/kill` variants display and count the full game duration
in minutes. For rolls above 366 days, the bot also explains that Telegram applies
a permanent mute. Use `/revive` or `/unmute` to lift it. A ricochet lasts one minute.

`/blesslist` and `/blesslistfull` are available in PM to users in `ZAVTRA_ADMINS` and `ZAVTRA_MODERS`.
In groups both commands direct users to PM. The pool is shared by `/blessing`, `/kill`, `/shotgun`,
`/megamlem` and their aliases. Deletion requires a separate confirmation of the exact text;
the last phrase cannot be deleted. The bot keeps a recovery copy of the deleted text, which can
be restored through the unchanged `/addbless` (up to 200 characters; longer legacy phrases show
a warning). Buttons are bound to the user and message and
expire after 30 minutes; reopen `/blesslist` after expiry or a restart. Statistics are unchanged.

The in-game gender commands and phrase import are available to main-chat administrators,
users in `ZAVTRA_ADMINS` and the sysadmin.

### Media
| Command | What it does | Needs |
|---|---|---|
| `/meow`, `/mlem`, `/woof` | a gif of a cat / a not-cat | MTProto |
| `/meme` | a meme from a channel | MTProto |
| `/quote` | a quote card from the replied-to message | — |
| `/sweet` | a greeting card for the author of the replied-to message | — |
| `/gifid` | get a GIF's `file_id` by replying to it in PM | — |
| `/convert` | convert to `mp3`/`audio`, `ogg`/`voice`, `gif`/`animation`, `jpg`/`photo`, `webp`/`sticker`, `mp4`/`video` | ffmpeg, ffprobe, plus yt-dlp for URL downloads |
| `/distort` | distort media. The limit is 1,000 frames for users outside `ZAVTRA_ADMINS` and `ZAVTRA_MODERS` | ffmpeg, ffprobe, plus ImageMagick (`convert`) for images and video frames |
| `/invert`, `/reverse`, `/loop` | reverse or loop media | ffmpeg, ffprobe |
| `/mp3` | download audio from a link (YouTube etc.) | yt-dlp, ffmpeg |
| `/download`, `/wget` | download video from a link | yt-dlp, ffmpeg |
| `/save`, `/savetopm`, `/giveme`, `/topm` | copy a post to PM. The bot copies cached album items if they include the selected message. Otherwise it copies only that message. The cache lasts 24 hours and the bot must be unblocked | — |

Before saving a post, open the bot in private and press `/start`. If Telegram blocks delivery because the private chat is unavailable, the bot explains how to start or unblock it.

`/sweet` sends a card in reply to the original message in a group or in PM.
Each card independently picks one of 200 affectionate nicknames, 30 backgrounds
and 8 typefaces: Go Bold, PT Serif Bold, Pangolin, Russo One, Neucha, Marmelad,
Lobster and Pacifico. This gives 48,000 combinations before sparkles; repeats
are possible. The original illustrations are joined by 20 pastel patterns with
flowers, cherries, ribbons, butterflies, cups, leaves, musical notes, candies
and rainbows. Fonts are embedded and generation runs locally.
Participants share a limit of five cards per hour. Main-chat administrators,
users in `ZAVTRA_ADMINS` and the sysadmin can send cards without a limit.

**Quoting.** When the Bot API omits a selection, `/quote` tries to recover it via MTProto. If the selection is unavailable, **the card may include the entire message**. If the retrieved selection does not match the source, the bot asks you to select it again. Both `/quote` and `/khaleesi` reject replies to ZavtraBot’s own messages privately.

Partial selections display ellipses on the omitted sides; technical status captions are omitted. `/quote` creates public quote cards from replies or selected Telegram fragments. There is no hourly limit. Each card has a “Цитату запросил(а): Name” caption linking to the user who requested it. The command message is deleted after successful card delivery. Invocations are ordinary messages; errors and administrator-only `/quote debug` replies remain private. Protected authors are configured via a private build secret or `ZAVTRA_QUOTE_PROTECTED_USERNAMES`, without publishing the roster in source, help or refusals. Only administrators may quote these authors. Forwarded original authors are checked; hidden-author forwards are administrator-only when protection is configured. Recognized protected IDs are persisted with a configuration hash across username changes. The bot creates a gradient PNG card with
a circular avatar, original text, author, and original timestamp in Moscow time.
Forwarded messages retain their original attribution, including Telegram's hidden-author
name. Avatar loading tries available photo sizes and then the current user/chat photo. File downloads reuse the Bot API HTTP client, including its proxy/TLS settings, and support shared-volume paths from local Bot API servers. All attempts share an 8-second deadline. If the avatar is unavailable, the card shows initials. Hidden forward authors are never guessed by name.

Each card independently picks a wallpaper and a typeface for the quotation. Eight
wallpapers (light, night, lilac, mint, apricot, rose, emerald and cherry) and four
typefaces (Go Bold, PT Serif Bold, Pangolin and Russo One) give 32 combinations.
Repeats are possible. Author and date styles stay the same. Fonts are embedded,
and common emoji render in monochrome. Dark themes use light text and light themes
use dark text. If a new typeface exceeds the height limit, the bot retries the
layout in Go Bold on the same background.

Cards remain 1200 px wide with adaptive height starting at 660 px, with the background covering the canvas without changing its aspect ratio. Command arguments cannot replace
the quotation. Text wraps without truncation; messages exceeding a 6000 px card height
receive a usage hint instead. Hints are visible only to the requester. Cards and requester captions are public in the originating group; PM responses stay private. Delivery errors never trigger a public fallback. Rendering uses the bounded media queue. No new configuration,
external generation services or database migration are required.

Cards use large quotation marks and a thick underline. The avatar is 160 px, the
author name 40 px and the date 28 px. Short quotes use up to 100 px body type;
longer quotes gradually reduce it to 36 px without truncation.

Single words of up to four letters and common Russian variants of the specified
obscene dismissal are rejected, normalizing case, ё/е, spacing, punctuation,
common spellings and repeated letters. Validation applies to the selected fragment
rather than unrelated source text. The requester-only rejection is exactly:
`Хехе, попа, а не цитата, выбери другое.`


### Utilities
| Command | What it does |
|---|---|
| `/get`, `/getall`, `/set`, `/del`, `/setgetowner` | "gets" — saved bot answers (text/media), inline selection via `@botname` |
| `/sed`, `/khaleesi`, `/say` | pattern-based text replacement, meme-khaleesi, making the bot say a text |
| `/predict` | Personal annual predictions and past results in the main group. Administrators use `/predict_admin` in private and `/predict_public` in the target topic. Type both admin commands manually. Access is granted to the main chat owner and admins, configured bot admins and the sysadmin. See the [setup and test guide in Russian](PREDICTIONS.md). |
| `/popularwords` | Top ten words by recency-weighted lifetime usage. After daily spike adjustment, each occurrence loses half its weight every 180 days. The displayed count is raw usage over the last 90 calendar days including today. Only the requesting main chat member sees the reply. |
| `/stats` | chat leaderboards: `likes`/`reactions` (likes per message), `mutes`/`blessings` (deaths), `mutetime`/`blesstime` (time muted), `messages`, `words`, `stickers`, `stickerpacks`, `saves` (in-game saves); period `day`/`week`, no period means all time; only messages from the main chat are counted |
| `/advice`, `/anekdot`, `/releases` | an advice, a joke, a list of game releases |
| `/cur` | currency rates (needs `ZAVTRA_CURRENCY_KEY`) |
| `/google` | a search link for the given text |
| `/date`, `/ping`, `/getid`, `/testrandom`, `/tldr` | server date, pong, user ID, randomness check, note about the TLDR button |
| `/restart` | `os.Exit(0)` — restarts the bot (needs `Restart=always` in systemd) |

Main chat members can use `/stats word игра` for a caller-only report on a word stem. It shows lifetime raw and adjusted counts, the active-day median, the share of the ten busiest days and daily adjustments with reasons. The report includes the stored spelling and stem, first and last dates, raw annual totals and rolling 7, 30 and 90 calendar day totals including today. December 16, 2025 is shown separately as the PostgreSQL commit date. The actual migration time is unknown. The read-only lookup returns no sender or message details and never inserts unknown words.

`/stats words` displays adjusted counts for every period. Raw counters stay intact. Each day contributes at most its known message count. Further clipping requires at least 50 uses and 20 uses per 100 messages (1000 uses if message counts are missing). The day must account for at least 20% of lifetime uses, or at least 5% if the top three days account for 60% or more. The ceiling is the rounded-up maximum of 10, four times the median and median + 3.5 MAD / 0.6745 across all active days. With at most three active days the ceiling is 10. This heuristic cannot identify individual senders.

Punctuation separates words even without whitespace. Links, numbers and standalone symbols are skipped. Internal hyphens and labels like PS5 are preserved. The leaderboard uses a local Golem Russian dictionary at display time, falling back to stored spellings for unknown or ambiguous words. Stem grouping and stored counts stay unchanged.

`/stats words [day|week]` omits Russian and English stop words: conjunctions,
pronouns, prepositions, particles, auxiliary verbs and some frequent adverbs.
Short content words remain eligible. Filtering happens before selecting the
ten leaders, including all-time history; collected counters and the dictionary
are preserved. The list is defined in `stats_stopwords.go`.

`/stats stickers` and `/stats stickerpacks` count uses since deployment. Sticker links open the latest message with that sticker in the main chat, even for shorter periods. Deleted links refresh on the next use. Pack links open the Telegram set. Packless stickers only count toward the individual sticker leaderboard.

### Bets

`/bet DD.MM.YYYY text` saves a prediction for tomorrow or a later date in Moscow
time. `/allbets` lists bets dated today or later, and `/allbets all` includes past
bets. The list shows when each bet was created where that date is known.
`/delbet DD.MM.YYYY text` deletes your own bet and cancels any pending reminder.

Both forms of `/allbets` look ahead 43,800 hours (about five years). Bets further in the future are stored and appear once they enter that window.

At 12:00 Moscow time on the prediction date, the bot posts a separate reminder
for each bet in the main chat (`ZAVTRA_CHAT`). It checks at startup and every minute,
catches up on today's reminders after a late restart and retries failed deliveries.
PostgreSQL tracks successful deliveries across restarts. A crash after Telegram
delivery or an ambiguous network timeout can still produce a duplicate.

### Personal reminders

`/remind` sends a reminder only to the requester in a private chat. It works in the
main group and in DMs, for members and administrators, and appears in both group
menus and the private menu. Group responses are visible only to the requester.
Start and unblock the bot in private first: creation sends a DM confirmation and
rolls back the reminder if that delivery fails. After a successful save, ordinary
group command messages are deleted. Ephemeral menu commands expire naturally. Failed
commands, help, `list`/`cancel`, and private-chat commands are retained.

- Reply with `/remind 2h` to revisit a message in two hours.
- `/remind 30m check the oven` creates a text reminder.
- `/remind завтра 19:00 watch the video` schedules tomorrow at 19:00 Moscow time.
- `/remind DD.MM.YYYY HH:MM text` schedules a specific date and time.
- `/remind list` lists your pending reminders and their IDs.
- `/remind cancel ID` cancels your pending reminder.

Durations use a whole number with `m`, `h`, `d` (or `м`, `ч`, `д`), from one minute
to 366 days. Calendar dates and the Russian words `сегодня` / `завтра` use Moscow time.
Without explicit text, the replied-to message text/caption is saved; uncaptioned
media uses a generic prompt. Replies in supergroups include the original-message link; standalone commands do not.
In DMs, the confirmation and reminder reply to the original, allowing delivery even
if it was deleted. Media files are not copied. Text is limited to 3500 UTF-16 units;
provide a shorter custom text for longer originals. Listing/cancellation is scoped
to the owner, including when invoked by an administrator.

Deadlines and delivery state persist in PostgreSQL. A worker checks on startup and
every 30 seconds, catching up overdue reminders in batches of 20. Transient errors
retry after a minute or Telegram's longer `retry_after`; errors 400/403 stop retries
for that record. Ordinary restarts and duplicate updates do not repeat a reminder;
row locks prevent concurrent workers from delivering the same record. A crash
between Telegram delivery and the database commit, or an ambiguous network timeout,
can still cause a duplicate. Cancellation may be too late if delivery is in progress.

### Performance measurement

`/perf` reports performance in PM to users in `ZAVTRA_ADMINS` and `ZAVTRA_MODERS`.
The default report includes lifetime totals and compact 15/60-minute summaries.
`/perf 15` and `/perf 60` select detailed recent reports. Windows include the current
partial minute and the previous 14/59 complete minutes, attributed at completion.
Only 60 minute aggregates are retained; no event history is stored.

Reports also show Go allocated/system memory, goroutine count, and live active/waiting
media jobs with capacity limits. Go memory is not process RSS and excludes separate
FFmpeg/yt-dlp processes. Queue counts are current, regardless of the selected window.
Group usage hints are visible only to the requesting user.

Group invocations point to PM; other users cannot access the report. Since startup,
metrics track completed handler calls, returned errors, calls taking at least 5 seconds,
and mean/max duration. The report lists up to 10 handlers by cumulative time; command
aliases are separate. All queries through the main GORM client are also counted, with
errors, mean/max duration and queries taking at least 200 ms, including startup and
background queries. Record-not-found results and dispatcher flow signals are not errors.

Only aggregates keyed by fixed handler names are retained, without individual messages,
arguments or user IDs. A restart resets them; no extra database or migration is needed.
Handler duration includes synchronous Telegram calls but excludes goroutines after return.
Internally handled errors do not count as handler failures; SQL failures count separately.
This does not measure the update queue or end-to-end delivery time. Driver BEGIN/COMMIT,
MTProto storage and third-party SQL clients are outside the GORM counter.

Slow or failed handlers and queries produce duration/failure events in the existing log.
The new SQL logger never includes SQL, parameters or error text. Existing diagnostics in
other parts of the bot are unchanged. The server owner can read these events using
`journalctl -u telegram-go-chatbot --since today | grep -E 'handler performance|database performance'`.

### Handlers without commands
- **Archived chat** (`ZAVTRA_RESERVE_CHAT`). The bot deletes regular messages and join/leave notices. It removes newcomers without a permanent ban. Regular messages skip the sender profile cache. **Do not use an active group here.**
- **Channel** (`ZAVTRA_CHANNEL`). The bot forwards posts to the main chat. Only posts containing `zavtracast/live` in text or links also go to `ZAVTRA_STREAM_CHANNEL`. One matching item forwards the whole album.
- **Inline search** via `@botname text` returns saved gets.
- **Reactions**. `/stats likes` counts each update with a nonempty reaction set, including emoji changes. Removing a reaction does not decrement the count.
- **“Щупать”**. The bot may reply to forms of this verb with a GIF in the main group up to three times per rolling hour.
- **«Нишев»** — in the main chat, the bot quotes the first word containing «нишев»
  and sends a card with the transformed word. The animal and one of the eight
  `/quote` wallpapers are picked independently. This trigger allows three replies
  per rolling hour.
- **Logging and anti-spam**. The bot logs incoming updates at debug level and tracks their frequency per user. Prediction callbacks and ephemeral `/predict` and `/predict_public` commands bypass both steps.

## Requirements

| Dependency | Where it is needed |
|---|---|
| Go | 1.27.4 (`go.mod`, CI test and deploy jobs via `go-version-file`, `Dockerfile` uses `golang:1.27.4-bookworm`) |
| PostgreSQL | required, tables are created by `AutoMigrate` at startup |
| ffmpeg, ffprobe | media conversion and effects. `/mp3` and `/download` use ffmpeg |
| ImageMagick | `convert` for photos, stickers, animations and video in `/distort` |
| yt-dlp | for `/mp3`, `/download` (**not** installed in the Docker image) |
| Bot API | Ephemeral group replies require [ephemeral message support](https://core.telegram.org/bots/api#ephemeralmessageparameters). Use Telegram’s hosted API or a compatible self-hosted server. Predictions require [Bot API 10.2 or newer](PREDICTIONS.md) |
| Direct access to Telegram datacenters | for the MTProto commands: TCP to `149.154.*` / `91.108.*:443` plus `app_id`/`app_hash` |

## Configuration

The bot reads `ZAVTRA_*` variables from the process environment and fills in missing
values from an optional `.env` file in the working directory. `ZAVTRA_ENV_FILE`
selects a different path. The template is [`.env.example`](.env.example). Use permissions
`0600` for files containing the bot token and database password.

Docker: `docker run --env-file .env`, compose `env_file: .env`, systemd `EnvironmentFile=`. The `.env`
never reaches the image (`.dockerignore`).

| Variable | Purpose |
|---|---|
| `ZAVTRA_TOKEN` | bot token — **required** |
| `ZAVTRA_CHAT` | ID of the main chat — **required** |
| `ZAVTRA_DSN` | PostgreSQL DSN |
| `ZAVTRA_CHAT_CHANNELS_SEED_FILE` | optional path to a private JSON file for a one-time import into PostgreSQL. On a manual launch without this setting, the bot looks for `chat-channels-seed.json` next to the binary |
| `ZAVTRA_BOT_API_URL` | Bot API base URL (defaults to `https://api.telegram.org`) |
| `ZAVTRA_BOT_API_DATADIR` | optional shared directory for reading self-hosted Bot API files directly |
| `ZAVTRA_QUOTE_PROTECTED_USERNAMES` | list of protected authors for `/quote`. Overrides the build-time setting |
| `ZAVTRA_APP_ID`, `ZAVTRA_APP_HASH` | MTProto credentials for `/meow`, `/mlem`, `/woof`, `/meme`, the full `/muted` list and selection recovery in `/quote` |
| `ZAVTRA_ALLOWED_UPDATES` | which updates to request (defaults to `message,channel_post,callback_query,chat_member`) |
| `ZAVTRA_LISTEN`, `ZAVTRA_ENDPOINT_PUBLIC_URL`, `ZAVTRA_MAX_CONNECTIONS` | webhook mode; if empty — long polling |
| `ZAVTRA_RESERVE_CHAT` | Archived group ID. The bot deletes messages and removes newcomers. Leave blank if unused |
| `ZAVTRA_CHANNEL`, `ZAVTRA_STREAM_CHANNEL` | Source channel and optional destination for posts with live stream links |
| `ZAVTRA_ADMINS`, `ZAVTRA_MODERS` | Lists of bot administrator and moderator IDs |
| `ZAVTRA_SYSADMIN` | One ID for ephemeral startup, system error and anti-spam notices in the main group |
| `ZAVTRA_CURRENCY_KEY` | CoinMarketCap API key for `/cur` |
| `ZAVTRA_RELEASES_URL` | calendar used by `/releases` (defaults to a PS/PS5/Switch/Xbox PAL calendar) |
| `ZAVTRA_PROXY` | HTTP proxy for outgoing requests: `/advice`, `/anekdot`, `/releases`, file downloads (10 s timeout) |
| `ZAVTRA_ANTISPAM_WINDOW`, `ZAVTRA_ANTISPAM_COUNT` | window in seconds and message threshold for anti-spam |
| `ZAVTRA_AI_URL`, `ZAVTRA_AI_TOKEN`, `ZAVTRA_AI_MODEL`, `ZAVTRA_AI_SYSTEM`, `ZAVTRA_AI_ADMIN_ONLY_TOOLS` | AI module (`ai_*.go`), currently disabled in `main.go` |
| `ZAVTRA_FONTPATH`, `ZAVTRA_COMMENT_CHAT` | Only used in the startup report |
| `ZAVTRA_ENV_FILE` | path of the `.env` file (defaults to `.env` in the working directory) |

**Inline search and reactions.** The default update list excludes both events. To enable them, turn on inline mode in BotFather, make the bot a chat administrator for [reaction updates](https://core.telegram.org/bots/api#update) and include these event types alongside any existing ones.

```dotenv
ZAVTRA_ALLOWED_UPDATES=message,channel_post,callback_query,chat_member,inline_query,message_reaction
```

**Anti-spam.** Set positive values for `ZAVTRA_ANTISPAM_COUNT` and `ZAVTRA_ANTISPAM_WINDOW` (seconds). A blank or zero count can trigger an alert on the first message. If `ZAVTRA_SYSADMIN` is set, the alert includes the message text, even from a private chat.

Lists are comma separated (spaces and `;` separate as well). Values with spaces, `$`, `#` or newlines go
in double quotes: `ZAVTRA_AI_SYSTEM="first line\nsecond line"`.

If a media file is unavailable on disk, `/distort`, `/convert`, `/invert`,
`/reverse` and `/loop` download it through the configured Bot API with the same
client the API requests use, within the job's time limit.

## Running

```bash
go build -o zavtrachat_bot
cp .env.example .env && chmod 600 .env   # fill in the token, chat ID, and PostgreSQL DSN
./zavtrachat_bot            # from the directory that holds .env
```

Docker:

```bash
docker build -t zavtrachat .
docker run -d --name zavtrachat --env-file .env zavtrachat
```

The image has `WORKDIR /`, `ENTRYPOINT /goapp` and ffmpeg installed; configuration comes from
`--env-file .env` (or single `-e ZAVTRA_TOKEN=...`). Secrets are never copied into the image
(`.dockerignore`). `yt-dlp` is not part of the image — `/mp3` and `/download` will not work in the container.

For URL downloads including `/wget`, add `yt-dlp` to the image. For images and video frames in `/distort`, install ImageMagick with the `convert` command.

[`deploy.yml`](.github/workflows/deploy.yml) lists the paths that trigger tests on
pull requests and pushes to `master`. The tests run on `ubuntu-latest` with
PostgreSQL 18. The [CI script](.github/scripts/test.py) runs three Go processes
in parallel with race detection and combines their coverage reports. The first
process tests quotes, the second tests birthdays and «нишев» cards, and the third
runs the remaining tests. Each PostgreSQL test uses its own schema.

Different commits can run tests concurrently. After tests pass on `master`, a
self-hosted runner builds `telegram-go-chatbot` one deployment at a time. Before
copying it to `/home/telegram/bot/` and restarting the service through systemd,
the runner skips installation if a newer push has triggered the same workflow.

The service can read its settings from the systemd environment or from `.env`
in its working directory. This workflow requires the `ZAVTRA_QUOTE_PROTECTED_USERNAMES`
build secret. If `ZAVTRA_CHAT_CHANNELS_SEED` is set, the workflow stages the private
JSON for the service, checks that the catalog and command menus are ready, and
removes the temporary files.

Automatic publishing to `ghcr.io` is disabled. GitHub Actions recognizes
`.yml` and `.yaml` extensions, and the file is named
[`docker-publish_yml`](.github/workflows/docker-publish_yml).

## Tests

```bash
go test -race -count=1 ./...                                   # PostgreSQL tests optional locally
PROTO_PROBE=1 go test -count=1 -run TestMtprotoConnectProbe -v .   # check datacenter access
```

CI installs ffmpeg, ffprobe, ImageMagick (`convert`) and yt-dlp `2026.07.04`.
With `ZAVTRA_REQUIRE_MEDIA_TESTS=1`, missing tools or unusable media fixtures fail
instead of skipping. The summary reports skipped tests and permits only the opt-in
live MTProto probe. The `coverage` artifact includes both the coverage profile and
`test-results.jsonl`. Media checks remain optional locally without these tools.

Duel tests control randomness and pauses while preserving production probabilities
and animation delays. They cover concurrent/repeated buttons, stale invitations,
ricochets, draws and Telegram errors. Invitations bind to their message and players;
completed buttons cannot restart a game, and pending invitations expire on restart.

Cat/meme tests replace the MTProto wire transport while exercising real response
decoding and file downloading. They assert sent media bytes/types, empty/error
responses, missing filenames and concurrent channel-cache access without credentials
or live Telegram channels.

Command scenarios cover concurrent warnings/game deaths, database write failures,
Telegram rejection and failed final delivery. Deaths retain their game-attempt meaning:
lifetime and daily counters advance in one transaction before the Telegram call;
mute time advances only after a confirmed restriction. Counter errors are propagated.
A delivery failure does not undo a successful mute. A rejected third warning is rolled
back so a new command can retry; an already reached threshold does not repeat the mute.
New `/kill` and `/blessing` commands remain new game actions. There is no general
exactly-once guarantee across Bot API calls and database commits.

`routing_scenarios_test.go` uses production middleware/handler registration for normal
and ephemeral commands, bot addressing, permissions, callbacks and `chat_member`.
`remaining_postgres_test.go` covers fresh/repeated migration, an older schema, reconnect
reads and concurrent game commands in isolated schemas. Further tests cover all six get
media types, complete formatted captions, ownership, malformed input, weekly warning
boundaries and daily draw midnight/DST. `FuzzSedPattern` includes a seed corpus; run
`go test -run '^$' -fuzz '^FuzzSedPattern$' -fuzztime 20s .` for generated input.

The test infrastructure is `testutils_test.go`:
- a fake Bot API client that records every call the bot makes (the sent text/actions are asserted);
  the `Observe` hook lets a test look inside a file the handler closes and removes right after sending;
- in-memory SQLite (`github.com/glebarez/sqlite`, pure Go, no CGO) instead of PostgreSQL;
- helpers `setupTestEnv`, `testMessage`, `testContext`, `testCallbackContext`, `seedUser`,
  `waitForCalls`.

Album saves to PM are tested with incoming messages and 128 concurrent save requests: each save
sorts its own snapshot, leaves the shared cache unchanged, and releases its lock before calling
Telegram. Empty-cache fallback and empty copy results are covered separately.

Most tests use local stand-ins and SQLite. `TestStatsPostgresConcurrent` additionally checks
concurrent dictionary creation and message, word and mute-time counters against real PostgreSQL:
32 concurrent workers, each updating every counter 20 times. CI provides a separate service
container; locally this test runs when `ZAVTRA_TEST_POSTGRES_DSN` points to a test database.
It creates a random isolated schema and drops it afterwards. Migrations, mute history, concurrent
game commands, daily draw rankings, predictions, reminders, birthdays, statistics and Mexican standoffs also have PostgreSQL tests.

`TestMessageStatsQueryCount` counts SQL statements in the message handler. With a warm dictionary,
10 distinct words require 1 statement instead of 15, and 10 repetitions of one word require
1 instead of 6, when the sender's data is also cached. BEGIN/COMMIT are excluded. All counters for one message commit in one atomic
batch without GORM's extra transaction; failure leaves no partially applied counters.
Keys are sorted for concurrent batches. Repetitions and inflected forms are combined
by existing dictionary ID, preserving first spellings, periods and historical rows. A FIFO cache
holds at most 4096 stems of up to 128 bytes, is scoped to its database, and coalesces concurrent
loads of one stem within the process. Errors and zero IDs are not cached. No database migration
or historical dictionary deduplication is needed.

Heavy media commands share a queue: 2 running jobs and up to 8 waiting for at most 30 seconds.
Each admitted job has a 5-minute processing deadline; a full queue fails immediately.
On Unix a timeout kills the process group, including yt-dlp's child FFmpeg processes.
`/distort` also retains its one-job limit. Ordinary commands do not wait on this queue.
Temporary outputs are removed on failure; conversions preserve shared Telegram source files.
The limit applies to jobs, not to FFmpeg's internal thread count.

User records are saved when any field changes. A database-pool-scoped FIFO cache holds at most
4096 users and serializes concurrent writes for the same user. It skips identical snapshots
for 5 minutes after a successful persistence; expiry revalidates with an upsert that only
physically updates changed PostgreSQL rows. Errors are retried and missing rows are repaired
after expiry. Empty strings and false flags are also saved. Messages update profiles. The registered `chat_member` handler tracks changes to mute restrictions in the main group.

Media tests generate local files with `ffmpeg` and inspect them with `ffprobe`. Visual effects in `/distort` also need `convert`. By default, local tests skip checks that require missing tools. Set `PROTO_PROBE=1` for `TestMtprotoConnectProbe` and install `yt-dlp` for `TestYtdlpGetVer`.

Temporary files of the conversions (`/convert`, `/mp3`, `/download`, the picture for `/ai`) and the
`/distort` work directories get unique names — `os.CreateTemp`, `chat_id` + `message_id`, and
`DistortTempDir` for tests. Several runs of the suite on one machine no longer wipe each other's
files, and concurrent requests for one and the same file no longer read someone else's copy;
`TestFFmpegConvertConcurrentSameName` and `TestGetImageForLLMConcurrentSameFile` prove it.

`/mp3` and `/download` run against the real `yt-dlp` on local media fixtures: `ytdlpFixtureServer`
builds a one-second m4a file and an HLS stream with separate video-only and audio-only variants,
serves them over HTTP on `127.0.0.1`, and `TestMain` takes loopback out of the proxy (`NO_PROXY`) so
`yt-dlp` reaches the fixture directly. `TestMp3LocalSource` and `TestDownloadLocalSource` check that
the quality format filter really finds the fixture, that `ffmpeg` merges/converts the tracks, and that
the file sent out is a finished mp3 and a finished mp4 carrying both tracks.

Tests never leave the machine: all outbound traffic goes to local stand-ins. `mitm_test.go` starts a
MITM proxy — `TestMain` generates a throwaway CA, points `SSL_CERT_FILE` at it and publishes the proxy
through `HTTP_PROXY`/`HTTPS_PROXY`, so even clients with the default transport (the CoinMarketCap
client) land in the stand-in; leaf certificates are signed per host on the fly. There are two
interception paths: `stubTLSProxy` (the proxy `httpClient()` uses) and `stubEnvRoute` (a route on the
process-wide proxy). The local `httptest` servers cover the Bot API (`TestBotInit` — `getMe`, webhook
deletion, polling and the sysadmin report; `TestBotInitWebhook` — the webhook server is up before
`setWebhook` is sent, and a request without the secret token gets 401) and the OpenAI format for `/ai`
(`TestAIStream`, `TestAIStreamError`, `TestAIWithPhoto`). Special tricks: `TestRestart` reruns the
process (`os.Exit` inside the handler cannot be checked from the same process), and `TestConfigInit`
works inside `t.TempDir()` with a cleared environment (`clearZavtraEnv`) so the `.env` of the
checkout is never touched. `TestStartupReport` checks that the startup notice omits the token,
database connection string, proxy password, app hash and API keys. Database information
is limited to the driver name and the table count when available.

## Layout

```
main.go              handler configuration and startup
utils_bot.go         bot init, polling/webhook, middleware + anti-spam
utils_bot_proto.go   MTProto client: connect, reconnect, timeouts
utils_config.go      Configuration + the ZAVTRA_* environment variables (.env)
utils_db.go          gorm models, AutoMigrate, the "yes/no" text pools
utils_handlers.go    update handlers: user update, album cache, ban check, reactions
utils_user.go        user names and mentions, admin lists, finding a user in a message and in the DB
utils_stats.go       message, word and mute-time counters, start of day
utils_reply.go       Reply, ReplyAndRemove and SysAdminReply — how commands answer the user and the sysadmin
utils_startup.go     the startup notice: build, host, connection, database, chats, tool versions (no credentials)
utils_common.go      RandInt, StringInSlice, MarshalOmitEmptyAll
utils_http.go        HTTP client with proxy and timeout, DownloadFile
utils_forward.go     forwarding channel posts
utils_files.go       go:embed of stickers and the /megamlem image (assets/*.png, assets/megamlem.jpg)
utils_plural.go      Russian numerals (ruPlural)
media.go             the media of a message: its type, its file, where it is on disk
media_ffmpeg.go      FFmpegConvert — conversion for /convert, /invert, /reverse, /loop
media_input.go       input file downloads for /distort, /convert, /invert, /reverse, /loop and /importphraseforms
command_*.go         commands
duel_*.go            duel: request/accept/stats
pidor_*.go           the "Pidor of the Day!" game
bets_*.go            bets
ai_*.go              AI module (disabled)
*_test.go            tests + harness
assets/              stickers, the /megamlem image (go:embed), and CREDITS.md
```

## MTProto client

`/meow`, `/mlem`, `/woof` and `/meme` use MTProto (`gotgproto` + `gotd`).
`/muted` uses it to fetch the full list of restrictions.

- the client starts in a background goroutine, the connection attempt is bounded by
  `protoConnectTimeout` (45 s), on failure it retries every `protoReconnectDelay` (30 s); the log shows
  `MTProto client connected` or the reason (`MTProto client is not connected (attempt=N, error=…)`);
- with the client not connected, the commands answer "the MTProto client has not connected yet"
  instead of failing;
- every request has its own deadline (60 s for RPC, 3 min for downloads), read-only requests are retried;
- `NoUpdates: true` — the bot does not take updates away from the Bot API long polling, MTProto is used
  for RPC only;
- MTProto needs direct TCP access to Telegram datacenters on port 443 or a separate
  MTProto relay.

## Known quirks

- `ZAVTRA_PROXY` sets the proxy for ordinary HTTP requests and yt-dlp downloads.
  Bot API and MTProto use their own network clients.
- On `SIGTERM` or `SIGINT`, the bot stops receiving updates, cancels background
  reminders and waits up to 30 seconds for ongoing work.
- `/restart` calls `os.Exit(0)` — the restart must be handled by an external supervisor (`Restart=always`
  in systemd, `restart: always` in compose).
- The dispatcher reports message handler errors privately to the caller. Reports and logs replace the bot token with `TOKEN`.
- The AI commands (`/ai`, `/restartai`, `/setaisystem`) are commented out in `main.go`.

## Development

The project has used AI models since **October 16, 2026**. The Git history includes
commits that identify the model (`Made with the … model.`) and co-author
(`Co-authored-by`).

Models of the local Strata stack — configurations in `~/.strata/*.json`, engine
`~/.strata/engine/strata`, weights in `~/Strata-data/models`:

| Model (`model_name`) | What it is | In this repository |
|---|---|---|
| `swift-1.5-iq3_xxs` | Swift-1.5 Qwen3.8-Flash-Next GSQ RCO, IQ3_XXS quant (`ukisai/Swift-1.5-Qwen3.8-Flash-Next-GSQ-RCO-GGUF`) | test harness, MTProto/plural fixes, command tests, real `yt-dlp` tests for `/mp3` and `/download`, `.env` configuration, README |
| `qwen3.8-flash-next-iq3_xxs` | Qwen3.8-Flash-Next GSQ RCO, IQ3_XXS quant (`ISTA-DASLab/Qwen3.8-Flash-Next-GSQ-RCO-GGUF`) | `e55e505` (go:embed), `30415bd` (helper tests + `RandInt` fix) |
| `qwen3.8-flash-next` | the same model, before the separate quant | `4ab27c5` — the first AI commit (`bot_api_url` for all API calls) |
| `orcarouter-qwen3.8-flash-next-uncensored-iq3_xxs` | Qwen3.8-Flash-Next Uncensored, IQ3_XXS | configured in `~/.strata`, not applied to this code |

Alongside them the stack also has the vision projections `mmproj-Qwen3.8-Flash-Next-BF16.gguf` and
`mmproj-Swift-Qwen3.8-Flash-Next-BF16.gguf`, a draft model for speculative decoding `mtp-q2_0.gguf`,
and `~/.strata/data/gguf_fingerprints.json` describes other quantizations of the same models (Q2_0,
IQ2_XS, IQ3_XXS, IQ3_S, coder IQ1_M, unsloth UD-IQ4_XS / UD-Q4_K_XL).

## License

MIT (see `LICENSE`), © 2026 NexonSU. The license covers the source code of the bot.

What it does not cover:

- `assets/bonk.png` and `assets/hug.png` — third-party memes, their rights are not granted; details in
  [`assets/CREDITS.en.md`](assets/CREDITS.en.md). Before publishing the project, remove them or replace
  them with your own.
- The bot runs [FFmpeg](https://ffmpeg.org/legal.html) and [yt-dlp](https://github.com/yt-dlp/yt-dlp#licensing) as separate processes. FFmpeg uses the LGPL by default and yt-dlp source uses the Unlicense. Distribution terms depend on the components in each build.
- Almost all Go dependencies are MIT / BSD-3 / Apache-2.0 and compatible with MIT. The exception is
  `github.com/celestix/gotgproto` under **GPL-3.0**: it is linked into the binary, so distributing the
  built bot puts the whole work under GPL-3 (the sources have to be disclosed). Running the bot on your
  own server carries no obligation: GPL triggers on distribution, not on use.
