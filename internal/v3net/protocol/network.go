package protocol

// ChatHistoryPolicy describes a hub with subscriber-only room reads.
// Days applies to room and private messages. Only room lines are replayed.
type ChatHistoryPolicy struct {
	Days      int `json:"days"`
	JoinLines int `json:"join_lines"`
	MaxLines  int `json:"max_lines"`
}

// NetworkInfo is the full metadata returned by GET /v3net/v1/{network}/info.
type NetworkInfo struct {
	ChatHistory  *ChatHistoryPolicy `json:"chat_history,omitempty"`
	Name         string             `json:"name"`
	Description  string             `json:"description"`
	HubNodeID    string             `json:"hub_node_id"`
	HubPubKeyB64 string             `json:"hub_pubkey_b64,omitempty"`
	LeafCount    int                `json:"leaf_count"`
	MessageCount int64              `json:"message_count"`
	Policy       NetworkPolicy      `json:"policy"`
	// Features names the optional features this hub serves on the network,
	// such as FeatureCentralDirectory. A hub from before the field sends
	// none, and a leaf then offers none of them.
	Features []string `json:"features,omitempty"`
}

// NetworkPolicy defines hub-enforced limits for a network.
type NetworkPolicy struct {
	MaxBodyBytes    int  `json:"max_body_bytes"`
	PollIntervalMin int  `json:"poll_interval_min"`
	RequireTearline bool `json:"require_tearline"`
}

// NetworkSummary is the short descriptor returned by GET /v3net/v1/networks.
type NetworkSummary struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	HubNodeID    string `json:"hub_node_id"`
	MessageCount int64  `json:"message_count"`
	CreatedAt    string `json:"created_at"`
}

// RegistryEntry is a network entry from the central V3Net registry.
type RegistryEntry struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	HubURL      string `json:"hub_url"`
	HubNodeID   string `json:"hub_node_id"`
	// HubPubKeyB64 is the hub's ed25519 public key (standard base64), when
	// the registry publishes it. A leaf joining from the registry pins it
	// instead of trusting the key the hub serves on first contact.
	HubPubKeyB64 string `json:"hub_pubkey_b64,omitempty"`
	// CoordPubKeyB64 is the network coordinator's ed25519 public key
	// (standard base64), when the registry publishes it. A leaf joining from
	// the registry pins it and rejects NALs signed by any other key.
	CoordPubKeyB64 string `json:"coordinator_pubkey_b64,omitempty"`
}

// Registry is the top-level structure of the V3Net registry JSON.
type Registry struct {
	V3NetRegistry string          `json:"v3net_registry"`
	Updated       string          `json:"updated"`
	Networks      []RegistryEntry `json:"networks"`
}

// SubscribeRequest is the body of POST /v3net/v1/subscribe.
type SubscribeRequest struct {
	Network   string   `json:"network"`
	NodeID    string   `json:"node_id"`
	PubKeyB64 string   `json:"pubkey_b64"`
	BBSName   string   `json:"bbs_name"`
	BBSHost   string   `json:"bbs_host"`
	AreaTags  []string `json:"area_tags,omitempty"`
	// Software is what the node says it runs (see SoftwareReport). A hub
	// records it only from a signed request; a request without one, from an
	// older leaf or the config editor, leaves the hub's record unchanged.
	Software *SoftwareReport `json:"software,omitempty"`
}

// SubscribeResponse is the response to a subscribe request.
type SubscribeResponse struct {
	ChatHistory *ChatHistoryPolicy `json:"chat_history,omitempty"`
	OK          bool               `json:"ok"`
	Status      string             `json:"status"`
}

// ChatRequest is the body of POST /v3net/v1/{network}/chat.
type ChatRequest struct {
	From string `json:"from"`
	Text string `json:"text"`
}

// PresenceRequest is the body of POST /v3net/v1/{network}/presence.
type PresenceRequest struct {
	Type   string `json:"type"` // "logon" or "logoff"
	Handle string `json:"handle"`
}

// MessageResponse is the response to a successful message POST.
type MessageResponse struct {
	OK      bool   `json:"ok"`
	MsgUUID string `json:"msg_uuid"`
}

