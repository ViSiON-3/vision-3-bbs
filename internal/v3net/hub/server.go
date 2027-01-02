package hub

import (
	"net/http"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// Mux returns the HTTP handler for the hub. Used by the standalone hub binary
// and integration tests.
func (h *Hub) Mux() http.Handler {
	return h.newMux()
}

// newMux creates the HTTP router for the hub.
func (h *Hub) newMux() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimRight(r.URL.Path, "/")

		// Public discovery and bootstrap (subscribe verifies its own signature).
		switch {
		case path == "/v3net/v1/networks" && r.Method == http.MethodGet:
			h.handleNetworks(w, r)
			return
		case path == "/v3net/v1/subscribe" && r.Method == http.MethodPost:
			h.signResponses(http.HandlerFunc(h.handleSubscribe)).ServeHTTP(w, r)
			return
		case strings.HasPrefix(path, "/v3net/") && strings.HasSuffix(path, "/info") && r.Method == http.MethodGet:
			h.handleNetworkInfo(w, r)
			return
		case strings.HasPrefix(path, "/v3net/") && strings.HasSuffix(path, "/nal") && r.Method == http.MethodGet:
			h.handleGetNAL(w, r)
			return
		}

		// All other /v3net/v1/{network}/* routes require auth, and their
		// responses, refusals included, are signed with the hub key.
		network := extractNetwork(r.URL.Path)
		if network == "" {
			http.NotFound(w, r)
			return
		}

		h.signResponses(h.authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case (path == "/v3net/v1/"+network+"/bre" || path == "/v3net/v1/"+network+"/globalwar" || path == "/v3net/v1/"+network+"/falconseye" || path == "/v3net/v1/"+network+"/ironox" || path == "/v3net/v1/"+network+"/interlord") && r.Method == http.MethodPost:
				h.handleBRE(w, r, network, path)
			case path == "/v3net/v1/"+network+"/chat/report" && r.Method == http.MethodPost:
				h.handleChatReport(w, r, network)
			case path == "/v3net/v1/"+network+"/chat/reports" && r.Method == http.MethodGet:
				h.handleChatReports(w, r, network, "")
			case strings.HasPrefix(path, "/v3net/v1/"+network+"/chat/reports/") && strings.HasSuffix(path, "/close") && r.Method == http.MethodPost:
				h.handleChatReports(w, r, network, strings.TrimPrefix(path, "/v3net/v1/"+network+"/chat/reports/"))
			case path == "/v3net/v1/"+network+"/chat/moderate" && r.Method == http.MethodPost:
				h.handleChatModerate(w, r, network)
			case path == "/v3net/v1/"+network+"/chat/sanctions" && r.Method == http.MethodGet:
				h.handleChatSanctions(w, network)
				// Core endpoints.
			case strings.HasSuffix(path, "/messages") && r.Method == http.MethodGet:
				h.handleGetMessages(w, r)
			case strings.HasSuffix(path, "/messages") && r.Method == http.MethodPost:
				h.handlePostMessage(w, r)
			case strings.HasSuffix(path, "/events") && r.Method == http.MethodGet:
				h.handleEvents(w, r)
			case strings.HasPrefix(path, "/v3net/v1/") && strings.HasSuffix(path, "/chat/rooms") && r.Method == http.MethodGet:
				h.handleChatRooms(w, r, network)
			case strings.HasPrefix(path, "/v3net/v1/") && strings.Contains(path, "/chat/rooms/") && strings.HasSuffix(path, "/history") && r.Method == http.MethodGet:
				h.handleChatHistory(w, r, network)
			case strings.HasSuffix(path, "/chat/rooms/join") && r.Method == http.MethodPost:
				h.handleChatJoin(w, r, network)
			case strings.HasSuffix(path, "/chat/rooms/leave") && r.Method == http.MethodPost:
				h.handleChatLeave(w, r, network)
			case strings.HasSuffix(path, "/chat/rooms/post") && r.Method == http.MethodPost:
				h.handleChatPost(w, r, network)
			case strings.HasSuffix(path, "/chat/rooms/private") && r.Method == http.MethodPost:
				h.handleChatPrivate(w, r, network)
			case strings.HasSuffix(path, "/chat/rooms/topic") && r.Method == http.MethodPost:
				h.handleChatTopic(w, r, network)
			case strings.HasSuffix(path, "/presence") && r.Method == http.MethodPost:
				h.handlePresence(w, r)

			// V3Net Central: the board directory.
			case strings.HasSuffix(path, "/central/listing") && r.Method == http.MethodPut:
				h.handlePutCentralListing(w, r, network)
			case strings.HasSuffix(path, "/central/listing") && r.Method == http.MethodDelete:
				h.handleDeleteCentralListing(w, r, network)
			case strings.HasSuffix(path, "/central/listings") && r.Method == http.MethodGet:
				h.handleGetCentralDirectory(w, r, network)

			// V3Net Central: the coordinator's board roster.
			case strings.HasSuffix(path, "/central/roster") && r.Method == http.MethodPost:
				h.handlePostCentralRoster(w, r, network)
			case strings.HasSuffix(path, "/central/roster") && r.Method == http.MethodGet:
				h.handleGetCentralRoster(w, r, network)

			// V3Net Central: activity alerts.
			case strings.HasSuffix(path, "/central/alerts") && r.Method == http.MethodPost:
				h.handlePostCentralAlert(w, r, network)

			// V3Net Central: Who's Online and Last Callers.
			case strings.HasSuffix(path, "/central/"+protocol.CentralKindPresence) || strings.HasSuffix(path, "/central/"+protocol.CentralKindLastCallers):
				kind := path[strings.LastIndex(path, "/")+1:]
				switch r.Method {
				case http.MethodPut:
					h.handlePutCentralActivity(w, r, network, kind)
				case http.MethodDelete:
					h.handleDeleteCentralActivity(w, r, network, kind)
				case http.MethodGet:
					h.handleGetCentralActivity(w, r, network, kind)
				default:
					jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
				}

			// NAL endpoint (POST requires coordinator auth).
			case strings.HasSuffix(path, "/nal") && r.Method == http.MethodPost:
				h.handlePostNAL(w, r)
			// Coordinator handover (any subscriber; the statement is signed).
			case strings.HasSuffix(path, "/nal/handover") && r.Method == http.MethodPost:
				h.handlePostHandover(w, r)
			// Recorded signers, for v3net-handover (any subscriber).
			case strings.HasSuffix(path, "/nal/signers") && r.Method == http.MethodGet:
				h.handleGetSigners(w, r)

			// Area proposals.
			case strings.HasSuffix(path, "/areas/propose") && r.Method == http.MethodPost:
				h.handlePropose(w, r)
			case strings.HasSuffix(path, "/areas/proposals") && r.Method == http.MethodGet:
				h.handleListProposals(w, r)
			case matchProposalActionPath(path, "approve") && r.Method == http.MethodPost:
				h.handleApproveProposal(w, r)
			case matchProposalActionPath(path, "reject") && r.Method == http.MethodPost:
				h.handleRejectProposal(w, r)

			// Area access management.
			case h.matchAreaAccessPath(path, "/access") && r.Method == http.MethodGet:
				h.handleGetAccess(w, r)
			case h.matchAreaAccessPath(path, "/access/mode") && r.Method == http.MethodPost:
				h.handleSetAccessMode(w, r)
			case h.matchAreaAccessPath(path, "/access/requests") && r.Method == http.MethodGet:
				h.handleListAccessRequests(w, r)
			case h.matchAreaAccessPath(path, "/access/approve") && r.Method == http.MethodPost:
				h.handleApproveAccess(w, r)
			case h.matchAreaAccessPath(path, "/access/deny") && r.Method == http.MethodPost:
				h.handleDenyAccess(w, r)
			case h.matchAreaAccessPath(path, "/access/remove") && r.Method == http.MethodPost:
				h.handleRemoveFromDenyList(w, r)

			// Area manager reassignment (coordinator only).
			case h.matchAreaAccessPath(path, "/manager") && r.Method == http.MethodPost:
				h.handleSetAreaManager(w, r)

			// Node management (hub operator only).
			case strings.HasSuffix(path, "/nodes") && r.Method == http.MethodGet:
				h.handleListNodes(w, r)
			case r.Method == http.MethodPost && isNodeAction(path):
				id, action, _ := matchNodeActionPath(path)
				h.handleNodeAction(w, r, id, action)

			default:
				http.NotFound(w, r)
			}
		}))).ServeHTTP(w, r)
	})
}

// matchAreaAccessPath checks if a path matches /v3net/v1/{network}/areas/{tag}/{suffix}.
// Requires the path segments to be exactly: v3net/v1/{network}/areas/{tag}/{suffix-segments...}
func (h *Hub) matchAreaAccessPath(path, suffix string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	// v3net/v1/{network}/areas/{tag}/access[/sub]
	if len(parts) < 6 || parts[3] != "areas" {
		return false
	}
	// Reconstruct the tail after the tag (parts[5:])
	tail := "/" + strings.Join(parts[5:], "/")
	return tail == suffix
}

// matchProposalActionPath checks if a path matches /v3net/v1/{network}/areas/proposals/{id}/{action}.
func matchProposalActionPath(path, action string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	// v3net/v1/{network}/areas/proposals/{id}/{action}
	if len(parts) != 7 {
		return false
	}
	return parts[3] == "areas" && parts[4] == "proposals" && parts[6] == action
}

// isNodeAction reports whether the path is a nodes admin action route.
func isNodeAction(path string) bool {
	_, _, ok := matchNodeActionPath(path)
	return ok
}
