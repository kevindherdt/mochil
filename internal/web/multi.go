package web

import (
	"encoding/json"
	"errors"
	"log/slog"
	"mochil/internal/bookcheck"
	"mochil/internal/bookstats"
	"mochil/internal/customcolumns"
	"mochil/internal/filefacts"
	"mochil/internal/isbn"
	"mochil/internal/narration"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mochil/internal/accounts"
	"mochil/internal/acquisition"
	"mochil/internal/added"
	"mochil/internal/annotations"
	"mochil/internal/appconfig"
	"mochil/internal/audio"
	"mochil/internal/catalog"
	"mochil/internal/document"
	"mochil/internal/enrichment"
	"mochil/internal/externallibrary"
	"mochil/internal/health"
	"mochil/internal/ingest"
	"mochil/internal/jellyfinsource"
	"mochil/internal/jobs"
	"mochil/internal/metadata"
	"mochil/internal/podcast"
	catalogquery "mochil/internal/query"
	"mochil/internal/reading"
	settingssvc "mochil/internal/settings"
	"mochil/internal/vaultwriter"
	"mochil/internal/video"
	"mochil/internal/wiki"
)

type Library struct {
	ID               string
	Name             string
	Kind             string
	SourceType       string
	SourcePath       string
	MetadataWrites   bool
	MetadataProvider string
	Store            catalog.Backend
	Video            *video.Store
	Audio            *audio.Store
	Documents        *document.Store
	VaultWriter      *vaultwriter.Writer
	PageStreaming    bool
}

