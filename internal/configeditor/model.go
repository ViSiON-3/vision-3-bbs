package configeditor

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/ftn"
	"github.com/ViSiON-3/vision-3-bbs/internal/qwknet"
	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

const (
	minWidth  = 80
	minHeight = 25
)

// editorMode represents the current interaction state.
type editorMode int

const (
	modeTopMenu                editorMode = iota // Top-level menu
	modeSysConfigMenu                            // System Configuration inner menu
	modeSysConfigEdit                            // System config field navigation
	modeSysConfigField                           // System config field editing (textinput active)
	modeRecordList                               // Scrollable record list
	modeRecordEdit                               // Single record field navigation
	modeRecordField                              // Single record field editing
	modeExitConfirm                              // Unsaved changes exit confirm
	modeSaveConfirm                              // Confirm save
	modeHelp                                     // Help screen overlay
	modeDeleteConfirm                            // Confirm delete record
	modeLookupPicker                             // Lookup picker popup
	modeRecordReorder                            // Reorder mode (move record to new position)
	modeCategoryMenu                             // Generic category sub-menu
	modeWizardForm                               // Wizard form field navigation
	modeWizardField                              // Wizard form field editing (textinput active)
	modeV3NetWizardStep                          // Hub areas sub-form
	modeV3NetIdentity                            // V3Net Node Identity screen
	modeV3NetHubAreas                            // Hub area management list
	modeV3NetAreaDeleteConfirm                   // Confirm area removal from config
	modeV3NetAreaDeleteJAM                       // Confirm JAM file deletion
	modeV3NetAreaRename                          // Rename area form
	modeV3NetAreaRenameJAM                       // Confirm JAM base path rename
	modeV3NetAreaInsert                          // Insert new area form
	modeNavSaveConfirm                           // Save-and-continue confirm (does not quit)
	modeWizardExitConfirm                        // Wizard discard/save confirm
	modeV3NetAreaBrowser                         // Area browser (NAL fetch + subscribe)
	modeRegistryBrowser                          // Registry browser (discover networks)
	modeFTNWizardForm                            // FTN wizard form navigation
	modeFTNWizardField                           // FTN wizard field editing (textinput active)
	modeFTNWizardPicker                          // Add-new vs edit-existing choice on wizard entry
	modeFTNNetworkBrowser                        // Known FTN network list with info panel
	modeFTNAreaBrowser                           // FTN echo area selection from downloaded echolist
	modeFTNAreaDownloading                       // Progress state while downloading echolist
	modeFTNNodelistLookup                        // Progress state while downloading nodelist
	modeQuitConfirm                              // Plain Exit? Y/N confirm (used by Task 10)
	modeV3NetNodes                               // Node management (hosted network node approvals)
	modeQWKWizardForm                            // QWK network wizard form navigation
	modeQWKWizardField                           // QWK network wizard field editing
	modeQWKNetworkBrowser                        // Known QWK network list
	modeQWKConfBrowser                           // Hub conference selection
	modeQWKConfFetching                          // Progress state while the hub's conference list downloads
	modeQWKWizardPicker                          // Add-new vs edit-existing choice on QWK wizard entry
	modeAreaSyncConfirm                          // Apply an Auto-Create change to the network's existing areas
	modeColorRamp                                // Colour ramp editor over the edit screen (color_ramp.go)
	modeColorAttr                                // Colour attribute picker over the edit screen (color_attr.go)
	modeBRE                                      // BRE league creation and board setup
)

// topMenuItem defines an entry in the top-level menu.
type topMenuItem struct {
	Key   string // Display key (1-9, A, Q)
	Label string // Display label
}

// categoryMenuItem defines an entry in a generic category sub-menu.
type categoryMenuItem struct {
	Label      string     // Display label
	RecordType string     // If non-empty, opens record list for this type
	Mode       editorMode // If non-zero, transitions to this mode instead
}

// sysConfigMenuItem defines an entry in a system-config-style inner menu.
// Build returns the field definitions for the item's sub-screen.
type sysConfigMenuItem struct {
	Label string
	Build func(m *Model) []fieldDef
}

