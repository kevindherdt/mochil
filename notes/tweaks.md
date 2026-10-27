1. [x] CBZ files open in the web reader. Large local comics use bounded page streaming, natural fixed-layout sizing, semantic previous/next controls, and exact persisted page restoration without transferring the complete archive.
2. [x] Series counts use a compact artwork badge in cover view.
3. [x] Expanded series suppress repeated author text while preserving real author changes between volumes.
4. [x] OPDS-P-style page streaming is active for compatible manga/comic libraries and is exercised by the large-CBZ reader path.
5. [x] OPDS exposes an account-scoped Continue Reading acquisition shelf, newest first and bounded to 100 entries.
6. [x] KoSync updates resolve catalogue publications and populate account-owned Continue Reading state.
7. [x] The web-reader KoSync bridge can be disabled independently without disabling KoSync or its plugin.
8. [x] Read-only Calibre library support is available; metadata editing remains an optional future refinement.
9. I have added metadatafixer which I used now for getting my metadata ok for the current books hosted, the app is barebones but works fairly ok, needs good minimalistic implementation in our app but making sure it will also work for libraries that have files and folders organized differently.
10. added mochi folder of a huge legacy app. while most of it worked it was my first passion project but sadly configured in a lot of bad code, a lot is being redone in this app but our code so far is cleaner. our ui much more clean and minimalistic . mochi does show a lot of possibilities that I eventually want in our app  for example the way it handles ai with its memories etc, it can play back videos. can stream and download podcasts well. it has a built in wiki, documents. etc.  But instead of trying to fix the old app I think now with more experience is to get bobobooks (later BoboMedia or something) working perfectly step by step and modular enough so adding features will not break current existing ones. 
11. Make sure not to create GODFILES or huge Monoliths
12. Go is a fast modern language. Keep code in a language that is fast, easy to troubleshoot. easy to read for llm and doesnt burn tokens too much. and scales very well.

The approved phases and non-negotiable modularity requirements for items 9–12
are maintained in `docs/ARCHITECTURE_ROADMAP.md`. Mochi is used to inventory
proven behavior and failure cases; its architecture is not copied into
BoboBooks.
