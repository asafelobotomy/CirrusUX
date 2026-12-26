# Wording

How CirrusUX talks, in the panel and on its sign-in pages. The aim: a page
can be used without reading it. New text follows this; old text is changed
to it when it is touched.

## The rules

1. **Say it once, short.** A title says what the thing is. Anything under
   it adds something the title didn't say, or it goes.
2. **Everyday words.** "Sleep", not "suspend". A technical word stays when
   it is the name of the thing (DNS, SFTP, Tailscale).
3. **Start with what matters.** "Deleted for good" before "from the archive".
4. **The same word for the same thing**, on every page (the list below).

| Text | Limit | Example |
| --- | --- | --- |
| Button | 1 to 3 words, verb first | **Add key** |
| Page or card title | 1 to 5 words | **Firewall rules** |
| Line under a title | one sentence, about 10 words | Checked with each report. |
| Hint under a field or switch | one sentence, about 10 words | Up to 3 servers, IPv4 or IPv6. |
| Empty list | what's missing, then what to do | No apps yet. **Add one** |
| Confirm dialog | what happens, then what can go wrong | about 25 words |
| Error | what failed, then what to do | about 20 words |
| Tip | why, or how it works | up to 40 words |

A button that opens a confirm dialog or a form ends in "…".

## Icons

An icon takes the place of a button's words when everyone knows the icon and
what it acts on is right beside it: in a table or list row, a card's toolbar,
or a page's corner. Use `label`: it is the button's name for screen readers and
the tip that shows on hover, with the keyboard, or by holding a finger on it.

```svelte
<Button size="sm" variant="ghost" label="Edit" aria-label="Edit {name}">{#snippet icon()}<Pencil />{/snippet}</Button>
```

| Icon | Means |
| --- | --- |
| `Pencil` | Edit, rename, replace |
| `Trash2` (variant `danger`) | Delete, remove, forget; always asks first if it can't be undone |
| `Download` | Download |
| `Copy` | Copy |
| `Scissors`, `ClipboardPaste` | Cut, paste |
| `PanelRight` | Show or hide the sidebar |
| `RefreshCw` | Refresh, check now; `busy` turns it |
| `Undo2` | Undo |
| `Play`, `Square` | Start or run, stop or cancel |
| `X`, `Plus` | Close or take off a list, add |

One icon means one thing. In a row, `aria-label` says which row it is for.

**Keep the words on** a page's or form's main button, dialog buttons, anything
that locks someone out or deletes for good from the archive, and any action
without an icon everyone knows (Rebase, Revoke, Make default). When in doubt,
keep the words.

## Tips

What only some people need, some of the time, goes in a tip: the small ⓘ
after a title or label. Use `info="…"` on `PageHead`, `Card` and `Toggle`,
or `<Info text="…" about="…" />` anywhere else. It opens on hover, on tap
and with the keyboard, and Esc closes it.

A disabled `Button` with a `title` shows the reason the same way. Don't put
an explanation in a bare `title=`: phones and keyboards never show it.

**Never only in a tip:** anything that can lose data or lock someone out,
what a confirmed action does, where data is sent, errors, and steps someone
has to follow. Those stay in view.

## One word for one thing

| Say | Not |
| --- | --- |
| Delete for good | delete permanently, goes for good |
| Undo | way back, take back |
| Sleep, wake | suspend, power down, resume |
| App | service, container (unless it is one) |
| Repository | repo, project |
| Update (an app, the system), upgrade (CirrusUX itself) | the other way round |
| Sign in (the panel), log in (a server account) | the other way round |
| Saved in Activity | written down, logged |
| Refresh | look again, reload (unless the page itself is) |
| Loading… | looking… |