// wizardArea is a single area entry in the hub setup wizard.
type wizardArea struct {
	Tag         string
	Name        string
	Description string
	BasePath    string
}

// areaBrowserItem represents one area in the NAL area browser.
type areaBrowserItem struct {
	Tag         string // NAL area tag (e.g. "fel.general")
	Name        string // Display name (e.g. "General")
	Description string
	Status      string // "", "ACTIVE", "PENDING", "DENIED"
	Subscribed  bool   // toggled by Space
	LocalBoard  string // auto-generated or user-edited local board name
}

// wizardState holds all transient state for the V3Net setup wizard.
type wizardState struct {
	flow string // "leaf" or "hub"
	step int    // current step index (hub areas sub-form only)

	// Leaf wizard fields
	hubURL       string
	networkName  string
	pollInterval string
	origin       string
	fetchError   string // set if auto-fetch failed

	// regEntry is the registry entry the hub URL and network were filled
	// from, if any. Its published keys become the new leaf's pins, provided
	// the sysop has not since changed the hub URL or network.
	regEntry *protocol.RegistryEntry
	// browsedCoordKey is the coordinator key the last NAL the area browser
	// verified for browsedHub/browsedNetwork was accepted under: the key
	// that signed it, or the registry key its handovers led from. With no
	// registry key it becomes the new leaf's pin; with one, the two must
	// agree.
	browsedCoordKey, browsedHub, browsedNetwork string

	selectedAreas []areaBrowserItem // areas selected during wizard flow

	// Hub wizard fields (steps 0–3)
	netName          string
	netDesc          string
	port             string
	autoApprove      bool
	autoApproveAreas bool
	areas            []wizardArea
	areaEditTag      string
	areaEditName     string
	areaEditDesc     string
	areaAdding       bool // true when the area form is open
	areaCursor       int  // highlighted area in the area list
	areaEditField    int  // active field in area form (0=tag, 1=name, 2=desc)
	areaEditIdx      int  // -1=adding new, >=0=editing existing area
}

