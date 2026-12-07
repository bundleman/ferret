## Changelog

### 0.18.0-r.9

### Added
- `directNavigation.lazyAttach` (CDP driver): `directNavigation` on `DOCUMENT()` params now also takes an object `{lazyAttach: {timeout, interval, url, title, waitReadyOnURL}}`. The tab is created straight on the target URL as with `directNavigation: true`, but no DevTools session is attached to it until the page comes to a verdict: an address matching a `url` pattern or a real title matching a `title` pattern, or until `timeout` (default 20000 ms) passes. Needed for anti-bot pages that score a live DevTools session on the tab during their check (ServicePipe). `directNavigation: true` and `false` work as before.
  - The tab is polled with `Target.getTargetInfo` through the browser connection every `interval` (default 300 ms) counted from the end of the previous poll; the first poll is made right away. Conditions combine as "any of", `url` is checked before `title`, and the end of `timeout`, also during a poll request, is not an error.
  - While a document has no title of its own, Chrome shows the tab address instead: without the scheme, the site root as the bare host, with some `%XX` sequences decoded, and for a while still the previous address. Such a placeholder does not match a `title` pattern as long as the address it shows was seen by a poll: the title is compared with the requested URL and with every address a poll has seen, whole, without the scheme and host only, after decoding valid `%XX` sequences on both sides. So a redirect or a protection step does not give a verdict while the page is still loading. A real title equal to one of these forms is taken for a placeholder too, so such a page gets no verdict by `title` and waits for `timeout`. The rule was checked on hosts in Latin letters only: for an internationalized domain Chrome may show the host in Unicode while the poll returns it as `xn--…`, and then a placeholder could give an early verdict. So could the placeholder of an address that lived shorter than `interval` and was seen by no poll.
  - Patterns use `*`, `?` and `\` and nothing else: unlike `ignore.resources.url` (gobwas/glob, which panics on an unpaired `{`), `[` and `{` are ordinary characters, and a pattern ending with an unpaired `\` is an error.
  - After the attach the driver waits only for the end of HTML parsing (`document.readyState` is not `loading`) and never for `complete`, which a page with long-running scripts may reach much later. Without any wait a page could be read in the middle of parsing. A stale context during the wait recreates the isolated world and repeats the call once per poll, as other waits do, and the wait fails if the repeated call hits a stale context too. Unlike `directNavigation: true`, any error of this wait fails the call and closes the tab. `waitReadyOnURL: false` skips the wait after a verdict by `url`; the wait for the first navigation event of a document not committed yet always stays.
  - Everything the driver does through the tab session applies from the attach on: `userAgent`, `headers`, `viewport`, `ignore` and a one-shot `evaluateArgs` (run before the wait for parsing). A script with `evaluateArgs.onEveryNewDocument` runs only in documents committed after the attach, so usually not in the document `DOCUMENT()` returns. The response of the main document is usually not seen: use `doc?.response`.
  - Errors are checked when the params are parsed, for any driver: the shape of `directNavigation`, unknown keys, types, empty patterns, `timeout`/`interval` not greater than zero or `interval` greater than `timeout`, `timeout` not less than the `DOCUMENT()` timeout, `waitReadyOnURL` without `url`, neither `url` nor `title` set, a pattern ending with an unpaired `\`, a `url` pattern matching the requested URL, an empty or `about:blank` document URL. Defaults are put in place before the checks. A query may swallow the error of `DOCUMENT()` with `?`, so a parse error of the object is also logged at warn level with the URL. A `directNavigation` that is neither a boolean nor an object now fails with "expected boolean or object" instead of "expected boolean", without a warn record.
  - A poll error or the end of the call's context during the wait closes the tab on a context of its own and fails the call; the original error text is kept, e.g. `the connection is closing`.
  - Each call with `lazyAttach` that opens a new tab writes one info record `lazyAttach document` to the ferret log, also when it fails: the tab id, whether it is incognito, the URL, how the wait ended (`url`, `title`, `timeout`, `poll_error`, `canceled` or `before_poll`), the pattern, the address and title at the verdict, whether a poll saw the tab attached, the wait time, whether the document was committed at the attach, the outcome and time of the wait for parsing (`ready`, `error`, `skipped`, `not_reached`), the result, the stage of a failure and its error.
  - `fetchMode`: the parameter acts when the pool opens a new tab and holds that place of the pool until the page is loaded; a reused tab is handed out as is and writes no record, nor does a call that ended while waiting for a free tab.
- `drivers.Params.LazyAttach`, `drivers.LazyAttach`, `drivers.DefaultLazyAttachTimeout`, `drivers.DefaultLazyAttachInterval`, `drivers.CompileLazyPattern`, `templates.DOMParsed`, `network.Manager.OnNavigationEvents` and `network.NavigationEventStream.Release`, which stops the stream without waiting for the document.
- `isolatedContext` (CDP driver): new optional boolean flag on `DOCUMENT()` params. When `true`, the tab of the call is opened in a new browser context that nothing else uses, so its cookies do not mix with those of other tabs. Without it every incognito tab of a driver shares one context, and tabs with `keepCookies: true` share the default one, so a session saved from a tab next to tabs of other sessions may carry their cookies. Default `false`.
  - The context is created with `Target.createBrowserContext` before the tab, with `disposeOnDetach`, so Chrome disposes it along with its tabs if the driver connection drops. The cookies of the call go to it, with `directNavigation` before the tab is created as usual. Works with and without `directNavigation` and `lazyAttach`.
  - The context is disposed with `Target.disposeBrowserContext` when the page is closed, after its tab, also when closing the tab failed, or at once if `DOCUMENT()` fails after the context was created. A page returned along with a load error has its context disposed already. The runtime closes only a document assigned to a variable (`LET`), so a document that is not keeps its tab and now its context too until the driver disconnects. The context is created on a context of its own bounded by the 5 s close timeout, not by the deadline of the call, and disposed at once if the call was canceled meanwhile, so a request the browser answers within that time does not leave a context behind; a call that comes already canceled does not ask for a context at all; a browser that does not answer in 5 s fails the call with `create a browser context: cdp.Target: CreateBrowserContext: context deadline exceeded`, and a context it creates later stays until the driver disconnects. A failed dispose is logged at warn level with the context id and the requested URL, unless the browser connection is closing. A call canceled while its context was being created returns up to 5 s after its deadline if the browser does not answer the create request, and up to 10 s if the browser answers it late and then does not answer the dispose (5 s for each), and cleanup after a failed call or in `Close` takes up to 5 s more than before.
  - Each call starts with an empty cache and its own renderer processes, so it costs more memory, CPU and traffic than a call in a shared context: see "Resources and speed" below.
  - `isolatedContext: true` with `keepCookies: true` or `fetchMode: true` fails when the params are parsed, for any driver, and the error is also logged at warn level with the URL, since a query may swallow it with `?`. `Driver.Open` of the CDP driver refuses the same combinations in `drivers.Params`; the HTTP driver and `cdp.LoadHTMLPage` ignore the field. The `lazyAttach document` record gets the field `isolated`; an isolated call is always written as incognito.
- `drivers.Params.IsolatedContext`.
- Runtime: every `Program.Run` gets its own log identifier, the field `run_id` (32 hex characters, from `crypto/rand`), and the logger of that run carries it, so every record written through that logger does too, including the driver records of this run. A caller may pass `run_id` in `runtime.WithLogFields`, but it is replaced: a field shared by concurrent runs would tie their records together. The caller's map is copied, never changed. A page of a `fetchMode` tab that the pool hands out again keeps the logger of the query that opened it, as on 0.18.0-r.7, so its own records (`cdp_page`, the network and the DOM managers) carry the `run_id` of that earlier query; the `reused a fetchMode tab` record, like every record of the current query, carries the current one.
  - For example, a query that opens a `fetchMode` tab gets the pool record (`opened a new fetchMode tab` or `reused a fetchMode tab`) and any record the query writes with `PRINT` under one `run_id`, so the tab a record belongs to and what that run saw can be read together. Without it the two records are told apart only by time and by the fields a policy chooses to pass in, while several threads of several processes run at once. Both records are written at debug level, so the pair appears when the log level lets debug through and not at info and above; ferret decides by its own numeric level, where `0` and `-1` pass debug.
  - The identifier is not secret and is meant for joining log records, not for security. A returned error of `crypto/rand.Read` is ignored, so it does not fail the query; on Go 1.24 and newer that read ends the process itself instead of returning an error.

#### Using `lazyAttach` and `isolatedContext`

Both are off by default, and a query that sets neither works as on 0.18.0-r.8. The full list of keys and checks is in the `@param` block of `DOCUMENT()` and in the entries above.

**When `lazyAttach` helps.** A page sits behind an anti-bot check that runs in the page before the content shows up, and the outcome of the check is visible from outside the page: the address (a blocked client is sent to a captcha page) or the title (the content page has one, the check page has none or another one). It helps only if the check scores the browser before that verdict and stops watching after it. A check that keeps watching the loaded page still sees the session attached after the verdict. A page that waits for a click or a form before its verdict gets none and is attached at the end of `timeout`. Whether a site needs it is told by pairs of calls with and without `lazyAttach` through the same proxy. `timeout` must be longer than the check takes on the site: a wait that ends during the check attaches in the middle of it. A page without such a check gains nothing and loses what the attach used to give from the start: usually the response of the main document, `userAgent`, `headers` and `ignore` on the requests made before the attach, and `onEveryNewDocument` scripts in the returned document.

**When `isolatedContext` helps.**
- Several `DOCUMENT()` calls run at the same time in one browser, and each carries a session of its own: saved cookies of a login, of a region or of a passed anti-bot check. Without the param, the incognito tabs of a driver share one context, and `keepCookies: true` tabs share the default context of the browser with every such tab of every client of that browser. A cookie one tab gets, from the site, from a script or from the `cookies` of another call, is then seen, sent and overwritten by the others.
- A call reads the cookies of its page back to save the session (`doc.cookies` returns the cookies of the browser context of the tab, of all sites, one per name).
- A call must start without the cookies that earlier calls of the driver left in its incognito context.

It is not needed when the calls of a browser run one at a time and the cookies of one call do no harm to the next, or when a query wants cookies to carry over between calls, which is what `keepCookies: true` is for.

**Example: a page behind a check.** The check page of the site has no title of its own, and a blocked client is sent to an address with `/captcha/`:

```fql
LET doc = DOCUMENT(@url, {
    driver: "cdp",
    timeout: 30000,
    directNavigation: {
        lazyAttach: {url: ["*/captcha/*"], title: ["*"], waitReadyOnURL: false, timeout: 20000}
    }
})

RETURN CONTAINS(doc.url, "/captcha/") ? NONE : INNER_HTML(doc)
```

A captcha address ends the wait, and the document is returned without waiting for HTML parsing, since the address alone tells the outcome. A real title ends it once the content page has one (`["*"]` matches any title, but not Chrome's placeholder of an address a poll has seen), and the driver then waits for the end of parsing. If neither comes within 20000 ms, the driver attaches anyway and waits for parsing within what is left of the 30000 ms of the call, that is 30000 − 20000 = 10000 ms at most. `DOCUMENT()` does not tell which verdict came: the query checks the address or the content itself, and the `lazyAttach document` log record has the verdict.

**Example: a saved session next to other sessions.** The session is replayed in a context of its own, and its cookies are read back to be saved again:

```fql
LET doc = DOCUMENT(@url, {
    driver: "cdp",
    isolatedContext: true,
    cookies: @session,
    directNavigation: {lazyAttach: {title: ["*"]}}
})

RETURN {html: INNER_HTML(doc), cookies: doc.cookies}
```

The context exists for this call only, so `doc.cookies` holds the cookies of `@session` and those the site set during this call, and none of other tabs. It keeps one cookie per name, so same-named cookies of other domains or paths overwrite each other, and its JSON names the flags `http_only`, `same_site` and `max_age` while the `cookies` param reads `httpOnly`, `sameSite` and `maxAge`: map the keys before replaying the set. With `keepCookies: true` instead, the same query would read the default context shared by every `keepCookies` tab of the browser. The document is assigned with `LET`, so the runtime closes the page at the end of the query, which disposes the context. A query that swallows the error of `DOCUMENT()` with `?` still gets a warn record for a broken `lazyAttach` object or for `isolatedContext` together with `keepCookies: true` or `fetchMode: true`.

**How the params combine.** The browser context of the tab depends on `keepCookies`, `isolatedContext` and `fetchMode`:

| Params of the call | Browser context of the tab | `lazyAttach document` record |
|---|---|---|
| neither `keepCookies: true` nor `isolatedContext: true`, a driver without `WithKeepCookies()` | the incognito context of the driver, shared by all its incognito tabs | `incognito: true`, `isolated: false` |
| `keepCookies: true`, or any call without `isolatedContext: true` to a driver created with `WithKeepCookies()` | the default context of the browser, shared by every such tab of every client of the browser | `incognito: false`, `isolated: false` |
| `isolatedContext: true`, with any driver options | a new context of the call, disposed with the page | `incognito: true`, `isolated: true` |
| `isolatedContext: true` with `keepCookies: true` or `fetchMode: true` | none: `DOCUMENT()` fails when the params are parsed and writes a warn record; `Driver.Open` refuses the same `drivers.Params` | none |
| `fetchMode: true`, a tab the pool opens | as in the first two rows, by `keepCookies`; `keepCookies` tabs and incognito tabs never share a pool | written if `lazyAttach` is set |
| `fetchMode: true`, a reused tab | the context the tab was opened in; the params of the call are not applied | none |

- The `cookies` of the call go to the context of the tab. With `directNavigation` (`true` or the object) they are set on the context before the tab is created, without it through the session of the tab before `Page.navigate`.
- `directNavigation` decides how the tab is opened and attached: `false` opens `about:blank`, attaches and navigates; `true` creates the tab on the URL and attaches at once; `{lazyAttach: {...}}` creates it on the URL and attaches after the verdict. `isolatedContext` works with all three.
- `disableRuntime` acts with `lazyAttach` as without it, on the session opened at the attach.
- `isolatedContext` changes only the browser context of the tab: `userAgent`, `headers`, `viewport`, `ignore`, `evaluateArgs` and `disableRuntime` act as without it. `userAgent`, `headers`, `viewport`, `ignore` and `evaluateArgs` apply from the attach on.
- The `timeout` of `DOCUMENT()` must be greater than `lazyAttach.timeout`, and what is left of it after the verdict bounds the wait for the document and its parsing, as in the first example. The wait for a verdict runs under the same deadline, after everything the call does before it: the wait for a free `fetchMode` tab, the driver connection, creating an isolated context and the tab. If the deadline comes first, the call fails with the verdict `canceled` and closes the tab instead of attaching. E.g. a call with `timeout` 60000 that waited 45000 ms for a free `fetchMode` tab has 60000 − 45000 = 15000 ms left, less than the default `lazyAttach.timeout` of 20000.
- The HTTP driver uses neither param, but `DOCUMENT()` checks both for any driver, so a broken `lazyAttach` object or a conflicting `isolatedContext` fails with the HTTP driver too. `cdp.LoadHTMLPage` ignores `isolatedContext`.
- A document that is not assigned to a variable is never closed by the runtime: its tab stays open, and with `isolatedContext` its context too, until the driver disconnects, or until Chrome restarts for a tab in the default context (`keepCookies: true`).

**Resources and speed.**
- `lazyAttach` adds no browser resources. While it waits, the page loads as it would anyway, no session lives on the tab, and the driver sends one `Target.getTargetInfo` per `interval` through the browser connection: at the default 300 ms and 20000 ms, at most 67 polls (at 0, 300, …, 19800 ms).
- `lazyAttach` attaches at most `interval` plus the time of one poll after the page comes to its verdict, and then waits only for the end of HTML parsing, not for the end of the load that `directNavigation: true` waits for. A page that never comes to a verdict costs the whole `timeout` on every call before the attach, and a new `fetchMode` tab holds its place in the pool meanwhile.
- `isolatedContext` costs memory, CPU and traffic on every call, because each context starts with an empty cache and takes renderer processes of its own. A tab takes about 12–30 MB of memory and 0.2–0.4 s of CPU more than in a shared context, a few more renderer processes run at the same time, and the resources of the page come from the network on every call instead of the cache, several times the traffic of a repeated call in a shared context. Under a memory limit the extra memory grows with the tabs open at the same time: 20 such tabs take 20 × 12 = 240 MB to 20 × 30 = 600 MB more. A page that goes through an anti-bot check keeps its tab and context longer.
- `isolatedContext` adds one request to the browser before the tab (`Target.createBrowserContext`) and one after the page is closed (`Target.disposeBrowserContext`). The page loads without a cache, so its load time grows with what it has to download.

### Changed
- CDP driver: "failed to close browser page after a failed load" is logged at trace level instead of warn. It is frequent in production logs, and ferret prints nothing below debug at log level 0, so the message no longer appears there.

### 0.18.0-r.8

### Fixed
- CDP driver: the goroutine behind a navigation event stream leaked whenever its reader stopped reading. `WaitForNavigation` takes the first matching event, cancels its context and closes the stream; if the goroutine was waiting in `Recv` at that moment, `Recv` failed and the goroutine blocked forever sending the error into a channel nobody read. The same happened to a navigation event that arrived after a reader had taken the one it waited for, like the wait for a document commit with `directNavigation`, or a `history.pushState` of a single-page app. Both the frame and the within-document branches were affected. In production a pprof dump of the six downloader pods on 0.18.0-r.5 counted 22,000 of their 35,000 goroutines stuck on these sends, and the goroutines of a downloader pod grow with its age, ~300 an hour (2,400 → 13,000 in 36 hours on 0.18.0-r.7). The pods' memory grows along with them until they are OOM-killed at the 3 GB limit every 1.5–2 days; that this leak is what holds the memory is to be confirmed after the release. The stream now sends through the new `events.Send`, so the goroutine exits once its context is done.
  - The goroutine of `WaitForNavigation` and of the `directNavigation` commit wait now exits as soon as they return: the latter reads the stream on a context of its own and cancels it right after the first event, as `WaitForNavigation` does on return. `WAITFOR EVENT` cancels its own context when it returns, which releases the goroutine as well.
- CDP driver: the generic CDP event stream behind `WAITFOR EVENT` had the same blocking send and now uses `events.Send` too.

### Changed
- Event streams of the CDP driver: a message is handed to a reader that is waiting for it, even if the context is done by then, but a message sent after the context is done while nobody is reading is dropped instead of blocking the stream's goroutine. Before, every message was eventually delivered to a reader that came back for it after the context was done.

### 0.18.0-r.7

### Added
- `fetchMode` (CDP driver): new optional boolean flag on `DOCUMENT()` params. When `true`, the tab is not closed when the query ends: it goes back to a pool, and the next `DOCUMENT()` with the same `fetchPoolKey` gets this tab as is, without navigation. Lets a query fetch data from inside a page that is already warmed up (anti-bot token, cookies, local storage) instead of loading it again. Needed for Wildberries: the WBAAS token lives from 30 seconds to a few minutes, and loading the product page on every query costs 3–15 seconds, while a request from an open page takes ~0.1 second. Default `false`.
  - `fetchPoolKey` (default `"default"`) groups tabs that can replace each other, e.g. a proxy. `fetchPoolSize` (default `1`) limits open tabs per key; a query that finds every tab busy waits for one up to `timeout`.
  - A tab serves one query at a time. It is closed and reopened after `fetchMaxUses` queries (default `500`), after `fetchMaxAge` seconds (default 30 minutes; unlike `timeout`, which is in milliseconds), when it stops answering `Page.getFrameTree`, or when the previous query left it on Chrome's error page.
  - The tab goes back to the pool when the runtime closes it at the end of the query, which happens only for a document assigned to a variable (`LET doc = DOCUMENT(...)`). A lease that is never returned is taken back after 10 minutes and the tab is closed. The limit applies to every lease: a query that holds a `fetchMode` tab for more than 10 minutes loses it, and its next calls on the page fail.
  - Idle tabs are closed after 10 minutes without a query, and a pool nobody asked for in 10 minutes is dropped, so rotating pool keys do not leave live tabs behind.
  - A new tab is opened the ordinary way on the `DOCUMENT()` URL, so `directNavigation` and other params apply to it. A reused tab keeps its URL, cookies, headers and the rest of the params it was opened with: refreshing it is up to the query (e.g. `NAVIGATE()`), and anything that must differ between queries belongs in `fetchPoolKey`. `keepCookies` tabs and incognito tabs never share a pool.
  - A reused tab is logged at debug level with the pool key, the requested URL and the tab's current URL, so a query that got a tab meant for another URL can be spotted.
  - A reused tab keeps the logger of the query that opened it: fields set with `runtime.WithLogFields` for later queries do not reach the page's own log records.
  - Pool size and limits are taken from the first `DOCUMENT()` that created the pool of the key. Opening the same key twice in one query with `fetchPoolSize` 1 waits for itself until `timeout`.

### Changed
- Runtime: a value assigned to several variables is closed once at the end of the query. Before, it was closed once per variable; for a `fetchMode` tab the second `Close` could hand back a tab that another query had taken in the meantime. Only pointers are checked, through a set, so registering a value stays O(1): 50,000 values register in ~11 ms against 3–5 ms before.
- CDP driver: the incognito browser context is created with `disposeOnDetach`, so Chrome disposes it with all its tabs when the driver's connection drops (the process exits or crashes without `Close`). Before, such tabs stayed open in a shared browser after every restart of the caller; with `fetchMode` they are live pages that keep running scripts. Checked on a live browser: a process that exits without `Close` leaves no tabs behind. A driver created with `WithKeepCookies()` uses the default context and is not affected.

### Fixed
- CDP driver, `fetchMode`: a tab left without a main frame (the root document reload after a navigation timed out) went back to the pool and every next query on it panicked on a nil document. The pool health check now drops such a tab and opens a new one.

### 0.18.0-r.6

### Fixed
- CDP driver: a tab that ended up on Chrome's error page was never closed. After a failed navigation (e.g. `net::ERR_HTTP_RESPONSE_CODE_FAILURE` on a 403 with an empty body) Chrome swaps the tab to its error page and `Page.close` answers "Not attached to an active page", so the tab stayed open for good. Now the target itself is closed with `Target.closeTarget` when `Page.close` fails, both when the first load of `DOCUMENT()` fails and when a page is closed at the end of a query. If the tab cannot be closed either way, a warning with the load error and both close errors is logged; before, the close error was built without a message and zerolog dropped it. On a live browser: 3 failed loads and 3 pages closed on an error page left 6 tabs open before the fix and none after. In production the Wildberries bundles collected 200–750 such tabs between restarts and were OOM-killed every 25–40 minutes.
- CDP driver: two more ways a tab was left open. If enabling the CDP domains of a new tab failed, `LoadHTMLPage` returned before its cleanup was registered, so neither the tab nor its connection was closed; the cleanup is now registered first. If attaching to a just created tab (`session.Dial`) failed, the tab stayed open; it is now closed with `Target.closeTarget` on a context of its own, since the query's context may be what made the attach fail.
- CDP driver: `Page.close` had no time limit. It now gives up after 5 seconds, like the `Target.closeTarget` fallback, so a tab that does not answer cannot hold up whoever closes it.

### 0.18.0-r.5

### Added
- `directNavigation` (CDP driver): new optional boolean flag on `DOCUMENT()` params. When `true`, the tab is created straight on the target URL via `Target.createTarget(url)` instead of opening `about:blank` and then issuing `Page.navigate`. Cookies are applied to the browser context with `Storage.setCookies` before the target exists, so they still reach the first request. Needed for anti-bot systems that score the blank-page-then-navigate pattern under a live CDP session (ServicePipe: 8 challenges out of 9 with the default flow, 0 out of 6 with this one, same machine and IP). Default `false`.
  - A one-shot `evaluateArgs.expression` still runs: with no `Page.navigate` call to hang it on, it is executed right after the document commit instead.
  - Note: `userAgent`, `headers` and `viewport` are session-level overrides applied after the target is created, so with `directNavigation` they do not affect the first request — only subsequent navigations within the page.

### 0.18.0-r.4

### Added
- CDP driver: automatic recovery from stale execution contexts. When Chrome destroys an isolated world after a navigation, reload, or anti-bot redirect, the runtime now recreates the world and retries the failed call once. A refresh hook re-resolves the root document's `RemoteObjectID`, so the same `HTMLDocument` instance stays usable across reloads instead of returning `Cannot find context with specified id (code = -32000)`.
- CDP driver: `HTMLElement` DOM operations (`GetInnerHTML`, `QuerySelector`, `QuerySelectorAll`, `GetAttribute`, `SetValue`, and all other template-backed methods) transparently rebuild their arguments with the refreshed ObjectID when the first attempt fails with `Argument should belong to the same JavaScript world as target object`.
- CDP driver: `WAIT_ELEMENT`, `WAIT_CLASS`, `WAIT_ATTRIBUTE`, `WAIT_STYLE` and related waiters rebuild the polled expression on every iteration through `events.NewEvalWaitTaskBuilder`, so they survive isolated-world recreation mid-poll.
- `evaluateArgs.onEveryNewDocument` (CDP driver): new optional flag on `DOCUMENT()` params. When set to `true`, the user script is registered via `Page.addScriptToEvaluateOnNewDocument` and executes on every new document (initial load, back/forward, reload, client-side redirect) before page scripts. Required for anti-bot pages that reload the client (DDoS-Guard and similar) where a one-shot `Runtime.Evaluate` would be wiped out. Default remains `false` to preserve the legacy single-shot behaviour.
- Public helpers in `pkg/drivers/cdp/eval`: `IsStaleContextErr`, `IsStaleObjectErr`, `IsStaleErr`, `Runtime.RefreshContext`, `Runtime.SetRefreshHook`. They allow higher layers to opt into the stale-context recovery loop.
- `disableRuntime` (CDP driver): new optional boolean flag on `DOCUMENT()` params. When `true`, the CDP driver skips `Runtime.enable` for that navigation, so the page loads without switching V8 into debug mode — needed to pass JS-challenge anti-bots (ServicePipe). Enabled per-document from FQL; default `false`.

### Changed
- `pkg/drivers/cdp/eval.Runtime` now stores the frame id it was created for, so the isolated world can be recreated on demand without a new `dom.Manager` call.
- `dom.Manager.LoadDocument` registers a refresh hook that re-evaluates `() => document` and updates the root element's `RemoteObjectID` after a world swap.

### 0.16.6

### Fixed
- Invalid XPath evaluation in HTTP driver [#725](https://github.com/MontFerret/ferret/pull/725)
- Go routines leakage [#726](https://github.com/MontFerret/ferret/pull/726)

### Updated
- Small tweak in FQL Parser for FQL Formatter [#723](https://github.com/MontFerret/ferret/pull/723)

### 0.16.5

### Fixed
- Query fails if an element is not found (regression) [#722](https://github.com/MontFerret/ferret/pull/722)

### Updated
- Small tweak in FQL Parser for FQL Formatter [#723](https://github.com/MontFerret/ferret/pull/723)

### 0.16.4

### Fixed
- Fixed inability to parse custom date formats with DATE function [#720](https://github.com/MontFerret/ferret/pull/720)

### 0.16.3

### Fixed
- Panic during XPath execution by HTTP driver [#715](https://github.com/MontFerret/ferret/pull/715)

### 0.16.2

### Fixed
- Unable to use dynamic values in LIMIT clause [#706](https://github.com/MontFerret/ferret/pull/706)
- HTTP driver does not allow to override header values [#707](https://github.com/MontFerret/ferret/pull/707), [#709](https://github.com/MontFerret/ferret/pull/709)
- Cleaned up deps [#710](https://github.com/MontFerret/ferret/pull/710), [#711](https://github.com/MontFerret/ferret/pull/711)

### 0.16.1

### Fixed
- Logical precedence in ternary operator condition [#704](https://github.com/MontFerret/ferret/pull/704)

### 0.16.0

### Added
- New ``WAITFOR EVENT`` syntax [#590](https://github.com/MontFerret/ferret/pull/590)
- Support of optional chaining [#634](https://github.com/MontFerret/ferret/pull/634)
- Tracing to CDP driver [#648](https://github.com/MontFerret/ferret/pull/648)
- Support of errors suppression in function calls [#652](https://github.com/MontFerret/ferret/pull/652)
- Support of error suppression in inline expressions [#671](https://github.com/MontFerret/ferret/pull/671)
- Support of XPath selectors throughout drivers API [#657](https://github.com/MontFerret/ferret/pull/657)
- Zero-allocation in ``FOR`` loops returning ``NONE`` [#673](https://github.com/MontFerret/ferret/pull/673)
- Ignorable ``_`` variable [#673](https://github.com/MontFerret/ferret/pull/673)

### Changed
- Updated Root API [#622](https://github.com/MontFerret/ferret/pull/622)
- Increased websocket maximum buffer size in CDP driver [#648](https://github.com/MontFerret/ferret/pull/648)

### Fixed
- ``values.Parse`` does not parse int64 [#621](https://github.com/MontFerret/ferret/pull/621)
- CPU leakage [#635](https://github.com/MontFerret/ferret/pull/635), [90792bc](https://github.com/MontFerret/ferret/pull/648/commits/90792bcf3cd0b95075988aafe5d1c5072f2985bc)
- Nil pointer exception [#636](https://github.com/MontFerret/ferret/pull/636)
- Use of deprecated CDP API methods [#637](https://github.com/MontFerret/ferret/pull/637)
- HTTP driver makes multiple requests [#642](https://github.com/MontFerret/ferret/pull/642)
- Log level is ignored [aeb1247](https://github.com/MontFerret/ferret/commit/aeb1247ab34c3107b66ef76cfedde0c747904889)

#### Dependencies 
- Upgraded github.com/mafredri/cdp
- Upgraded github.com/antchfx/xpath
- Upgraded github.com/PuerkitoBio/goquery
- Upgraded github.com/rs/zerolog

#### Other
- Dropped support of Go 1.13 [0cb7623](https://github.com/MontFerret/ferret/commit/0cb7623a7fca00cc044ba3b62822b78557d96f2f)
- New Eval API in CDP driver [#651](https://github.com/MontFerret/ferret/pull/651), [#658](https://github.com/MontFerret/ferret/pull/658)

### 0.15.0
#### Added
- Support of document charset in HTTP driver [#609](https://github.com/MontFerret/ferret/pull/609)
- ``Walk`` method to FQL Parser [80c278e](https://github.com/MontFerret/ferret/commit/80c278ec6c783e29a8df12865da8208d1c148c65)
- Possibility to send keyboard events like 'Enter' or 'Shift' [#618](https://github.com/MontFerret/ferret/pull/618)

#### Changed
- Moved CLI to a separate repository [#608](https://github.com/MontFerret/ferret/pull/608)

#### Fixed
- Passing headers and cookies to HTTP driver [#614](https://github.com/MontFerret/ferret/pull/614)
- Reading property of anyonymous object [#616](https://github.com/MontFerret/ferret/pull/616)
- Clearing input text containing special characteers [#619](https://github.com/MontFerret/ferret/pull/619)

### 0.14.1
#### Fixed
- Parsing HTTP headers and cookies [#598](https://github.com/MontFerret/ferret/pull/598)
- Parsing cookie expiration datetime [#602](https://github.com/MontFerret/ferret/pull/602)

### 0.14.0
#### Added
- Support of History API [#584](https://github.com/MontFerret/ferret/pull/584)
- Support of custom http transport in HTTP driver [#586](https://github.com/MontFerret/ferret/pull/586)
- ``LIKE`` operator [#591](https://github.com/MontFerret/ferret/pull/591)
- Support of ignoring page resources [#592](https://github.com/MontFerret/ferret/pull/592)
- Support of handling non-200 status codes in HTTP driver [#593](https://github.com/MontFerret/ferret/pull/593)
- ``DOCUMENT_EXISTS`` function [#594](https://github.com/MontFerret/ferret/pull/594)

#### Fixed
- ``RAND(0,100)`` always same result [#579](https://github.com/MontFerret/ferret/pull/579)
- Element.children always returns empty array [#580](https://github.com/MontFerret/ferret/pull/580)
- Passing parameters with a nested nil structure leads to panic [#587](https://github.com/MontFerret/ferret/pull/587)

### 0.13.0
#### Added
- ``WHILE`` loop and ``ATTR_QUERY`` function [#567](https://github.com/MontFerret/ferret/pull/567)
- Support of Element.nextElementSibling and Element.previousElement [#569](https://github.com/MontFerret/ferret/pull/569)
- Support of Element.getParentElement [#571](https://github.com/MontFerret/ferret/pull/571)
- Support of computed styles [#570](https://github.com/MontFerret/ferret/pull/570)

#### Fixed
- HTML escaping [#573](https://github.com/MontFerret/ferret/pull/573)

#### Updated 
- Upgraded CDP client [#536](https://github.com/MontFerret/ferret/pull/563)
- Upgraded GoQuery [#562](https://github.com/MontFerret/ferret/pull/562)
- Upgraded XPath [#572](https://github.com/MontFerret/ferret/pull/572)

### 0.12.1
#### Fixed
- Missing regexp FILTER operator [#558](https://github.com/MontFerret/ferret/pull/558)
- Open tabs on page load error [#564](https://github.com/MontFerret/ferret/pull/564)
- Docs for WAIT_NAVIGATION [#557](https://github.com/MontFerret/ferret/pull/557)

### 0.12.0
#### Added
- iFrame navigation handling [#535](https://github.com/MontFerret/ferret/pull/535)
- ``FRAMES`` function for fast frame lookup [#535](https://github.com/MontFerret/ferret/pull/535)
- Assertion library [#526](https://github.com/MontFerret/ferret/pull/526)

#### Changed
- Removed property caching and tracking [#531](https://github.com/MontFerret/ferret/pull/531)
- Updated dependencies [#528](https://github.com/MontFerret/ferret/pull/528), [#525](https://github.com/MontFerret/ferret/pull/525)
- ``IO::FS::WRITE`` accepts any type as a file content [#544](https://github.com/MontFerret/ferret/pull/544)
- Print errors on stderr [#539](https://github.com/MontFerret/ferret/pull/539)

#### Fixed
- ``WAIT`` does not respect cancellation signal [#524](https://github.com/MontFerret/ferret/pull/524)
- Missed ``DATE_COMPARE`` [#537](https://github.com/MontFerret/ferret/pull/537)
- Spelling [#534](https://github.com/MontFerret/ferret/pull/534)
- ``SCREENSHOT`` param type check [#545](https://github.com/MontFerret/ferret/pull/545)
- Wrong base for int formatter [e283722](https://github.com/MontFerret/ferret/commit/e283722d37f392f755ace2a42232c0d4b37d1838)

### 0.11.1
#### Fixed
- Fixed use of unquoted scroll options [#521](https://github.com/MontFerret/ferret/pull/521)
- Upgraded ANTLR version [#517](https://github.com/MontFerret/ferret/pull/517)


### 0.11.0
#### Added
- USE statement. [#470](https://github.com/MontFerret/ferret/pull/470)
- Scroll options. [#471](https://github.com/MontFerret/ferret/pull/471)
- Functions for working with file paths. [#505](https://github.com/MontFerret/ferret/pull/505)
- Fuzzer. [#501](https://github.com/MontFerret/ferret/pull/501)

## Updated
- ``DECODED_URI_COMPONENT`` decodes unicode symbols now. [#499](https://github.com/MontFerret/ferret/pull/499) 
- Dependencies. [87265cf](https://github.com/MontFerret/ferret/commit/87265cf470c4b614d144706020729dd453620a0c)

# Fixed
- ``RAND`` always returns same result . [#484](https://github.com/MontFerret/ferret/pull/484)
- ``RAND`` does not work on Windows. [#497](https://github.com/MontFerret/ferret/pull/497)
- ``IO::FS::WRITE`` does not add read permissions. [#494](https://github.com/MontFerret/ferret/pull/494)
- Unable to use keywords in namespaces. [#481](https://github.com/MontFerret/ferret/pull/481)

### 0.10.2
#### Updated
- Updated dependencies. [#466](https://github.com/MontFerret/ferret/pull/466) [#467](https://github.com/MontFerret/ferret/pull/467)

### 0.10.1
#### Fixed
- Added string functions with correct names. [#461](https://github.com/MontFerret/ferret/pull/461)
- Added missed datetime library. [#462](https://github.com/MontFerret/ferret/pull/462)

### 0.10.0
#### Added
- Response information to drivers. [#391](https://github.com/MontFerret/ferret/pull/391), [#450](https://github.com/MontFerret/ferret/pull/450)
- Compilation check whether parameter values are provided. [#396](https://github.com/MontFerret/ferret/pull/396)
- Allowed HTTP response codes to HTTP driver. [#398](https://github.com/MontFerret/ferret/pull/398)
- IO functions to standard library. [#403](https://github.com/MontFerret/ferret/pull/403), [#405](https://github.com/MontFerret/ferret/pull/405), [#452](https://github.com/MontFerret/ferret/pull/452)
- Compilation check whether a variable name is unique. [#416](https://github.com/MontFerret/ferret/pull/416)
- Loading HTML page into memory. Supported by all drivers. [#413](https://github.com/MontFerret/ferret/pull/434)

#### Fixed
- Fixes in HTTP driver. [#390](https://github.com/MontFerret/ferret/pull/390)
- Inability to handle redirects correctly. [#432](https://github.com/MontFerret/ferret/pull/432)
- XPath selector gives faulty output. [#435](https://github.com/MontFerret/ferret/pull/435)
- Typos in README and comments. [#446](https://github.com/MontFerret/ferret/pull/446)
- ``PAGINATION`` fails during redirects. [#448](https://github.com/MontFerret/ferret/pull/448)

#### Changed
- Made FQL keywords case insensitive. [#393](https://github.com/MontFerret/ferret/pull/393)
- Performance boost in EventBroker. [#402](https://github.com/MontFerret/ferret/pull/402), [#407](https://github.com/MontFerret/ferret/pull/407), [#408](https://github.com/MontFerret/ferret/pull/408)
- Updated dependencies.


### 0.9.0
#### Added
- ``INPUT_CLEAR`` function to clear input's value. [#366](https://github.com/MontFerret/ferret/pull/366)
- Support of tick for string literals. [#367](https://github.com/MontFerret/ferret/pull/367)
- Support of default headers and cookies. [#372](https://github.com/MontFerret/ferret/pull/372)
- Support of use of params in dot notation. [#378](https://github.com/MontFerret/ferret/pull/378)
- Optional count param to ``CLICK`` function. [#377](https://github.com/MontFerret/ferret/pull/377)
- ``BLUR`` function. [#379](https://github.com/MontFerret/ferret/pull/379)

#### Fixed
- Tabs don't get closed on page load error. [#359](https://github.com/MontFerret/ferret/pull/359)
- ``CLICK`` function does not allow to use element with a selector. [#355](https://github.com/MontFerret/ferret/pull/355)
- Unable to use member expression right after a function call. [#368](https://github.com/MontFerret/ferret/pull/368)

#### Changed
- Updated zerolog. [#352](https://github.com/MontFerret/ferret/pull/352)
- Runtime ``Object`` and ``Array`` values implement ``core.Getter`` interface. [#353](https://github.com/MontFerret/ferret/pull/353)
- Externalized default timeout values. [#371](https://github.com/MontFerret/ferret/pull/371) 
- Refactored ``drivers.HTMLDocument`` and ``drivers.HTMLElement`` interfaces. [#376](https://github.com/MontFerret/ferret/pull/376), [#375](https://github.com/MontFerret/ferret/pull/375)

### 0.8.3
#### Fixed
- Unable to click by selector using an element.

### 0.8.2
#### Fixed
- Scrolling position is not centered. [#343](https://github.com/MontFerret/ferret/pull/343)
- Unable to set custom logger fields. [#346](https://github.com/MontFerret/ferret/pull/346)
- Fixed ``INNER_HTML``, ``INNER_TEXT``, ``INNER_HTML_SET``, ``INNER_TEXT_SET`` functions. [#347](https://github.com/MontFerret/ferret/pull/347)
- Unable to set custom headers. [#348](https://github.com/MontFerret/ferret/pull/348)

### 0.8.1
#### Fixed
- Added existence check to ``CLICK`` and ``CLICK_ALL`` functions. [#341](https://github.com/MontFerret/ferret/pull/341)
- Added a check whether an element is in the viewport before scrolling. [#342](https://github.com/MontFerret/ferret/pull/342)

### 0.8.0
#### Added
- Delay randomization for inputs. [#283](https://github.com/MontFerret/ferret/pull/283)
- Namespace support. [#269](https://github.com/MontFerret/ferret/pull/296)
- iframe support. [#315](https://github.com/MontFerret/ferret/pull/315)
- Better emulation of user interaction. [#316](https://github.com/MontFerret/ferret/pull/316), [#331](https://github.com/MontFerret/ferret/pull/331)
- ``ESCAPE_HTML``, ``UNESCAPE_HTML`` and ``DECODE_URI_COMPONENT`` functions. [#318](https://github.com/MontFerret/ferret/pull/318)
- XPath support. [#322](https://github.com/MontFerret/ferret/pull/322)
- Regular expression operator. [#326](https://github.com/MontFerret/ferret/pull/326)
- ``INNER_HTML_SET`` and ``INNER_TEXT_SET`` functions. [#329](https://github.com/MontFerret/ferret/pull/329)
- Possibility to set viewport size. [#334](https://github.com/MontFerret/ferret/pull/334)
- ``FOCUS`` function. [#340](https://github.com/MontFerret/ferret/pull/340)

#### Changed
- ``RAND`` accepts optional upper and lower limits. [#271](https://github.com/MontFerret/ferret/pull/271)
- Updated CDP definitions. [#328](https://github.com/MontFerret/ferret/pull/328) 
- Logic of iterator termination. [#330](https://github.com/MontFerret/ferret/pull/330)

#### Fixed
- Order of arguments in ``SCROLL`` function. [#269](https://github.com/MontFerret/ferret/pull/269)
- The command line parameter "--param" does not support colon. [#282](https://github.com/MontFerret/ferret/pull/282)
- Race condition during ``WAIT_NAVIGATION`` call. [#281](https://github.com/MontFerret/ferret/pull/281)
- Arithmetic operators. [#298](https://github.com/MontFerret/ferret/pull/298)
- Missed UA setting for HTTP driver. [#318](https://github.com/MontFerret/ferret/pull/318)
- Improper math operator used in calculating page load timeout. [#319](https://github.com/MontFerret/ferret/pull/319)
- Wrong function names in README. [#321](https://github.com/MontFerret/ferret/pull/321)
- JSON serialization for HTTPHeader type. [#323](https://github.com/MontFerret/ferret/pull/323)

### 0.7.0
#### Added
- Autocomplete to CLI [#219](https://github.com/MontFerret/ferret/pull/219).
- New mouse functions - ``MOUSE(x, y)`` and ``SCROLL(x, y)`` [#237](https://github.com/MontFerret/ferret/pull/237).
- ``WAIT_NO_ELEMENT``, ``WAIT_NO_CLASS`` and ``WAIT_NO_CLASS_ALL`` functions [#249](https://github.com/MontFerret/ferret/pull/249).
- Computed ``HTMLElement.style`` property [#255](https://github.com/MontFerret/ferret/pull/255).
- ``ATTR_GET``, ``ATTR_SET``, ``ATTR_REMOVE``, ``STYLE_GET``, ``STYLE_SET`` and ``STYLE_REMOVE`` functions [#255](https://github.com/MontFerret/ferret/pull/255).
- ``WAIT_STYLE``, ``WAIT_NO_STYLE``, ``WAIT_STYLE_ALL`` and ``WAIT_NO_STYLE_ALL`` functions [#256](https://github.com/MontFerret/ferret/pull/260).
- Cookies support. Now a document can be loaded with preset cookies. Also, HTMLDocument has ``.cookies`` property.
In order to manipulate with cookies, ``COOKIE_DEL``, ``COOKIE_SET`` AND ``COOKIE_GET`` functions were added [#242](https://github.com/MontFerret/ferret/pull/242).

```
LET doc = DOCUMENT(url, {
    driver: "cdp",
    cookies: [{
        name: "x-e2e",
        value: "test"
    }, {
        name: "x-e2e-2",
        value: "test2"
    }]
})
```

#### Changed
- Renamed ParseTYPEP to MustParseTYPE [#231](https://github.com/MontFerret/ferret/pull/231).
- Added context to all HTML object [#235](https://github.com/MontFerret/ferret/pull/235).

#### Fixed
- Click events are not cancellable [#222](https://github.com/MontFerret/ferret/pull/222).
- Name collision [#223](https://github.com/MontFerret/ferret/pull/223).
- Invalid return in FQL Compiler constructor [#227](https://github.com/MontFerret/ferret/pull/227).
- Incorrect string length computation [#238](https://github.com/MontFerret/ferret/pull/238).
- Access to HTML object properties via dot notation [#239](https://github.com/MontFerret/ferret/pull/239).
- Graceful process termination [#240](https://github.com/MontFerret/ferret/pull/240).
- Browser launcher for macOS [#246](https://github.com/MontFerret/ferret/pull/246). 

#### Breaking changes
- New runtime type system [#232](https://github.com/MontFerret/ferret/pull/232).
- Moved and renamed ``collections.IterableCollection`` and ```collections.CollectionIterator``` interfaces.
Now they are in ``core`` package and called ``Iterable`` and ``Iterator`` [1af8b37](https://github.com/MontFerret/ferret/commit/f8e061cc8034fd4cfa4ce2a094276d50137a4b98).
- Renamed ``collections.Collection`` interface to ``collections.Measurable`` [1af8b37](https://github.com/MontFerret/ferret/commit/f8e061cc8034fd4cfa4ce2a094276d50137a4b98).
- Moved html interfaces from ``runtime/values`` package into ``drivers`` package [#234](https://github.com/MontFerret/ferret/pull/234).
- Changed drivers initialization. Replaced old ``drivers.WithDynamic`` and ``drivers.WithStatic`` methods with a new ``drivers.WithContext`` method with optional parameter ``drivers.AsDefault()`` [#234](https://github.com/MontFerret/ferret/pull/234).
- New document load params [#234](https://github.com/MontFerret/ferret/pull/234).
```
LET doc = DOCUMENT(url, {
    driver: "cdp"
})
```


### 0.6.0
#### Added
- Added support for ```context.Done()``` to interrupt an execution [#201](https://github.com/MontFerret/ferret/pull/201).
- Added support for custom HTML drivers [#209](https://github.com/MontFerret/ferret/pull/209).
- Added support for dot notation access and assignments for custom types [#214](https://github.com/MontFerret/ferret/pull/214/commits/0ea36e511540e569ef53b8748301512b6d8a046b)
- Added ```ELEMENT_EXISTS(doc, selector) -> Boolean``` function [#210](https://github.com/MontFerret/ferret/pull/210).
```
LET exists = ELEMENT_EXISTS(doc, ".nav")
```
- Added ```PageLoadParams``` to ```DOCUMENT``` function [#214](https://github.com/MontFerret/ferret/pull/214/commits/3434323cd08ca3186e90cb5ab1faa26e28a28709).
```
LET doc = DOCUMENT("https://www.google.com/", {
    dynamic: true,
    timeout: 10000
})
```
 
#### Fixed
- Math operators precedence [#202](https://github.com/MontFerret/ferret/pull/202).
- Memory leak in ```DOWNLOAD``` function [#213](https://github.com/MontFerret/ferret/pull/213).

#### Breaking change
- **(Embedded)** Removed builtin drivers initialization in Program [#198](https://github.com/MontFerret/ferret/pull/198).
The initialization must be done via context manually.

### 0.5.2
#### Fixed
- Does not close browser tab when fails to load a page [#193](https://github.com/MontFerret/ferret/pull/193).
- ```HTMLElement.value``` does not return actual value [#195](https://github.com/MontFerret/ferret/pull/195)
- Compiles a query with duplicate variable in FOR statement [#196](https://github.com/MontFerret/ferret/pull/196)
- Default CDP address [#197](https://github.com/MontFerret/ferret/pull/197).  

### 0.5.1
#### Fixed
- Unable to change a page load timeout [#186](https://github.com/MontFerret/ferret/pull/186).
- ``RETURN doc`` returns an empty string [#187](https://github.com/MontFerret/ferret/pull/187).
- Unable to pass an HTML Node without a selector to ``INNER_TEXT`` and ``INNER_HTML`` [#187](https://github.com/MontFerret/ferret/pull/187).
- ``doc.innerText`` returns an error [#187](https://github.com/MontFerret/ferret/pull/187).
- Panics when ``WAIT_CLASS`` does not receive all required arguments [#192](https://github.com/MontFerret/ferret/pull/192).

### 0.5.0
#### Added
- ``FMT`` function [#151](https://github.com/MontFerret/ferret/pull/151).
- DateTime functions [#152](https://github.com/MontFerret/ferret/pull/152), [#153](https://github.com/MontFerret/ferret/pull/153), [#154](https://github.com/MontFerret/ferret/pull/154), [#156](https://github.com/MontFerret/ferret/pull/156), [#157](https://github.com/MontFerret/ferret/pull/157), [#165](https://github.com/MontFerret/ferret/pull/165), [#175](https://github.com/MontFerret/ferret/pull/175), [#182](https://github.com/MontFerret/ferret/pull/182).
- ``PAGINATION`` function [#173](https://github.com/MontFerret/ferret/pull/173).
- ``SCROLL_TOP``, ``SCROLL_BOTTOM`` and ``SCROLL_ELEMENT`` functions [#174](https://github.com/MontFerret/ferret/pull/174).
- ``HOVER`` function [#178](https://github.com/MontFerret/ferret/pull/178).
- Panic recovery mechanism [#158](https://github.com/MontFerret/ferret/pull/158).

#### Fixed
- Unable to define variables and make function calls before FILTER, SORT and etc statements [#148](https://github.com/MontFerret/ferret/pull/148).
- Unable to use params in LIMIT clause [#173](https://github.com/MontFerret/ferret/pull/173).
- ```RIGHT``` should return substr counting from right rather than left [#164](https://github.com/MontFerret/ferret/pull/164).
- ``INNER_HTML`` returns outer HTML instead for dynamic elements [#170](https://github.com/MontFerret/ferret/pull/170).
- ``INNER_TEXT`` returns HTML instead from dynamic elements [#170](https://github.com/MontFerret/ferret/pull/170).

#### Breaking change:
- Name collision between ```math``` and ```utils``` packages in standard library. Renamed ```LOG``` to ```PRINT``` [#162](https://github.com/MontFerret/ferret/pull/162).

### 0.4.0
#### Added
- ``COLLECT`` keyword [#141](https://github.com/MontFerret/ferret/pull/141)
- ``VALUES`` function [#128](https://github.com/MontFerret/ferret/pull/128) 
- ``MERGE_RECURSIVE`` function [#140](https://github.com/MontFerret/ferret/pull/140) 

#### Fixed
- Unable to use string literals as object properties [commit](https://github.com/MontFerret/ferret/commit/685c5872aaed42852ce32e7ab8b69b1a269185be)

### 0.3.0

#### Added
- ``FROM_BASE64`` function [commit](https://github.com/MontFerret/ferret/commit/5db8df55db46336927ca32ab096569fa09df58d3)
- Support for multi line strings [commit](https://github.com/MontFerret/ferret/commit/cf70088fd84fa0e02887c0f34298793b98f96073)
- ``DOWNLOAD`` function [commit](https://github.com/MontFerret/ferret/commit/dd13878f80f340c4727d3ad5a6a70859dd958b92)
- Binary expressions [commit](https://github.com/MontFerret/ferret/commit/e5ca63bcdb83418b40792bc65bf83f58a0cb1b4e)

#### Fixed
- ``KEEP`` function does not perform deep cloning [commit](https://github.com/MontFerret/ferret/commit/0f3128e8428cd3dc5377a2ead3134c1ae14cc9a0)
- WaitForNavigation callback can get called more than once [commit](https://github.com/MontFerret/ferret/commit/1d6a23fa967643a737cd052234d480052d3ec2d9)
- Concurrent map iteration and map write  [commit](https://github.com/MontFerret/ferret/commit/1d6a23fa967643a737cd052234d480052d3ec2d9)

#### Breaking changes
- Renamed ``.innerHtml`` to ``.innerHTML`` [commit](https://github.com/MontFerret/ferret/commit/393980029976405d9e432faadd407e964c995fd4)

### 0.2.0

#### Added
- Numeric functions [commit](https://github.com/MontFerret/ferret/commit/5f94b77a39709846a922a3bf421f81e78c2b0c7e)
- ``PDF`` function [commit](https://github.com/MontFerret/ferret/commit/2417be3f9da6db49dcee5ac6f061cc66142fbef5)
- ``ZIP`` function [commit](https://github.com/MontFerret/ferret/commit/5d0d9ec5374d42b0e882436955666c737d9dab0c)
- ``MERGE`` function [commit](https://github.com/MontFerret/ferret/commit/446ce3ead5812fe105726bae16196fb7ce4a7185)