type MultiConfig struct {
	PublicURL string
	// PublicURLFromEnvironment says MOCHIL_PUBLIC_URL supplied PublicURL, so the settings page can say
	// that the file's copy is not the one in force.
	PublicURLFromEnvironment bool
	Username                 string
	Password                 string
	// AllowOpen serves the library without a sign-in. It exists for installs that sit behind their
	// own proxy or on a machine only the owner reaches; a fresh install that leaves it off asks for
	// its first account instead of publishing itself to whoever finds the port.
	AllowOpen bool
	// DefaultTheme is the palette a client that has never chosen one gets. Written into the served HTML as
	// data-palette by the server — the generated stylesheet has no colour variables at :root, so a page that
	// ships without the attribute renders colourless until React hydrates. Empty means appconfig.DefaultTheme.
	DefaultTheme string
	Sessions     *SessionContinuity
	ConfigJSON   func() ([]byte, error)
	// Modules is the effective on/off state of each optional module. Nil means
	// every module is on, which keeps single-library and test setups unchanged.
	Modules map[string]bool
	// BaseModules is the module state from local libraries and explicit switches
	// only, before stored Jellyfin connections are counted. The runtime uses it to
	// turn video back off when the last connection is removed.
	BaseModules map[string]bool
	// ExplicitModules keeps only the module switches written in the configuration,
	// so a module that was off because no local library needed it can turn on when
	// a Jellyfin connection appears at runtime. An explicit false always wins.
	ExplicitModules map[string]bool
	// VideoFactory builds the optional video runtime the first time it is needed.
	// Nil uses the explicit video fields above (test compositions).
	VideoFactory           func() *VideoServices
	SaveConfig             func([]byte) error
	ApplyConfig            func([]byte) (SettingsApplyResult, error)
	ScanLibrary            func(string) (string, error)
	Restart                func()
	CoverCache             string
	CoverCacheMaximumBytes int64
	CoverMaximumWidth      int
	CoverMaximumHeight     int
	CoverJPEGQuality       int
	// BrowseRoots limits the folders administrators can browse when choosing a library location.
	BrowseRoots                  []string
	PublicationCache             string
	PublicationCacheBytes        int64
	PublicationCacheExpiry       time.Duration
	KoSyncEnabled                bool
	DisableKoSyncWebReaderBridge bool
	KoSyncDatabase               string
	KoSyncRegistration           bool
	KoSyncProvider               string
	KoSyncServerURL              string
	KoSyncUsername               string
	KoSyncPassword               string
	ReadingState                 string
	// AddedState is the first-seen time state file used by the Recently added
	// row. Added, when set, is the process's live store handed over by a reload.
	AddedState string
	Added      *added.Store
	// ReadingStore, when set, is the process's live reading store. A live
	// settings reload hands the running one over instead of opening the same file
	// a second time: two stores over one path each hold their own snapshot, so a
	// save through the old handler disappeared at the successor's next write.
	ReadingStore *reading.Store
	// Stores, when set, is the process's live security state (accounts and device
	// registries). A live reload hands it over so both handler generations mutate
	// one store; see StoreSet.
	Stores                     *StoreSet
	VideoState                 string
	AudioState                 string
	AudioQueueState            string
	AudioFavoritesState        string
	AudioPlaylistsState        string
	PodcastState               string
	PodcastDownloads           string
	PodcastDownloadBytes       int64
	VideoPreferences           string
	VideoMetadataState         string
	VideoMetadataArtworkCache  string
	VideoMetadataArtworkBytes  int64
	DefaultVideoPreferences    video.LanguagePreferences
	TMDBToken                  string
	HardcoverToken             string
	SubtitleExtractor          video.SubtitleExtractor
	SubtitleImages             *video.SubtitleImageStore
	HLS                        *video.HLSStore
	VideoArtwork               *video.ArtworkStore
	VideoPreviews              *video.PreviewStore
	AudioArtwork               *audio.ArtworkStore
	AudioHLS                   *audio.HLSStore
	AudioAnalysis              *audio.AnalysisQueue
	RuntimeJobs                *jobs.Pool
	CollectionsState           string
	MetadataReviewState        string
	MetadataOverrideState      string
	MetadataBackupDirectory    string
	CalibreDBCommand           string
	AndroidAPK                 string
	Narration                  narration.Config
	NarrationVoices            string
	NarrationDefaultVoiceState string
	Avatar                     appconfig.Avatar
	AvatarState                string
	Hermes                     appconfig.Hermes
	AndroidDiagnosticsState    string
	ManagedIngest              *ingest.Executor
	AccountsState              string
	// TransferJournalState is the file that records transfers whose bookkeeping
	// steps have not all finished, so they can be completed after a restart.
	TransferJournalState string
	// jellyfinQuickConnect tunes the server-side Quick Connect poller; zero
	// uses production defaults. Tests shorten timings here.
	jellyfinQuickConnect jellyfinsource.Options
}

type SettingsApplyResult = settingssvc.ApplyResult

