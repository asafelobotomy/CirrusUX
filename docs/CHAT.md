# Chat and models

**Chat** is a page for talking to a language model: about this server, or
about anything else. **Settings → Models** is where the owner says which
models it can use: one that runs on your own hardware, a hosted service you
have a key for, or several of each.

The **Ask** panel on every page uses the same model, for a quick question
about the page you are on.

## Setting up a model

Open **Settings → Models**. Nothing is contacted until you press a button
there.

### On your own hardware

**Find models** looks for Ollama, LM Studio and a llama.cpp server on
the machine the panel runs on, and on the server too when the two are
separate machines and the server is awake. Pick one that was found, or
type the address of another computer of yours, for example
`http://desktop:11434/v1`.

With Ollama, the connection's card can also download a model: type a name
from [ollama.com/library](https://ollama.com/library) and press
**Download**. Ollama fetches it from there onto the machine it runs on.

Ollama listens only to its own machine unless told otherwise. For a
gateway on another machine to reach it, set `OLLAMA_HOST=0.0.0.0` for the
Ollama service, and let only your own network reach port 11434.

In a split setup, a model on the server can't answer while the server is
asleep. The chat says so and never wakes the server by itself.

### A hosted service

**Add with a key** has Anthropic, OpenAI, xAI, Google Gemini and
OpenRouter ready, and takes any other service with an OpenAI-style
address. Paste a key from the service's console, press **Check that it
answers**, and tick the models to offer in the chat.

The key is kept in `models.json` in the gateway's data folder
(`CIRRUS_DATA_DIR`), which only the gateway's account can read. The panel
never shows it again, only its last four characters.

An address outside your own network has to start with `https://`, and so
does the address of each service named above. Plain `http://` is taken
only for an address on your own network, such as `127.0.0.1` or
`192.168.1.20`, where a key and your conversations don't cross the
internet.

### Trying one

**Try it** on a model sends one short question. It tells you whether the
model answers, and whether it can look things up on the server. A model
that can't use tools still chats, and the chat says so under its answers.

**Make default** picks the model that new conversations, the Ask panel and
the morning digest's summary use.

## Chatting

Answers appear as they are written, with headings, lists, tables and code
laid out. A line above an answer names what the model looked at on the
server. You can stop an answer, ask for it again, edit a message of yours
and ask again, and pick another model for a conversation at any time.

Conversations are saved on the gateway, under `chat/` in its data folder,
separately for each person, so they are there on your phone too. Rename or
delete one from its menu; **Delete all** removes the lot.
A conversation holds up to 400 messages, and the last 40 are sent to the
model with each new one.

The model can read what the panel shows (the same reports the pages are
drawn from) and can suggest an action, such as starting a backup. It can't
do anything by itself: a suggestion is a button, and pressing it asks you
to confirm like any other action in the panel.

## Bugs a model finds

When a tool fails or something looks broken, a model can log it with a tool
called `report_bug`. This works the same for a model on your own hardware, a
hosted one, the Ask panel and [connected apps](MCP.md). The answer then has a
link, **Bug report in Logs**.

**Logs → Model use** lists the last 500 times the panel asked a model
something: which model, how many tokens, how long it took, and whether it
failed. What was asked isn't in it, and the Ask panel's questions aren't
kept anywhere. An action a model suggested says so in Activity.

Read the reports under **Logs → Model reports**. The gateway keeps the last
200, so they open while the server sleeps too. Each is also a warning in the
gateway's own log. Under systemd, on the machine the gateway runs on:

```
journalctl -u cirrusux-gateway | grep "bug reported by a model"
```

- A report says when, which model or app, what went wrong and what it was
  about. It is the model's own account, and a model can be wrong or be
  tricked by something it read. Check it before you act on it.
- Passwords and keys that are recognised are masked, and a report is kept to
  one line.
- The same report again within a day is counted, not logged again. One model
  or app can log 10 an hour, all of them together 30.
- A model that can't use tools can't report anything. When a model doesn't
  answer at all, the gateway logs that by itself.

## What a model is sent

| | A model on your own network | A hosted service |
|---|---|---|
| What you type | As written, but for passwords and keys | As written, but for passwords and keys |
| What it reads from the server | As it is, but for passwords and keys | Masked: addresses, names of machines on your tailnet, file paths, e-mail addresses and long codes are replaced first |
| Daily token budget | Doesn't count | Counts (`CIRRUS_ASSISTANT_DAILY_TOKENS`) |

A connection counts as on your own network when you say so and its address
is a private one such as `192.168.1.10`, a name without dots, or a name
ending `.ts.net`, `.local`, `.lan`, `.home.arpa` or `.internal`. An address
out on the internet is treated as a hosted service whatever is ticked. The
chat shows which it is under the message box.

Passwords and keys are recognised by their shape (`password=…`, private
keys, tokens that start `sk-`, `ghp_` and the like). A secret of a shape
the panel doesn't know is sent as you typed it, so don't paste one into a
conversation with a hosted model.

The Ask panel masks what you type more heavily than the Chat page does,
because the Logs page sends log lines through it: for a hosted service,
what you type is masked like what is read from the server. A model on your
own network gets it as written, but for passwords and keys.

## Switching it off

**Settings → Assistant** set to **Off** stops the chat, the Ask panel and
the digest's summary for everyone. Removing every connection does the
same.

## Settings in gateway.env

A model set with `ASSISTANT_PROVIDER`, `ASSISTANT_MODEL` and the lines
after them ([CONFIG.md](CONFIG.md)) keeps working. It is listed on the
Models page as **Set in gateway.env**, and is changed in that file, not in
the panel. Connections added on the page sit beside it.

## Limits

- The panel talks to every service through its OpenAI-style chat API.
  Anything a service offers only through its own API (Anthropic's prompt
  caching, for one) isn't used.
- A file or a picture can't be attached to a message yet.
- A model can read the server's state. It can't search the web or read
  your files.
- A slow model on a small machine can take minutes to start answering.
  The chat waits up to five minutes for the first word, and gives up on an
  answer that goes quiet for 90 seconds.
