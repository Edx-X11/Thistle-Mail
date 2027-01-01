# How it works

One program holds an engine and a small web page. The page is what you see. The engine talks to your providers and keeps your mail, and both are on your device.

```mermaid
flowchart LR
  subgraph You["Your device"]
    W["Window<br>WebView2, WebKit, WebView or a browser"] <--> S["Local server<br>127.0.0.1 only"]
    T["Terminal"] --> E
    S <--> E["Engine, in Go"]
    E <--> D[("Encrypted folder")]
    E <--> K["System keyring"]
  end
  E <-->|"IMAP and SMTP over TLS"| P["Your providers"]
  W <-.->|"Patch chat, only when open"| O["People in the room"]
```

There's no Thistle Mail server in that picture because there isn't one.

## A new message, step by step

1. The engine keeps one connection open for each account and the server says when something arrives (IMAP IDLE). Servers without that get asked now and then.
2. It fetches the sender, subject and a short preview. The whole message comes when you open it.
3. Your scripts that listen for new mail run, and may file or star it.
4. You get a notice.
5. When you open it, the page takes out scripts, forms, frames and trackers, then shows what's left in a frame that can't run anything.

## A message you send

1. Your scripts can stop you, for a forgotten file, say.
2. If you sealed it, the words and files are locked before they leave the page.
3. It waits in the Outbox, encrypted on your device, while Undo shows.
4. It goes over TLS to your provider's outgoing server. If that server offers no encryption, nothing is sent.
5. A copy goes in Sent, unless your provider does that by itself.

Before the message goes out, the Outbox notes that it's on its way. If the app or the connection stops at that exact point, it isn't sent again by itself: a double is worse than a question.

## Finding your provider

You type an address. Thistle Mail looks in its own list first, then at who handles mail for your domain (its MX records), then for settings your domain publishes. If nothing is found it guesses, and says so.

## Signing in on a provider's page

For Google, the engine opens their page in your browser with a random question attached (OAuth 2 with PKCE). Google sends your browser back to `127.0.0.1` with an answer that only fits that question, once, within 15 minutes. For Microsoft you type a short code instead. Either way the engine ends up with a token, which it keeps encrypted and renews by itself.

A Microsoft token only fits one of its services. So when a mailbox can't send through the outgoing server, sending through Graph has a code and a token of its own, and that one can only send.

## Keeping strangers out of the local page

- It only listens on `127.0.0.1`, so nothing else on your network can reach it.
- Each start makes a new random key, and nothing answers without it.
- Requests from other websites are refused, and so are ones that arrive under another name.
- The page isn't allowed to load code from anywhere else.

## What comes from Thistle

Patch chat, moods, the RBIScript interpreter and the feed reader are copied unchanged from the [Thistle browser](https://github.com/Edx-X11/Thistle). That's why chat rooms and moods work in both.
