package file

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// MaxBatchFiles is how many files a caller can mark for download at once.
const MaxBatchFiles = 50

// FileArea defines a logical grouping or directory for files.
type FileArea struct {
	ID           int    `json:"id"`
	Tag          string `json:"tag"`  // e.g., "UTILS", "TEXTS" (Unique, uppercase)
	Name         string `json:"name"` // e.g., "Utility Programs"
	Description  string `json:"description"`
	Path         string `json:"path"`                    // Server filesystem path (relative to a base path, e.g., "utils")
	ACSList      string `json:"acs_list"`                // ACS to list files in this area
	ACSUpload    string `json:"acs_upload"`              // ACS to upload to this area
	ACSDownload  string `json:"acs_download"`            // ACS to download from this area
	ConferenceID int    `json:"conference_id,omitempty"` // Conference this area belongs to (0=ungrouped)

	// Network and FileEcho link the area to an FTN file echo: files arriving
	// by TIC for that echo from one of the network's links land here. Both
	// empty means a local area. Network is a network name in ftn.json.
	Network  string `json:"network,omitempty"`
	FileEcho string `json:"file_echo,omitempty"` // e.g. "TQW_LINUXFILES"

	// Sponsor is the handle of the caller who looks after the area's files
	// (files.manage there), for show. SponsorID, the account's ID, decides
	// who that is: 0 means not yet bound (see BindSponsors), NoSponsorID
	// that Sponsor named no account then. Anything that sets Sponsor sets
	// SponsorID, or clears it to 0 to have it bound.
	Sponsor   string `json:"sponsor,omitempty"`
	SponsorID int    `json:"sponsor_id,omitempty"`
}

// NoSponsorID is FileArea.SponsorID when Sponsor named no account as the
// areas were loaded. Nobody is that area's sponsor until it is set again.
const NoSponsorID = -1

// KeepsSponsorBinding reports whether setting a's sponsor to name leaves its
// account binding as it is: the same name, already bound to an account. As
// for a message area, Enter on the field can't hand the area to someone who
// has since taken the sponsor's old handle, and a binding to nobody isn't
// kept, so entering the name again binds it once the account exists.
func (a FileArea) KeepsSponsorBinding(name string) bool {
	return a.SponsorID > 0 && strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(a.Sponsor))
}

// SponsoredBy reports whether the account with ID id is a's sponsor.
func (a FileArea) SponsoredBy(id int) bool {
	return id > 0 && a.Sponsor != "" && a.SponsorID == id
}

// IsFileEcho reports whether the area is fed by an FTN file echo.
func (a FileArea) IsFileEcho() bool {
	return a.Network != "" && a.FileEcho != ""
}

// FileRecord holds metadata about a specific file within a FileArea.
type FileRecord struct {
	ID          uuid.UUID `json:"id"`          // Unique ID for the record
	AreaID      int       `json:"area_id"`     // Link to FileArea.ID
	Filename    string    `json:"filename"`    // Actual filename on disk (basename)
	Description string    `json:"description"` // User-provided description
	Size        int64     `json:"size"`        // File size in bytes
	UploadedAt  time.Time `json:"uploaded_at"`
	UploadedBy  string    `json:"uploaded_by"` // User Handle
	// UploadedByID is the uploading account's ID, which decides who owns
	// the record; UploadedBy is only its name for display (#1020). 0 means
	// not yet bound (a record from before IDs, bound once at startup);
	// NoUploaderID means no local account uploaded it (TIC, an import).
	UploadedByID  int  `json:"uploaded_by_id,omitempty"`
	DownloadCount int  `json:"download_count"`
	Reviewed      bool `json:"reviewed,omitempty"`
	// CRC32 is the file's CRC-32 as 8 uppercase hex digits, recorded for
	// files that arrived by TIC, whose control file carries it. Empty for
	// other files.
	CRC32 string `json:"crc32,omitempty"`
	// TODO: Add []string Tags for keyword tagging later if needed
}

// NoUploaderID is FileRecord.UploadedByID for a file no local account
// uploaded: it came by TIC or an import, or its uploader's handle matched no
// account when old records were bound. Nobody owns such a record.
const NoUploaderID = -1

// UploadedByAccount reports whether the account with ID id uploaded r, and
// so owns it.
func (r FileRecord) UploadedByAccount(id int) bool {
	return id > 0 && r.UploadedByID == id
}