// Model is the BubbleTea model for the config editor TUI.
type Model struct {
	bre *breSetup
	// Config data
	configs    *allConfigs
	origServer config.ServerConfig // snapshot for dirty tracking
	configPath string
	dirty      bool

	// Own addresses binkd.conf may still declare, keyed by network: changes
	// saved to ftn.json that have not been applied to binkd.conf yet. See
	// saveAll.
	staleBinkdAddrs map[string]string

	// Why the last save could not sync binkd.conf, nil if it could. saveAll
	// puts this in its status message; a caller that replaces the message
	// with its own result has to carry the warning across.
	binkdSyncErr error

	// Top menu state
	topCursor int
	topItems  []topMenuItem

	// Category sub-menu state
	catMenuTitle  string
	catMenuItems  []categoryMenuItem
	catMenuCursor int

	// Back-navigation: where Escape in record list / wizard returns to.
	// Zero means modeTopMenu (default for items opened directly from top menu).
	returnMode editorMode

	// System config inner menu
	sysMenuCursor int
	sysMenuItems  []sysConfigMenuItem
	sysMenuTitle  string     // header for the active inner menu
	sysSubScreen  int        // index of the active sub-screen within sysMenuItems
	sysFields     []fieldDef // current sub-screen fields

	// Record list state
	recordType    string // "msgarea", "filearea", "conference", etc.
	recordCursor  int
	recordScroll  int
	recordFields  []fieldDef // fields for current record
	recordEditIdx int        // index of record being edited
	eventAsCron   bool       // the event being edited has its schedule shown as cron
	editField     int        // current field index
	fieldScroll   int        // first visible field row in edit screens
	stayOnField   bool       // if true, don't advance to next field after apply (e.g. FTN network rename)

	// Reorder state
	reorderSourceIdx int // index of record being moved (-1 when inactive)
	reorderMinIdx    int // lower bound for cursor in reorder mode (conference clamp)
	reorderMaxIdx    int // upper bound (inclusive) for cursor in reorder mode

	// Text input (shared for editing fields)
	textInput textinput.Model

	// Lookup picker state
	pickerItems      []LookupItem // items for current picker
	pickerCursor     int          // highlighted item
	pickerScroll     int          // scroll offset
	pickerReturnMode editorMode   // mode to return to on cancel/select
	ramp             rampEditor   // colour ramp editor state (color_ramp.go)
	attr             attrEditor   // colour attribute picker state (color_attr.go)

	// Confirm dialog
	confirmYes        bool
	areaSync          *areaSyncPrompt // pending offer opened by modeAreaSyncConfirm
	navSaveDestMode   editorMode      // where to go on Yes or No
	navSaveSourceMode editorMode      // where to return on ESC (cancel)

	// V3Net setup wizard state
	wizard       *wizardState // pointer so field closures survive value-receiver copies
	wizardFields []fieldDef   // fields for wizard form
	wizardTitle  string       // title for wizard form box

	// V3Net Node Identity screen state
	identitySubState      int // 0=main, 1=showPhrase, 2=exportPrompt, 3=recoverInput, 4=recoverConfirm
	identityPhrase        string
	identityRecoverInput  string
	identityRecoverNodeID string

	// V3Net hub area management state
	hubAreaNetwork   string // network name for filtering areas
	hubAreaCursor    int
	hubAreaScroll    int
	hubAreaTargetIdx int // MsgAreas index of area being edited/deleted

	// Edit form state (0=tag, 1=name, 2=desc, 3=basepath)
	hubAreaEditStep int
	hubAreaEditTag  string
	hubAreaEditName string
	hubAreaEditDesc string
	hubAreaEditBase string
	hubAreaOldTag   string // original tag before editing (for self-leaf sync)
	hubAreaOldBase  string // original base path (for JAM rename detection)

	// Insert form state (0=tag, 1=name, 2=desc, 3=basepath)
	hubAreaInsertStep int
	hubAreaInsertTag  string
	hubAreaInsertName string
	hubAreaInsertDesc string
	hubAreaInsertBase string

	// V3Net area browser state
	areaBrowserHub     string            // hub URL being browsed
	areaBrowserNetwork string            // network name
	areaBrowserAreas   []areaBrowserItem // fetched areas with status
	areaBrowserCursor  int               // highlighted row
	areaBrowserScroll  int               // scroll offset
	areaBrowserLoading bool              // true while NAL fetch in flight
	areaBrowserError   string            // error from fetch/subscribe
	areaBrowserReturn  editorMode        // mode to return to on ESC

	// V3Net registry browser state
	regBrowserEntries   []protocol.RegistryEntry // fetched networks
	regBrowserCursor    int                      // highlighted row
	regBrowserScroll    int                      // scroll offset
	regBrowserLoading   bool                     // true while fetch in flight
	regBrowserCancel    context.CancelFunc       // cancels the in-flight fetch
	regBrowserRequestID uint64                   // monotonic; stale responses are ignored
	regBrowserError     string                   // error from fetch
	regBrowserReturn    editorMode               // mode to return to on ESC

	// V3Net node management state
	nodesNetwork       string              // hosted network being managed
	nodesList          []protocol.NodeInfo // fetched node registrations
	nodesCursor        int                 // highlighted row
	nodesScroll        int                 // scroll offset
	nodesLoading       bool                // true while node fetch in flight
	nodesError         string              // error from fetch
	nodesConfirmDelete bool                // true while awaiting Y/N for remove

	// FTN setup wizard state
	ftnWizard       *ftnWizardState // pointer so field closures survive value-receiver copies
	ftnWizardFields []fieldDef      // fields for FTN wizard form

	// FTN network browser state
	ftnNetBrowserEntries []ftn.RegistryNetwork // loaded from embedded registry
	ftnNetBrowserCursor  int
	ftnNetBrowserScroll  int

	// FTN wizard entry picker: choose between adding a network and editing
	// one that is already configured. Entry 0 is always "add new"; the rest
	// index into ftnWizardPickerKeys.
	ftnWizardPickerKeys   []string
	ftnWizardPickerCursor int
	ftnWizardPickerScroll int

	// wizardExitSource is the wizard form that opened the "Unsaved Wizard"
	// dialog, so Y/N act on that wizard and not on stale data left in
	// another one.
	wizardExitSource editorMode

	// QWK network wizard state
	qwkWizard          *qwkWizardState // pointer so field closures survive value-receiver copies
	qwkWizardFields    []fieldDef
	qwkNetBrowserNets  []qwknet.KnownNetwork
	qwkNetBrowserCur   int
	qwkNetBrowserScrl  int
	qwkConfBrowserCur  int
	qwkConfBrowserScrl int
	qwkConfBrowserSel  []bool // working copy; Enter commits, ESC discards
	qwkConfBrowserErr  string
	// QWK wizard entry picker: entry 0 is "add new", the rest index into
	// qwkWizardPickerKeys.
	qwkWizardPickerKeys   []string
	qwkWizardPickerCursor int
	qwkWizardPickerScroll int

	// FTN area browser state
	ftnAreaBrowserAreas      []ftn.EchoArea // parsed from downloaded echolist
	ftnAreaBrowserSelected   []bool         // parallel array, true = subscribed
	ftnAreaBrowserCursor     int
	ftnAreaBrowserScroll     int
	ftnAreaBrowserLoading    bool
	ftnAreaBrowserError      string
	ftnAreaBrowserGeneration uint64 // monotonic across wizard sessions
	ftnAreaBrowserFiles      bool   // browsing file echoes rather than echo areas

	// Seed phrase interstitial (shown after first-time wizard save)
	showSeedInterstitial   bool
	seedInterstitialPhrase string
	seedInterstitialNodeID string
	keyExistedBeforeSave   bool

	// Terminal
	width    int
	height   int
	mode     editorMode
	message  string // Flash message
	backdrop *backdrop
	// backdropArt is the raw bytes of the backdrop screen chosen at startup,
	// reused when the backdrop is rebuilt on resize.
	backdropArt []byte

	splashActive bool // true while the startup art splash is showing
}

