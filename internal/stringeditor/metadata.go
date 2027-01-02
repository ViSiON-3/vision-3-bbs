package stringeditor

// StringEntry defines the metadata for a single editable string.
// It maps a JSON key to a human-readable label and description,
// matching the original Pascal STRINGS.PAS "things" array.
type StringEntry struct {
	Label       string // Display name shown in the editor list
	Key         string // JSON key in strings.json
	Description string // Help text shown in the description bar

	// Number is the entry's 1-based position in the full catalog. It is shown
	// in the list and stays fixed when reserved entries are filtered out, so a
	// sysop's note that "string 199 is wrong" keeps meaning the same string.
	Number int
}

// StringEntries returns the ordered catalog with stable numbering applied.
func StringEntries() []StringEntry {
	entries := stringCatalog()
	for i := range entries {
		entries[i].Number = i + 1
	}
	return entries
}

// stringCatalog returns the ordered list of all editable strings.
// The first 178 entries match the original Pascal STRINGS.EXE ordering.
// V3-specific strings follow in logical groups.
func stringCatalog() []StringEntry {
	return []StringEntry{
		// === Original Vision/2 Strings (matching Pascal things[] order) ===

		// Page 1: Items 1-20
		{Label: "Default User's Prompt", Key: "defPrompt", Description: "This is the Default prompt for new users"},
		{Label: "System Pause String", Key: "pauseString", Description: "This is displayed anytime the screen pauses awaiting a key to be pressed"},
		{Label: "System Password String", Key: "systemPasswordStr", Description: "Legacy Vision/2 string - ViSiON/3 has no system password prompt"},
		{Label: "Enter Alias String", Key: "whatsYourAlias", Description: "Legacy Vision/2 string - not used by ViSiON/3; the login prompt uses Exec: Username Prompt"},
		{Label: "Enter Password String", Key: "whatsYourPw", Description: "Legacy Vision/2 string - not used by ViSiON/3; the login prompt uses Exec: Password Prompt"},
		{Label: "SysOp Working String", Key: "sysopWorkingStr", Description: "This is displayed when the SysOp hits [F2] while a user is online"},
		{Label: "Enter Chat String", Key: "enterChat", Description: "This is displayed when the sysop hits F2,F3,F4 to enter chat"},
		{Label: "Exit Chat String", Key: "exitChat", Description: "This is displayed when the sysop exits out of chat"},
		{Label: "SysOp In Dos String", Key: "sysopInDos", Description: "This is displayed to the user online when you Shell to DOS"},
		{Label: "Quote Starting Line", Key: "quoteStartLine", Description: "When asking Start Line to Quote |ST=Start Line |EN=Max Lines"},
		{Label: "Quote End Line", Key: "quoteEndLine", Description: "When asking End line to Quote |ST=Start Line |EN=Max Line"},
		{Label: "Connect String", Key: "connectionStr", Description: "This is the modem connect string displayed to user (|BR = Baud Rate)"},
		{Label: "Locked Baud String", Key: "lockedBaudStr", Description: "This string is displayed after the connect string if the baud is locked"},
		{Label: "Apply as New String", Key: "applyAsNewStr", Description: "Displayed when asking a new user if he wished to apply (@ = Yes/No Bar)"},
		{Label: "New User Pw Prompt", Key: "getNupStr", Description: "This is the prompt displayed before a new user enters the NUP (If Any..)"},
		{Label: "Request Chat Prompt", Key: "chatRequestStr", Description: "This prompt is displayed when a user requests chat (If CHAT.ANS not used)"},
		{Label: "Leave Feedback Prompt", Key: "leaveFBStr", Description: "This prompt is displayed when a user want to leave Feedback (@=Yes/No Bar)"},
		{Label: "Quoting Title", Key: "quoteTitle", Description: "Displayed when quoting a message  |TI=Title |FR=From"},
		{Label: "Quote which message", Key: "quoteMessageStr", Description: "Prompt for quoting which message |NU=Default Number"},
		{Label: "Erasing 5 Msgs Prompt", Key: "erase5MsgsStr", Description: "This is displayed when clearing 5 post out of a message base to create room"},

		// Page 2: Items 21-40
		{Label: "Change Sub-Board Prompt", Key: "changeBoardStr", Description: "This is used when a user hits 'A'/'*' to change areas in the Msg. Base"},
		{Label: "NewScanning Board String", Key: "newscanBoardStr", Description: "This is displayed for each Sub-Board that is newscanned (|CB = Current Board)"},
		{Label: "Not Used (extra3)", Key: "_extra3", Description: "Reserved - not currently used"},
		{Label: "Not Used (extra11)", Key: "_extra11", Description: "Reserved - not currently used"},
		{Label: "Post on Current Board", Key: "postOnBoardStr", Description: "Used when asking if a user wants to leave a Post ( |CB=Current Board )"},
		{Label: "Message Title String", Key: "msgTitleStr", Description: "This is displayed when a user is asked what he wishes to title a message"},
		{Label: "Send Message To String", Key: "msgToStr", Description: "This is displayed when a user is asked who he wishes to send the msg to"},
		{Label: "Upload a Message String", Key: "uploadMsgStr", Description: "Legacy Vision/2 string - upload-a-message is not implemented in ViSiON/3"},
		{Label: "Post Anonymous String", Key: "msgAnonStr", Description: "This is displayed when asking a user if he wished to post Anonymous"},
		{Label: "Save/Quote/Abort String", Key: "slashStr", Description: "This String is displayed in the message editor Save/Quote/Abort prompt"},
		{Label: "Not Used (extra7a)", Key: "_extra7a", Description: "Reserved - not currently used"},
		{Label: "NewScanning Current Area", Key: "newScanningStr", Description: "This is displayed for each file area that is newscanned (|AN = Area Name)"},
		{Label: "File Area Change", Key: "changeFileAreaStr", Description: "This is the prompt that is displayed when asking a user what area to change to"},
		{Label: "Log Off String", Key: "logOffStr", Description: "Displayed when user hit [G] to Logoff (If LOGOFF.ANS is not used)"},
		{Label: "Change Auto Message?", Key: "changeAutoMsgStr", Description: "Displayed when asking if user wishes to change auto-message"},
		{Label: "New User Handle", Key: "newUserNameStr", Description: "This is displayed when asking a New User's Handle"},
		{Label: "New User Password", Key: "createAPassword", Description: "This is diplayed when asking a New User to specify a password"},
		{Label: "SysOp is IN String", Key: "sysOpIsIn", Description: "Displayed at login if you are available for chat"},
		{Label: "SysOp is OUT String", Key: "sysOpIsOut", Description: "Displayed at login if you are not available for chat"},
		{Label: "One Line Header", Key: "headerStr", Description: "This is the One-Line Header displayed all over.. |HD = String"},

		// Page 3: Items 41-60
		{Label: "Not Used (extra7b)", Key: "_extra7b", Description: "Reserved - not currently used"},
		{Label: "Current File Area", Key: "curFileArea", Description: "Displays current file area user is in"},
		{Label: "Quoting Top Line", Key: "quoteTop", Description: "Quoted Section (Top); ^N=Author ^T=Title ^F=Who To ^D=Date ^W=Time"},
		{Label: "Quoting Bottom Line", Key: "quoteBottom", Description: "Quoted Section (Bottom); ^N=Author ^T=Title ^F=Who To ^D=Date ^W=Time"},
		{Label: "NewScan From What Date", Key: "newScanDateStr", Description: "Displayed when asking NewScan Date; |NS = User's Last NewScan"},
		{Label: "Add Batch Prompt", Key: "addBatchPrompt", Description: "Displayed when asking for a range to add to batch"},
		{Label: "View Archive Prompt", Key: "viewArchivePrompt", Description: "Displayed when asking for a range of files to view"},
		{Label: "Get File Info Prompt", Key: "getInfoPrompt", Description: "Displayed when asking for a range of files to get info on"},
		{Label: "Type a Text File Prompt", Key: "typeFilePrompt", Description: "Displayed when asking for a range of files to type"},
		{Label: "Upload File Prompt", Key: "uploadFileStr", Description: "|NU = Current File Number; Asked for each file user enters to upload"},
		{Label: "Download Files Now Prompt", Key: "downloadStr", Description: "Valid Commands are e[X]it, [Cr] Continue; [A]dd More Files"},
		{Label: "Listing Range Prompt", Key: "listRange", Description: "|ST List String |SR = Start Range |ER = End Range"},
		{Label: "Continue List String", Key: "continueStr", Description: "Displayed when page is full; [Y]es [N]o or Non-[S]top"},
		{Label: "Conference Prompt", Key: "confPrompt", Description: "Displayed when selecting conference, |DE = Default Selection"},
		{Label: "Area NewScan Prompt", Key: "areaMsgNewScan", Description: "|CB=Current Bul |NB=Total Buls, Commands: [P]ost [S]kip [Q]uit [N]onStop"},
		{Label: "List Users Prompt", Key: "listUsers", Description: "Displayed when asking (A)lphabetical / (N)umerical"},
		{Label: "Ask One-Liner", Key: "askOneLiner", Description: "Asks user if he wished to enter a one-liner after displayed"},
		{Label: "Enter Your One-Liner", Key: "enterOneLiner", Description: "Displayed when user enters a One-Liner"},
		{Label: "Re-Enter PW Prompt", Key: "reEnterPassword", Description: "When prompting to re-enter a user password"},
		{Label: "Enter Real Name Prompt", Key: "enterRealName", Description: "When prompting for a user's real name"},

		// Page 4: Items 61-80
		{Label: "Enter User Note", Key: "enterUserNote", Description: "When prompting for a User Note"},
		{Label: "New User Welcome", Key: "welcomeNewUser", Description: "Displayed to New Users before User Number (|BN = board name)"},
		{Label: "Your User Number", Key: "yourUserNum", Description: "When giving user his User Number (|UN = User Number)"},
		{Label: "New User Current Prompt", Key: "yourCurrentPrompt", Description: "Displayed to new users before displaying their prompt"},
		{Label: "Create new Prompt?", Key: "designNewPrompt", Description: "Displayed when asking if new user wants to re-configure his prompt"},
		{Label: "Use Hot Keys?", Key: "wantHotKeys", Description: "Displayed when asking if user wishes to use hotkeys"},
		{Label: "Show Rumors?", Key: "wantRumors", Description: "Displayed when asking if user wished to see rumors"},
		{Label: "Unknown User, Apply?", Key: "userNotFound", Description: "Asks unknown users if they wish to apply.."},
		{Label: "Infoforms Prompt", Key: "infoformPrompt", Description: "Infoforms Prompt (V)iew, (Q)uit or (#)"},
		{Label: "NewUser Infoforms Prompt", Key: "newInfoFormPrompt", Description: "NewUser Infoforms Prompt, (Q)uit or (#)"},
		{Label: "View which Infoform", Key: "viewWhichForm", Description: "Displayed when a user (V)iews his infoform"},
		{Label: "Checking User Database", Key: "checkingUserBase", Description: "Displayed when finding a place for new users"},
		{Label: "Name is already used", Key: "nameAlreadyUsed", Description: "Displayed when a newuser enters a name already in use"},
		{Label: "Invalid Name", Key: "invalidUserName", Description: "Displayed if new user enters an invalid name"},
		{Label: "System Password Is...", Key: "sysPwIs", Description: "|PW = System Password; Displayed when checking for System PW"},
		{Label: "Access too Low", Key: "notValidated", Description: "Displayed when user's access is too low (when getting sys pw)"},
		{Label: "Mail Waiting Header", Key: "haveMail", Description: "Displayed to users w/mail waiting (|MA = # Mail)"},

		// Page 5: Items 81-100
		{Label: "Read Mail Now?", Key: "readMailNow", Description: "Asks if user wishes to read waiting mail (|MA = # Mail)"},
		{Label: "Delete Notice Files?", Key: "deleteNotice", Description: "Displayed when asking if user wishes to delete his notices"},
		{Label: "Feedback Waiting", Key: "haveFeedback", Description: "Displayed to sysop's with feedback waiting (|FB=#Feedback)"},
		{Label: "Read Feedback Now?", Key: "readFeedback", Description: "Displayed when asking if SysOp wishes to read feedback"},
		{Label: "Login Now?", Key: "loginNow", Description: "Displayed after user checks (and gets) the system password"},
		{Label: "New Users Waiting", Key: "newUsersWaiting", Description: "If using NUV this is displayed to notify users (|NE = #New)"},
		{Label: "Vote on New Users", Key: "voteOnNewUsers", Description: "When asking Users if they wish to vote on New Users"},
		{Label: "Adding BBS Name", Key: "addBBSName", Description: "Displayed when adding to the BBS List (Name)"},
		{Label: "Adding BBS Number", Key: "addBBSNumber", Description: "Displayed when adding to the BBS List (Number)"},
		{Label: "Adding BBS Baud", Key: "addBBSBaud", Description: "Dispayed when adding to the BBS List (Baud)"},
		{Label: "Adding BBS Software", Key: "addBBSSoftware", Description: "Displayed when adding to the BBS List (Software)"},
		{Label: "Add Extended BBS Descrip", Key: "addExtendedBBSDescr", Description: "Displayed when asking if user wants to add extended descrip."},
		{Label: "BBS Entry Added", Key: "bbsEntryAdded", Description: "Displayed after adding to the BBS List"},
		{Label: "View Next Extended Desc", Key: "viewNextDescrip", Description: "Displayed when viewing extended BBS descrips. (If > 1)"},
		{Label: "Joined Message Conf.", Key: "joinedMsgConf", Description: "Displayed when joining Message Conf (|NA=Name, |NU=#)"},
		{Label: "Joined File Conf.", Key: "joinedFileConf", Description: "Displayed when joining File Conf (|NA=Name, |NU=#)"},
		{Label: "Who's being voted on", Key: "whosBeingVotedOn", Description: "(|NA = Name) displays NUV victim's name"},
		{Label: "Number of YES Votes", Key: "numYesVotes", Description: "(|YV = Yes Votes) displays # of YES Votes"},
		{Label: "Number of NO Votes", Key: "numNoVotes", Description: "(|NV = No Votes) displays # of NO Votes"},
		{Label: "NUV Comment Header", Key: "nuvCommentHeader", Description: "Displayed above Comments on New User"},

		// Page 6: Items 101-120
		{Label: "Enter NUV Comment", Key: "enterNUVCommentPrompt", Description: "Prompt displayed when asking for a comment on new user"},
		{Label: "NUV Vote Prompt", Key: "nuvVotePrompt", Description: "(If BARS are off) Prompt displayed when voting on user"},
		{Label: "Yes Vote Cast", Key: "yesVoteCast", Description: "Displayed when YES is cast (|NA=Name)"},
		{Label: "No Vote Cast", Key: "noVoteCast", Description: "Displayed when NO is cast (|NA=Name)"},
		{Label: "No New Users Pending", Key: "noNewUsersPending", Description: "Displayed when no New User Voting victims exist"},
		{Label: "Enter Rumor Title", Key: "enterRumorTitle", Description: "Prompt displayed when entering a rumor title"},
		{Label: "Add Rumor Anonymous?", Key: "addRumorAnonymous", Description: "Add Rumor Anonymous prompt"},
		{Label: "Enter Rumor Level", Key: "enterRumorLevel", Description: "Lowest Level allowed to see rumor prompt"},
		{Label: "Enter Rumor Prompt", Key: "enterRumorPrompt", Description: "Prompt for entering a new rumor"},
		{Label: "Rumor Added!", Key: "rumorAdded", Description: "Displayed after a rumor has been added"},
		{Label: "List Rumors Prompt", Key: "listRumorsPrompt", Description: "Valid Commands: (R)umors, (S)tats, (B)oth, (E)xit"},
		{Label: "Send Mail To Who", Key: "sendMailToWho", Description: "Displayed when asking who to send mail to."},
		{Label: "Carbon Copy Mail", Key: "carbonCopyMail", Description: "Carbon Copy Mail to Who Prompt"},
		{Label: "Notify E-Mail", Key: "notifyEMail", Description: "Asks if user would like to be notified when read"},
		{Label: "E-Mail Announcement", Key: "eMailAnnouncement", Description: "Prompt, Commands: (C)hange/Create, (D)elete, (Q)uit"},
		{Label: "SysOp not here", Key: "sysOpNotHere", Description: "Displayed if user request chat while you are not around"},
		{Label: "Chat Costs Header", Key: "chatCostsHeader", Description: "(|CC = Chat Cost) header displayed if chat costs FP's"},
		{Label: "Still want to try?", Key: "stillWantToTry", Description: "Displayed when asking user still wants to pay for chat"},
		{Label: "Not enough file points", Key: "notEnoughFPPoints", Description: "Displayed if user doesn't have enough file points!"},
		{Label: "[C] Turns off chat", Key: "chatCallOff", Description: "Displayed after user invokes chat call"},

		// Page 7: Items 121-140
		{Label: "[C] Turns chat call on", Key: "chatCallOn", Description: "Displayed after user turns chat call off"},
		{Label: "Feedback Sent!", Key: "feedbackSent", Description: "Displayed after user sends feedback."},
		{Label: "You have read mail", Key: "youHaveReadMail", Description: "Header when deleting mail (|TI=Title/|SB=Sent By)"},
		{Label: "Delete mail now", Key: "deleteMailNow", Description: "When asking if user wants to delete mail"},
		{Label: "Current Mail (None)", Key: "currentMailNone", Description: "When displaying mail and there is none"},
		{Label: "Current Mail Reading", Key: "currentMailWaiting", Description: "|NU = Number, |TI = Title, |AU = Author"},
		{Label: "Pick this mail header?", Key: "pickMailHeader", Description: "When asking if user wants to use this mail header"},
		{Label: "List Title Type", Key: "listTitleType", Description: "Either by (R)ange or (N)ext in Line"},
		{Label: "No More Titles to List", Key: "noMoreTitles", Description: "Displayed when no more titles to list."},
		{Label: "List Titles to you?", Key: "listTitlesToYou", Description: "When asking if user only wishes to list titles to himself"},
		{Label: "Sub doesn't exist!", Key: "subDoesNotExist", Description: "Displayed when user trys to enter a Sub that doesn't exist"},
		{Label: "Msg. NewScan Aborted", Key: "msgNewScanAborted", Description: "Displayed if user aborts Message NewScan"},
		{Label: "Message NewScan Prompt", Key: "msgNewScanPrompt", Description: "(If No Bars) |BN=Board Name |CB=Cur. Msg # |NB=Total Msgs."},
		{Label: "Reading Msg. Prompt", Key: "msgReadingPrompt", Description: "(If No Bars) |BN=Board Name |CB=Cur. Msg # |NB=Total Msgs."},
		{Label: "Current Sub (NewScan)", Key: "currentSubNewScan", Description: "Current Sub Display |BN=Board Name |NU=Board #"},
		{Label: "Jump to Message #", Key: "jumpToMessageNum", Description: "Displayed when jumping messages (|NB=Total Msgs)"},
		{Label: "Posting QWK Msg.", Key: "postingQWKMsg", Description: "When adding a QWK Packet |TO=Total |BN=Board Name"},
		{Label: "Total QWK Added", Key: "totalQWKAdded", Description: "Total Messages Added (|TO=Total)"},
		{Label: "Sending QWK Packet", Key: "sendQWKPacketPrompt", Description: "Displayed before sending QWK Packet - [Q]uits"},
		{Label: "Not Used (extra8)", Key: "_extra8", Description: "Reserved - not currently used"},

		// Page 8: Items 141-160
		{Label: "Not Used (extra9)", Key: "_extra9", Description: "Reserved - not currently used"},
		{Label: "Not Used (extra10)", Key: "_extra10", Description: "Reserved - not currently used"},
		{Label: "Thread Which-Way?", Key: "threadWhichWay", Description: "Prompts when user wants to message thread (F)ore, (B)ack"},
		{Label: "Auto-Validating File", Key: "autoValidatingFile", Description: "Displayed when auto-validating a new upload |FN=Filename"},
		{Label: "File is Worth..", Key: "fileIsWorth", Description: "|FP=File Points |FS=FileSize - after Auto-Validating File"},
		{Label: "Granting User FP's", Key: "grantingUserFP", Description: "|FP = File Points - Displayed when giving user FP's for upload"},
		{Label: "File is Offline", Key: "fileIsOffline", Description: "Displayed if user tries to access offline file"},
		{Label: "Crashed File", Key: "crashedFile", Description: "Displayed if user tries to access an incomplete file"},
		{Label: "Bad Baud Rate", Key: "badBaudRate", Description: "Displayed if user tries to access files with a bad baud"},
		{Label: "UnValidated File", Key: "unvalidatedFile", Description: "Displayed if user tries to access an unvalidated file"},
		{Label: "Special File", Key: "specialFile", Description: "Displayed if user tries to access a 'special' file"},
		{Label: "No Downloads Here", Key: "noDownloadsHere", Description: "Displayed if user tries to download from a non-download area"},
		{Label: "Private File", Key: "privateFile", Description: "Displayed if user tries to download a private file"},
		{Label: "File Password", Key: "filePassword", Description: "When Prompting for password on passworded files"},
		{Label: "Wrong File PW", Key: "wrongFilePW", Description: "Displayed if user enters wrong file password"},
		{Label: "File List Prompt", Key: "fileListPrompt", Description: "Displayed when listing files (after a full page) |AN=Area Name"},
		{Label: "Invalid File Selection", Key: "invalidArea", Description: "Displayed if user enters an invalid #/Name"},
		{Label: "Untagging Batch File", Key: "untaggingBatchFile", Description: "Displayed when removing file from Batch list (|FN=Filename)"},
		{Label: "File NewScan Prompt", Key: "fileNewScanPrompt", Description: "Prompt displayed when newscanning files - |AN = Area Name"},
		{Label: "File Extraction Prompt", Key: "fileExtractionPrompt", Description: "[A]dd to Batch or [Q]uit - displayed after extracting a zip"},

		// Page 9: Items 161-178
		{Label: "Bad UD Ratio", Key: "badUDRatio", Description: "|RA=Upload/Download Ratio |RR=Required Ratio"},
		{Label: "Bad UD 'K' Ratio", Key: "badUDKRatio", Description: "|RA=Upload/Download Kilobyte Ratio |RR=Required Ratio"},
		{Label: "Exceeded Daily KB Limit", Key: "exceededDailyKBLimit", Description: "|DK = Downloaded K Today  |KL = Kilobyte Limit"},
		{Label: "File Point Commission", Key: "filePointCommision", Description: "|NA = Who's getting points |FP = how many file points"},
		{Label: "Successful Download", Key: "successfulDownload", Description: "|FN=Filename |CP=CPS |CO=File Cost |ER=# Errors"},
		{Label: "File Crash, Save?", Key: "fileCrashSave", Description: "Displayed if transfer crashed, save partial file?"},
		{Label: "Invalid Upload Name", Key: "invalidFilename", Description: "Displayed if user enters an invalid filename to upload"},
		{Label: "Already Entered Filename", Key: "alreadyEnteredFilename", Description: "Displayed if user enters a filename already in upload queue"},
		{Label: "File Already Exists!", Key: "fileAlreadyExists", Description: "Displayed if user enters a filename that already exists"},
		{Label: "Enter File Description", Key: "enterFileDescription", Description: "Enter File Description Prompt"},
		{Label: "Extended Upload Setup", Key: "extendedUploadSetup", Description: "Valid Commands = [A]dd Password, [P]rivate, [D]esc., [Cr] Quit"},
		{Label: "Re-Enter File Descrip.", Key: "reEnterFileDescrip", Description: "Prompted after batch uploads if no description exists"},
		{Label: "Notify if Downloaded", Key: "notifyIfDownloaded", Description: "Prompted after downloads"},
		{Label: "50 Files Maximum", Key: "fiftyFilesMaximum", Description: "Displayed if user tries to add more than 50 files to batch"},
		{Label: "You can't download here", Key: "youCantDownloadHere", Description: "Displayed to a user who is not allowed to download from area"},
		{Label: "File is already marked", Key: "fileAlreadyMarked", Description: "Displayed to a user who tags a marked file"},
		{Label: "Not enough File Points", Key: "notEnoughFP", Description: "Displayed when user tries to leech without enough file points"},
		{Label: "File Area Password", Key: "fileAreaPassword", Description: "When prompting for file area password."},

		// Download/batch workflow
		{Label: "Batch Queue Empty", Key: "batchQueueEmpty", Description: "Displayed when user tries to clear an already empty batch queue"},
		{Label: "Batch Cleared Format", Key: "batchClearedFormat", Description: "Displayed after clearing batch queue (%d=count)"},
		{Label: "Added to Batch Format", Key: "addedToBatchFormat", Description: "Displayed when file is added to batch (%s=filename)"},
		{Label: "No Files Tagged", Key: "noFilesTagged", Description: "Displayed when batch queue is empty at download time"},
		{Label: "Batch Count Format", Key: "batchCountFormat", Description: "Shows number of tagged files (%d=count)"},
		{Label: "Files Resolve Error", Key: "filesResolveError", Description: "Displayed when tagged files cannot be resolved to paths"},
		{Label: "Download Finished", Key: "downloadFinishedFormat", Description: "Displayed after transfer completes (%d=success, %d=failed)"},
		{Label: "File Area Not Found", Key: "fileAreaNotFound", Description: "Displayed when selected file area no longer exists"},
		{Label: "Save User Error", Key: "saveUserError", Description: "Displayed when user data fails to save"},

		// === V3-Specific Strings ===

		// General / Misc
		{Label: "Anonymous Name", Key: "anonymousName", Description: "The name shown for anonymous posts"},
		{Label: "Wrong Password", Key: "wrongPassword", Description: "Displayed when user enters wrong password"},
		{Label: "Yes Prompt Text", Key: "yesPromptText", Description: "Text for 'Yes' in yes/no prompts"},
		{Label: "No Prompt Text", Key: "noPromptText", Description: "Text for 'No' in yes/no prompts"},
		{Label: "Abort Message Prompt", Key: "abortMessagePrompt", Description: "Confirmation prompt when aborting a message"},
		{Label: "Quote Prefix", Key: "QuotePrefix", Description: "Prefix on quoted lines; ^I = author initials, ^N = author name"},
		{Label: "Net Quoting Top Line", Key: "quoteTopNet", Description: "Quote top line in echomail/netmail/QWK areas; blank = none, colors stripped, avoid leading ---; ^N ^T ^F ^D ^W"},
		{Label: "Net Quoting Bottom Line", Key: "quoteBottomNet", Description: "Quote bottom line in echomail/netmail/QWK areas; blank = none, colors stripped, avoid leading ---; ^N ^T ^F ^D ^W"},
		{Label: "One-Liner Legend", Key: "One_Liner_Legend", Description: "Color code legend shown when entering one-liners"},
		{Label: "One-Liner Anon Prompt", Key: "oneLinerAnonymousPrompt", Description: "Asks if user wants to post one-liner anonymously"},

		// Chat (V3)
		{Label: "Chat Header", Key: "chatHeader", Description: "Header displayed when entering teleconference chat"},
		{Label: "Chat Separator", Key: "chatSeparator", Description: "Line separator in chat display"},
		{Label: "Chat User Entered", Key: "chatUserEntered", Description: "Message shown when a user enters chat (%s=username)"},
		{Label: "Chat User Left", Key: "chatUserLeft", Description: "Message shown when a user leaves chat (%s=username)"},
		{Label: "Chat System Prefix", Key: "chatSystemPrefix", Description: "Prefix for system messages in chat (%s=message)"},
		{Label: "Chat Message Format", Key: "chatMessageFormat", Description: "Format for chat messages (%s=user, %s=message)"},

		// Page/Node (V3)
		{Label: "Page: Online Nodes Hdr", Key: "pageOnlineNodesHeader", Description: "Header for online nodes list when paging"},
		{Label: "Page: Node List Entry", Key: "pageNodeListEntry", Description: "Format for each node in the list (%d=node, %s=user)"},
		{Label: "Page: Which Node", Key: "pageWhichNodePrompt", Description: "Prompt asking which node to page"},
		{Label: "Page SysOp: Reason", Key: "pageSysopReasonPrompt", Description: "Prompt for why the caller is paging the SysOp"},
		{Label: "Page SysOp: Paging", Key: "pageSysopPaging", Description: "Shown while waiting for the SysOp to answer"},
		{Label: "Page SysOp: Unavailable", Key: "pageSysopUnavailable", Description: "Shown when the SysOp does not answer"},
		{Label: "Page SysOp: Cooldown", Key: "pageSysopCooldown", Description: "Shown when the caller pages too soon (%d=minutes)"},
		{Label: "SysOp Chat: Header", Key: "sysopChatHeader", Description: "Split-screen chat title bar (%s=sysop, %s=caller)"},
		{Label: "SysOp Chat: Back", Key: "sysopChatBack", Description: "Shown when the caller returns from chat"},
		{Label: "Page: Message Prompt", Key: "pageMessagePrompt", Description: "Prompt for page message text"},
		{Label: "Page: Message Format", Key: "pageMessageFormat", Description: "Format of received page (%s=from, %s=msg)"},
		{Label: "Page: Sent", Key: "pageSent", Description: "Confirmation that page was sent (%d=node)"},
		{Label: "Page: Cancelled", Key: "pageCancelled", Description: "Shown when page is cancelled"},
		{Label: "Page: Invalid Node", Key: "pageInvalidNode", Description: "Shown for invalid node number"},
		{Label: "Page: Self Error", Key: "pageSelfError", Description: "Shown when trying to page yourself"},
		{Label: "Page: Node Offline", Key: "pageNodeOffline", Description: "Shown when target node is not online"},

		// New User (V3)
		{Label: "New Users Closed", Key: "newUsersClosedStr", Description: "Shown when new user registration is disabled"},
		{Label: "New User: Location", Key: "newUserLocationPrompt", Description: "Prompt for new user's location/group"},
		{Label: "New User: PW Too Short", Key: "newUserPasswordTooShort", Description: "Shown when new user password is too short"},
		{Label: "New User: PW Mismatch", Key: "newUserPasswordMismatch", Description: "Shown when password confirmation doesn't match"},
		{Label: "New User: Invalid Name", Key: "newUserInvalidRealName", Description: "Shown when real name format is invalid"},
		{Label: "New User: Too Many Try", Key: "newUserTooManyAttempts", Description: "Shown after too many invalid attempts"},
		{Label: "New User: Created", Key: "newUserAccountCreated", Description: "Shown after account creation (pending validation)"},
		{Label: "New User: Error", Key: "newUserCreationError", Description: "Shown on account creation error"},
		{Label: "New User: Maybe Later", Key: "newUserMaybeAnotherTime", Description: "Shown when new user declines to apply"},

		// Stats (V3)
		{Label: "Stats: BBS Name", Key: "statsBBSName", Description: "Format for BBS name in stats display (%s=name)"},
		{Label: "Stats: SysOp", Key: "statsSysOp", Description: "Format for SysOp name in stats display (%s=name)"},
		{Label: "Stats: Version", Key: "statsVersion", Description: "Format for version in stats display (%s=version)"},
		{Label: "Stats: Total Users", Key: "statsTotalUsers", Description: "Format for total users in stats (%s=count)"},
		{Label: "Stats: Total Calls", Key: "statsTotalCalls", Description: "Format for total calls in stats (%s=count)"},
		{Label: "Stats: Total Messages", Key: "statsTotalMessages", Description: "Format for total messages in stats (%s=count)"},
		{Label: "Stats: Total Files", Key: "statsTotalFiles", Description: "Format for total files in stats (%s=count)"},
		{Label: "Stats: Active Nodes", Key: "statsActiveNodes", Description: "Format for active nodes in stats (%s/%s)"},
		{Label: "Stats: Date", Key: "statsDate", Description: "Format for date in stats display (%s=date)"},
		{Label: "Stats: Time", Key: "statsTime", Description: "Format for time in stats display (%s=time)"},

		// User Config (V3)
		{Label: "Cfg: Toggle ON", Key: "cfgToggleOn", Description: "Text shown when a toggle is ON"},
		{Label: "Cfg: Toggle OFF", Key: "cfgToggleOff", Description: "Text shown when a toggle is OFF"},
		{Label: "Cfg: Current PW Prompt", Key: "cfgCurrentPwPrompt", Description: "Prompt for current password verification"},
		{Label: "Cfg: Incorrect PW", Key: "cfgIncorrectPw", Description: "Shown when current password is wrong"},
		{Label: "Cfg: PW Changed", Key: "cfgPasswordChanged", Description: "Confirmation of password change"},

		// Message Reader (V3)
		{Label: "Msg: End of Messages", Key: "msgEndOfMessages", Description: "Shown at end of message list"},
		{Label: "Msg: First Message", Key: "msgFirstMessage", Description: "Shown when already at first message"},
		{Label: "Msg: Reply Deferred", Key: "msgMailReplyDeferred", Description: "Shown when mail reply is not yet implemented"},
		{Label: "Msg: List Deferred", Key: "msgListDeferred", Description: "Shown when message list is not yet implemented"},
		{Label: "Msg: Hdr Load Error", Key: "msgHdrLoadError", Description: "Shown when message header template fails to load"},
		{Label: "Msg: Board Info Fmt", Key: "msgBoardInfoFormat", Description: "Format for message board info bar"},
		{Label: "Msg: Scroll Percent", Key: "msgScrollPercent", Description: "Format for scroll percentage indicator"},
		{Label: "Msg: NewScan Suffix", Key: "msgNewScanSuffix", Description: "Suffix added during newscan mode"},
		{Label: "Msg: Reading Suffix", Key: "msgReadingSuffix", Description: "Suffix added during reading mode"},
		{Label: "Msg: Jump Prompt", Key: "msgJumpPrompt", Description: "Prompt for jumping to a message number"},
		{Label: "Msg: Invalid Num", Key: "msgInvalidMsgNum", Description: "Shown for invalid message number"},
		{Label: "Msg: Reply Empty Subj", Key: "msgReplySubjectEmpty", Description: "Shown when reply subject is empty"},
		{Label: "Msg: Launching Editor", Key: "msgLaunchingEditor", Description: "Shown when launching message editor"},
		{Label: "Msg: Reply Cancelled", Key: "msgReplyCancelled", Description: "Shown when reply is cancelled"},
		{Label: "Msg: Reply Error", Key: "msgReplyError", Description: "Shown on reply save error"},
		{Label: "Msg: Reply Success", Key: "msgReplySuccess", Description: "Shown on successful reply post"},
		{Label: "Msg: Editor Error", Key: "msgEditorError", Description: "Shown on editor error"},

		// Message Scan (V3)
		{Label: "Scan: Date Line", Key: "scanDateLine", Description: "Display format for scan date filter"},
		{Label: "Scan: To Line", Key: "scanToLine", Description: "Display format for scan 'to' filter"},
		{Label: "Scan: From Line", Key: "scanFromLine", Description: "Display format for scan 'from' filter"},
		{Label: "Scan: Range Line", Key: "scanRangeLine", Description: "Display format for scan range filter"},
		{Label: "Scan: Update Line", Key: "scanUpdateLine", Description: "Display format for scan update pointers setting"},
		{Label: "Scan: Which Line", Key: "scanWhichLine", Description: "Display format for scan area selection"},
		{Label: "Scan: Abort Line", Key: "scanAbortLine", Description: "Display format for scan abort option"},
		{Label: "Scan: Selection", Key: "scanSelectionPrompt", Description: "Prompt for scan selection (Cr/Scan)"},
		{Label: "Scan: Date Prompt", Key: "scanDatePrompt", Description: "Prompt for scan date filter value"},
		{Label: "Scan: To Prompt", Key: "scanToPrompt", Description: "Prompt for scan 'to' filter value"},
		{Label: "Scan: From Prompt", Key: "scanFromPrompt", Description: "Prompt for scan 'from' filter value"},
		{Label: "Scan: Invalid Date", Key: "scanInvalidDate", Description: "Shown when a scan date cannot be parsed"},
		{Label: "Scan: Invalid Range", Key: "scanInvalidRange", Description: "Shown when a scan range is out of bounds"},
		{Label: "Scan: No Matches", Key: "scanNoMatches", Description: "Shown when no messages match the scan settings"},
		{Label: "Scan: Range Start", Key: "scanRangeStartPrompt", Description: "Prompt for scan range start"},
		{Label: "Scan: Range End", Key: "scanRangeEndPrompt", Description: "Prompt for scan range end"},
		{Label: "Scan: Which Prompt", Key: "scanWhichPrompt", Description: "Prompt for scan area selection"},
		{Label: "Scan: Header", Key: "scanHeader", Description: "Header shown during message scanning"},
		{Label: "Scan: No Area", Key: "scanNoAreaSelected", Description: "Shown when no message area is selected"},
		{Label: "Scan: No Messages", Key: "scanNoMessages", Description: "Shown when area has no messages"},
		{Label: "Scan: No Tagged", Key: "scanNoTaggedAreas", Description: "Shown when no areas are tagged for newscan"},
		{Label: "Scan: Area Progress", Key: "scanAreaProgress", Description: "Progress display during area scan"},
		{Label: "Scan: Complete", Key: "scanComplete", Description: "Shown when newscan is complete"},
		{Label: "Scan: Login Required", Key: "scanLoginRequired", Description: "Shown when not logged in for scan"},
		{Label: "Scan: No Areas Avail", Key: "scanNoAreasAvailable", Description: "Shown when no areas are available"},
		{Label: "Scan: No Access Areas", Key: "scanNoAccessibleAreas", Description: "Shown when no accessible areas found"},
		{Label: "Scan: Config Saved", Key: "scanConfigSaved", Description: "Shown when newscan config is saved"},
		{Label: "Scan: Config Error", Key: "scanConfigError", Description: "Shown on newscan config save error"},
		{Label: "Scan: Cfg Login Req", Key: "scanConfigLoginRequired", Description: "Shown when not logged in for scan config"},

		// Update Newscan Pointers (V3)
		{Label: "UpdPtr: Login Req", Key: "updatePtrsLoginRequired", Description: "Shown when not logged in for update newscan pointers"},
		{Label: "UpdPtr: Cancelled", Key: "updatePtrsCancelled", Description: "Shown when update newscan pointers is cancelled"},
		{Label: "UpdPtr: Date Prompt", Key: "updatePtrsDatePrompt", Description: "Prompt for target date (A=All New, N=Mark All Read, or MM/DD/YY)"},
		{Label: "UpdPtr: Scope Prompt", Key: "updatePtrsScopePrompt", Description: "Prompt for scope: C=Current Conference, A=All Conferences, Enter=default Current"},
		{Label: "UpdPtr: Success", Key: "updatePtrsSuccess", Description: "Shown after successful pointer update (%d=areas updated)"},
		{Label: "UpdPtr: Error", Key: "updatePtrsError", Description: "Shown when one or more pointer updates fail"},

		// Message List (V3)
		{Label: "MsgList: Login Req", Key: "msgListLoginRequired", Description: "Shown when not logged in for message list"},
		{Label: "MsgList: No Area", Key: "msgListNoAreaSelected", Description: "Shown when no area selected for list"},
		{Label: "MsgList: Area Error", Key: "msgListAreaNotFound", Description: "Shown when message area not found"},
		{Label: "MsgList: Load Error", Key: "msgListLoadError", Description: "Shown on message list load error"},
		{Label: "MsgList: No Messages", Key: "msgListNoMessages", Description: "Shown when no messages in area"},

		// File Viewer (V3)
		{Label: "File: No Area", Key: "fileNoAreaSelected", Description: "Shown when no file area is selected"},
		{Label: "File: Prompt Format", Key: "filePromptFormat", Description: "Prompt format for file operations (%s=action)"},
		{Label: "File: Not Found", Key: "fileNotFoundFormat", Description: "Shown when file is not found (%s=name)"},
		{Label: "File: Locate Error", Key: "fileLocateError", Description: "Shown on file locate error"},
		{Label: "File: Viewing Header", Key: "fileViewingHeader", Description: "Header when viewing a file (%s=name)"},
		{Label: "File: End of File", Key: "fileEndOfFile", Description: "Shown at end of viewed file"},
		{Label: "File: More Prompt", Key: "fileMorePrompt", Description: "More prompt during file viewing"},
		{Label: "File: Pause Prompt", Key: "filePausePrompt", Description: "Pause prompt during file viewing"},
		{Label: "File: Open Error", Key: "fileOpenError", Description: "Shown on file open error"},

		// Door Handler (V3)
		{Label: "Door: Dropfile Error", Key: "doorDropfileError", Description: "Shown on door dropfile creation error (%s=door)"},
		{Label: "Door: Error Format", Key: "doorErrorFormat", Description: "General door error format (%s=error)"},
		{Label: "Door: Login Required", Key: "doorLoginRequired", Description: "Shown when not logged in for doors"},
		{Label: "Door: Prompt", Key: "doorPrompt", Description: "Door selection prompt (?=List, Q=Quit)"},
		{Label: "Door: Not Found", Key: "doorNotFoundFormat", Description: "Shown when door is not found (%s=name)"},
		{Label: "Door: None Configured", Key: "doorNoneConfigured", Description: "Shown when no doors are configured"},
		{Label: "Door: Template Error", Key: "doorTemplateError", Description: "Shown on door list template error"},
		{Label: "Door: Info Login Req", Key: "doorInfoLoginRequired", Description: "Shown when not logged in for door info"},

		// Matrix/Login (V3)
		{Label: "Matrix: Disconnecting", Key: "matrixDisconnecting", Description: "Shown when disconnecting from matrix"},
		{Label: "Matrix: Check Access", Key: "matrixCheckAccessPrompt", Description: "Prompt to check access level"},
		{Label: "Matrix: User Not Found", Key: "matrixUserNotFound", Description: "Shown when user not found in matrix"},
		{Label: "Matrix: Validated", Key: "matrixAccountValidated", Description: "Shown for validated account (%s=user, %d=level)"},
		{Label: "Matrix: Not Validated", Key: "matrixAccountNotValidated", Description: "Shown for unvalidated account"},
		{Label: "Idle Timeout", Key: "idleTimeout", Description: "Shown when user is disconnected for idle timeout"},
		{Label: "Time Limit Expired", Key: "timeLimitExpired", Description: "Shown when user is disconnected because their time limit is up"},
		{Label: "Time Limit Warning", Key: "timeLimitWarning", Description: "Shown at menu prompts in the last minutes of a call (%d=minutes left)"},

		// Conference (V3)
		{Label: "Conf: Login Required", Key: "confLoginRequired", Description: "Shown when not logged in for conferences"},
		{Label: "Conf: No Conferences", Key: "confNoConferences", Description: "Shown when no conferences configured"},
		{Label: "Conf: Not Found", Key: "confNotFound", Description: "Shown when conference not found (%s=name)"},
		{Label: "Conf: No Areas", Key: "confNoAccessibleAreas", Description: "Shown when no accessible areas in conference"},
		{Label: "Conf: Current Area", Key: "confCurrentAreaFormat", Description: "Display format for current area (%s=name, %s=conf)"},
		{Label: "Conf: Template Error", Key: "confTemplateError", Description: "Shown on conference template error"},
		{Label: "Conf: Nav Login Req", Key: "confNavLoginRequired", Description: "Shown when not logged in for conference nav"},
		{Label: "Conf: No Access Conf", Key: "confNoAccessibleConferences", Description: "Shown when no accessible conferences"},
		{Label: "Conf: No Access Areas", Key: "confNoAccessibleMsgAreas", Description: "Shown when no accessible msg areas"},
		{Label: "Conf: Area Tmpl Err", Key: "confAreaTemplateError", Description: "Shown on message area template error"},

		// Executor (V3)
		{Label: "Exec: Unknown Command", Key: "execUnknownCommand", Description: "Shown for unrecognized menu commands"},
		{Label: "Exec: Door Login", Key: "execDoorLogin", Description: "Shown when not logged in for doors"},
		{Label: "Exec: Door Not Config", Key: "execDoorNotConfigured", Description: "Shown when door not configured (%s=name)"},
		{Label: "Exec: Goodbye", Key: "execGoodbye", Description: "Goodbye message on logoff"},
		{Label: "Exec: Stats Login", Key: "execStatsLogin", Description: "Shown when not logged in for stats"},
		{Label: "Exec: Stats Error", Key: "execStatsError", Description: "Shown on stats display error (%s=err)"},
		{Label: "Exec: OL Template Err", Key: "execOnelinerTemplateErr", Description: "Shown on oneliner template error"},
		{Label: "Exec: OL Color Error", Key: "execOnelinerColorError", Description: "Shown for invalid oneliner colors"},
		{Label: "Exec: OL Write Error", Key: "execOnelinerWriteError", Description: "Shown on oneliner write error"},
		{Label: "Exec: OL Added", Key: "execOnelinerAdded", Description: "Shown when oneliner is added"},
		{Label: "Exec: OL Empty", Key: "execOnelinerEmpty", Description: "Shown when oneliner is empty"},
		{Label: "Exec: Already Logged", Key: "execAlreadyLoggedIn", Description: "Shown when user is already logged in"},
		{Label: "Exec: Username Prompt", Key: "execUsernamePrompt", Description: "Prompt for username during login"},
		{Label: "Exec: Password Prompt", Key: "execPasswordPrompt", Description: "Prompt for password during login"},
		{Label: "Exec: Abort Login", Key: "execAbortLoginPrompt", Description: "Prompt to abort login"},
		{Label: "Exec: Login Cancelled", Key: "execLoginCancelled", Description: "Shown when login is cancelled"},
		{Label: "Exec: IP Lockout", Key: "execIPLockout", Description: "Shown when IP is locked out (%d=minutes)"},
		{Label: "Exec: Login Incorrect", Key: "execLoginIncorrect", Description: "Shown for incorrect login"},
		{Label: "Exec: Not Validated", Key: "execNotValidated", Description: "Shown for unvalidated accounts"},
		{Label: "Exec: Menu Load Err", Key: "execMenuLoadError", Description: "Shown on menu load error (%s=menu, %v=err)"},
		{Label: "Exec: Menu PW Prompt", Key: "execMenuPasswordPrompt", Description: "Prompt for menu password (%s=menu, %d=attempt)"},
		{Label: "Exec: PW Accepted", Key: "execPasswordAccepted", Description: "Shown when password is correct"},
		{Label: "Exec: Incorrect PW", Key: "execIncorrectPassword", Description: "Shown when password is wrong"},
		{Label: "Exec: Too Many Tries", Key: "execTooManyAttempts", Description: "Shown after too many password attempts"},
		{Label: "Exec: Access Denied", Key: "execAccessDenied", Description: "Shown when access is denied"},
		{Label: "Exec: LastCall TmplErr", Key: "execLastcallTemplateErr", Description: "Shown on last callers template error"},
		{Label: "Exec: File Load Error", Key: "execFileLoadError", Description: "Shown on file load error (%s=file)"},
		{Label: "Exec: No New Mail", Key: "execNoNewMail", Description: "Shown when no new mail"},
		{Label: "Exec: New Mail Count", Key: "execNewMailCount", Description: "Shown with new mail count (%d=count)"},
		{Label: "Exec: UList Tmpl Err", Key: "execUserlistTemplateErr", Description: "Shown on user list template error"},
		{Label: "Exec: Pending Valid", Key: "execPendingValidation", Description: "Shown with pending validation count (%d=count)"},
		{Label: "Exec: Run Cmd Error", Key: "execRunCommandError", Description: "Shown on command run error (%s=cmd, %v=err)"},
		{Label: "Exec: Cmd Not Found", Key: "execRunCommandNotFound", Description: "Shown when command not found (%s=cmd)"},
		{Label: "Exec: Run Door Error", Key: "execRunDoorError", Description: "Shown on door run error (%s=door, %v=err)"},
		{Label: "Exec: Login Critical", Key: "execLoginCriticalError", Description: "Shown on critical login config error (Missing P/O)"},
		{Label: "Exec: Version String", Key: "execVersionString", Description: "Version string format (%s=version)"},

		// Terminal / Session (V3)
		{Label: "Term: Size Detected", Key: "termSizeNewDetectedPrompt", Description: "Prompt when new terminal size is detected"},
		{Label: "Term: Update Defaults", Key: "termSizeUpdateDefaultsPrompt", Description: "Prompt to update default terminal size"},
		{Label: "Invisible Logon", Key: "invisibleLogonPrompt", Description: "Prompt for invisible (hidden) logon"},

		// File Search (V3)
		{Label: "Search: Prompt", Key: "searchFilesPrompt", Description: "Prompt for file search text"},
		{Label: "Search: Min Chars", Key: "searchFilesMinChars", Description: "Shown when search text is too short (min 3 chars)"},
		{Label: "Search: No Results", Key: "searchNoResults", Description: "Shown when no files match the search"},
		{Label: "Search: Results Header", Key: "searchResultsHeader", Description: "Header for search results (%s=query)"},
		{Label: "Search: Result Line", Key: "searchResultFormat", Description: "Format for each search result line (%s=area,file,size,desc)"},
		{Label: "Search: Summary", Key: "searchResultsSummary", Description: "Summary shown after search results (%d=count)"},

		// File Info (V3)
		{Label: "File: Info Prompt", Key: "fileInfoPrompt", Description: "Prompt for filename when showing file info"},
		{Label: "File: Info Header", Key: "fileInfoHeader", Description: "Header text before file info display"},

		// File Newscan (V3)
		{Label: "File Newscan Header", Key: "fileNewscanHeader", Description: "Header displayed at start of file newscan"},
		{Label: "File Newscan Area Hdr", Key: "fileNewscanAreaHdr", Description: "Per-area header during file newscan (%s=area name, %d=count)"},
		{Label: "File Newscan No New", Key: "fileNewscanNoNew", Description: "Shown when no new files found during newscan"},
		{Label: "File Newscan Complete", Key: "fileNewscanComplete", Description: "Shown at end of file newscan (%d=total new files)"},

		// Sysop File Review (V3)
		{Label: "SysRev: Header", Key: "sysopReviewHeader", Description: "Header displayed when reviewing a file record"},
		{Label: "SysRev: Action Prompt", Key: "sysopReviewPrompt", Description: "Action menu prompt for file review"},
		{Label: "SysRev: Marked", Key: "sysopReviewMarked", Description: "Shown after marking a file as reviewed"},
		{Label: "SysRev: No Files", Key: "sysopReviewNoFiles", Description: "Shown when no unreviewed files exist"},
		{Label: "SysRev: Scan All?", Key: "sysopReviewScanAll", Description: "Prompt asking whether to scan all areas or current only"},
		{Label: "SysRev: Renamed", Key: "sysopReviewRenamed", Description: "Shown after successfully renaming a file"},

		// File Newscan Config (V3)
		{Label: "FileNS Config Header", Key: "fileNewscanConfigHeader", Description: "Header for file newscan config screen"},
		{Label: "FileNS Config Prompt", Key: "fileNewscanConfigPrompt", Description: "Prompt in file newscan config"},
		{Label: "FileNS Config Saved", Key: "fileNewscanConfigSaved", Description: "Shown after saving file newscan config (%d=count)"},

		// Column Config (V3)
		{Label: "ColCfg: Header", Key: "cfgFileColumnsHeader", Description: "Header for column config screen"},
		{Label: "ColCfg: Toggle", Key: "cfgFileColumnsToggle", Description: "Toggle prompt for column config"},
		{Label: "ColCfg: Saved", Key: "cfgFileColumnsSaved", Description: "Shown after saving column config"},

		// Want List (V3)
		{Label: "WantList: Filename", Key: "wantListPrompt", Description: "Prompt for filename to request"},
		{Label: "WantList: Reason", Key: "wantListReasonPrompt", Description: "Prompt for reason (optional)"},
		{Label: "WantList: Submitted", Key: "wantListSubmitted", Description: "Shown after request is submitted"},
		{Label: "WantList: Empty", Key: "wantListEmpty", Description: "Shown when want list has no requests"},
		{Label: "WantList: Header", Key: "wantListHeader", Description: "Header displayed above want list entries"},
		{Label: "WantList: Cleared", Key: "wantListCleared", Description: "Shown after want list is cleared"},

		// === Strings that shipped in strings.json but had no catalog entry ===
		// These are live: the BBS reads every one of them. Without an entry
		// here they were invisible in the editor and could only be changed by
		// hand-editing strings.json.

		// Chat networks and rooms (V3)
		{Label: "Chat: Network Header", Key: "chatNetworkPickerHeader", Description: "Header above the chat network picker"},
		{Label: "Chat: Network Entry", Key: "chatNetworkPickerEntry", Description: "One row of the chat network picker (%d=number, %s=name, %s=address)"},
		{Label: "Chat: Room Header", Key: "chatRoomListHeader", Description: "Header above the active chat room list"},
		{Label: "Chat: Room Entry", Key: "chatRoomListEntry", Description: "One row of the chat room list (%s=room, %d=user count, %s=topic)"},
		{Label: "Chat: Private Message", Key: "chatPrivateMsgFormat", Description: "A private chat message sent to you (%s=sender, %s=message)"},
		{Label: "Chat: User Joined", Key: "chatJoinMsg", Description: "Announced when a user joins a room (%s=user, %s=room)"},
		{Label: "Chat: User Left", Key: "chatLeaveMsg", Description: "Announced when a user leaves a room (%s=user, %s=room)"},
		{Label: "Chat: Room Topic", Key: "chatTopicMsg", Description: "Announced when a room topic is shown (%s=room, %s=topic)"},
		{Label: "Chat: Reconnected", Key: "chatReconnected", Description: "Shown when the chat connection is re-established"},

		// Door access control (V3)
		{Label: "Door: Access Denied", Key: "doorAccessDenied", Description: "Shown when a user lacks access to a door (%s=door name)"},
		{Label: "Door: In Use", Key: "doorBusyFormat", Description: "Shown when a door is already in use (%s=door name)"},

		// Matrix login outcome (V3)
		{Label: "Matrix: Cannot Log On", Key: "matrixAccountCannotLogon", Description: "Account exists but access is too low (%s=alias, %d=level, %d=minimum)"},

		// New user signup outcome (V3)
		{Label: "New User: Ready", Key: "newUserAccountReady", Description: "Shown when a new account can log on immediately"},
		{Label: "New User: Pending", Key: "newUserPendingReview", Description: "Shown when a new account awaits SysOp review"},

		// Newscan network join prompt (V3)
		{Label: "NewScan: New Network", Key: "newscanNewNetworkPrompt", Description: "Asks whether to add a newly available network to newscan (%s=network)"},

		// Conference navigation (V3)
		{Label: "Conf: Current Format", Key: "confCurrentConfFormat", Description: "Current conference banner (%s=conference name, %s=tag)"},
		{Label: "Conf: No Accessible", Key: "confNoAccessibleConfs", Description: "Shown when no conferences are accessible to the user"},

		// Declared in the runtime config but with no call site in ViSiON/3.
		// Kept so the key is documented rather than silently dropped on save.
		{Label: "Enter Number Header", Key: "enterNumberHeader", Description: "Legacy - declared in strings.json but not currently used"},
		{Label: "Enter Number Prompt", Key: "enterNumber", Description: "Legacy - declared in strings.json but not currently used"},

		// Appended, not inserted. Number is an entry's position in this slice
		// and is shown in the list, so a sysop's note that "string 199 is
		// wrong" only keeps meaning the same string while new entries go on
		// the end.
		{Label: "New User: SysOp Page", Key: "newUserSysopPage", Description: "Paged to online SysOps when a signup completes (%s=handle, %d=node)"},
		{Label: "New User: SysOp Notice", Key: "newUserSysopNotice", Description: "Shown at login to SysOps who were offline at signup (%s=handle, %s=age, %d=node)"},
		{Label: "New User: Email Prompt", Key: "newUserEmailPrompt", Description: "Require-email fallback shown when NUEMAIL.ANS is absent, asking the caller to message the SysOp"},
		{Label: "New User: Email Subject", Key: "newUserEmailSubject", Description: "Default subject of the required new-user message (%s=handle)"},
		{Label: "New User: Email Required", Key: "newUserEmailRequired", Description: "Shown when a caller tries to skip the required message, before returning them to the editor"},
		{Label: "New User: Logging In", Key: "newUserLoggingIn", Description: "Shown after a new user who can log on finishes signup, as they are carried into a session"},
		{Label: "File: Scan Date Prompt", Key: "fileScanDatePrompt", Description: "Prompts for the file newscan cutoff (SETFILESCANDATE): a date, A=all, R=reset"},
		{Label: "Door: Connecting", Key: "doorRemoteConnecting", Description: "Shown while dialling a remote door server (%s=door name)"},
		{Label: "Door: Connect Failed", Key: "doorRemoteConnectFailed", Description: "Shown when a remote door server cannot be reached (%s=door name)"},
		{Label: "Door: Disconnected", Key: "doorRemoteDisconnected", Description: "Shown after a remote door session ends (%s=door name)"},
		{Label: "V3Net: New Area Notice", Key: "v3netNewAreaNotice", Description: "Login question when a hub adds a V3Net area; Yes subscribes (%s=network, %s=area)"},
		{Label: "V3Net: New Area Declined", Key: "v3netNewAreaDeclined", Description: "Shown after No to a new V3Net area: not asked again, how to add it later (%s=area tag)"},
		{Label: "V3Net: Key Changed", Key: "v3netKeyChangedNotice", Description: "Login warning when a V3Net hub offers a key that differs from the pinned one (%s=network, %s=coordinator or hub)"},
		{Label: "V3Net: Key Handover", Key: "v3netKeyHandoverNotice", Description: "Login notice when a V3Net pinned key moved to a new one by a signed coordinator handover (%s=network, %s=coordinator or hub)"},
		{Label: "Door Menu: Empty", Key: "doorMenuEmpty", Description: "Shown when the generated door menu has no accessible entries"},
		{Label: "Door Menu: Denied", Key: "doorMenuDenied", Description: "Shown when the generated menu or a direct category cannot be accessed"},
		{Label: "Door Menu: Other", Key: "doorMenuOther", Description: "Name of the generated menu's uncategorized group"},

		// User Konfig (K) form (V3)
		{Label: "Konfig: Title", Key: "konfigTitle", Description: "Title drawn when the menu set has no KONFIG.ANS. Plain text, no colour codes"},
		{Label: "Konfig: Title Quit Hint", Key: "konfigTitleQuit", Description: "How to leave, at the right of the title row, shown only when the menu set has no KONFIG.ANS"},
		{Label: "Konfig: Key Legend", Key: "konfigLegend", Description: "Key legend on the form's last row. Blank by default: the stock KONFIG.ANS shows how to quit. Set one if your KONFIG.ANS doesn't"},
		{Label: "Konfig: Terminal Section", Key: "konfigSectionTerminal", Description: "Section title. Plain text, no colour codes"},
		{Label: "Konfig: Messages Section", Key: "konfigSectionMessages", Description: "Section title. Plain text, no colour codes"},
		{Label: "Konfig: Personal Section", Key: "konfigSectionPersonal", Description: "Section title. Plain text, no colour codes"},
		{Label: "Konfig: Files Section", Key: "konfigSectionFiles", Description: "Section title. Plain text, no colour codes"},
		{Label: "Konfig: Appearance Section", Key: "konfigSectionAppearance", Description: "Section title. Plain text, no colour codes"},
		{Label: "Konfig: Width Label", Key: "konfigScreenWidthLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Width Help", Key: "konfigScreenWidthHelp", Description: "Help line shown while Screen Width is highlighted"},
		{Label: "Konfig: Height Label", Key: "konfigScreenHeightLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Height Help", Key: "konfigScreenHeightHelp", Description: "Help line shown while Screen Height is highlighted"},
		{Label: "Konfig: Encoding Label", Key: "konfigEncodingLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Encoding Help", Key: "konfigEncodingHelp", Description: "Help line shown while Encoding is highlighted"},
		{Label: "Konfig: Hot Keys Label", Key: "konfigHotKeysLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Hot Keys Help", Key: "konfigHotKeysHelp", Description: "Help line shown while Hot Keys is highlighted"},
		{Label: "Konfig: Header Label", Key: "konfigHeaderStyleLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Header Help", Key: "konfigHeaderStyleHelp", Description: "Help line shown while Header Style is highlighted"},
		{Label: "Konfig: Signature Label", Key: "konfigAutoSigLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Signature Help", Key: "konfigAutoSigHelp", Description: "Help line shown while Auto-Signature is highlighted"},
		{Label: "Konfig: Real Name Label", Key: "konfigRealNameLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Real Name Help", Key: "konfigRealNameHelp", Description: "Help line shown while Real Name is highlighted"},
		{Label: "Konfig: Location Label", Key: "konfigLocationLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Location Help", Key: "konfigLocationHelp", Description: "Help line shown while Location is highlighted"},
		{Label: "Konfig: User Note Label", Key: "konfigUserNoteLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: User Note Help", Key: "konfigUserNoteHelp", Description: "Help line shown while User Note is highlighted"},
		{Label: "Konfig: Password Label", Key: "konfigPasswordLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Password Help", Key: "konfigPasswordHelp", Description: "Help line shown while Password is highlighted"},
		{Label: "Konfig: Listing Label", Key: "konfigListingModeLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Listing Help", Key: "konfigListingModeHelp", Description: "Help line shown while Listing Mode is highlighted"},
		{Label: "Konfig: Columns Label", Key: "konfigFileColumnsLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Columns Help", Key: "konfigFileColumnsHelp", Description: "Help line shown while File Columns is highlighted"},
		{Label: "Konfig: Default Value", Key: "konfigDefaultFormat", Description: "Value of a setting left at the default (%s=value). Plain text, no colour codes"},
		{Label: "Konfig: Not Set", Key: "konfigNotSet", Description: "Value of an empty text setting. Plain text, no colour codes"},
		{Label: "Konfig: On", Key: "konfigOn", Description: "A switch that is on. Plain text, no colour codes"},
		{Label: "Konfig: Off", Key: "konfigOff", Description: "A switch that is off. Plain text, no colour codes"},
		{Label: "Konfig: Encoding Auto", Key: "konfigAutoFormat", Description: "Encoding left on Auto (%s=encoding in use). Plain text, no colour codes"},
		{Label: "Konfig: Lightbar", Key: "konfigLightbar", Description: "Lightbar file listing mode. Plain text, no colour codes"},
		{Label: "Konfig: Classic", Key: "konfigClassic", Description: "Classic file listing mode. Plain text, no colour codes"},
		{Label: "Konfig: Header Not Chosen", Key: "konfigNotChosen", Description: "No message header style chosen. Plain text, no colour codes"},
		{Label: "Konfig: Header Style N", Key: "konfigStyleFormat", Description: "Header style with no name in MSGHDR.BAR (%d=number). Plain text, no colour codes"},
		{Label: "Konfig: No Signature", Key: "konfigNone", Description: "No auto-signature. Plain text, no colour codes"},
		{Label: "Konfig: Sig 1 Line", Key: "konfigOneLine", Description: "A one-line auto-signature. Plain text, no colour codes"},
		{Label: "Konfig: Sig Lines", Key: "konfigLinesFormat", Description: "Auto-signature length (%d=lines). Plain text, no colour codes"},
		{Label: "Konfig: All Columns", Key: "konfigAll", Description: "Every file column shown. Plain text, no colour codes"},
		{Label: "Konfig: Columns Shown", Key: "konfigCountFormat", Description: "File columns shown (%d=shown, %d=total). Plain text, no colour codes"},
		{Label: "Konfig: Save Failed", Key: "konfigSaveError", Description: "A setting could not be saved (%s=setting)"},
		{Label: "Konfig: Saved", Key: "konfigSavedFormat", Description: "A setting was changed (%s=setting, %s=new value)"},
		{Label: "Konfig: Cleared", Key: "konfigClearedFormat", Description: "A text setting was emptied (%s=setting)"},
		{Label: "Konfig: Updated", Key: "konfigUpdatedFormat", Description: "A text setting was changed (%s=setting)"},
		{Label: "Konfig: Out Of Range", Key: "konfigRangeError", Description: "A number outside its range (%s=setting, %d=min, %d=max)"},
		{Label: "Konfig: Range Hint", Key: "konfigRangeHint", Description: "Shown beside a number being edited (%d=min, %d=max)"},
		{Label: "Konfig: Encoding Auto Set", Key: "konfigEncodingAuto", Description: "Encoding set back to Auto"},
		{Label: "Konfig: Encoding Saved", Key: "konfigEncodingSaved", Description: "Encoding forced to the one in use (%s=encoding)"},
		{Label: "Konfig: Encoding Mismatch", Key: "konfigEncodingMismatch", Description: "Encoding forced to one this terminal is not using (%s=in use, %s=saved)"},
		{Label: "Konfig: Name Required", Key: "konfigRealNameRequired", Description: "Real name left empty"},
		{Label: "Konfig: Name Too Short", Key: "konfigRealNameTooShort", Description: "Real name too short (%d=minimum)"},
		{Label: "Konfig: Name Needs Space", Key: "konfigRealNameNeedsSpace", Description: "Real name without a space"},
		{Label: "Konfig: Current Password", Key: "konfigPwCurrent", Description: "Prompt for the current password. Plain text, no colour codes"},
		{Label: "Konfig: New Password", Key: "konfigPwNew", Description: "Prompt for the new password. Plain text, no colour codes"},
		{Label: "Konfig: Confirm Password", Key: "konfigPwAgain", Description: "Prompt to repeat the new password. Plain text, no colour codes"},
		{Label: "Konfig: Wrong Password", Key: "konfigPwIncorrect", Description: "Current password did not match"},
		{Label: "Konfig: Password Short", Key: "konfigPwTooShort", Description: "New password too short (%d=minimum)"},
		{Label: "Konfig: Password Long", Key: "konfigPwTooLong", Description: "New password too long (%d=maximum bytes)"},
		{Label: "Konfig: Passwords Differ", Key: "konfigPwMismatch", Description: "The repeated password was different"},
		{Label: "Konfig: Password Failed", Key: "konfigPwFailed", Description: "The new password could not be stored"},
		{Label: "Konfig: Password Changed", Key: "konfigPwChanged", Description: "Password changed"},
		{Label: "Konfig: Sig Choice", Key: "konfigAutoSigChoice", Description: "Asked when a signature exists. E edits, D deletes, A switches asking before each post"},
		{Label: "Konfig: Sig Deleted", Key: "konfigAutoSigDeleted", Description: "Signature deleted"},
		{Label: "Konfig: Editor Failed", Key: "konfigAutoSigEditorFailed", Description: "The signature editor could not start"},
		{Label: "Konfig: Sig Unchanged", Key: "konfigAutoSigUnchanged", Description: "The editor was left without saving"},
		{Label: "Konfig: Sig Cleared", Key: "konfigAutoSigCleared", Description: "The signature was saved empty"},
		{Label: "Konfig: Sig Cut", Key: "konfigAutoSigTruncated", Description: "The signature was too long (%d=lines kept)"},
		{Label: "Konfig: Sig Updated", Key: "konfigAutoSigUpdated", Description: "Signature changed"},
		{Label: "Konfig: Columns Box Title", Key: "konfigColumnsTitle", Description: "Title of the file columns box. Plain text, no colour codes"},
		{Label: "Konfig: Columns Box Hint", Key: "konfigColumnsHint", Description: "Hint at the foot of the file columns box. Plain text, no colour codes"},
		{Label: "Konfig: Last Column", Key: "konfigColumnsKeepOne", Description: "Tried to switch off the last column"},
		{Label: "Konfig: Column Saved", Key: "konfigColumnSaved", Description: "A column was switched (%s=column, %s=On/Off)"},
		{Label: "Konfig: Name Column", Key: "konfigColumnName", Description: "File column name. Plain text, no colour codes"},
		{Label: "Konfig: Size Column", Key: "konfigColumnSize", Description: "File column name. Plain text, no colour codes"},
		{Label: "Konfig: Date Column", Key: "konfigColumnDate", Description: "File column name. Plain text, no colour codes"},
		{Label: "Konfig: Downloads Column", Key: "konfigColumnDownloads", Description: "File column name. Plain text, no colour codes"},
		{Label: "Konfig: Uploader Column", Key: "konfigColumnUploader", Description: "File column name. Plain text, no colour codes"},
		{Label: "Konfig: Descr. Column", Key: "konfigColumnDescription", Description: "File column name. Plain text, no colour codes"},

		// Chat commands, help and scrollback (V3)
		{Label: "Chat: Help", Key: "chatHelp", Description: "Command list shown by /? and /HELP, one chat line per line of text"},
		{Label: "Chat: Unknown Command", Key: "chatUnknownCommand", Description: "Shown instead of posting a line that starts with an unknown /command (%s=command)"},
		{Label: "Chat: /JOIN Usage", Key: "chatJoinUsage", Description: "Shown when /JOIN is typed without a room"},
		{Label: "Chat: /TOPIC Usage", Key: "chatTopicUsage", Description: "Shown when /TOPIC is typed without a topic"},
		{Label: "Chat: /MSG Usage", Key: "chatMsgUsage", Description: "Shown when /MSG is typed without a user and a message"},
		{Label: "Chat: Scrollback Hint", Key: "chatScrollbackHint", Description: "Replaces the command hints while the chat is paged back with PgUp"},
		{Label: "Twit: NamePrompt", Key: "twitNamePrompt", Description: "Prompt for a local handle or network name with optional address"},
		{Label: "Twit: DeletePrompt", Key: "twitDeletePrompt", Description: "Prompt for the entry number to remove"},
		{Label: "Twit: ClearConfirm", Key: "twitClearConfirm", Description: "Confirmation before removing every entry"},
		{Label: "Twit: QuickConfirm", Key: "twitQuickConfirm", Description: "Reader confirmation before adding an author (%s=author)"},
		{Label: "Twit: Added", Key: "twitAdded", Description: "Confirmation after saving an added entry"},
		{Label: "Twit: Removed", Key: "twitRemoved", Description: "Confirmation after removing one entry"},
		{Label: "Twit: Cleared", Key: "twitCleared", Description: "Confirmation after clearing the list"},
		{Label: "Twit: Self", Key: "twitSelf", Description: "Refusal when adding your own account"},
		{Label: "Twit: Exempt", Key: "twitExempt", Description: "Refusal when adding a protected local account"},
		{Label: "Twit: Full", Key: "twitFull", Description: "Refusal when the list has reached its configured limit"},
		{Label: "Twit: Duplicate", Key: "twitDuplicate", Description: "Refusal when the author is already on the list"},
		{Label: "Twit: Invalid", Key: "twitInvalid", Description: "Error for an invalid name or entry number"},
		{Label: "Twit: SaveFailed", Key: "twitSaveFailed", Description: "Error when an edit could not be saved"},
		{Label: "Twit: Anonymous", Key: "twitAnonymous", Description: "Refusal when quick-adding an anonymous author"},
		{Label: "Twit: HiddenSummary", Key: "twitHiddenSummary", Description: "Shown after a newscan that hid messages (%d=count)"},
		{Label: "Twit: Empty", Key: "twitEmpty", Description: "Shown in place of the list when it has no entries"},
		{Label: "Twit: Disabled", Key: "twitDisabled", Description: "Shown when the sysop has turned Twit Lists off"},

		{Label: "Twit: Label", Key: "konfigTwitListLabel", Description: "User configuration field label"},
		{Label: "Twit: Help", Key: "konfigTwitListHelp", Description: "User configuration field help"},

		{Label: "Konfig: QWK Devices", Key: "konfigQwkDevicesLabel", Description: "User configuration field label"},
		{Label: "Konfig: QWK Devices Help", Key: "konfigQwkDevicesHelp", Description: "User configuration field help"},
		{Label: "QWK Devices: Title", Key: "qwkDevicesTitle", Description: "Heading of the paired device screen"},
		{Label: "QWK Devices: Header", Key: "qwkDevicesHeader", Description: "Column heading above the device list"},
		{Label: "QWK Devices: Empty", Key: "qwkDevicesEmpty", Description: "Shown in place of the list when nothing is paired"},
		{Label: "QWK Devices: Never", Key: "qwkDevicesNever", Description: "Last Used value for a device that has never logged in"},
		{Label: "QWK Devices: Prompt", Key: "qwkDevicesPrompt", Description: "Prompt under the device list"},
		{Label: "QWK Devices: Removed", Key: "qwkDevicesRemoved", Description: "Confirmation after unpairing a device"},
		{Label: "QWK Devices: Invalid", Key: "qwkDevicesInvalid", Description: "Shown when the number entered matches no device"},
		{Label: "QWK Devices: Save Failed", Key: "qwkDevicesSaveFailed", Description: "Error when the unpairing could not be saved"},
		{Label: "QWK Devices: Disabled", Key: "qwkDevicesDisabled", Description: "Shown when the screen is opened on a board without the QWK API"},

		// Auto-Signature: ask before each post (#697)
		{Label: "Msg: Add Signature?", Key: "msgAutoSigPrompt", Description: "Yes/No asked after saving a message when the caller wants to be asked before their Auto-Signature is added"},
		{Label: "Konfig: Sig Ask On", Key: "konfigAutoSigAskOn", Description: "Asking before each post was switched on"},
		{Label: "Konfig: Sig Ask Off", Key: "konfigAutoSigAskOff", Description: "Asking before each post was switched off"},
		{Label: "Konfig: Sig Ask Mark", Key: "konfigAutoSigAskSuffix", Description: "Added after the signature length when asking is on. Plain text, no colour codes"},

		// SysOp chat: summon and return notices (#725)
		{Label: "SysOp Chat: Summon", Key: "sysopChatSummon", Description: "Centered on a cleared screen before chat opens (empty to skip)"},
		{Label: "SysOp Chat: Return", Key: "sysopChatReturn", Description: "Centered when the SysOp ends chat (empty to skip)"},
		{Label: "SysOp Chat: Caller Left", Key: "sysopChatCallerLeft", Description: "Centered when the caller ends chat with Esc Esc (empty to skip)"},

		// Login: password tries used up (#726)
		{Label: "Exec: Login Tries Used", Key: "execLoginTooManyTries", Description: "Shown before disconnecting after too many wrong passwords, when NICETRY.ANS is missing"},

		// Message reader: the thread pane
		{Label: "Msg: Thread Pane Title", Key: "msgThreadPaneTitle", Description: "Label on the reader's docked thread pane"},

		// Message list: threaded mode
		{Label: "MsgList: Threaded Title", Key: "msgListThreadedTitle", Description: "Title of the list in threaded mode (%s=area, or conference > area)"},
		{Label: "MsgList: Thread Column", Key: "msgListThreadColumn", Description: "Heading of the tree column in threaded mode"},
		{Label: "MsgList: Help Threaded", Key: "msgListHelpThreaded", Description: "Help line in threaded mode (%s/%s=up/down arrows)"},
		{Label: "MsgList: Help Flat", Key: "msgListHelpFlat", Description: "Help line in flat mode (%s/%s=up/down arrows)"},
		{Label: "MsgList: Deleted Row", Key: "msgListDeletedPlaceholder", Description: "Row for a deleted message a reply hangs from (%d=message number)"},

		// User Konfig: the reader's thread pane
		{Label: "Konfig: Thread View Label", Key: "konfigThreadViewLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Thread View Help", Key: "konfigThreadViewHelp", Description: "Help line shown while Thread View is highlighted"},

		// User Konfig and the message editor: autocorrect
		{Label: "Konfig: Autocorrect Label", Key: "konfigAutocorrectLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Autocorrect Help", Key: "konfigAutocorrectHelp", Description: "Help line shown while Autocorrect is highlighted"},
		{Label: "Editor: Autocorrect Fixed", Key: "editorAutocorrectFixed", Description: "Prompt-row notice after a fix (%s=word as typed, %s=the fix)"},
		{Label: "Editor: Autocorrect Kept", Key: "editorAutocorrectKept", Description: "Prompt-row notice when Backspace undoes a fix (%s=the word kept)"},
		{Label: "Editor: Autocorrect On", Key: "editorAutocorrectOn", Description: "Prompt-row notice when Ctrl-O turns autocorrect on"},
		{Label: "Editor: Autocorrect Off", Key: "editorAutocorrectOff", Description: "Prompt-row notice when Ctrl-O turns autocorrect off"},

		// Toasts
		{Label: "Toast: Overlay Format", Key: "toastOverlayFormat", Description: "Frames a toast drawn over a screen, kept to one row (%s=the toast)"},
		{Label: "Toast: Logon", Key: "toastLogon", Description: "Shown to other callers when someone logs on (%s=handle, %d=node)"},
		{Label: "Toast: Logoff", Key: "toastLogoff", Description: "Shown to other callers when someone logs off (%s=handle, %d=node)"},

		// Pipes in names. New entries go last: an entry's number is its position.
		{Label: "New User: Name Has Pipe", Key: "newUserRealNamePipe", Description: "Shown when a real name contains a | character"},
		{Label: "New User: Handle Has Pipe", Key: "newUserHandlePipe", Description: "Shown when a handle contains a | character"},
		{Label: "Konfig: Name Has Pipe", Key: "konfigRealNamePipe", Description: "Real name containing a | character"},

		// Message search (SEARCHMSGS)
		{Label: "Msg Search: Prompt", Key: "msgSearchPrompt", Description: "Prompt for the message search query"},
		{Label: "Msg Search: Invalid", Key: "msgSearchInvalid", Description: "Shown when the query can't be parsed (%s=reason)"},
		{Label: "Msg Search: No Areas", Key: "msgSearchNoAreas", Description: "Shown when the caller can read no area in the search's scope"},
		{Label: "Msg Search: Searching", Key: "msgSearchSearching", Description: "Shown while the search runs"},
		{Label: "Msg Search: No Matches", Key: "msgSearchNoMatches", Description: "Shown when no message matches"},
		{Label: "Msg Search: Stopped", Key: "msgSearchStopped", Description: "Shown when the caller stops a search before anything matched"},
		{Label: "Msg Search: Results Header", Key: "msgSearchHeader", Description: "Header above the results (%s=query, %d=matches)"},
		{Label: "Msg Search: Partial", Key: "msgSearchPartial", Description: "Shown under the header when the search hit its limit of 500 matches (%d=matches)"},
		{Label: "Msg Search: Columns", Key: "msgSearchColumns", Description: "Column titles above the results"},
		{Label: "Msg Search: Page Prompt", Key: "msgSearchPagePrompt", Description: "Prompt under each page of results (%d=page, %d=pages)"},
		{Label: "Msg Search: Gone", Key: "msgSearchGone", Description: "Shown when a result can no longer be opened (deleted, or access changed)"},
		{Label: "Msg Search: Stopped Early", Key: "msgSearchStoppedPartial", Description: "Shown under the header when the caller stopped the search (%d=matches)"},

		// The sysop's ACS tester in the user editor (#608)
		{Label: "ACS Test: Title", Key: "acsTestTitle", Description: "Heading of the sysop's ACS tester in the user editor; the user's handle follows"},
		{Label: "ACS Test: Menu", Key: "acsTestMenu", Description: "Choices under the tester's result"},
		{Label: "ACS Test: Expression", Key: "acsTestExprPrompt", Description: "Prompt for the expression to test"},
		{Label: "ACS Test: Session?", Key: "acsTestSessionPrompt", Description: "Yes/No: test with a made-up session instead of none"},
		{Label: "ACS Test: Local?", Key: "acsTestLocalPrompt", Description: "Yes/No: whether the made-up call is local"},
		{Label: "ACS Test: Terminal?", Key: "acsTestTerminalPrompt", Description: "Yes/No: whether the made-up call has a terminal"},
		{Label: "ACS Test: Minutes In", Key: "acsTestElapsedPrompt", Description: "Prompt for how long the made-up call has run"},
		{Label: "ACS Test: Chat Credit", Key: "acsTestCreditPrompt", Description: "Prompt for the chat time credited back to the made-up call"},
		{Label: "ACS Test: Time", Key: "acsTestTimePrompt", Description: "Prompt for the time the clock terms read"},
		{Label: "ACS Test: Bad Number", Key: "acsTestBadNumber", Description: "Shown when a minutes answer is not a whole number"},
		{Label: "ACS Test: Bad Time", Key: "acsTestBadTime", Description: "Shown when the time can't be read"},
		{Label: "ACS Test: Denied", Key: "acsTestDenied", Description: "Shown in the user editor when someone below sysOpLevel asks for the tester"},

		{Label: "Konfig: V3Net Sharing", Key: "konfigV3NetSharingLabel", Description: "User configuration field label"},
		{Label: "Konfig: V3Net Sharing Help", Key: "konfigV3NetSharingHelp", Description: "User configuration field help"},

		// The shared More prompt (#424)
		{Label: "More: Prompt", Key: "morePrompt", Description: "Pause after each screen of a long listing: Y/Enter/Space one more screen, C the rest, N/Q stop"},
		{Label: "Konfig: More Prompts Label", Key: "konfigMorePromptsLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: More Prompts Help", Key: "konfigMorePromptsHelp", Description: "Help line shown while More Prompts is highlighted"},

		// V3Net Central activity alerts (#978)
		{Label: "Alert: Network Logon", Key: "centralAlertLogon", Description: "Toast: a caller elsewhere logged on (%s=handle, %s=board, %s=network); blank = none"},
		{Label: "Alert: Network Logoff", Key: "centralAlertLogoff", Description: "Toast: a caller elsewhere logged off (%s=handle, %s=board, %s=network); blank = none"},
		{Label: "Alert: Network Chat", Key: "centralAlertChatJoin", Description: "Toast: a caller elsewhere joined net chat (%s=handle, %s=board, %s=room, %s=network)"},
		{Label: "Alert: Network Post", Key: "centralAlertPost", Description: "Toast: a caller elsewhere posted (%s=handle, %s=board, %s=area, %s=network); blank = none"},
		{Label: "Toast: Post", Key: "toastPost", Description: "Shown to other callers here when someone posts (%s=poster, %s=area); blank = none"},

		// The caller's own menu prompt (#425)
		{Label: "Konfig: Menu Prompt Label", Key: "konfigCustomPromptLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Menu Prompt Help", Key: "konfigCustomPromptHelp", Description: "Help line shown while Menu Prompt is highlighted. Write || for a pipe that should show"},
		{Label: "Konfig: Prompt Preview", Key: "konfigCustomPromptPreview", Description: "Shown before the prompt being typed, on the help row"},

		// The caller colour slots (#426)
		{Label: "Konfig: Colours Label", Key: "konfigColorsLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Colours Help", Key: "konfigColorsHelp", Description: "Help line shown while Colours is highlighted"},
		{Label: "Konfig: Colours Default", Key: "konfigColorsDefault", Description: "Colours value when the caller has set none. Plain text"},
		{Label: "Konfig: Theme Label", Key: "konfigThemeLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Theme Help", Key: "konfigThemeHelp", Description: "Help line shown while Theme is highlighted"},
		{Label: "Konfig: Themes Box Title", Key: "konfigThemeTitle", Description: "Title of the themes box. Plain text, no colour codes"},
		{Label: "Konfig: Themes Box Hint", Key: "konfigThemeHint", Description: "Hint at the foot of the themes box. Plain text, no colour codes"},
		{Label: "Konfig: Board's Theme Tag", Key: "konfigThemeBoardTag", Description: "Shown beside the board's own theme, the default, in the themes box. Plain text"},
		{Label: "Konfig: Only One Theme", Key: "konfigThemeOnlyOne", Description: "Shown when Theme is chosen and the board has only one theme (%s=its name)"},
		{Label: "Konfig: Colours Custom", Key: "konfigColorsCustom", Description: "Colours value when the caller has set some. Plain text"},
		{Label: "Konfig: Colours Box Title", Key: "konfigColorsTitle", Description: "Title of the colours box. Plain text, no colour codes"},
		{Label: "Konfig: Colours Box Hint", Key: "konfigColorsHint", Description: "Hint at the foot of the colours box. Plain text, no colour codes"},
		{Label: "Konfig: Colour Slot Names", Key: "konfigColorSlotNames", Description: "The seven slots |C1-|C7, comma-separated in order: prompt, input, text, stat, text2, stat2, bar. Plain text"},
		{Label: "Konfig: Colours Sample", Key: "konfigColorsSample", Description: "Text each slot is drawn in, as a sample. Plain text"},
		{Label: "Konfig: Colours No Background", Key: "konfigColorsNoBG", Description: "The background choice for none. Plain text; 4 characters fit"},
		{Label: "Konfig: Colour Saved", Key: "konfigColorSaved", Description: "A slot's colour was saved (%s=slot name)"},
		{Label: "Konfig: Colour Reset", Key: "konfigColorReset", Description: "A slot went back to the default (%s=slot name)"},

		// The ACS tester's made-up call, for the session terms (#1075)
		{Label: "ACS Test: Node", Key: "acsTestNodePrompt", Description: "Prompt for the made-up call's node, for NODE"},
		{Label: "ACS Test: Connection", Key: "acsTestConnPrompt", Description: "Prompt for how the made-up call connected (ssh, telnet, local or web), for CONN"},
		{Label: "ACS Test: Encoding", Key: "acsTestEncPrompt", Description: "Prompt for the made-up call's encoding (utf8 or cp437), for ENC"},
		{Label: "ACS Test: Width", Key: "acsTestWidthPrompt", Description: "Prompt for the width the made-up call's menus render at, for WIDTH"},
		{Label: "ACS Test: Address", Key: "acsTestAddrPrompt", Description: "Prompt for a remote made-up call's IP address, for IP"},
		{Label: "ACS Test: Bad Value", Key: "acsTestBadValue", Description: "Shown when a node, connection, encoding, width or address answer can't be used"},

		// The Top Ten screen, RUN:TOPTEN (#956)
		{Label: "Top Ten: Posters", Key: "topTenPosts", Description: "Title of RUN:TOPTEN posts (@TITLE@ in the TOPTEN templates). Plain text"},
		{Label: "Top Ten: Callers", Key: "topTenCalls", Description: "Title of RUN:TOPTEN calls (@TITLE@ in the TOPTEN templates). Plain text"},
		{Label: "Top Ten: Uploaders", Key: "topTenUploads", Description: "Title of RUN:TOPTEN uploads, by files uploaded (@TITLE@). Plain text"},
		{Label: "Top Ten: Downloaders", Key: "topTenDownloads", Description: "Title of RUN:TOPTEN downloads, by files downloaded (@TITLE@). Plain text"},
		{Label: "Top Ten: Upload Size", Key: "topTenUploaded", Description: "Title of RUN:TOPTEN uploaded, by bytes uploaded (@TITLE@). Plain text"},
		{Label: "Top Ten: Download Size", Key: "topTenDownloaded", Description: "Title of RUN:TOPTEN downloaded, by bytes downloaded (@TITLE@). Plain text"},
		{Label: "Top Ten: Nobody Yet", Key: "topTenNobody", Description: "Shown when no user has any of what the Top Ten list counts"},

		// The announcement toasts a caller sees (#1081)
		{Label: "Konfig: Announcements Label", Key: "konfigToastsLabel", Description: "Setting name in the form. Plain text, no colour codes; 15 characters fit"},
		{Label: "Konfig: Announcements Help", Key: "konfigToastsHelp", Description: "Help line shown while Announcements is highlighted"},
		{Label: "Konfig: Announcements Box Title", Key: "konfigToastsTitle", Description: "Title of the announcements box. Plain text, no colour codes"},
		{Label: "Konfig: Announcements Box Hint", Key: "konfigToastsHint", Description: "Hint at the foot of the announcements box. Plain text, no colour codes"},
		{Label: "Konfig: Announcements: Logons", Key: "konfigToastsLogons", Description: "Switch for logon announcements. Plain text; 14 characters fit"},
		{Label: "Konfig: Announcements: Logoffs", Key: "konfigToastsLogoffs", Description: "Switch for logoff announcements. Plain text; 14 characters fit"},
		{Label: "Konfig: Announcements: Posts", Key: "konfigToastsPosts", Description: "Switch for post announcements. Plain text; 14 characters fit"},

		// Generated door statistics menus
		{Label: "Door Menu: Most Played", Key: "doorMenuMostPlayed", Description: "Heading of the most launched doors (DOORMENU:@MOSTPLAYED)"},
		{Label: "Door Menu: Recent", Key: "doorMenuRecent", Description: "Heading of the doors launched last on the board (DOORMENU:@RECENT)"},
		{Label: "Door Menu: My Recent", Key: "doorMenuMyRecent", Description: "Heading of the doors the caller launched last (DOORMENU:@MYRECENT)"},
		{Label: "Door Menu: Longest", Key: "doorMenuLongest", Description: "Heading of the doors with the most play time (DOORMENU:@LONGEST)"},
		{Label: "Door Menu: No Stats", Key: "doorMenuNoStats", Description: "Shown when a statistics door menu has nothing to list"},
		{Label: "Door Menu: Never Played", Key: "doorMenuNeverPlayed", Description: "Last played (^LP) for a door nobody has launched"},

		// Generated door search
		{Label: "Door Menu: Search", Key: "doorMenuSearch", Description: "Heading for door search results"},
		{Label: "Door Menu: Search Prompt", Key: "doorMenuSearchPrompt", Description: "Prompt for a door search term"},
		{Label: "Door Menu: No Matches", Key: "doorMenuNoMatches", Description: "Shown when no accessible door matches a search"},

		// The Nodelist Browser, RUN:NODELIST (#579)
		{Label: "Nodelist: Title", Key: "nodelistTitle", Description: "Title of the Nodelist Browser's network list (@TITLE@ in the NODELIST templates). Plain text"},
		{Label: "Nodelist: None", Key: "nodelistNone", Description: "Shown when no network has a compiled nodelist"},
		{Label: "Nodelist: List Keys", Key: "nodelistHelp", Description: "Bottom row of the browser's lists. |15 and |08 follow the theme's hotkey and hint colours"},
		{Label: "Nodelist: System Keys", Key: "nodelistNodeHelp", Description: "Bottom row while one system is shown. |15 and |08 follow the theme's hotkey and hint colours"},
		{Label: "Nodelist: More Below", Key: "nodelistMore", Description: "@MORE@ at the top of a system's page while there is more of it below. Plain text"},
		{Label: "Nodelist: Search Prompt", Key: "nodelistSearchPrompt", Description: "Prompt for the browser's search"},
		{Label: "Nodelist: No Match", Key: "nodelistNoMatch", Description: "Shown on the bottom row when a search finds nothing (%s=what was typed)"},
		{Label: "Nodelist: Results Title", Key: "nodelistResults", Description: "Title of a search's results (%s=what was typed). Plain text"},
		{Label: "Nodelist: Points Note", Key: "nodelistPoints", Description: "Last line of a system's details"},
	}
}