type multiServer struct {
	cfg               MultiConfig
	libraries         []Library
	handlers          map[string]http.Handler
	root              *Server
	covers            *coverCache
	publications      *acquisition.PublicationCache
	koSyncContent     koSyncDigests
	kosync            *koSyncStore
	kosyncRemote      *koSyncRemote
	reading           *reading.Store
	readingOwned      bool // false when a live reload handed its store over
	readingSync       *reading.SyncCoordinator
	annotations       *annotations.Store
	added             *added.Store
	videoProgress     *video.ProgressStore
	audioProgress     *audio.ProgressStore
	hermesPlays       *hermesPlayStore
	hermesPlaysOnce   sync.Once
	audioQueue        *audio.QueueStore
	audioFavorites    *audio.QueueStore
	audioPlaylists    *audio.PlaylistStore
	podcasts          *podcast.Store
	podcastDownloads  *podcast.Downloader
	videoPreferences  *video.PreferenceStore
	videoMetadata     *video.MetadataStore
	metadataArtwork   *enrichment.ArtworkCache
	video             atomic.Pointer[VideoServices]
	videoFactory      func() *VideoServices
	videoInitMu       sync.Mutex
	videoInitTried    bool
	videoViewers      videoViewers
	audioArtwork      *audio.ArtworkStore
	audioHLS          *audio.HLSStore
	audioAnalysis     *audio.AnalysisQueue
	collections       *collectionStore
	externalLibrary   *externallibrary.Store
	metadataJobs      *metadata.JobStore
	metadataOverrides *catalog.OverrideStore
	customColumns     *customcolumns.Store
	bookCounts        sync.Map   // see health_http.go
	hermesTurn        sync.Mutex // one helper request to Hermes at a time, see hermes_ask.go
	musicEngines      sync.Map   // library id -> *musicrename.Engine
	polishMu          sync.Mutex // guards polishJobs, see hermes_polish.go
	polishJobs        map[string]*polishJob
	bookStats         *bookstats.Store              // words and pages counted for the editor
	bookQuality       *bookcheck.Store              // what the editor's quality check found in each file
	isbnFound         *filefacts.Store[isbn.Result] // the ISBNs the editor found by reading books
	matchFound        *filefacts.Store[bulkMatch]   // what the editor's Hardcover lookups found for each book
	hardcoverLinks    *hardcoverLinkStore
	hardcoverSkipped  *hardcoverSkipped
	hardcoverMatches  *hardcoverMatches
	// When the linked-match sweep last ran: it costs one Hardcover call per unrecorded link, so a page
	// load must not trigger it every time.
	linkedRecordMu         sync.Mutex
	linkedRecordedAt       time.Time
	hardcoverIgnored       *hardcoverIgnored
	editorUndo             editorUndo
	hardcoverMu            sync.Mutex
	hardcoverEnqueue       func(hardcoverJob) bool // set only while the Hardcover module runs; guarded by hardcoverMu
	hardcoverStop          chan struct{}           // closes when the worker is retired
	hardcoverStopOnce      sync.Once
	hardcoverWorkers       sync.WaitGroup // the sync worker and its maintenance tick, so a stop can wait for them
	hardcoverRef           *hardcoverWorkerRef
	metadataApplyMu        sync.Mutex
	ingestPreviewMu        sync.Mutex
	ingestPreviews         map[string]cachedIngestPreview
	managedIngest          *ingest.Executor
	ingestMu               sync.Mutex
	ingestTargets          map[string]*ingest.Executor
	openLibrary            *enrichment.OpenLibrary
	tmdb                   *enrichment.TMDB
	hardcover              *enrichment.Hardcover
	calibre                metadata.CalibreRunner
	calibreError           string
	devices                *koReaderDeviceStore
	androidDevices         *androidDeviceStore
	dropSessions           func(account string) error // signs an account out of every browser
	forgetBasicAuth        func()                     // drops memoized Basic-auth results after account changes
	jellyfinDevices        *androidDeviceStore
	jellyfinSource         *jellyfinsource.Service
	jellyfinLogins         jellyfinLimiter
	jellyfinStreamLogMu    sync.Mutex
	jellyfinStreamLogAt    map[string]time.Time
	androidPairings        *androidPairingStore
	androidDiagnosticStore *androidDiagnosticStore
	narration              *narration.Engine
	narrationVoices        *narration.Voices
	// Look-ahead generations and prepared sentence audio belong to this server: servers can
	// share a process (or an id for a book), and one must not stop or satisfy another's
	// look-ahead. Generations are per book, so a reader moving through another book cannot
	// cancel the sentences being prepared for this one.
	narrationLookaheadMu sync.Mutex
	narrationLookahead   map[string]int64
	narrationClipsOnce   sync.Once
	narrationClips       *narrationClips
	// accountsStore is read on every request and written once when the first account is created, or when a live
	// reload adopts the previous store. A plain field made that a data race, and a request that sampled nil was
	// treated as administrator because isAdministrator returns true while there is no account store.
	accountsStoreField atomic.Pointer[accounts.Store]
	stores             *StoreSet
	// Where the first account will be written on an install that has none yet; empty once it has one.
	firstRunAccountsPath string
	accountMutationMu    sync.Mutex
	coverSlots           chan struct{}
	// subtitleSlots bounds concurrent subtitle extractions: every request starts its
	// own ffmpeg pass over the whole file, and nothing limited how many could run.
	subtitleSlots       chan struct{}
	query               *catalogquery.Service
	wiki                *wiki.Store
	settingsService     settingssvc.Service
	health              *health.Service
	backgroundJobs      *jobs.Pool
	runtimeJobs         *jobs.Pool
	scanLibrary         func(string) (string, error)
	transferJournalOnce sync.Once
	transferJournal     *transferJournal
	transferJournalErr  error
	// The claim that keeps reconcile off a transfer a request is applying lives in the journal file, not on this
	// struct: a rebuilt server (every settings save) gets a fresh struct, and an empty in-memory set there replayed
	// live moves. See transferJournal.claim.
	// What each editor tool has had discarded, per library and per tool, so one tool's discard cannot hide
	// another tool's results for the same book.
	taskDismissals *taskDismissals
	// Which fields a Hardcover match may write, per library: the choice belongs to the library, not to the
	// browser that happened to make it.
	matchFields *matchFieldsStore
	// The palette every page wears. It has to outlive the browser's own storage: that is per origin and per device,
	// so without this a reader who picks Dusk on their phone meets the shipped theme on their desktop. Opened in
	// openStores; nil only before that runs, and effective() answers the configured default then.
	themes *themeStore
}