// splashDoneMsg fires when the startup art splash timer elapses.
type splashDoneMsg struct{}

// New creates a new config editor model.
func New(configPath string) (Model, error) {
	cfgs, err := loadAllConfigs(configPath)
	if err != nil {
		return Model{}, fmt.Errorf("loading configs: %w", err)
	}
	configs := &cfgs

	ti := textinput.New()
	ti.Prompt = ""
	ti.CharLimit = 80
	ti.Width = 40

	topItems := []topMenuItem{
		{"1", "System Setup"},
		{"2", "Access & Security"},
		{"3", "Areas and Conferences"},
		{"4", "Echomail Networking"},
		{"5", "QWK Networking"},
		{"6", "ViSiON/3 Networking (V3Net)"},
		{"7", "Door Programs"},
		{"8", "Transfer Protocols"},
		{"9", "Archivers"},
		{"0", "Event Scheduler"},
		{"A", "Login Sequence"},
		{"B", "ZipLab Upload Processing"},
		{"C", "Theme"},
		{"Q", "Quit Program"},
	}

	sysMenuItems := systemConfigMenuItems()

	// Choose the backdrop screen once per startup; the bytes are reused on
	// resize so the screen stays consistent for the session.
	art := pickBackdropArt()

	return Model{
		configs:      configs,
		origServer:   configs.Server,
		configPath:   configPath,
		topItems:     topItems,
		sysMenuItems: sysMenuItems,
		sysMenuTitle: "System Setup",
		textInput:    ti,
		wizard:       &wizardState{},
		width:        minWidth,
		height:       minHeight,
		mode:         modeTopMenu,
		backdropArt:  art,
		backdrop:     loadBackdropFrom(art, minWidth, minHeight),
	}, nil
}

// WithStartupSplash enables the ~2s startup art splash. Opt-in so tests that
// build via New are unaffected; cmd/config/main.go calls it for the real TUI.
func (m Model) WithStartupSplash() Model {
	m.splashActive = true
	return m
}

