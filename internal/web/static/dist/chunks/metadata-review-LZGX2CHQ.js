var vt=`
  <form method="dialog">
    <header>
      <h2>Apply metadata repairs?</h2>
      <button value="cancel" aria-label="Close"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m7 7 10 10M17 7 7 17" /></svg></button>
    </header>
    <p>This writes the reviewed metadata through the shelf\u2019s supported adapter. Restore copies are kept and the entire job rolls back if one book fails.</p>
    <label>Type <strong id="metadata-confirmation-label"></strong><input id="metadata-confirmation" autocomplete="off" spellcheck="false" /></label>
    <button type="button" class="danger" id="confirm-metadata-apply" disabled>Apply reviewed changes</button>
    <p id="metadata-apply-status" role="status"></p>
  </form>`;function Z(o){if(o.querySelector("#metadata-apply-dialog"))return;let t=o.createElement("dialog");t.className="apply-dialog",t.id="metadata-apply-dialog",t.innerHTML=vt,o.body.append(t)}var bt=`
        <section class="settings-panel" data-settings-panel="metadata">
          <header>
            <h2>Metadata</h2>
            <p id="metadata-intro">
              Inspect one library at a time. Nothing changes until you review
              and confirm it.
            </p>
          </header>
          <div class="metadata-toolbar">
            <label>Shelf<select id="metadata-library"></select></label
            ><label id="metadata-filter-wrap" hidden
              >Show<select id="metadata-filter">
                <option value="pending">Needs review</option>
                <option value="all">All issues</option>
                <option value="accepted">Accepted</option>
                <option value="ignored">Ignored</option>
              </select></label
            ><label id="music-quality-filter-wrap" hidden
              >Finding<select id="music-quality-filter">
                <option value="all">All findings</option>
              </select></label
            ><button class="primary" id="inspect-metadata">
              New inspection
            </button>
          </div>
          <details class="settings-accordion metadata-ingest-preview">
            <summary>
              <span
                ><strong>Import preview</strong
                ><small
                  >See what structured paths can safely fill in</small
                ></span
              ><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m8 10 4 4 4-4" /></svg>
            </summary>
            <div class="settings-accordion-body">
              <p>
                Read-only preview. Existing metadata, folders, and files are
                never changed.
              </p>
              <button type="button" id="preview-ingest">
                Preview this shelf
              </button>
              <p id="ingest-preview-status" role="status"></p>
              <div id="ingest-preview-results"></div>
              <div id="ingest-preview-sentinel" aria-hidden="true"></div>
              <button type="button" id="ingest-preview-more" hidden>
                Show next proposals
              </button>
            </div>
          </details>
          <details
            class="settings-accordion metadata-ingest-managed"
            id="managed-ingest-workflow"
            hidden
          >
            <summary>
              <span
                ><strong>Managed ingest</strong
                ><small
                  >Review verified copies into managed storage</small
                ></span
              ><svg viewBox="0 0 24 24" aria-hidden="true">
                <path d="m8 10 4 4 4-4" />
              </svg>
            </summary>
            <div class="settings-accordion-body settings-fields">
              <p>
                Paths are relative to the folders configured under Libraries \u2192 Managed ingest.
                Incoming files are never moved or deleted.
              </p>
              <div class="managed-ingest-discovery-controls">
                <label
                  >Show<select id="managed-ingest-kind">
                    <option value="">All recognized media</option>
                    <option value="publication">Books and comics</option>
                    <option value="music">Music and audio</option>
                    <option value="video">Video</option>
                  </select></label
                ><button type="button" id="managed-ingest-discover">
                  Inspect incoming folder
                </button>
              </div>
              <p id="managed-ingest-discovery-status" role="status"></p>
              <div
                id="managed-ingest-discovery-results"
                class="managed-ingest-discovery-results"
                hidden
              ></div>
              <button type="button" id="managed-ingest-discovery-more" hidden>
                Show more files
              </button>
              <div
                id="managed-ingest-batch-actions"
                class="managed-ingest-batch-actions"
                hidden
              >
                <span
                  ><strong id="managed-ingest-batch-count">0 selected</strong
                  ><small
                    >Check all destinations together before creating one
                    plan.</small
                  ></span
                ><button type="button" id="managed-ingest-batch-preview">
                  Review selected</button
                ><button type="button" id="managed-ingest-batch-clear">
                  Clear
                </button>
              </div>
              <section
                id="managed-ingest-batch-review"
                class="managed-ingest-batch-review"
                hidden
                aria-label="Batch destination review"
              >
                <header>
                  <strong>Batch review</strong
                  ><small
                    id="managed-ingest-batch-status"
                    role="status"
                  ></small>
                </header>
                <div id="managed-ingest-batch-entries"></div>
                <div>
                  <button
                    type="button"
                    class="primary"
                    id="managed-ingest-batch-plan"
                    hidden
                  >
                    Create verified plan
                  </button>
                </div>
              </section>
              <label
                >Incoming file<input
                  id="managed-ingest-source"
                  maxlength="2048"
                  autocomplete="off"
                  placeholder="Author/Book.epub"
              /></label>
              <label
                >Final managed path<input
                  id="managed-ingest-destination"
                  maxlength="2048"
                  autocomplete="off"
                  placeholder="Author/Series/Book.epub"
              /></label>
              <div>
                <button type="button" class="primary" id="managed-ingest-plan">
                  Review copy
                </button>
              </div>
              <p id="managed-ingest-status" role="status"></p>
              <section
                id="managed-ingest-review"
                hidden
                aria-label="Managed ingest review"
              >
                <p><strong id="managed-ingest-review-paths"></strong></p>
                <small
                  >Type the transaction ID below. BoboBooks copies, verifies,
                  and publishes only if the destination is still unused.</small
                >
                <label
                  >Transaction ID<input
                    id="managed-ingest-confirmation"
                    autocomplete="off"
                    spellcheck="false"
                /></label>
                <div>
                  <button
                    type="button"
                    class="primary"
                    id="managed-ingest-execute"
                    disabled
                  >
                    Copy verified file
                  </button>
                  <button type="button" id="managed-ingest-discard">
                    Cancel plan
                  </button>
                </div>
              </section>
            </div>
          </details>
          <p id="metadata-status" class="catalog-status" role="status"></p>
          <div id="metadata-summary" class="metadata-summary" hidden></div>
          <div id="metadata-issues" class="metadata-issues"></div>
          <div id="metadata-apply" class="metadata-apply" hidden></div>
          <details class="settings-accordion metadata-history">
            <summary><span><strong>Previous inspections</strong><small>Reopen an earlier review</small></span><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m8 10 4 4 4-4" /></svg></summary>
            <div id="metadata-jobs"></div>
          </details>
        </section>`;function W(o){o.querySelector('[data-settings-panel="metadata"]')||o.querySelector('[data-settings-panel="libraries"]').insertAdjacentHTML("beforeend",bt)}var z={unknown_artist:"Unknown artists",duplicate_track:"Duplicate tracks",duplicate_file_candidate:"Likely file copies",track_identity_conflict:"Track identity conflicts",inconsistent_album_tags:"Inconsistent albums",missing_artwork:"No known artwork"};function ft(o){return String(o||"").split("/").filter(Boolean).slice(-2).join("/")}function yt(o,t,l="all"){let a=Object.entries(o.counts||{}).filter(([,m])=>m>0),c=[`<span><strong>${Number(o.tracks||0).toLocaleString()}</strong>Tracks</span>`,`<span><strong>${Number(o.albums||0).toLocaleString()}</strong>Album folders</span>`,...a.map(([m,$])=>`<span><strong>${$.toLocaleString()}</strong>${t(z[m]||m)}</span>`)].join(""),p=(o.issues||[]).filter(m=>l==="all"||m.code===l).map(m=>{let $=(m.paths||[]).join(" \xB7 "),w=(m.paths||[]).map(ft).join(" \xB7 ");return`<article><div class="metadata-book"><strong>${t(m.title||"Untitled")}</strong><small title="${t($)}">${t(w)}</small></div><span>${t(z[m.code]||m.code)}</span><p>${t(m.detail||"")}</p></article>`}).join(""),g=(o.issues||[]).length?"No findings match this category.":"No obvious music tag problems found.";return{summary:c,issues:p||`<p class="empty-state">${g}</p>`}}function X({$:o,escapeHTML:t,requestJSON:l}){let a;function c(){if(!a)return;let g=yt(a,t,o("#music-quality-filter").value);o("#metadata-summary").hidden=!1,o("#metadata-summary").innerHTML=g.summary,o("#metadata-issues").innerHTML=g.issues}async function r(g){a=(await l(`/api/metadata/music-quality?library=${encodeURIComponent(g)}`)).data;let m=Object.entries(a.counts||{}).filter(([,w])=>w>0),$=o("#music-quality-filter");$.innerHTML='<option value="all">All findings</option>'+m.map(([w,h])=>`<option value="${t(w)}">${t(z[w]||w)} (${h.toLocaleString()})</option>`).join(""),$.value=m[0]?.[0]||"all",o("#music-quality-filter-wrap").hidden=m.length===0,c(),o("#metadata-status").textContent=`${Number(a.tracks||0).toLocaleString()} tracks checked \xB7 embedded-artwork cache and folder sidecars checked without decoding media files.`}function p(){a=void 0,o("#music-quality-filter-wrap").hidden=!0}return{inspect:r,render:c,reset:p}}function wt(o,t){let l=(o.changes||[]).map(c=>`<li><span><strong>${t(c.field.replaceAll("_"," "))}</strong><small>${t(c.source)} \xB7 ${t(c.confidence)} confidence</small></span><b>${t(c.proposed)}</b></li>`).join(""),a=String(o.path||"").split("/").pop()||"Untitled";return`<article class="ingest-preview-item"><header><strong>${t(o.title||a)}</strong><small>${t(o.path||"")}</small></header><ul>${l}</ul></article>`}function J({$:o,escapeHTML:t,requestJSON:l,IntersectionObserverClass:a=globalThis.IntersectionObserver}){let c=0,r=!1,p;function g(){c=0,o("#ingest-preview-results").innerHTML="",o("#ingest-preview-status").textContent="",o("#ingest-preview-more").hidden=!0,p?.disconnect()}async function m($=!1){if(r)return;$&&g();let w=o("#metadata-library").value;if(w){r=!0,p?.disconnect(),o("#preview-ingest").disabled=!0,o("#ingest-preview-status").textContent=c?"Loading more proposals\u2026":"Inspecting structured paths\u2026";try{let h=(await l(`/api/metadata/ingest-preview?library=${encodeURIComponent(w)}&offset=${c}&limit=100`)).data;o("#ingest-preview-results").insertAdjacentHTML("beforeend",(h.items||[]).map(R=>wt(R,t)).join("")),c=h.next_offset||0;let S=o("#ingest-preview-results").children.length;o("#ingest-preview-status").textContent=`${h.inspected.toLocaleString()} items checked \xB7 ${h.matched.toLocaleString()} have safe fill-in proposals${h.matched?` \xB7 ${S.toLocaleString()} shown`:""}`,o("#ingest-preview-more").hidden=!h.next_offset,h.next_offset&&a&&(p=new a(R=>{R.some(C=>C.isIntersecting)&&m()},{rootMargin:"500px 0px"}),p.observe(o("#ingest-preview-sentinel")),o("#ingest-preview-more").hidden=!0)}catch(h){o("#ingest-preview-status").textContent=`Could not preview this shelf: ${h.message}`,o("#ingest-preview-more").hidden=c===0}finally{r=!1,o("#preview-ingest").disabled=!1}}}return{load:m,reset:g}}function V(o,t,l=`${t}s`){return`${Number(o).toLocaleString()} ${Number(o)===1?t:l}`}function M(o,t){let l=[],a=String(o.apply_mode||"").toLowerCase(),c=String(t?.source_type||"").toLowerCase(),r=a==="calibre-database"||c==="calibre";o.source_books&&l.push(r?`${V(o.source_books,"Calibre record")} updated`:`${V(o.source_books,"source file")} updated`),o.override_books&&l.push(`${V(o.override_books,"catalogue override")} saved`);let p=new Set((t?.changes||[]).filter(g=>g.mode==="catalogue override").map(g=>String(g.format||"").toLowerCase()));return r&&o.source_books?l.push("Calibre database updated; publication archives unchanged"):o.override_books?p.has("cbz")||p.has("cbr")?l.push("Comic archives unchanged; ComicInfo.xml was not rewritten"):l.push("Original publication files unchanged"):o.source_books&&l.push("Verified backup copies retained"),o.scan_warning?l.push(`Catalogue refresh needs attention: ${o.scan_warning}`):o.scan_books&&l.push(`${V(o.scan_books,"catalogue item")} verified after refresh`),l.join(" \xB7 ")||`${V(o.applied_books||0,"publication")} updated`}function T(o){let t=o?.changes||[],l=new Set(t.filter(a=>a.mode==="catalogue override").map(a=>String(a.format||"").toLowerCase()));return l.has("cbz")||l.has("cbr")?"Comic changes are reversible catalogue overrides. CBZ/CBR archives and ComicInfo.xml remain unchanged.":String(o?.source_type||"").toLowerCase()==="calibre"?"Changes update the Calibre database after verification; publication archives remain unchanged.":t.some(a=>a.mode==="catalogue override")?"Catalogue overrides change how BoboBooks and OPDS display these publications; original files remain unchanged.":t.some(a=>a.mode==="source file")?"Validated EPUB source files are updated with rollback copies retained.":""}function kt(o,t,l,a){let c=(o.authors||[]).join(" & "),r=l.code==="missing_author"?c:l.code==="missing_title"?o.title:"",p=o.cover_url?`<img src="/api/metadata/suggestion-artwork?url=${encodeURIComponent(o.cover_url)}" alt="Cover suggestion for ${a(o.title)}" loading="lazy" decoding="async">`:"";return`<div class="metadata-suggestion${p?" has-cover":""}">${p}<span><strong>${a(o.title)}${o.year?` <small>(${o.year})</small>`:""}</strong><small>${a(c||"Unknown author")} \xB7 ${a(o.provider)}</small>${o.overview?`<small class="metadata-result-overview">${a(o.overview)}</small>`:""}<small class="metadata-cover-status" role="status"></small></span><div class="metadata-suggestion-actions">${r?`<button type="button" data-suggestion="${t}" data-value="${a(r)}">Use ${a(l.code==="missing_author"?"author":"title")}</button>`:""}${p?`<button type="button" data-cover-action="save" data-result="${t}">Use cover</button>`:""}<a href="${a(o.source_url)}" target="_blank" rel="noopener noreferrer">Source</a></div></div>`}function H({escapeHTML:o,requestJSON:t,getContext:l}){async function a(p,g,m){try{let{job:$}=l(),w=(await t(`/api/publication-metadata/${encodeURIComponent($.library_id)}/${encodeURIComponent(g)}`)).data;if(!w.configured)return;let h=m.findIndex(R=>R.cover_url===w.metadata?.artwork_url),S=p.querySelector(`[data-cover-action][data-result="${h}"]`);if(!S)return;S.dataset.coverAction="remove",S.textContent="Remove cover",S.closest(".metadata-suggestion").querySelector(".metadata-cover-status").textContent="Current catalogue cover."}catch{}}async function c(p,g,m){let{job:$}=l(),w=p.closest(".metadata-suggestion").querySelector(".metadata-cover-status"),h=p.dataset.coverAction==="remove";p.disabled=!0,w.textContent=h?"Restoring the embedded cover\u2026":"Saving this cover\u2026";try{await t(`/api/publication-metadata/${encodeURIComponent($.library_id)}/${encodeURIComponent(m)}`,h?{method:"DELETE"}:{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify({artwork_url:g.cover_url,provider:g.provider,provider_id:g.provider_id})}),p.dataset.coverAction=h?"save":"remove",p.textContent=h?"Use cover":"Remove cover",w.textContent=h?"Embedded cover restored.":"Cover saved as a reversible catalogue override."}catch(S){w.textContent=`Could not ${h?"remove":"save"} this cover: ${S.message}`}finally{p.disabled=!1}}async function r(p,g){let{job:m,libraries:$}=l(),w=g.querySelector("[data-online-lookup]"),h=g.querySelector(".metadata-suggestions"),R=$.find(C=>C.id===m.library_id)?.metadata_provider==="hardcover"?"Hardcover":"Open Library";w.disabled=!0,h.textContent=`Searching ${R}\u2026`;try{let C=(await t(`/api/metadata/suggestions?library=${encodeURIComponent(m.library_id)}&book=${encodeURIComponent(p.dataset.book)}`)).data,G=m.items.find(x=>x.book_id===p.dataset.book&&x.code===p.dataset.code),j=C.results||[];h.innerHTML=j.length?`<p>Shared: <b>${o(C.shared.title)}</b>${C.shared.author?` \xB7 ${o(C.shared.author)}`:""}</p>${j.map((x,U)=>kt(x,U,G,o)).join("")}`:"<p>No close matches were returned. Keep the current value or enter a correction manually.</p>",h.querySelectorAll("[data-suggestion]").forEach(x=>x.onclick=()=>{let U=g.querySelector("input");U.value=x.dataset.value,U.dispatchEvent(new Event("input",{bubbles:!0})),U.focus()}),h.querySelectorAll("[data-cover-action]").forEach(x=>x.onclick=()=>c(x,j[Number(x.dataset.result)],p.dataset.book)),await a(h,p.dataset.book,j)}catch(C){h.textContent=`Could not search ${R}: ${C.message}`}finally{w.disabled=!1}}return{search:r}}function qt({document:o,$:t,$$:l,escapeHTML:a,requestJSON:c}){W(o),Z(o);let r,p,g=[],m=X({$:t,escapeHTML:a,requestJSON:c}),$=J({$:t,escapeHTML:a,requestJSON:c}),w=H({escapeHTML:a,requestJSON:c,getContext:()=>({job:r,libraries:g})}),h={missing_author:"Missing author",missing_title:"Missing title",missing_series_index:"Missing volume number",duplicate_series_index:"Reading-order conflict",duplicate_edition:"Possible duplicate edition"};function S(){return g.find(e=>e.id===t("#metadata-library").value)}async function R(){p=void 0;let e=t("#metadata-library").value;if(!e){t("#metadata-status").textContent="Add a publication shelf before inspecting metadata.";return}let i=t("#inspect-metadata");i.disabled=!0,t("#metadata-status").textContent="Inspecting the catalogue\u2026",t("#metadata-summary").hidden=!0,t("#metadata-issues").innerHTML="";try{if(S()?.kind==="music"){await m.inspect(e);return}r=(await c(`/api/metadata/jobs?library=${encodeURIComponent(e)}`,{method:"POST"})).data,E(),await P()}catch(n){t("#metadata-status").textContent=`Inspection failed: ${n.message}`}finally{i.disabled=!1}}function C(e){return e.decision||"pending"}function G(e){return e.code==="missing_author"?"Author":e.code==="missing_title"?"Title":"Volume number"}function j(e){return e.code==="missing_author"?e.authors?.filter(Boolean).join(" & ")||"Not set":e.code==="missing_title"?e.title||"Not set":e.series_index===null||e.series_index===void 0?"Not set":String(e.series_index)}function x(e){if(e.code!=="duplicate_series_index")return[];let i=String(e.series||"").trim().toLocaleLowerCase();return r.items.filter(n=>n.code==="duplicate_series_index"&&n.book_id!==e.book_id&&String(n.series||"").trim().toLocaleLowerCase()===i&&Number(n.series_index)===Number(e.series_index))}function U(e){return`${String(e.series||"").trim().toLocaleLowerCase()}\0${j(e)}`}function tt(e){let i=new Map;return e.filter(n=>n.code==="duplicate_series_index").forEach(n=>{let d=U(n);i.has(d)||i.set(d,[]),i.get(d).push(n)}),i}function et(e){return e.code!=="missing_author"||e.proposal?.source!=="consistent series siblings"||!e.proposal?.proposed?"":`${String(e.series||"").trim().toLocaleLowerCase()}\0${e.proposal.proposed.toLocaleLowerCase()}`}function at(e){let i=new Map;e.forEach(n=>{let d=et(n);d&&(i.has(d)||i.set(d,[]),i.get(d).push(n))});for(let[n,d]of i)d.length<2&&i.delete(n);return i}function ot(e,i){let n=e[0],d=n.proposal.proposed,f=e.filter(y=>C(y)==="pending").length,u=e.map(y=>`<div class="metadata-author-row" data-book="${a(y.book_id)}"><div><strong>${a(y.title||"Untitled")}</strong><small class="metadata-path">${a(y.path)}</small></div><span>${C(y)==="accepted"?"Correction saved":C(y)==="ignored"?"Keeping Unknown":"Unknown"}</span></div>`).join(""),v=i?"":`<div class="metadata-group-actions"><button data-author-action="save">Use ${a(d)} for these books</button><button data-author-action="keep">Keep all as Unknown</button></div>`;return`<article class="metadata-author-group" data-author="${a(d)}"><header><div><strong>${a(n.series||"Unnamed series")}</strong><small>${e.length.toLocaleString()} books are missing an author</small></div><span>${f?`${f.toLocaleString()} to review`:"Reviewed"}</span></header><div class="metadata-author-proposal"><small>Consistent author on other books in this series</small><strong>${a(d)}</strong></div><div class="metadata-author-rows">${u}</div>${v}<p class="metadata-group-status" role="status"></p></article>`}function nt(e,i){let n=e[0],d=j(n),f=e.filter(b=>C(b)==="pending").length,u=e.filter(b=>b.proposal?.proposed&&b.proposal.proposed!==j(b)).length,v=g.find(b=>b.id===r.library_id)?.metadata_provider,y=v==="hardcover"?"Hardcover":v==="openlibrary"?"Open Library":"",I=e.map(b=>{let K=(b.authors||[]).filter(Boolean).join(" & "),k=b.decision==="accepted"?b.decision_value:b.proposal?.proposed||j(b),N=b.proposal?.proposed&&b.proposal.proposed!==j(b),B=y?`<div class="metadata-online"><button type="button" data-online-lookup>Inspect ${y} match</button><div class="metadata-suggestions" role="status"></div></div>`:"";return`<div class="metadata-group-row" data-book="${a(b.book_id)}" data-code="${a(b.code)}" data-current="${a(j(b))}"><div><strong>${a(b.title||"Untitled")}</strong><small>${a(K||"Unknown author")}</small><small class="metadata-path">${a(b.path)}</small>${B}</div>${i?`<b>Volume ${a(k)}</b>`:`<label><span>Volume</span><input inputmode="decimal" maxlength="20" value="${a(k)}" aria-label="Volume number for ${a(b.title||"Untitled")}">${N?`<small>Title suggests ${a(b.proposal.proposed)}</small>`:""}</label>`}</div>`}).join(""),q=i?"":'<div class="metadata-group-actions"><button data-group-action="save">Save these volume numbers</button><button data-group-action="keep">Keep all as-is</button></div>',A=u?` \xB7 ${u.toLocaleString()} title ${u===1?"match":"matches"}`:"";return`<article class="metadata-duplicate-group" data-duplicate-group="${a(U(n))}"><details><summary><span><strong>${a(n.series||"Unnamed series")}</strong><small>${e.length.toLocaleString()} books share reading position ${a(d)}${A}</small></span><b>${f?`${f.toLocaleString()} to review`:"Reviewed"}</b></summary><div class="metadata-duplicate-group-body"><p>These books share one series position. BoboBooks cannot safely choose their order; enter the intended positions or keep them unchanged.</p><div class="metadata-group-rows">${I}</div>${q}<p class="metadata-group-status" role="status"></p></div></details></article>`}function it(e,i,n){let d=G(e),f=j(e),u=e.decision_value||e.proposal?.proposed||"",v=x(e),y=v.length?`<div class="metadata-conflicts"><h4>Also marked volume ${a(f)}</h4>${v.map(k=>`<div><strong>${a(k.title||"Untitled")}</strong><small>${a((k.authors||[]).join(" & ")||k.path)}</small><small class="metadata-path">${a(k.path)}</small></div>`).join("")}</div>`:"",I=`<div class="metadata-comparison"><div><small>Current ${a(d.toLowerCase())}</small><strong>${a(f)}</strong></div><div><small>${u?"Proposed correction":"Correction"}</small><strong>${u?a(u):"Enter below"}</strong></div></div>`;if(e.code==="duplicate_edition"){if(n)return"<p>Kept as an intentional edition.</p>";let k=i==="ignored",N=g.find(_=>_.id===r.library_id)?.metadata_provider,B=N==="hardcover"?"Hardcover":N==="openlibrary"?"Open Library":"",s=B?`<div class="metadata-online"><button type="button" data-online-lookup>Inspect ${B} match</button><small>This lookup does not merge or delete either edition.</small><div class="metadata-suggestions" role="status"></div></div>`:"";return`<details class="metadata-decision" ${k?"open":""}><summary>${k?"Intentional edition":"Choose what to do"}</summary><div>${s}<p>${k?"This choice will be remembered by future inspections.":"BoboBooks will keep both files. This only classifies the finding."}</p><div class="metadata-decision-actions"><button data-decision="${k?"pending":"ignored"}">${k?"Review again":"Keep both editions"}</button></div></div></details>`}if(n)return I+y;let q=d==="Volume number"?' inputmode="decimal"':"",A=g.find(k=>k.id===r.library_id)?.metadata_provider,b=A==="hardcover"?"Hardcover":A==="openlibrary"?"Open Library":"",K=b&&["missing_author","missing_title"].includes(e.code)?`<div class="metadata-online"><button type="button" data-online-lookup>Search ${b}</button><small>Shares this title${e.authors?.some(k=>k&&k.toLowerCase()!=="unknown")?" and author":""} only when pressed.</small><div class="metadata-suggestions" role="status"></div></div>`:"";return`${I}${y}<details class="metadata-decision" ${i==="pending"?"":"open"}><summary>${i==="pending"?"Choose what to do":"Change decision"}</summary><div>${K}<label>${a(d)}<input value="${a(u)}" maxlength="500"${q} aria-label="Correct ${a(d.toLowerCase())}" placeholder="Enter the correct ${a(d.toLowerCase())}"></label><div class="metadata-decision-actions"><button data-decision="accepted" ${u?"":"disabled"}>Save correction</button><button data-decision="ignored">Keep as-is</button></div></div></details>`}function E(){if(!r)return;let e=tt(r.items),i=Object.entries(r.counts||{}).filter(([,s])=>s>0);t("#metadata-summary").hidden=i.length===0,t("#metadata-summary").innerHTML=i.map(([s,_])=>s==="duplicate_series_index"?`<span><strong>${e.size.toLocaleString()}</strong>Reading-order conflict ${e.size===1?"group":"groups"}<small>${_.toLocaleString()} affected books</small></span>`:`<span><strong>${_.toLocaleString()}</strong>${a(h[s]||s)}</span>`).join("");let n=t("#metadata-filter").value,d=r.items.filter(s=>n==="all"||C(s)===n),f=new Set(d.filter(s=>s.code==="duplicate_series_index").map(U)),u=at(d),v=new Set([...u.values()].flat().map(s=>s.book_id)),y=d.filter(s=>s.code!=="duplicate_series_index"&&!v.has(s.book_id)),I=r.items.filter(s=>C(s)==="pending").length,q=r.items.filter(st).slice(0,500),A=r.status==="applied";t("#metadata-filter-wrap").hidden=A||r.issue_count===0;let b=r.inherited_decisions?` \xB7 ${r.inherited_decisions.toLocaleString()} remembered`:"";t("#metadata-status").textContent=A?`${r.books_inspected.toLocaleString()} books inspected \xB7 changes applied`:`${r.books_inspected.toLocaleString()} books inspected \xB7 ${I.toLocaleString()} ${I===1?"issue":"issues"} left to review${b}`,rt(q,A),t("#metadata-apply").hidden=r.status!=="resolved",t("#metadata-apply").innerHTML=r.status==="resolved"?'<button id="preview-metadata-apply">Review apply plan</button><p>Nothing changes until you confirm a supported apply plan.</p>':"",t("#preview-metadata-apply")?.addEventListener("click",lt);let K=[...e.entries()].filter(([s])=>f.has(s)).map(([,s])=>nt(s,A)),k=[...u.values()].map(s=>ot(s,A)),N=y.slice(0,100).map(s=>{let _=C(s),L=s.proposal?`${a(s.proposal.confidence)}-confidence suggestion from ${a(s.proposal.source)}.`:"No reliable correction could be inferred automatically.",D=(s.authors||[]).filter(Boolean).join(" & "),F=_==="pending"?h[s.code]||s.code:_==="accepted"?"Correction saved":s.code==="duplicate_edition"?"Intentional edition":"Keeping current value";return`<article data-book="${a(s.book_id)}" data-code="${a(s.code)}"><div class="metadata-book"><strong>${a(s.title||"Untitled")}</strong><small>${a(D||s.series||s.path)}</small><small class="metadata-path">${a(s.path)}</small></div><span>${a(F)}</span><p>${a(s.reason)} ${L}</p>${it(s,_,A)}</article>`}),B=[...k,...K,...N];t("#metadata-issues").innerHTML=B.length?B.join(""):`<p class="empty-state">${r.issue_count?"No issues match this filter.":"No obvious metadata problems found."}</p>`,y.length>100&&t("#metadata-issues").insertAdjacentHTML("beforeend",`<p class="metadata-more">Showing 100 of ${y.length.toLocaleString()} matching individual issues.</p>`),l(".metadata-decision").forEach(s=>{let _=s.querySelector("input"),L=s.querySelector('[data-decision="accepted"]');_&&L&&(_.oninput=()=>{L.disabled=!_.value.trim()}),s.querySelectorAll("[data-decision]").forEach(D=>D.onclick=F=>{F.preventDefault(),ut(s.closest("article"),D.dataset.decision,_?.value||"")}),s.querySelector("[data-online-lookup]")?.addEventListener("click",D=>{D.preventDefault(),w.search(s.closest("article"),s)})}),l(".metadata-duplicate-group").forEach(s=>{s.querySelector('[data-group-action="save"]')?.addEventListener("click",()=>Q(s,!1)),s.querySelector('[data-group-action="keep"]')?.addEventListener("click",()=>Q(s,!0)),s.querySelectorAll(".metadata-group-row").forEach(_=>_.querySelector("[data-online-lookup]")?.addEventListener("click",L=>{L.preventDefault(),w.search(_,_)}))}),l(".metadata-author-group").forEach(s=>{s.querySelector('[data-author-action="save"]')?.addEventListener("click",()=>O(s,!1)),s.querySelector('[data-author-action="keep"]')?.addEventListener("click",()=>O(s,!0))})}function st(e){return C(e)==="pending"&&e.proposal?.field==="series_index"&&e.proposal?.source==="title volume marker"&&e.proposal?.confidence==="high"&&e.proposal?.proposed}function rt(e,i){if(o.querySelector("#metadata-batch")?.remove(),i||!e.length)return;let n=o.createElement("div");n.id="metadata-batch",n.className="metadata-batch",n.innerHTML=`<div><strong>${e.length.toLocaleString()} clear volume ${e.length===1?"match":"matches"}</strong><small>Explicit volume or book numbers found in titles.</small></div><button>Accept ${e.length===1?"correction":"corrections"}</button><p role="status"></p>`,t("#metadata-summary").insertAdjacentElement("afterend",n),n.querySelector("button").onclick=()=>dt(n,e)}async function dt(e,i){let n=e.querySelector("button"),d=e.querySelector('[role="status"]');n.disabled=!0,n.textContent="Saving\u2026",d.textContent="";try{let f=i.map(u=>({book_id:u.book_id,code:u.code,decision:"accepted",value:u.proposal.proposed}));r=(await c(`/api/metadata/jobs/${encodeURIComponent(r.id)}/items`,{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify({decisions:f})})).data,E(),await P()}catch(f){d.textContent=`Could not save these corrections: ${f.message}`,n.disabled=!1,n.textContent="Try again"}}async function O(e,i){let n=e.querySelectorAll("button"),d=e.querySelector(".metadata-group-status"),f=new Set([...e.querySelectorAll(".metadata-author-row")].map(v=>v.dataset.book)),u=r.items.filter(v=>v.code==="missing_author"&&f.has(v.book_id));n.forEach(v=>{v.disabled=!0}),d.textContent=i?"Keeping the current authors\u2026":"Saving the author corrections\u2026";try{let v=u.map(y=>({book_id:y.book_id,code:y.code,decision:i?"ignored":"accepted",value:i?"":e.dataset.author}));r=(await c(`/api/metadata/jobs/${encodeURIComponent(r.id)}/items`,{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify({decisions:v})})).data,E(),await P()}catch(v){d.textContent=`Could not save this group: ${v.message}`,n.forEach(y=>{y.disabled=!1})}}async function Q(e,i){let n=e.querySelectorAll("button"),d=e.querySelector(".metadata-group-status"),f=[...e.querySelectorAll(".metadata-group-row")];n.forEach(u=>{u.disabled=!0}),d.textContent=i?"Keeping the current numbers\u2026":"Saving the volume numbers\u2026";try{let u=f.map(v=>{let y=v.querySelector("input"),I=i?"":y.value.trim();if(!i&&!I)throw new Error(`Enter a volume number for ${v.querySelector("strong").textContent}.`);let q=i||I===v.dataset.current?"ignored":"accepted";return{book_id:v.dataset.book,code:v.dataset.code,decision:q,value:I}});r=(await c(`/api/metadata/jobs/${encodeURIComponent(r.id)}/items`,{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify({decisions:u})})).data,E(),await P()}catch(u){d.textContent=`Could not save this group: ${u.message}`,n.forEach(v=>{v.disabled=!1})}}async function lt(){let e=t("#preview-metadata-apply");e.disabled=!0,t("#metadata-status").textContent="Preparing apply plan\u2026";try{let i=(await c(`/api/metadata/jobs/${encodeURIComponent(r.id)}/preview`)).data;p=i;let n=i.changes.length;t("#metadata-status").textContent=`${n.toLocaleString()} supported ${n===1?"change":"changes"} \xB7 ${i.unsupported.toLocaleString()} unavailable`;let d=i.mode!=="unavailable",f=T(i);t("#metadata-apply").innerHTML=`<strong>${a(i.source_type)} library</strong><p>${a(i.message)}</p>${f?`<p><b>File impact:</b> ${a(f)}</p>`:""}${n?`<details><summary>See ${n.toLocaleString()} proposed ${n===1?"change":"changes"}</summary><div>${i.changes.slice(0,100).map(u=>`<span><b>${a(u.title)}</b><small>${a(u.field.replace("_"," "))} \u2192 ${a(u.value)} \xB7 ${a(u.mode)}</small></span>`).join("")}</div></details>`:""}${d&&n&&!i.unsupported?'<button id="start-metadata-apply" class="danger">Apply these changes\u2026</button>':""}`,t("#start-metadata-apply")?.addEventListener("click",ct)}catch(i){t("#metadata-status").textContent=`Could not prepare apply plan: ${i.message}`,e.disabled=!1}}function ct(){let e=`APPLY ${r.id}`;t("#metadata-confirmation-label").textContent=e,t("#metadata-confirmation").value="",t("#metadata-apply-status").textContent="",t("#confirm-metadata-apply").disabled=!0,t("#metadata-apply-dialog").showModal(),t("#metadata-confirmation").focus()}async function pt(){let e=`APPLY ${r.id}`;if(t("#metadata-confirmation").value!==e)return;let i=t("#confirm-metadata-apply");i.disabled=!0,t("#metadata-apply-status").textContent="Applying, verifying, and preparing rollback copies\u2026";try{let n=(await c(`/api/metadata/jobs/${encodeURIComponent(r.id)}/apply`,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({confirmation:e})})).data;r=n.job,t("#metadata-apply-dialog").close(),E(),t("#metadata-status").textContent=M(n,p),await P()}catch(n){t("#metadata-apply-status").textContent=`Apply stopped: ${n.message}`,i.disabled=!1}}async function ut(e,i,n){let d=e.querySelectorAll("button");d.forEach(f=>{f.disabled=!0}),t("#metadata-status").textContent="Saving review decision\u2026";try{let f=`/api/metadata/jobs/${encodeURIComponent(r.id)}/items/${encodeURIComponent(e.dataset.book)}/${encodeURIComponent(e.dataset.code)}`;r=(await c(f,{method:"PUT",headers:{"Content-Type":"application/json"},body:JSON.stringify({decision:i,value:n})})).data,E(),await P()}catch(f){t("#metadata-status").textContent=`Could not save decision: ${f.message}`,d.forEach(u=>{u.disabled=!1})}}async function mt(e){p=void 0,t("#metadata-status").textContent="Opening saved inspection\u2026";try{r=(await c(`/api/metadata/jobs/${encodeURIComponent(e)}`)).data,t("#metadata-filter").value="pending",E()}catch(i){t("#metadata-status").textContent=`Could not open inspection: ${i.message}`}}async function P(){let e=t("#metadata-library").value;if(!e){t("#metadata-jobs").innerHTML="<p>No publication shelf selected.</p>";return}if(S()?.kind==="music"){t("#metadata-jobs").innerHTML="";return}try{let i=(await c(`/api/metadata/jobs?library=${encodeURIComponent(e)}`)).data;t("#metadata-jobs").innerHTML=i.length?i.slice(0,8).map(n=>`<button data-job="${a(n.id)}"><span><strong>${new Intl.DateTimeFormat(void 0,{dateStyle:"medium",timeStyle:"short"}).format(new Date(n.created_at))}</strong><small>${n.books_inspected.toLocaleString()} books inspected</small></span><b>${n.status==="applied"?"Applied":n.status==="resolved"?"Resolved":`${n.issue_count.toLocaleString()} issues`}</b></button>`).join(""):"<p>No saved inspections yet.</p>",l("#metadata-jobs [data-job]").forEach(n=>n.onclick=()=>mt(n.dataset.job))}catch(i){t("#metadata-jobs").innerHTML=`<p>Could not load inspection history: ${a(i.message)}</p>`}}function gt(e){g=e;let i=t("#metadata-library"),n=i.value;i.innerHTML=e.filter(d=>["books","lightnovels","comics","manga","mixed","music"].includes(d.kind||"books")).map(d=>`<option value="${a(d.id)}">${a(d.name)}</option>`).join(""),n&&[...i.options].some(d=>d.value===n)&&(i.value=n),Y()}function Y(){let e=S()?.kind==="music";o.querySelector("#metadata-batch")?.remove(),t(".metadata-ingest-preview").hidden=e,t(".metadata-history").hidden=e,t("#metadata-filter-wrap").hidden=!0,t("#music-quality-filter-wrap").hidden=!0,t("#metadata-apply").hidden=!0,t("#inspect-metadata").textContent=e?"Check music quality":"New inspection",t("#metadata-intro").textContent=e?"Review a read-only health report for one music shelf. Tags and media files are never changed.":"Inspect one library at a time. Nothing changes until you review and confirm it.",t("#metadata-status").textContent=e?"Check tags and known artwork for this music shelf.":"",m.reset(),t("#metadata-summary").hidden=!0,t("#metadata-issues").innerHTML="",e||P()}function ht(){t("#inspect-metadata").onclick=R,t("#metadata-library").onchange=()=>{$.reset(),Y()},t("#preview-ingest").onclick=()=>$.load(!0),t("#ingest-preview-more").onclick=()=>$.load(),t("#metadata-filter").onchange=E,t("#music-quality-filter").onchange=m.render,t("#metadata-confirmation").oninput=()=>{t("#confirm-metadata-apply").disabled=t("#metadata-confirmation").value!==`APPLY ${r?.id}`},t("#confirm-metadata-apply").onclick=pt}return{bind:ht,setLibraries:gt}}export{qt as createMetadataReview};
