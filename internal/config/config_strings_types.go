package config

// StringsConfig holds all the configurable strings for the BBS.
// This is the single source of truth.
type StringsConfig struct {
	KonfigAutocorrectLabel string `json:"konfigAutocorrectLabel"`
	KonfigAutocorrectHelp  string `json:"konfigAutocorrectHelp"`
	EditorAutocorrectFixed string `json:"editorAutocorrectFixed"`
	EditorAutocorrectKept  string `json:"editorAutocorrectKept"`
	EditorAutocorrectOn    string `json:"editorAutocorrectOn"`
	EditorAutocorrectOff   string `json:"editorAutocorrectOff"`

	KonfigThreadViewLabel string `json:"konfigThreadViewLabel"`
	KonfigThreadViewHelp  string `json:"konfigThreadViewHelp"`

	KonfigQwkDevicesLabel string `json:"konfigQwkDevicesLabel"`
	KonfigQwkDevicesHelp  string `json:"konfigQwkDevicesHelp"`

	KonfigV3NetSharingLabel string `json:"konfigV3NetSharingLabel"`
	KonfigV3NetSharingHelp  string `json:"konfigV3NetSharingHelp"`
	QwkDevicesTitle         string `json:"qwkDevicesTitle"`
	QwkDevicesHeader        string `json:"qwkDevicesHeader"`
	QwkDevicesEmpty         string `json:"qwkDevicesEmpty"`
	QwkDevicesNever         string `json:"qwkDevicesNever"`
	QwkDevicesPrompt        string `json:"qwkDevicesPrompt"`
	QwkDevicesRemoved       string `json:"qwkDevicesRemoved"`
	QwkDevicesInvalid       string `json:"qwkDevicesInvalid"`
	QwkDevicesSaveFailed    string `json:"qwkDevicesSaveFailed"`
	QwkDevicesDisabled      string `json:"qwkDevicesDisabled"`

	AcsTestTitle          string `json:"acsTestTitle"`
	AcsTestMenu           string `json:"acsTestMenu"`
	AcsTestExprPrompt     string `json:"acsTestExprPrompt"`
	AcsTestSessionPrompt  string `json:"acsTestSessionPrompt"`
	AcsTestLocalPrompt    string `json:"acsTestLocalPrompt"`
	AcsTestTerminalPrompt string `json:"acsTestTerminalPrompt"`
	AcsTestElapsedPrompt  string `json:"acsTestElapsedPrompt"`
	AcsTestCreditPrompt   string `json:"acsTestCreditPrompt"`
	AcsTestTimePrompt     string `json:"acsTestTimePrompt"`
	AcsTestBadNumber      string `json:"acsTestBadNumber"`
	AcsTestBadTime        string `json:"acsTestBadTime"`
	AcsTestDenied         string `json:"acsTestDenied"`
	// The made-up call's values for the session terms (#1075).
	AcsTestNodePrompt  string `json:"acsTestNodePrompt"`
	AcsTestConnPrompt  string `json:"acsTestConnPrompt"`
	AcsTestEncPrompt   string `json:"acsTestEncPrompt"`
	AcsTestWidthPrompt string `json:"acsTestWidthPrompt"`
	AcsTestAddrPrompt  string `json:"acsTestAddrPrompt"`
	AcsTestBadValue    string `json:"acsTestBadValue"`

	// The shared More prompt that pauses long output, and its Konfig switch.
	MorePrompt             string `json:"morePrompt"`
	KonfigMorePromptsLabel string `json:"konfigMorePromptsLabel"`
	KonfigMorePromptsHelp  string `json:"konfigMorePromptsHelp"`

	// The caller's own menu prompt in Konfig.
	KonfigCustomPromptLabel   string `json:"konfigCustomPromptLabel"`
	KonfigCustomPromptHelp    string `json:"konfigCustomPromptHelp"`
	KonfigCustomPromptPreview string `json:"konfigCustomPromptPreview"`

	// The announcement toasts a caller sees, in Konfig (#1081).
	KonfigToastsLabel   string `json:"konfigToastsLabel"`
	KonfigToastsHelp    string `json:"konfigToastsHelp"`
	KonfigToastsTitle   string `json:"konfigToastsTitle"`
	KonfigToastsHint    string `json:"konfigToastsHint"`
	KonfigToastsLogons  string `json:"konfigToastsLogons"`
	KonfigToastsLogoffs string `json:"konfigToastsLogoffs"`
	KonfigToastsPosts   string `json:"konfigToastsPosts"`

	KonfigTwitListLabel string `json:"konfigTwitListLabel"`
	KonfigTwitListHelp  string `json:"konfigTwitListHelp"`
	TwitNamePrompt      string `json:"twitNamePrompt"`
	TwitDeletePrompt    string `json:"twitDeletePrompt"`
	TwitClearConfirm    string `json:"twitClearConfirm"`
	TwitQuickConfirm    string `json:"twitQuickConfirm"`
	TwitAdded           string `json:"twitAdded"`
	TwitRemoved         string `json:"twitRemoved"`
	TwitCleared         string `json:"twitCleared"`
	TwitSelf            string `json:"twitSelf"`
	TwitExempt          string `json:"twitExempt"`
	TwitFull            string `json:"twitFull"`
	TwitDuplicate       string `json:"twitDuplicate"`
	TwitInvalid         string `json:"twitInvalid"`
	TwitSaveFailed      string `json:"twitSaveFailed"`
	TwitAnonymous       string `json:"twitAnonymous"`
	TwitHiddenSummary   string `json:"twitHiddenSummary"`
	TwitEmpty           string `json:"twitEmpty"`
	TwitDisabled        string `json:"twitDisabled"`

	ConnectionStr           string `json:"connectionStr"`
	LockedBaudStr           string `json:"lockedBaudStr"`
	ApplyAsNewStr           string `json:"applyAsNewStr"`
	GetNupStr               string `json:"getNupStr"`
	ChatRequestStr          string `json:"chatRequestStr"`
	LeaveFBStr              string `json:"leaveFBStr"`
	QuoteTitle              string `json:"quoteTitle"`
	QuoteMessageStr         string `json:"quoteMessageStr"`
	QuoteStartLine          string `json:"quoteStartLine"`
	QuoteEndLine            string `json:"quoteEndLine"`
	Erase5MsgsStr           string `json:"erase5MsgsStr"`
	ChangeBoardStr          string `json:"changeBoardStr"`
	NewscanBoardStr         string `json:"newscanBoardStr"`
	PostOnBoardStr          string `json:"postOnBoardStr"`
	MsgTitleStr             string `json:"msgTitleStr"`
	MsgToStr                string `json:"msgToStr"`
	MsgAnonStr              string `json:"msgAnonStr"`
	AnonymousName           string `json:"anonymousName"`
	SlashStr                string `json:"slashStr"`
	NewScanningStr          string `json:"newScanningStr"`
	ChangeFileAreaStr       string `json:"changeFileAreaStr"`
	LogOffStr               string `json:"logOffStr"`
	ChangeAutoMsgStr        string `json:"changeAutoMsgStr"`
	NewUserNameStr          string `json:"newUserNameStr"`
	CreateAPassword         string `json:"createAPassword"`
	PauseString             string `json:"pauseString"`
	WhatsYourAlias          string `json:"whatsYourAlias"`
	WhatsYourPw             string `json:"whatsYourPw"`
	SysopWorkingStr         string `json:"sysopWorkingStr"`
	SysopInDos              string `json:"sysopInDos"`
	SystemPasswordStr       string `json:"systemPasswordStr"`
	DefPrompt               string `json:"defPrompt"`
	EnterChat               string `json:"enterChat"`
	ExitChat                string `json:"exitChat"`
	SysOpIsIn               string `json:"sysOpIsIn"`
	SysOpIsOut              string `json:"sysOpIsOut"`
	HeaderStr               string `json:"headerStr"`
	InfoformPrompt          string `json:"infoformPrompt"`
	NewInfoFormPrompt       string `json:"newInfoFormPrompt"`
	UserNotFound            string `json:"userNotFound"`
	DesignNewPrompt         string `json:"designNewPrompt"`
	YourCurrentPrompt       string `json:"yourCurrentPrompt"`
	WantHotKeys             string `json:"wantHotKeys"`
	WantRumors              string `json:"wantRumors"`
	YourUserNum             string `json:"yourUserNum"`
	WelcomeNewUser          string `json:"welcomeNewUser"`
	EnterNumberHeader       string `json:"enterNumberHeader"`
	EnterNumber             string `json:"enterNumber"`
	EnterUserNote           string `json:"enterUserNote"`
	CurFileArea             string `json:"curFileArea"`
	EnterRealName           string `json:"enterRealName"`
	ReEnterPassword         string `json:"reEnterPassword"`
	QuoteTop                string `json:"quoteTop"`
	QuoteBottom             string `json:"quoteBottom"`
	QuoteTopNet             string `json:"quoteTopNet"`
	QuoteBottomNet          string `json:"quoteBottomNet"`
	AskOneLiner             string `json:"askOneLiner"`
	OneLinerAnonymousPrompt string `json:"oneLinerAnonymousPrompt"`
	EnterOneLiner           string `json:"enterOneLiner"`
	OneLinerLegend          string `json:"One_Liner_Legend"`
	NewScanDateStr          string `json:"newScanDateStr"`
	AddBatchPrompt          string `json:"addBatchPrompt"`
	ListUsers               string `json:"listUsers"`
	ViewArchivePrompt       string `json:"viewArchivePrompt"`
	AreaMsgNewScan          string `json:"areaMsgNewScan"`
	GetInfoPrompt           string `json:"getInfoPrompt"`
	MsgNewScanPrompt        string `json:"msgNewScanPrompt"`
	TypeFilePrompt          string `json:"typeFilePrompt"`
	ConfPrompt              string `json:"confPrompt"`
	FileListPrompt          string `json:"fileListPrompt"`
	UploadFileStr           string `json:"uploadFileStr"`
	DownloadStr             string `json:"downloadStr"`
	ListRange               string `json:"listRange"`
	ContinueStr             string `json:"continueStr"`
	ViewWhichForm           string `json:"viewWhichForm"`
	CheckingUserBase        string `json:"checkingUserBase"`
	NameAlreadyUsed         string `json:"nameAlreadyUsed"`
	InvalidUserName         string `json:"invalidUserName"`
	SysPwIs                 string `json:"sysPwIs"`
	NotValidated            string `json:"notValidated"`
	HaveMail                string `json:"haveMail"`
	ReadMailNow             string `json:"readMailNow"`
	DeleteNotice            string `json:"deleteNotice"`
	HaveFeedback            string `json:"haveFeedback"`
	ReadFeedback            string `json:"readFeedback"`
	LoginNow                string `json:"loginNow"`
	NewUsersWaiting         string `json:"newUsersWaiting"`
	VoteOnNewUsers          string `json:"voteOnNewUsers"`
	WrongPassword           string `json:"wrongPassword"`
	YesPromptText           string `json:"yesPromptText"`
	NoPromptText            string `json:"noPromptText"`
	AbortMessagePrompt      string `json:"abortMessagePrompt"`

	// Added from Page 5
	AddBBSName          string `json:"addBBSName"`
	AddBBSNumber        string `json:"addBBSNumber"`
	AddBBSBaud          string `json:"addBBSBaud"`
	AddBBSSoftware      string `json:"addBBSSoftware"`
	AddExtendedBBSDescr string `json:"addExtendedBBSDescr"`
	BBSEntryAdded       string `json:"bbsEntryAdded"`
	ViewNextDescrip     string `json:"viewNextDescrip"`
	JoinedMsgConf       string `json:"joinedMsgConf"`
	JoinedFileConf      string `json:"joinedFileConf"`
	WhosBeingVotedOn    string `json:"whosBeingVotedOn"`
	NumYesVotes         string `json:"numYesVotes"`
	NumNoVotes          string `json:"numNoVotes"`
	NUVCommentHeader    string `json:"nuvCommentHeader"`

	// Added from Page 6
	EnterNUVCommentPrompt string `json:"enterNUVCommentPrompt"`
	NUVVotePrompt         string `json:"nuvVotePrompt"`
	YesVoteCast           string `json:"yesVoteCast"`
	NoVoteCast            string `json:"noVoteCast"`
	NoNewUsersPending     string `json:"noNewUsersPending"`
	EnterRumorTitle       string `json:"enterRumorTitle"`
	AddRumorAnonymous     string `json:"addRumorAnonymous"`
	EnterRumorLevel       string `json:"enterRumorLevel"`
	EnterRumorPrompt      string `json:"enterRumorPrompt"`
	RumorAdded            string `json:"rumorAdded"`
	ListRumorsPrompt      string `json:"listRumorsPrompt"`
	SendMailToWho         string `json:"sendMailToWho"`
	CarbonCopyMail        string `json:"carbonCopyMail"`
	NotifyEMail           string `json:"notifyEMail"`
	EMailAnnouncement     string `json:"eMailAnnouncement"`
	SysOpNotHere          string `json:"sysOpNotHere"`
	ChatCostsHeader       string `json:"chatCostsHeader"`
	StillWantToTry        string `json:"stillWantToTry"`
	NotEnoughFPPoints     string `json:"notEnoughFPPoints"`
	ChatCallOff           string `json:"chatCallOff"`

	// Added from Page 7
	ChatCallOn          string `json:"chatCallOn"`
	FeedbackSent        string `json:"feedbackSent"`
	YouHaveReadMail     string `json:"youHaveReadMail"`
	DeleteMailNow       string `json:"deleteMailNow"`
	CurrentMailNone     string `json:"currentMailNone"`
	CurrentMailWaiting  string `json:"currentMailWaiting"`
	PickMailHeader      string `json:"pickMailHeader"`
	ListTitleType       string `json:"listTitleType"`
	NoMoreTitles        string `json:"noMoreTitles"`
	ListTitlesToYou     string `json:"listTitlesToYou"`
	SubDoesNotExist     string `json:"subDoesNotExist"`
	MsgNewScanAborted   string `json:"msgNewScanAborted"`
	MsgReadingPrompt    string `json:"msgReadingPrompt"`
	CurrentSubNewScan   string `json:"currentSubNewScan"`
	JumpToMessageNum    string `json:"jumpToMessageNum"`
	PostingQWKMsg       string `json:"postingQWKMsg"`
	TotalQWKAdded       string `json:"totalQWKAdded"`
	SendQWKPacketPrompt string `json:"sendQWKPacketPrompt"`

	// Added from Page 8
	ThreadWhichWay       string `json:"threadWhichWay"`
	AutoValidatingFile   string `json:"autoValidatingFile"`
	FileIsWorth          string `json:"fileIsWorth"`
	GrantingUserFP       string `json:"grantingUserFP"`
	FileIsOffline        string `json:"fileIsOffline"`
	CrashedFile          string `json:"crashedFile"`
	BadBaudRate          string `json:"badBaudRate"`
	UnvalidatedFile      string `json:"unvalidatedFile"`
	SpecialFile          string `json:"specialFile"`
	NoDownloadsHere      string `json:"noDownloadsHere"`
	PrivateFile          string `json:"privateFile"`
	FilePassword         string `json:"filePassword"`
	WrongFilePW          string `json:"wrongFilePW"`
	FileNewScanPrompt    string `json:"fileNewScanPrompt"`
	InvalidArea          string `json:"invalidArea"`
	UntaggingBatchFile   string `json:"untaggingBatchFile"`
	FileExtractionPrompt string `json:"fileExtractionPrompt"`

	// Added from Page 9
	BadUDRatio             string `json:"badUDRatio"`
	BadUDKRatio            string `json:"badUDKRatio"`
	ExceededDailyKBLimit   string `json:"exceededDailyKBLimit"`
	FilePointCommision     string `json:"filePointCommision"`
	SuccessfulDownload     string `json:"successfulDownload"`
	FileCrashSave          string `json:"fileCrashSave"`
	InvalidFilename        string `json:"invalidFilename"`
	AlreadyEnteredFilename string `json:"alreadyEnteredFilename"`
	FileAlreadyExists      string `json:"fileAlreadyExists"`
	EnterFileDescription   string `json:"enterFileDescription"`
	ExtendedUploadSetup    string `json:"extendedUploadSetup"`
	ReEnterFileDescrip     string `json:"reEnterFileDescrip"`
	NotifyIfDownloaded     string `json:"notifyIfDownloaded"`
	FiftyFilesMaximum      string `json:"fiftyFilesMaximum"`
	YouCantDownloadHere    string `json:"youCantDownloadHere"`
	FileAlreadyMarked      string `json:"fileAlreadyMarked"`
	NotEnoughFP            string `json:"notEnoughFP"`
	FileAreaPassword       string `json:"fileAreaPassword"`

	// Download/batch workflow strings (V3-specific)
	BatchQueueEmpty        string `json:"batchQueueEmpty"`
	BatchClearedFormat     string `json:"batchClearedFormat"`
	AddedToBatchFormat     string `json:"addedToBatchFormat"`
	NoFilesTagged          string `json:"noFilesTagged"`
	BatchCountFormat       string `json:"batchCountFormat"`
	FilesResolveError      string `json:"filesResolveError"`
	DownloadFinishedFormat string `json:"downloadFinishedFormat"`
	FileAreaNotFound       string `json:"fileAreaNotFound"`
	SaveUserError          string `json:"saveUserError"`

	QuotePrefix string `json:"QuotePrefix"`

	// Chat strings (V3-specific)
	ChatHeader        string `json:"chatHeader"`
	ChatSeparator     string `json:"chatSeparator"`
	ChatUserEntered   string `json:"chatUserEntered"`
	ChatUserLeft      string `json:"chatUserLeft"`
	ChatSystemPrefix  string `json:"chatSystemPrefix"`
	ChatMessageFormat string `json:"chatMessageFormat"`

	ChatNetworkPickerHeader string `json:"chatNetworkPickerHeader"`
	ChatNetworkPickerEntry  string `json:"chatNetworkPickerEntry"`
	ChatRoomListHeader      string `json:"chatRoomListHeader"`
	ChatRoomListEntry       string `json:"chatRoomListEntry"`
	ChatPrivateMsgFormat    string `json:"chatPrivateMsgFormat"`
	ChatJoinMsg             string `json:"chatJoinMsg"`
	ChatLeaveMsg            string `json:"chatLeaveMsg"`
	ChatTopicMsg            string `json:"chatTopicMsg"`
	ChatReconnected         string `json:"chatReconnected"`
	ChatHelp                string `json:"chatHelp"`
	ChatUnknownCommand      string `json:"chatUnknownCommand"`
	ChatJoinUsage           string `json:"chatJoinUsage"`
	ChatTopicUsage          string `json:"chatTopicUsage"`
	ChatMsgUsage            string `json:"chatMsgUsage"`
	ChatScrollbackHint      string `json:"chatScrollbackHint"`

	// Page strings (V3-specific)
	PageOnlineNodesHeader string `json:"pageOnlineNodesHeader"`
	PageNodeListEntry     string `json:"pageNodeListEntry"`
	PageWhichNodePrompt   string `json:"pageWhichNodePrompt"`
	PageSysopReasonPrompt string `json:"pageSysopReasonPrompt"`
	PageSysopPaging       string `json:"pageSysopPaging"`
	PageSysopUnavailable  string `json:"pageSysopUnavailable"`
	PageSysopCooldown     string `json:"pageSysopCooldown"`
	SysopChatHeader       string `json:"sysopChatHeader"`
	SysopChatBack         string `json:"sysopChatBack"`
	SysopChatSummon       string `json:"sysopChatSummon"`
	SysopChatReturn       string `json:"sysopChatReturn"`
	SysopChatCallerLeft   string `json:"sysopChatCallerLeft"`
	PageMessagePrompt     string `json:"pageMessagePrompt"`
	PageMessageFormat     string `json:"pageMessageFormat"`
	PageSent              string `json:"pageSent"`
	PageCancelled         string `json:"pageCancelled"`
	PageInvalidNode       string `json:"pageInvalidNode"`
	PageSelfError         string `json:"pageSelfError"`
	PageNodeOffline       string `json:"pageNodeOffline"`
	// ToastLogon and ToastLogoff announce a caller to other nodes (%s=handle,
	// %d=node). An empty string sends nothing.
	ToastLogon  string `json:"toastLogon"`
	ToastLogoff string `json:"toastLogoff"`
	// ToastPost announces a caller's post to other callers here (%s=the
	// poster as the post names them, %s=area). An empty string sends nothing.
	ToastPost string `json:"toastPost"`
	// ToastOverlayFormat frames a toast drawn over a screen (%s=the toast).
	ToastOverlayFormat string `json:"toastOverlayFormat"`
	// CentralAlertLogon, CentralAlertLogoff, CentralAlertChatJoin and
	// CentralAlertPost are V3Net Central activity alerts from other boards
	// (%s=handle, %s=board, then for a chat join %s=room and for a post
	// %s=area, then %s=network). An empty string shows no alert of that kind.
	CentralAlertLogon    string `json:"centralAlertLogon"`
	CentralAlertLogoff   string `json:"centralAlertLogoff"`
	CentralAlertChatJoin string `json:"centralAlertChatJoin"`
	CentralAlertPost     string `json:"centralAlertPost"`
	// NewUserSysopPage is queued to every online co-sysop when a signup
	// completes, and delivered through the same page queue as PageMessageFormat.
	NewUserSysopPage string `json:"newUserSysopPage"`
	// NewUserSysopNotice is the same news for a co-sysop who was offline at
	// signup time, shown by the SYSOPNOTICES login step. It is a separate string
	// because "just signed up" is only true of the live page: a queued notice is
	// read whenever the sysop next calls, so it carries how long ago the signup
	// happened (%s=handle, %s=age such as "2 hours", %d=node).
	NewUserSysopNotice string `json:"newUserSysopNotice"`
	// V3NetNewAreaNotice asks a sysop at login whether to add an area a
	// V3Net hub has just added to a network the BBS is on (%s=network,
	// %s=area name).
	V3NetNewAreaNotice string `json:"v3netNewAreaNotice"`
	// V3NetNewAreaDeclined follows a No to V3NetNewAreaNotice: the sysop
	// will not be asked about the area again, so it says how to add it by
	// hand later (%s=area tag).
	V3NetNewAreaDeclined string `json:"v3netNewAreaDeclined"`
	// V3NetKeyChangedNotice warns a sysop at login that a V3Net hub offered
	// a coordinator or hub key that differs from the pinned one, which the
	// leaf rejects until the sysop accepts it (%s=network, %s=key kind,
	// "coordinator" or "hub").
	V3NetKeyChangedNotice string `json:"v3netKeyChangedNotice"`
	// V3NetKeyHandoverNotice tells a sysop at login that a V3Net leaf moved
	// a pinned coordinator or hub key to a new one along a signed
	// coordinator handover, and saved it in v3net.json (%s=network, %s=key
	// kind, "coordinator" or "hub").
	V3NetKeyHandoverNotice string `json:"v3netKeyHandoverNotice"`

	// Newuser strings (V3-specific)
	NewUsersClosedStr       string `json:"newUsersClosedStr"`
	NewUserLocationPrompt   string `json:"newUserLocationPrompt"`
	NewUserPasswordTooShort string `json:"newUserPasswordTooShort"`
	NewUserPasswordMismatch string `json:"newUserPasswordMismatch"`
	NewUserInvalidRealName  string `json:"newUserInvalidRealName"`
	NewUserRealNamePipe     string `json:"newUserRealNamePipe"`
	NewUserHandlePipe       string `json:"newUserHandlePipe"`
	NewUserTooManyAttempts  string `json:"newUserTooManyAttempts"`
	NewUserAccountCreated   string `json:"newUserAccountCreated"`
	NewUserAccountReady     string `json:"newUserAccountReady"`
	NewUserPendingReview    string `json:"newUserPendingReview"`
	NewUserCreationError    string `json:"newUserCreationError"`
	NewUserMaybeAnotherTime string `json:"newUserMaybeAnotherTime"`
	// Shown (in place of a missing NUEMAIL.ANS) when requireNewUserEmail is on,
	// telling the caller to leave the SysOp a message before continuing.
	NewUserEmailPrompt string `json:"newUserEmailPrompt"`
	// Default subject for that message; "%s" is replaced with the new handle.
	NewUserEmailSubject string `json:"newUserEmailSubject"`
	// Shown when a caller tries to skip the required message (abort/empty),
	// before returning them to the editor.
	NewUserEmailRequired string `json:"newUserEmailRequired"`
	// FileScanDatePrompt asks for the file newscan cutoff (SETFILESCANDATE).
	FileScanDatePrompt string `json:"fileScanDatePrompt"`
	// Shown after a new user who can log on finishes signup, as they are carried
	// straight into a session.
	NewUserLoggingIn string `json:"newUserLoggingIn"`

	// System stats strings (V3-specific)
	StatsBBSName     string `json:"statsBBSName"`
	StatsSysOp       string `json:"statsSysOp"`
	StatsVersion     string `json:"statsVersion"`
	StatsTotalUsers  string `json:"statsTotalUsers"`
	StatsTotalCalls  string `json:"statsTotalCalls"`
	StatsTotalMsgs   string `json:"statsTotalMessages"`
	StatsTotalFiles  string `json:"statsTotalFiles"`
	StatsActiveNodes string `json:"statsActiveNodes"`
	StatsDate        string `json:"statsDate"`
	StatsTime        string `json:"statsTime"`

	// User config strings (V3-specific)
	CfgToggleOn        string `json:"cfgToggleOn"`
	CfgToggleOff       string `json:"cfgToggleOff"`
	CfgCurrentPwPrompt string `json:"cfgCurrentPwPrompt"`
	CfgIncorrectPw     string `json:"cfgIncorrectPw"`
	CfgPasswordChanged string `json:"cfgPasswordChanged"`

	// Message reader strings (V3-specific)
	MsgEndOfMessages     string `json:"msgEndOfMessages"`
	MsgFirstMessage      string `json:"msgFirstMessage"`
	MsgMailReplyDeferred string `json:"msgMailReplyDeferred"`
	MsgListDeferred      string `json:"msgListDeferred"`
	MsgHdrLoadError      string `json:"msgHdrLoadError"`
	MsgBoardInfoFormat   string `json:"msgBoardInfoFormat"`
	MsgScrollPercent     string `json:"msgScrollPercent"`
	MsgNewScanSuffix     string `json:"msgNewScanSuffix"`
	MsgReadingSuffix     string `json:"msgReadingSuffix"`
	// The docked thread pane's label.
	MsgThreadPaneTitle   string `json:"msgThreadPaneTitle"`
	MsgJumpPrompt        string `json:"msgJumpPrompt"`
	MsgInvalidMsgNum     string `json:"msgInvalidMsgNum"`
	MsgReplySubjectEmpty string `json:"msgReplySubjectEmpty"`
	MsgLaunchingEditor   string `json:"msgLaunchingEditor"`
	MsgReplyCancelled    string `json:"msgReplyCancelled"`
	MsgReplyError        string `json:"msgReplyError"`
	MsgReplySuccess      string `json:"msgReplySuccess"`
	MsgEditorError       string `json:"msgEditorError"`
	MsgAutoSigPrompt     string `json:"msgAutoSigPrompt"`

	// Message scan strings (V3-specific)
	ScanDateLine            string `json:"scanDateLine"`
	ScanToLine              string `json:"scanToLine"`
	ScanFromLine            string `json:"scanFromLine"`
	ScanRangeLine           string `json:"scanRangeLine"`
	ScanUpdateLine          string `json:"scanUpdateLine"`
	ScanWhichLine           string `json:"scanWhichLine"`
	ScanAbortLine           string `json:"scanAbortLine"`
	ScanSelectionPrompt     string `json:"scanSelectionPrompt"`
	ScanDatePrompt          string `json:"scanDatePrompt"`
	ScanToPrompt            string `json:"scanToPrompt"`
	ScanFromPrompt          string `json:"scanFromPrompt"`
	ScanInvalidDate         string `json:"scanInvalidDate"`
	ScanInvalidRange        string `json:"scanInvalidRange"`
	ScanNoMatches           string `json:"scanNoMatches"`
	ScanRangeStartPrompt    string `json:"scanRangeStartPrompt"`
	ScanRangeEndPrompt      string `json:"scanRangeEndPrompt"`
	ScanWhichPrompt         string `json:"scanWhichPrompt"`
	ScanHeader              string `json:"scanHeader"`
	ScanNoAreaSelected      string `json:"scanNoAreaSelected"`
	ScanNoMessages          string `json:"scanNoMessages"`
	ScanNoTaggedAreas       string `json:"scanNoTaggedAreas"`
	NewscanNewNetworkPrompt string `json:"newscanNewNetworkPrompt"`
	ScanAreaProgress        string `json:"scanAreaProgress"`
	ScanComplete            string `json:"scanComplete"`
	ScanLoginRequired       string `json:"scanLoginRequired"`
	ScanNoAreasAvailable    string `json:"scanNoAreasAvailable"`
	ScanNoAccessibleAreas   string `json:"scanNoAccessibleAreas"`
	ScanConfigSaved         string `json:"scanConfigSaved"`
	ScanConfigError         string `json:"scanConfigError"`
	ScanConfigLoginRequired string `json:"scanConfigLoginRequired"`

	// Update newscan pointers strings
	UpdatePtrsLoginRequired string `json:"updatePtrsLoginRequired"`
	UpdatePtrsCancelled     string `json:"updatePtrsCancelled"`
	UpdatePtrsDatePrompt    string `json:"updatePtrsDatePrompt"`
	UpdatePtrsScopePrompt   string `json:"updatePtrsScopePrompt"`
	UpdatePtrsSuccess       string `json:"updatePtrsSuccess"`
	UpdatePtrsError         string `json:"updatePtrsError"`

	// Message list strings (V3-specific)
	MsgListLoginRequired  string `json:"msgListLoginRequired"`
	MsgListNoAreaSelected string `json:"msgListNoAreaSelected"`
	MsgListAreaNotFound   string `json:"msgListAreaNotFound"`
	MsgListLoadError      string `json:"msgListLoadError"`
	MsgListNoMessages     string `json:"msgListNoMessages"`
	// Threaded list mode (T in the list, V from the reader).
	MsgListThreadedTitle      string `json:"msgListThreadedTitle"`
	MsgListThreadColumn       string `json:"msgListThreadColumn"`
	MsgListHelpThreaded       string `json:"msgListHelpThreaded"`
	MsgListHelpFlat           string `json:"msgListHelpFlat"`
	MsgListDeletedPlaceholder string `json:"msgListDeletedPlaceholder"`

	// File viewer strings (V3-specific)
	FileNoAreaSelected string `json:"fileNoAreaSelected"`
	FilePromptFormat   string `json:"filePromptFormat"`
	FileNotFoundFormat string `json:"fileNotFoundFormat"`
	FileLocateError    string `json:"fileLocateError"`
	FileViewingHeader  string `json:"fileViewingHeader"`
	FileEndOfFile      string `json:"fileEndOfFile"`
	FileMorePrompt     string `json:"fileMorePrompt"`
	FilePausePrompt    string `json:"filePausePrompt"`
	FileOpenError      string `json:"fileOpenError"`

	// Message search strings (SEARCHMSGS)
	MsgSearchColumns        string `json:"msgSearchColumns"`
	MsgSearchGone           string `json:"msgSearchGone"`
	MsgSearchHeader         string `json:"msgSearchHeader"`
	MsgSearchInvalid        string `json:"msgSearchInvalid"`
	MsgSearchNoAreas        string `json:"msgSearchNoAreas"`
	MsgSearchNoMatches      string `json:"msgSearchNoMatches"`
	MsgSearchPagePrompt     string `json:"msgSearchPagePrompt"`
	MsgSearchPartial        string `json:"msgSearchPartial"`
	MsgSearchPrompt         string `json:"msgSearchPrompt"`
	MsgSearchSearching      string `json:"msgSearchSearching"`
	MsgSearchStopped        string `json:"msgSearchStopped"`
	MsgSearchStoppedPartial string `json:"msgSearchStoppedPartial"`

	// File search strings
	SearchFilesPrompt    string `json:"searchFilesPrompt"`
	SearchFilesMinChars  string `json:"searchFilesMinChars"`
	SearchNoResults      string `json:"searchNoResults"`
	SearchResultsHeader  string `json:"searchResultsHeader"`
	SearchResultFormat   string `json:"searchResultFormat"`
	SearchResultsSummary string `json:"searchResultsSummary"`

	// File info strings
	FileInfoPrompt string `json:"fileInfoPrompt"`
	FileInfoHeader string `json:"fileInfoHeader"`

	// File newscan strings
	FileNewscanHeader   string `json:"fileNewscanHeader"`
	FileNewscanAreaHdr  string `json:"fileNewscanAreaHdr"`
	FileNewscanNoNew    string `json:"fileNewscanNoNew"`
	FileNewscanComplete string `json:"fileNewscanComplete"`

	// Sysop file review strings
	SysopReviewHeader  string `json:"sysopReviewHeader"`
	SysopReviewPrompt  string `json:"sysopReviewPrompt"`
	SysopReviewMarked  string `json:"sysopReviewMarked"`
	SysopReviewNoFiles string `json:"sysopReviewNoFiles"`
	SysopReviewScanAll string `json:"sysopReviewScanAll"`
	SysopReviewRenamed string `json:"sysopReviewRenamed"`

	// File newscan config strings
	FileNewscanConfigHeader string `json:"fileNewscanConfigHeader"`
	FileNewscanConfigPrompt string `json:"fileNewscanConfigPrompt"`
	FileNewscanConfigSaved  string `json:"fileNewscanConfigSaved"`

	// Column config strings
	CfgFileColumnsHeader string `json:"cfgFileColumnsHeader"`
	CfgFileColumnsToggle string `json:"cfgFileColumnsToggle"`
	CfgFileColumnsSaved  string `json:"cfgFileColumnsSaved"`

	// Want list strings
	WantListPrompt       string `json:"wantListPrompt"`
	WantListReasonPrompt string `json:"wantListReasonPrompt"`
	WantListSubmitted    string `json:"wantListSubmitted"`
	WantListEmpty        string `json:"wantListEmpty"`
	WantListHeader       string `json:"wantListHeader"`
	WantListCleared      string `json:"wantListCleared"`

	// Door handler strings (V3-specific)
	DoorDropfileError       string `json:"doorDropfileError"`
	DoorErrorFormat         string `json:"doorErrorFormat"`
	DoorLoginRequired       string `json:"doorLoginRequired"`
	DoorPrompt              string `json:"doorPrompt"`
	DoorNotFoundFormat      string `json:"doorNotFoundFormat"`
	DoorNoneConfigured      string `json:"doorNoneConfigured"`
	DoorTemplateError       string `json:"doorTemplateError"`
	DoorInfoLoginRequired   string `json:"doorInfoLoginRequired"`
	DoorMenuEmpty           string `json:"doorMenuEmpty"`
	DoorMenuSearch          string `json:"doorMenuSearch"`
	DoorMenuSearchPrompt    string `json:"doorMenuSearchPrompt"`
	DoorMenuNoMatches       string `json:"doorMenuNoMatches"`
	DoorMenuDenied          string `json:"doorMenuDenied"`
	DoorMenuOther           string `json:"doorMenuOther"`
	DoorMenuMostPlayed      string `json:"doorMenuMostPlayed"`
	DoorMenuRecent          string `json:"doorMenuRecent"`
	DoorMenuMyRecent        string `json:"doorMenuMyRecent"`
	DoorMenuLongest         string `json:"doorMenuLongest"`
	DoorMenuNoStats         string `json:"doorMenuNoStats"`
	DoorMenuNeverPlayed     string `json:"doorMenuNeverPlayed"`
	DoorAccessDenied        string `json:"doorAccessDenied"`
	DoorBusyFormat          string `json:"doorBusyFormat"`
	DoorRemoteConnecting    string `json:"doorRemoteConnecting"`
	DoorRemoteConnectFailed string `json:"doorRemoteConnectFailed"`
	DoorRemoteDisconnected  string `json:"doorRemoteDisconnected"`

	// Matrix strings (V3-specific)
	MatrixDisconnecting       string `json:"matrixDisconnecting"`
	MatrixCheckAccessPrompt   string `json:"matrixCheckAccessPrompt"`
	MatrixUserNotFound        string `json:"matrixUserNotFound"`
	MatrixAccountValidated    string `json:"matrixAccountValidated"`
	MatrixAccountNotValidated string `json:"matrixAccountNotValidated"`
	// MatrixAccountCannotLogon replaces MatrixAccountNotValidated for the
	// "check your access" reply. It is a separate key because it takes three
	// verbs where the old one took one: reusing that key would have appended
	// "%!(EXTRA int=..., int=...)" to every strings.json already in the wild.
	MatrixAccountCannotLogon string `json:"matrixAccountCannotLogon"`
	IdleTimeout              string `json:"idleTimeout"`
	TimeLimitExpired         string `json:"timeLimitExpired"`
	TimeLimitWarning         string `json:"timeLimitWarning"`

	// Conference menu strings (V3-specific)
	ConfLoginRequired           string `json:"confLoginRequired"`
	ConfNoConferences           string `json:"confNoConferences"`
	ConfNotFound                string `json:"confNotFound"`
	ConfNoAccessibleAreas       string `json:"confNoAccessibleAreas"`
	ConfCurrentAreaFormat       string `json:"confCurrentAreaFormat"`
	ConfTemplateError           string `json:"confTemplateError"`
	ConfNavLoginRequired        string `json:"confNavLoginRequired"`
	ConfNoAccessibleConferences string `json:"confNoAccessibleConferences"`
	ConfNoAccessibleMsgAreas    string `json:"confNoAccessibleMsgAreas"`
	ConfAreaTemplateError       string `json:"confAreaTemplateError"`
	ConfCurrentConfFormat       string `json:"confCurrentConfFormat"`
	ConfNoAccessibleConfs       string `json:"confNoAccessibleConfs"`

	// Executor strings (V3-specific)
	ExecUnknownCommand      string `json:"execUnknownCommand"`
	ExecDoorLogin           string `json:"execDoorLogin"`
	ExecDoorNotConfigured   string `json:"execDoorNotConfigured"`
	ExecGoodbye             string `json:"execGoodbye"`
	ExecStatsLogin          string `json:"execStatsLogin"`
	ExecStatsError          string `json:"execStatsError"`
	ExecOnelinerTemplateErr string `json:"execOnelinerTemplateErr"`
	ExecOnelinerColorError  string `json:"execOnelinerColorError"`
	ExecOnelinerWriteError  string `json:"execOnelinerWriteError"`
	ExecOnelinerAdded       string `json:"execOnelinerAdded"`
	ExecOnelinerEmpty       string `json:"execOnelinerEmpty"`
	ExecAlreadyLoggedIn     string `json:"execAlreadyLoggedIn"`
	ExecUsernamePrompt      string `json:"execUsernamePrompt"`
	ExecPasswordPrompt      string `json:"execPasswordPrompt"`
	ExecAbortLoginPrompt    string `json:"execAbortLoginPrompt"`
	ExecLoginCancelled      string `json:"execLoginCancelled"`
	ExecIPLockout           string `json:"execIPLockout"`
	ExecLoginIncorrect      string `json:"execLoginIncorrect"`
	ExecLoginTooManyTries   string `json:"execLoginTooManyTries"`
	ExecNotValidated        string `json:"execNotValidated"`
	ExecMenuLoadError       string `json:"execMenuLoadError"`
	ExecMenuPasswordPrompt  string `json:"execMenuPasswordPrompt"`
	ExecPasswordAccepted    string `json:"execPasswordAccepted"`
	ExecIncorrectPassword   string `json:"execIncorrectPassword"`
	ExecTooManyAttempts     string `json:"execTooManyAttempts"`
	ExecAccessDenied        string `json:"execAccessDenied"`
	ExecLastcallTemplateErr string `json:"execLastcallTemplateErr"`
	ExecFileLoadError       string `json:"execFileLoadError"`
	ExecNoNewMail           string `json:"execNoNewMail"`
	ExecNewMailCount        string `json:"execNewMailCount"`
	ExecUserlistTemplateErr string `json:"execUserlistTemplateErr"`
	ExecPendingValidation   string `json:"execPendingValidation"`
	ExecRunCommandError     string `json:"execRunCommandError"`
	ExecRunCommandNotFound  string `json:"execRunCommandNotFound"`
	ExecRunDoorError        string `json:"execRunDoorError"`
	ExecLoginCriticalError  string `json:"execLoginCriticalError"`
	ExecVersionString       string `json:"execVersionString"`

	// Terminal size mismatch prompts (shown post-login when detected size differs from saved)
	TermSizeNewDetectedPrompt    string `json:"termSizeNewDetectedPrompt"`
	TermSizeUpdateDefaultsPrompt string `json:"termSizeUpdateDefaultsPrompt"`

	// Invisible login prompt (shown to SysOp/CoSysOp after authentication)
	InvisibleLogonPrompt string `json:"invisibleLogonPrompt"`

	// LegacyColorSlots are the board's defaults for the caller colour slots
	// |C1 to |C7 from the defColor1-defColor7 values of a strings.json from
	// before the slots were implemented, as pipe codes; "" where it has none.
	// LoadStrings reads them; they are not strings, and nothing writes them.
	LegacyColorSlots [7]string `json:"-"`

	// User Konfig (K) form, USERCONFIG. Labels, section titles and values
	// are plain text drawn into fixed-width cells; the rest take pipe codes.
	KonfigTitle               string `json:"konfigTitle"`
	KonfigLegend              string `json:"konfigLegend"`
	KonfigTitleQuit           string `json:"konfigTitleQuit"`
	KonfigSectionTerminal     string `json:"konfigSectionTerminal"`
	KonfigSectionMessages     string `json:"konfigSectionMessages"`
	KonfigSectionPersonal     string `json:"konfigSectionPersonal"`
	KonfigSectionFiles        string `json:"konfigSectionFiles"`
	KonfigSectionAppearance   string `json:"konfigSectionAppearance"`
	KonfigScreenWidthLabel    string `json:"konfigScreenWidthLabel"`
	KonfigScreenWidthHelp     string `json:"konfigScreenWidthHelp"`
	KonfigScreenHeightLabel   string `json:"konfigScreenHeightLabel"`
	KonfigScreenHeightHelp    string `json:"konfigScreenHeightHelp"`
	KonfigEncodingLabel       string `json:"konfigEncodingLabel"`
	KonfigEncodingHelp        string `json:"konfigEncodingHelp"`
	KonfigHotKeysLabel        string `json:"konfigHotKeysLabel"`
	KonfigHotKeysHelp         string `json:"konfigHotKeysHelp"`
	KonfigHeaderStyleLabel    string `json:"konfigHeaderStyleLabel"`
	KonfigHeaderStyleHelp     string `json:"konfigHeaderStyleHelp"`
	KonfigAutoSigLabel        string `json:"konfigAutoSigLabel"`
	KonfigAutoSigHelp         string `json:"konfigAutoSigHelp"`
	KonfigRealNameLabel       string `json:"konfigRealNameLabel"`
	KonfigRealNameHelp        string `json:"konfigRealNameHelp"`
	KonfigLocationLabel       string `json:"konfigLocationLabel"`
	KonfigLocationHelp        string `json:"konfigLocationHelp"`
	KonfigUserNoteLabel       string `json:"konfigUserNoteLabel"`
	KonfigUserNoteHelp        string `json:"konfigUserNoteHelp"`
	KonfigPasswordLabel       string `json:"konfigPasswordLabel"`
	KonfigPasswordHelp        string `json:"konfigPasswordHelp"`
	KonfigListingModeLabel    string `json:"konfigListingModeLabel"`
	KonfigListingModeHelp     string `json:"konfigListingModeHelp"`
	KonfigFileColumnsLabel    string `json:"konfigFileColumnsLabel"`
	KonfigFileColumnsHelp     string `json:"konfigFileColumnsHelp"`
	KonfigDefaultFormat       string `json:"konfigDefaultFormat"`
	KonfigNotSet              string `json:"konfigNotSet"`
	KonfigOn                  string `json:"konfigOn"`
	KonfigOff                 string `json:"konfigOff"`
	KonfigAutoFormat          string `json:"konfigAutoFormat"`
	KonfigLightbar            string `json:"konfigLightbar"`
	KonfigClassic             string `json:"konfigClassic"`
	KonfigNotChosen           string `json:"konfigNotChosen"`
	KonfigStyleFormat         string `json:"konfigStyleFormat"`
	KonfigNone                string `json:"konfigNone"`
	KonfigOneLine             string `json:"konfigOneLine"`
	KonfigLinesFormat         string `json:"konfigLinesFormat"`
	KonfigAll                 string `json:"konfigAll"`
	KonfigCountFormat         string `json:"konfigCountFormat"`
	KonfigSaveError           string `json:"konfigSaveError"`
	KonfigSavedFormat         string `json:"konfigSavedFormat"`
	KonfigClearedFormat       string `json:"konfigClearedFormat"`
	KonfigUpdatedFormat       string `json:"konfigUpdatedFormat"`
	KonfigRangeError          string `json:"konfigRangeError"`
	KonfigRangeHint           string `json:"konfigRangeHint"`
	KonfigEncodingAuto        string `json:"konfigEncodingAuto"`
	KonfigEncodingSaved       string `json:"konfigEncodingSaved"`
	KonfigEncodingMismatch    string `json:"konfigEncodingMismatch"`
	KonfigRealNameRequired    string `json:"konfigRealNameRequired"`
	KonfigRealNameTooShort    string `json:"konfigRealNameTooShort"`
	KonfigRealNamePipe        string `json:"konfigRealNamePipe"`
	KonfigRealNameNeedsSpace  string `json:"konfigRealNameNeedsSpace"`
	KonfigPwCurrent           string `json:"konfigPwCurrent"`
	KonfigPwNew               string `json:"konfigPwNew"`
	KonfigPwAgain             string `json:"konfigPwAgain"`
	KonfigPwIncorrect         string `json:"konfigPwIncorrect"`
	KonfigPwTooShort          string `json:"konfigPwTooShort"`
	KonfigPwTooLong           string `json:"konfigPwTooLong"`
	KonfigPwMismatch          string `json:"konfigPwMismatch"`
	KonfigPwFailed            string `json:"konfigPwFailed"`
	KonfigPwChanged           string `json:"konfigPwChanged"`
	KonfigAutoSigChoice       string `json:"konfigAutoSigChoice"`
	KonfigAutoSigDeleted      string `json:"konfigAutoSigDeleted"`
	KonfigAutoSigEditorFailed string `json:"konfigAutoSigEditorFailed"`
	KonfigAutoSigUnchanged    string `json:"konfigAutoSigUnchanged"`
	KonfigAutoSigCleared      string `json:"konfigAutoSigCleared"`
	KonfigAutoSigTruncated    string `json:"konfigAutoSigTruncated"`
	KonfigAutoSigUpdated      string `json:"konfigAutoSigUpdated"`
	KonfigAutoSigAskOn        string `json:"konfigAutoSigAskOn"`
	KonfigAutoSigAskOff       string `json:"konfigAutoSigAskOff"`
	KonfigAutoSigAskSuffix    string `json:"konfigAutoSigAskSuffix"`
	KonfigColumnsTitle        string `json:"konfigColumnsTitle"`
	KonfigColumnsHint         string `json:"konfigColumnsHint"`
	KonfigColumnsKeepOne      string `json:"konfigColumnsKeepOne"`
	KonfigColumnSaved         string `json:"konfigColumnSaved"`
	KonfigColumnName          string `json:"konfigColumnName"`
	KonfigColumnSize          string `json:"konfigColumnSize"`
	KonfigColumnDate          string `json:"konfigColumnDate"`
	KonfigColumnDownloads     string `json:"konfigColumnDownloads"`
	KonfigColumnUploader      string `json:"konfigColumnUploader"`
	KonfigColumnDescription   string `json:"konfigColumnDescription"`

	// The caller colour slots |C1-|C7 in Konfig (#426).
	KonfigColorsLabel    string `json:"konfigColorsLabel"`
	KonfigColorsHelp     string `json:"konfigColorsHelp"`
	KonfigColorsDefault  string `json:"konfigColorsDefault"`
	KonfigColorsCustom   string `json:"konfigColorsCustom"`
	KonfigColorsTitle    string `json:"konfigColorsTitle"`
	KonfigColorsHint     string `json:"konfigColorsHint"`
	KonfigColorSlotNames string `json:"konfigColorSlotNames"`
	KonfigColorsSample   string `json:"konfigColorsSample"`
	KonfigColorsNoBG     string `json:"konfigColorsNoBG"`
	KonfigColorSaved     string `json:"konfigColorSaved"`
	KonfigColorReset     string `json:"konfigColorReset"`

	// The caller's theme in Konfig (#1099).
	KonfigThemeLabel    string `json:"konfigThemeLabel"`
	KonfigThemeHelp     string `json:"konfigThemeHelp"`
	KonfigThemeTitle    string `json:"konfigThemeTitle"`
	KonfigThemeHint     string `json:"konfigThemeHint"`
	KonfigThemeBoardTag string `json:"konfigThemeBoardTag"`
	KonfigThemeOnlyOne  string `json:"konfigThemeOnlyOne"`

	// The Top Ten screen, RUN:TOPTEN (#956).
	TopTenPosts      string `json:"topTenPosts"`
	TopTenCalls      string `json:"topTenCalls"`
	TopTenUploads    string `json:"topTenUploads"`
	TopTenDownloads  string `json:"topTenDownloads"`
	TopTenUploaded   string `json:"topTenUploaded"`
	TopTenDownloaded string `json:"topTenDownloaded"`
	TopTenNobody     string `json:"topTenNobody"`

	// The Nodelist Browser, RUN:NODELIST (#579).
	NodelistTitle        string `json:"nodelistTitle"`
	NodelistNone         string `json:"nodelistNone"`
	NodelistHelp         string `json:"nodelistHelp"`
	NodelistNodeHelp     string `json:"nodelistNodeHelp"`
	NodelistMore         string `json:"nodelistMore"`
	NodelistSearchPrompt string `json:"nodelistSearchPrompt"`
	NodelistNoMatch      string `json:"nodelistNoMatch"`
	NodelistResults      string `json:"nodelistResults"`
	NodelistPoints       string `json:"nodelistPoints"`
}

// GlobalStrings holds the loaded configuration.
// var GlobalStrings StringsConfig // Removed duplicate