// WithStartupMessage sets the initial status-line message shown when the
// editor opens (e.g. "binkd.conf was missing - regenerated"). Opt-in like
// WithStartupSplash; cmd/config/main.go uses it for startup notices.
func (m Model) WithStartupMessage(msg string) Model {
	m.message = msg
	return m
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	title := tea.SetWindowTitle("ViSiON/3 Configuration Editor")
	if m.splashActive {
		return tea.Batch(title, tea.Tick(2*time.Second, func(time.Time) tea.Msg {
			return splashDoneMsg{}
		}))
	}
	return title
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.width < minWidth {
			m.width = minWidth
		}
		if m.height < minHeight {
			m.height = minHeight
		}
		m.backdrop = loadBackdropFrom(m.backdropArt, m.width, m.height)
		return m, nil

	case splashDoneMsg:
		m.splashActive = false
		return m, nil

	case fetchNetworksMsg:
		return m.handleFetchNetworksMsg(msg)

	case fetchNALMsg:
		return m.handleFetchNALMsg(msg)

	case subscribeAreasMsg:
		return m.handleSubscribeAreasMsg(msg)

	case breLoaded:
		return m.finishBRE(msg)
	case fetchNodesMsg:
		return m.handleFetchNodesMsg(msg)

	case nodeActionMsg:
		return m.handleNodeActionMsg(msg)

	case fetchRegistryMsg:
		return m.handleFetchRegistryMsg(msg)

	case ftnEcholistMsg:
		return m.handleFTNEcholistMsg(msg)

	case ftnNodelistMsg:
		return m.handleFTNNodelistMsg(msg)

	case qwkConfsMsg:
		return m.handleQWKConfsMsg(msg)

	case rampTickMsg:
		return m.handleRampTick(msg)

	case tea.KeyMsg:
		if m.splashActive {
			m.splashActive = false
			return m, nil
		}
		prevMode := m.mode
		prevMessage := m.message
		var result tea.Model
		var cmd tea.Cmd
		switch m.mode {
		case modeTopMenu:
			result, cmd = m.updateTopMenu(msg)
		case modeBRE:
			result, cmd = m.updateBRE(msg)
		case modeCategoryMenu:
			result, cmd = m.updateCategoryMenu(msg)
		case modeSysConfigMenu:
			result, cmd = m.updateSysConfigMenu(msg)
		case modeSysConfigEdit:
			result, cmd = m.updateSysConfigEdit(msg)
		case modeSysConfigField:
			result, cmd = m.updateSysConfigField(msg)
		case modeRecordList:
			result, cmd = m.updateRecordList(msg)
		case modeRecordReorder:
			result, cmd = m.updateRecordReorder(msg)
		case modeRecordEdit:
			result, cmd = m.updateRecordEdit(msg)
		case modeRecordField:
			result, cmd = m.updateRecordField(msg)
		case modeExitConfirm, modeSaveConfirm, modeDeleteConfirm, modeQuitConfirm:
			result, cmd = m.updateConfirm(msg)
		case modeLookupPicker:
			result, cmd = m.updateLookupPicker(msg)
		case modeColorRamp:
			result, cmd = m.updateColorRamp(msg)
		case modeColorAttr:
			result, cmd = m.updateColorAttr(msg)
		case modeHelp:
			result, cmd = m.updateHelp(msg)
		case modeWizardForm:
			result, cmd = m.updateWizardForm(msg)
		case modeWizardField:
			result, cmd = m.updateWizardField(msg)
		case modeV3NetWizardStep:
			result, cmd = m.updateV3NetWizardStep(msg)
		case modeV3NetIdentity:
			result, cmd = m.updateV3NetIdentity(msg)
		case modeV3NetHubAreas:
			result, cmd = m.updateV3NetHubAreas(msg)
		case modeV3NetAreaDeleteConfirm, modeV3NetAreaDeleteJAM:
			result, cmd = m.updateV3NetAreaDelete(msg)
		case modeV3NetAreaInsert:
			result, cmd = m.updateV3NetAreaInsert(msg)
		case modeV3NetAreaRename, modeV3NetAreaRenameJAM:
			result, cmd = m.updateV3NetAreaRename(msg)
		case modeNavSaveConfirm:
			result, cmd = m.updateNavSaveConfirm(msg)
		case modeWizardExitConfirm:
			result, cmd = m.updateWizardExitConfirm(msg)
		case modeV3NetAreaBrowser:
			result, cmd = m.updateV3NetAreaBrowser(msg)
		case modeV3NetNodes:
			result, cmd = m.updateV3NetNodes(msg)
		case modeRegistryBrowser:
			result, cmd = m.updateRegistryBrowser(msg)
		case modeFTNWizardForm:
			result, cmd = m.updateFTNWizardForm(msg)
		case modeFTNWizardField:
			result, cmd = m.updateFTNWizardField(msg)
		case modeFTNWizardPicker:
			result, cmd = m.updateFTNWizardPicker(msg)
		case modeFTNNetworkBrowser:
			result, cmd = m.updateFTNNetworkBrowser(msg)
		case modeFTNAreaBrowser:
			result, cmd = m.updateFTNAreaBrowser(msg)
		case modeFTNAreaDownloading:
			result, cmd = m.updateFTNAreaDownloading(msg)
		case modeFTNNodelistLookup:
			result, cmd = m.updateFTNNodelistLookup(msg)
		case modeQWKWizardForm:
			result, cmd = m.updateQWKWizardForm(msg)
		case modeQWKWizardField:
			result, cmd = m.updateQWKWizardField(msg)
		case modeQWKNetworkBrowser:
			result, cmd = m.updateQWKNetworkBrowser(msg)
		case modeQWKConfBrowser:
			result, cmd = m.updateQWKConfBrowser(msg)
		case modeQWKConfFetching:
			result, cmd = m.updateQWKConfFetching(msg)
		case modeQWKWizardPicker:
			result, cmd = m.updateQWKWizardPicker(msg)
		case modeAreaSyncConfirm:
			result, cmd = m.updateAreaSyncConfirm(msg)
		default:
			return m, nil
		}
		// A field edit may have queued an offer to apply it to existing areas.
		if nm, ok := result.(Model); ok {
			result = nm.showPendingAreaSync()
		}
		// Clear a stale non-error flash message when navigating to a
		// different screen. A message set by this key's own handler (a save
		// confirmation, or why a submitted form reopened) is the result of the
		// navigation and must stay visible.
		if nm, ok := result.(Model); ok && nm.mode != prevMode && nm.message == prevMessage && !strings.HasPrefix(nm.message, "SAVE ERROR") {
			nm.message = ""
			return nm, cmd
		}
		return result, cmd
	}
	return m, nil
}

