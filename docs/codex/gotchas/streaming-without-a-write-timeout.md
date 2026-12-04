---
title: Long transfers run without a WriteTimeout, so each write carries its own deadline
created: 2026-12-04
updated: 2026-12-04
type: gotcha
tags: [gotcha]
sources: [cmd/mochil/main.go, internal/web/stall_guard.go, internal/web/audio_collection_download.go, internal/web/audio_delivery_http.go, internal/web/video_http.go, internal/web/video_catalogue_http.go, internal/web/document_http.go]
confidence: high
---

# Long transfers run without a WriteTimeout, so each write carries its own deadline

## The trap

The HTTP server sets `ReadHeaderTimeout` and `IdleTimeout` but no `WriteTimeout`
(`cmd/mochil/main.go:145-146`) — deliberately, since a fixed one would cut a 20 GB audiobook
download off mid-file. The consequence is that `Write` blocks forever against a peer that holds
the socket open and stops reading. For a collection download that is one of two global slots
(`internal/web/audio_collection_download.go:142`); for a plain file it is a descriptor, a
goroutine and the client's bandwidth. Nothing reports it: the process looks healthy, and the
second simultaneous download is the one that hangs.

## The mechanism

`stallGuard` wraps the writer and pushes the connection's write deadline forward as bytes flow
(`internal/web/stall_guard.go:32-48`), refreshing at most once every 5 s so the extra syscall is
not measurable. Set with `http.NewResponseController` so it works on both HTTP/1.1 and HTTP/2
(on HTTP/2 it is a no-op and the transport's own flow control applies). A stalled peer fails its
next write, the handler returns, and the slot is released.

Installed at the five places that stream a body from disk: the collection zip, audio file, video
file, HLS segment and document.

## The check

Any new handler that copies a file or a long body to `w` needs `newStallGuard(w)` in front of it,
including anything passed to `http.ServeContent`. A handler that writes only a short JSON body
does not.

## Related

- [[overview]] — the request path and the two device namespaces.
- [[reading-state]] — the same class of decision: bound a resource instead of trusting the peer.