type managedHandler struct {
	http.Handler
	close        func()
	reconcile    func()
	flushReading func() error
	readingStore *reading.Store
	stores       *StoreSet
}

// ReadingStore hands the live reading store to a replacement handler, so a
// reload continues the same writer instead of opening a second one.
func (h *managedHandler) ReadingStore() *reading.Store { return h.readingStore }

// Stores hands the live account and device registries to a replacement handler,
// so an account change made through either generation is one change.
func (h *managedHandler) Stores() *StoreSet { return h.stores }

func (h *managedHandler) Close() {
	if h.close != nil {
		h.close()
	}
}

// FlushReadingState puts pending reading progress on disk. A live settings
// reload builds a second server that opens the same state file before the old
// one is closed, so the pending window must be written first.
func (h *managedHandler) FlushReadingState() error {
	if h.flushReading == nil {
		return nil
	}
	return h.flushReading()
}

// ReconcileTransfers lets the process's scan scheduler finish interrupted
// library transfers on the same schedule as the catalogue rescan.
func (h *managedHandler) ReconcileTransfers() {
	if h.reconcile != nil {
		h.reconcile()
	}
}

func NewMulti(cfg MultiConfig, libraries []Library, logger *slog.Logger) (http.Handler, error) {
	if (cfg.Username == "") != (cfg.Password == "") {
		return nil, errors.New("username and password must be configured together")
	}
	stores := cfg.Stores
	if stores == nil {
		stores = NewStoreSet()
	}
	m := &multiServer{
		cfg:             cfg,
		stores:          stores,
		libraries:       append([]Library(nil), libraries...),
		handlers:        make(map[string]http.Handler, len(libraries)),
		root:            &Server{cfg: Config{PublicURL: strings.TrimRight(cfg.PublicURL, "/"), BasePath: "/opds"}, log: logger},
		coverSlots:      make(chan struct{}, 3),
		subtitleSlots:   make(chan struct{}, 2),
		audioArtwork:    cfg.AudioArtwork,
		audioHLS:        cfg.AudioHLS,
		audioAnalysis:   cfg.AudioAnalysis,
		backgroundJobs:  jobs.New(2, 64),
		runtimeJobs:     cfg.RuntimeJobs,
		scanLibrary:     cfg.ScanLibrary,
		openLibrary:     enrichment.NewOpenLibrary(nil),
		tmdb:            enrichment.NewTMDB(cfg.TMDBToken, nil),
		hardcover:       enrichment.NewHardcover(cfg.HardcoverToken, nil),
		metadataArtwork: enrichment.NewArtworkCache(cfg.VideoMetadataArtworkCache, cfg.VideoMetadataArtworkBytes, nil),
		managedIngest:   cfg.ManagedIngest,
		videoFactory:    cfg.VideoFactory,
	}
	if cfg.SubtitleExtractor != nil || cfg.SubtitleImages != nil || cfg.HLS != nil || cfg.VideoArtwork != nil || cfg.VideoPreviews != nil {
		m.video.Store(&VideoServices{
			Subtitles:      cfg.SubtitleExtractor,
			SubtitleImages: cfg.SubtitleImages,
			HLS:            cfg.HLS,
			VideoArtwork:   cfg.VideoArtwork,
			VideoPreviews:  cfg.VideoPreviews,
		})
	}
	if shared := stores.existingHardcoverStores(); shared != nil {
		m.useHardcoverStores(shared)
	} else {
		m.useHardcoverStores(newHardcoverStores())
	}
	if cfg.VideoMetadataState != "" {
		m.tmdb.PersistEpisodes(filepath.Join(filepath.Dir(cfg.VideoMetadataState), "tmdb-episodes.json"))
		m.tmdb.PersistDetails(filepath.Join(filepath.Dir(cfg.VideoMetadataState), "tmdb-details.json"))
	}
	if cfg.Modules != nil && cfg.Modules["narration"] {
		m.narration = narration.New(cfg.Narration)
		if cfg.NarrationVoices != "" {
			m.narrationVoices = narration.NewVoices(cfg.NarrationVoices)
		}
	}
	if cfg.moduleOn("android") {
		m.androidDiagnosticStore = newAndroidDiagnosticStore(cfg.AndroidDiagnosticsState, 2<<20)
	}
	built := false
	defer func() {
		if !built {
			m.close()
		}
	}()
	effectiveUsername := cfg.KoSyncUsername
	passwordConfigured := cfg.KoSyncPassword != ""
	if effectiveUsername == "" && cfg.KoSyncProvider != "external" {
		effectiveUsername = cfg.Username
		passwordConfigured = cfg.Password != ""
	}
	m.settingsService = settingssvc.Service{ReadSource: cfg.ConfigJSON, SaveSource: cfg.SaveConfig, ApplySource: cfg.ApplyConfig, EffectiveUser: effectiveUsername, PasswordConfigured: passwordConfigured, EffectivePublicURL: cfg.PublicURL, PublicURLFromEnvironment: cfg.PublicURLFromEnvironment}
	if command, err := metadata.FindCalibreCommand(cfg.CalibreDBCommand); err != nil {
		m.calibreError = err.Error()
	} else {
		m.calibre = command
	}
	if cfg.CoverCache != "" {
		m.covers = newCoverCache(cfg.CoverCache, cfg.CoverCacheMaximumBytes, cfg.CoverMaximumWidth, cfg.CoverMaximumHeight, cfg.CoverJPEGQuality, logger)
		m.scheduleCoverMaintenance()
	}
	if cfg.PublicationCache != "" {
		m.publications = acquisition.NewPublicationCache(cfg.PublicationCache, cfg.PublicationCacheBytes, cfg.PublicationCacheExpiry, logger)
		m.schedulePublicationMaintenance()
	}
	if err := m.configurePersistentStores(cfg); err != nil {
		return nil, err
	}
	// Boot creates the video runtime only when the module is already effective
	// (local video libraries or a stored Jellyfin connection). Otherwise the
	// factory waits for the first request that actually needs it.
	m.moduleOn("video")
	if err := m.configureKoSync(cfg); err != nil {
		return nil, err
	}
	if err := m.configureLibraries(cfg, logger); err != nil {
		return nil, err
	}
	// Open the transfer journal before serving and finish anything a previous
	// run left behind: the stores are open and the libraries are known now.
	if _, err := m.transfers(); err != nil {
		return nil, err
	}
	m.reconcileTransfers()
	var handler http.Handler = m
	if (cfg.Username != "" || m.accountStore() != nil || m.needsFirstAccount()) && !cfg.AllowOpen {
		sessions := cfg.Sessions
		if sessions == nil {
			sessions = NewSessionContinuity()
		}
		m.dropSessions = sessions.revokeAccount
		m.forgetBasicAuth = sessions.forgetCredentials
		sessions.setSetup(m.needsFirstAccount, m.createFirstRunAccount)
		// The sign-in and first-run pages are drawn before any identity exists, so the server has to
		// tell them which palette to wear: without this they fall back to the compiled default and a
		// reader who chose something else is greeted in the wrong colours.
		sessions.SetThemeSource(m.themeAttributes)
		handler = sessions.wrap(cfg.Username, cfg.Password, m.authenticateAccount, m.resolveAccountIdentity, handler, func(r *http.Request) bool {
			return r.URL.Path == "/healthz" || r.URL.Path == "/about" || r.URL.Path == "/api/version" || r.URL.Path == "/sw.js" || r.URL.Path == "/manifest.webmanifest" || strings.HasPrefix(r.URL.Path, "/assets/") || strings.HasPrefix(r.URL.Path, "/next/") || (m.kosync != nil && isKoSyncPath(r.URL.Path)) || strings.HasPrefix(r.URL.Path, "/api/koreader/v1/") || (strings.HasPrefix(r.URL.Path, "/api/android/v1/") && r.URL.Path != "/api/android/v1/login") || isJellyfinPath(r.URL.Path)
		})
	}
	built = true
	return &managedHandler{Handler: handler, close: m.close, reconcile: m.reconcileTransfers, flushReading: m.flushReading, readingStore: m.reading, stores: m.stores}, nil
}