// --- Top Menu Mode ---

// updateTopMenu handles key events in the top-level category menu.
func (m Model) updateTopMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyUp:
		if m.topCursor > 0 {
			m.topCursor--
		}
	case tea.KeyDown:
		if m.topCursor < len(m.topItems)-1 {
			m.topCursor++
		}
	case tea.KeyHome:
		m.topCursor = 0
	case tea.KeyEnd:
		m.topCursor = len(m.topItems) - 1
	case tea.KeyEnter:
		return m.selectTopMenuItem()
	case tea.KeyEscape:
		return m.tryExit()
	default:
		key := strings.ToUpper(msg.String())
		for i, item := range m.topItems {
			if item.Key == key {
				m.topCursor = i
				return m.selectTopMenuItem()
			}
		}
	}
	return m, nil
}

// selectTopMenuItem activates the currently highlighted top-menu item.
func (m Model) selectTopMenuItem() (Model, tea.Cmd) {
	switch m.topCursor {
	case 0: // System Setup
		m.sysMenuItems = systemConfigMenuItems()
		m.sysMenuTitle = "System Setup"
		m.mode = modeSysConfigMenu
		m.sysMenuCursor = 0
		return m, nil

	case 1: // Access & Security
		m.sysMenuItems = securityMenuItems()
		m.sysMenuTitle = "Access & Security"
		m.mode = modeSysConfigMenu
		m.sysMenuCursor = 0
		return m, nil

	case 2: // Areas and Conferences
		m.catMenuTitle = "Areas and Conferences"
		m.catMenuItems = []categoryMenuItem{
			{Label: "Message Areas", RecordType: "msgarea"},
			{Label: "File Areas", RecordType: "filearea"},
			{Label: "Conferences", RecordType: "conference"},
		}
		m.catMenuCursor = 0
		m.mode = modeCategoryMenu
		return m, nil

	case 3: // Echomail Networking
		m.catMenuTitle = "Echomail Networking"
		m.catMenuItems = []categoryMenuItem{
			{Label: "Echomail Networks", RecordType: "ftn"},
			{Label: "Echomail Links", RecordType: "ftnlink"},
			{Label: "FTN Setup Wizard", Mode: modeFTNWizardForm},
		}
		m.catMenuCursor = 0
		m.mode = modeCategoryMenu
		return m, nil

	case 4: // QWK Networking: its own network type, not FidoNet echomail.
		m.catMenuTitle = "QWK Networking"
		m.catMenuItems = []categoryMenuItem{
			{Label: "QWK Networks", RecordType: "qwknet"},
			{Label: "QWK Network Wizard", Mode: modeQWKWizardForm},
		}
		m.catMenuCursor = 0
		m.mode = modeCategoryMenu
		return m, nil

	case 5: // V3Net Networking
		m.catMenuTitle = "ViSiON/3 Networking (V3Net)"
		m.catMenuItems = []categoryMenuItem{
			{Label: "Node Identity", Mode: modeV3NetIdentity},
			{Label: "Subscriptions", RecordType: "v3netleaf"},
			{Label: "Hosted Networks", RecordType: "v3nethub"},
		}
		m.catMenuCursor = 0
		m.mode = modeCategoryMenu
		return m, nil

	case 6: // Door Programs: the doors and the categories that group them
		m.catMenuTitle = "Door Programs"
		m.catMenuItems = []categoryMenuItem{
			{Label: "Doors", RecordType: "door"},
			{Label: "Door Categories", RecordType: "doorcategory"},
			{Label: "InterBBS League Setup", Mode: modeBRE},
		}
		m.catMenuCursor = 0
		m.mode = modeCategoryMenu
		return m, nil

	case 7: // Transfer Protocols (direct)
		m.recordType = "protocol"
		m.recordCursor = 0
		m.recordScroll = 0
		m.returnMode = modeTopMenu
		m.mode = modeRecordList
		return m, nil

	case 8: // Archivers (direct)
		m.recordType = "archiver"
		m.recordCursor = 0
		m.recordScroll = 0
		m.returnMode = modeTopMenu
		m.mode = modeRecordList
		return m, nil

	case 9: // Event Scheduler (direct)
		m.recordType = "event"
		m.recordCursor = 0
		m.recordScroll = 0
		m.returnMode = modeTopMenu
		m.mode = modeRecordList
		return m, nil

	case 10: // Login Sequence (direct)
		m.recordType = "login"
		m.recordCursor = 0
		m.recordScroll = 0
		m.returnMode = modeTopMenu
		m.mode = modeRecordList
		return m, nil

	case 11: // ZipLab Upload Processing
		m.sysMenuItems = zipLabMenuItems()
		m.sysMenuTitle = "ZipLab Upload Processing"
		m.mode = modeSysConfigMenu
		m.sysMenuCursor = 0
		return m, nil

	case 12: // Theme
		m.sysMenuItems = themeMenuItems()
		m.sysMenuTitle = "Theme"
		m.mode = modeSysConfigMenu
		m.sysMenuCursor = 0
		return m, nil
	case 13: // Quit
		return m.tryExit()
	}
	return m, nil
}