// AreaProposal represents a proposed area awaiting coordinator approval.
type AreaProposal struct {
	ID          string `json:"id"`
	Tag         string `json:"tag"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Language    string `json:"language"`
	AccessMode  string `json:"access_mode"`
	AllowANSI   bool   `json:"allow_ansi"`
	FromNode    string `json:"from_node"`
	FromBBS     string `json:"from_bbs"`
	ProposedAt  string `json:"proposed_at"`
	Status      string `json:"status"`
}

// ProposalResponse holds the hub's response to an area proposal.
type ProposalResponse struct {
	OK         bool   `json:"ok"`
	ProposalID string `json:"proposal_id"`
	Status     string `json:"status"`
	Error      string `json:"error"`
}

// AreaProposalRequest is the body of POST /areas/propose.
type AreaProposalRequest struct {
	Tag         string `json:"tag"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Language    string `json:"language"`
	AccessMode  string `json:"access_mode"`
	AllowANSI   bool   `json:"allow_ansi"`
}

// ProposalApproveRequest is the optional body for approve with overrides.
type ProposalApproveRequest struct {
	AccessMode    string `json:"access_mode,omitempty"`
	ManagerNodeID string `json:"manager_node_id,omitempty"`
}

// AreaManagerRequest is the body of POST /areas/{tag}/manager. The hub looks
// up the new manager's public key from its own subscriber registry.
type AreaManagerRequest struct {
	ManagerNodeID string `json:"manager_node_id"`
}

// ProposalRejectRequest is the optional body for reject.
type ProposalRejectRequest struct {
	Reason string `json:"reason"`
}

// AccessRequest represents a pending area subscription request.
type AccessRequest struct {
	NodeID      string `json:"node_id"`
	BBSName     string `json:"bbs_name"`
	BBSHost     string `json:"bbs_host"`
	RequestedAt string `json:"requested_at"`
}

// AreaAccessConfig is the access configuration for an area.
type AreaAccessConfig struct {
	Mode      string   `json:"mode"`
	AllowList []string `json:"allow_list"`
	DenyList  []string `json:"deny_list"`
}

// AccessModeRequest is the body of POST /areas/{tag}/access/mode.
type AccessModeRequest struct {
	Mode string `json:"mode"`
}

// NodeIDsRequest is the body for approve/deny/remove endpoints.
type NodeIDsRequest struct {
	NodeIDs []string `json:"node_ids"`
	Reason  string   `json:"reason,omitempty"`
}

// AreaSubscriptionStatus is a per-area status in the subscribe response.
type AreaSubscriptionStatus struct {
	Tag    string `json:"tag"`
	Status string `json:"status"`
}

// SubscribeWithAreasResponse is the response when area_tags are provided.
// Status is the network-level subscription status (e.g. "active", "pending").
// Areas contains per-area subscription statuses; may be empty if no areas were processed.
type SubscribeWithAreasResponse struct {
	ChatHistory *ChatHistoryPolicy       `json:"chat_history,omitempty"`
	OK          bool                     `json:"ok"`
	Status      string                   `json:"status"`
	Areas       []AreaSubscriptionStatus `json:"areas,omitempty"`
}

// NodeInfo describes a subscriber node registration on a hub. Served by
// the hub-operator nodes admin endpoints. A hub from before software
// reports sends none of the fields from Software on, which read as a node
// that has not reported.
type NodeInfo struct {
	NodeID    string `json:"node_id"`
	BBSName   string `json:"bbs_name"`
	BBSHost   string `json:"bbs_host"`
	Status    string `json:"status"` // "active" | "pending" | "banned"
	CreatedAt string `json:"created_at"`
	// Software is the node's latest software report, nil if it has sent
	// none (an older leaf) or its last one was not valid. It is
	// self-reported, not proof of what the node runs.
	Software *SoftwareReport `json:"software,omitempty"`
	// SoftwareReportedAt is when the hub recorded that report, or the
	// invalid one that cleared it, RFC 3339 UTC; empty if the node has never
	// reported.
	SoftwareReportedAt string `json:"software_reported_at,omitempty"`
	// Online is whether the node has an event stream open on the network
	// now. A node that is offline may have changed its software since it
	// last reported.
	Online bool `json:"online"`
	// Features is AssessFeatures for the node on this hub.
	Features []FeatureSupport `json:"features,omitempty"`
}