func (m *multiServer) close() {
	// The Hardcover worker belongs to this handler generation: retire it so a live
	// settings save does not leave the old worker retrying against the stores the
	// replacement now owns.
	m.stopHardcoverSync()
	// Reading progress is written in the background, so shutdown has to put the
	// last window on disk itself. Everything below only stops goroutines; this
	// is the one store whose data would otherwise be lost silently.
	if m.reading != nil && m.readingOwned {
		if err := m.reading.Close(); err != nil {
			slog.Error("reading progress could not be saved at shutdown", "error", err)
		}
	}
	if m.narration != nil {
		m.narration.Close()
	}
	if m.jellyfinSource != nil {
		m.jellyfinSource.Close()
	}
	if m.podcastDownloads != nil {
		m.podcastDownloads.Close()
	}
	if m.backgroundJobs != nil {
		m.backgroundJobs.Close()
	}
	m.videoState().Close()
	if m.audioArtwork != nil {
		m.audioArtwork.Close()
	}
	if m.audioHLS != nil {
		m.audioHLS.Close()
	}
	if m.audioAnalysis != nil {
		m.audioAnalysis.Close()
	}
}

// flushReading writes pending reading progress without stopping the writer; see
// managedHandler.FlushReadingState.
func (m *multiServer) flushReading() error {
	if m.reading == nil {
		return nil
	}
	return m.reading.Flush()
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// narrationEnabled reports the switch, not the runtime: "off" and "no runtime installed" are
// different problems for the person reading the settings page, and one of them is a two-tap fix.
func (m *multiServer) narrationEnabled() bool { return m.moduleOn("narration") }

// accountStore returns the account store, or nil during the first run before one exists. Every read goes through the atomic
// so a request cannot observe a half-published store -- and, more importantly, cannot be treated as administrator merely
// because the field still held nil while the first account was being created (or a live reload was adopting the previous one).
func (m *multiServer) accountStore() *accounts.Store { return m.accountsStoreField.Load() }