// backMode returns the mode to navigate back to. If returnMode is set, it is
// used (and cleared); otherwise falls back to the top menu.
func (m *Model) backMode() editorMode {
	if m.returnMode != 0 {
		mode := m.returnMode
		m.returnMode = 0
		return mode
	}
	return modeTopMenu
}

// tryExit begins the exit flow: prompt to save if there are unsaved changes,
// otherwise confirm a plain exit.
func (m Model) tryExit() (Model, tea.Cmd) {
	if m.dirty {
		m.mode = modeExitConfirm
		m.confirmYes = true
		return m, nil
	}
	m.mode = modeQuitConfirm
	m.confirmYes = true
	return m, nil
}

// --- Confirm Dialog ---

// updateConfirm handles key events in the generic confirmation dialog.
func (m Model) updateConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyLeft, tea.KeyRight:
		m.confirmYes = !m.confirmYes
	case tea.KeyEnter:
		if m.confirmYes {
			return m.executeConfirm()
		}
		return m.rejectConfirm()
	case tea.KeyEscape:
		return m.cancelConfirm()
	default:
		switch msg.String() {
		case "y", "Y":
			m.confirmYes = true
			return m.executeConfirm()
		case "n", "N":
			return m.rejectConfirm()
		}
	}
	return m, nil
}

// cancelConfirm handles ESC on any confirm dialog — returns to the screen
// behind the dialog without taking action.
func (m Model) cancelConfirm() (Model, tea.Cmd) {
	switch m.mode {
	case modeExitConfirm:
		m.mode = modeTopMenu
		return m, nil
	case modeDeleteConfirm:
		m.mode = modeRecordList
		return m, nil
	case modeQuitConfirm:
		m.mode = modeTopMenu
		return m, nil
	default:
		m.mode = modeTopMenu
		return m, nil
	}
}

// rejectConfirm dismisses the confirmation dialog without running its action.
func (m Model) rejectConfirm() (Model, tea.Cmd) {
	switch m.mode {
	case modeExitConfirm:
		return m, tea.Quit
	case modeDeleteConfirm:
		m.mode = modeRecordList
		return m, nil
	case modeQuitConfirm:
		m.mode = modeTopMenu
		return m, nil
	default:
		m.mode = modeTopMenu
		return m, nil
	}
}

// executeConfirm runs the action associated with the active confirmation dialog.
func (m Model) executeConfirm() (Model, tea.Cmd) {
	switch m.mode {
	case modeQuitConfirm:
		return m, tea.Quit
	case modeExitConfirm, modeSaveConfirm:
		if !m.saveAll() {
			// Nothing reached disk. Quitting would throw away every change in
			// this session and take the reason off the screen with it, so stay
			// in the editor with the error showing.
			m.mode = modeTopMenu
			return m, nil
		}
		return m, tea.Quit
	case modeDeleteConfirm:
		m.deleteRecord()
		m.dirty = true
		m.mode = modeRecordList
		return m, nil
	}
	m.mode = modeTopMenu
	return m, nil
}

// --- Navigation Save Confirm ---

// promptNavSave shows a save-and-continue dialog. If not dirty, navigates
// directly to dest. Otherwise shows the confirmation overlay.
// source is the mode to return to if the user presses ESC (cancel).
func (m Model) promptNavSave(dest editorMode) (Model, tea.Cmd) {
	if !m.dirty {
		m.mode = dest
		return m, nil
	}
	m.navSaveDestMode = dest
	m.navSaveSourceMode = m.mode
	m.confirmYes = true
	m.mode = modeNavSaveConfirm
	return m, nil
}

// updateNavSaveConfirm handles key events in the save-before-navigating prompt.
func (m Model) updateNavSaveConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyLeft, tea.KeyRight:
		m.confirmYes = !m.confirmYes
	case tea.KeyEnter:
		if m.confirmYes {
			if !m.saveAll() {
				m.mode = m.navSaveSourceMode
				return m, nil
			}
			m.mode = m.navSaveDestMode
			return m, nil
		}
		// No — navigate away without saving.
		m.mode = m.navSaveDestMode
		return m, nil
	case tea.KeyEscape:
		// Cancel — return to where the user was.
		m.mode = m.navSaveSourceMode
		return m, nil
	default:
		switch msg.String() {
		case "y", "Y":
			if !m.saveAll() {
				m.mode = m.navSaveSourceMode
				return m, nil
			}
			m.mode = m.navSaveDestMode
			return m, nil
		case "n", "N":
			m.mode = m.navSaveDestMode
			return m, nil
		}
	}
	return m, nil
}

// --- Help Mode ---

// updateHelp handles key events while the help overlay is shown.
func (m Model) updateHelp(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.mode = modeTopMenu
	return m, nil
}
