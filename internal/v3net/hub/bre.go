package hub

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// Keep receipts for the season even after releasing the payload. A sender
// retrying after a lost HTTP response must not requeue an imported file.
const breSchema = `CREATE TABLE IF NOT EXISTS bre_queue (
 seq INTEGER PRIMARY KEY, network TEXT, league INTEGER, season INTEGER,
 src TEXT, dst TEXT, id TEXT, name TEXT, data BLOB,
 UNIQUE(network,league,season,src,dst,id));
 CREATE INDEX IF NOT EXISTS bre_pending ON bre_queue(network,league,season,dst,seq) WHERE data IS NOT NULL;`

func (h *Hub) handleBRE(w http.ResponseWriter, r *http.Request, network, path string) {
	lord := strings.HasSuffix(path, "/interlord")
	ox := strings.HasSuffix(path, "/ironox")
	gw := strings.HasSuffix(path, "/globalwar")
	fe := strings.HasSuffix(path, "/falconseye")
	file := "bre.json"
	if gw {
		file = "globalwar.json"
	}
	if fe {
		file = "falconseye.json"
	}
	if ox {
		file = "ironox.json"
	}
	if lord {
		file = "interlord.json"
	}
	raw, err := os.ReadFile(filepath.Join(h.cfg.DataDir, file))
	var g protocol.BRELeague
	node := r.Header.Get(headerNodeID)
	if err != nil || json.Unmarshal(raw, &g) != nil || g.GlobalWar != gw || g.FalconsEye != fe || g.IronOx != ox || g.Network != network || g.Board(node) == 0 || lord != (g.InterLORD != nil) {
		jsonError(w, "BRE disabled or not a league member", 403)
		return
	}
	// BRE league numbers are strictly positive. Reserve negative keys for
	// Inter-LORD so both games can use the same network and season.
	queue := g.League
	if gw {
		queue += 3000
	}
	if fe {
		queue += 2000
	}
	if ox {
		queue += 1000
	}
	if lord {
		if g.InterLORD.Validate() != nil || len(g.Boards) != len(g.InterLORD.Addresses) || g.InterLORD.Addresses[g.Board(node)] == "" {
			jsonError(w, "invalid Inter-LORD roster", 403)
			return
		}
		queue = -queue
	}
	var q protocol.BRERequest
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		jsonError(w, "invalid BRE request", 400)
		return
	}
	if q.Action == "roster" {
		writeJSON(w, 200, protocol.BREResponse{Roster: &g})
		return
	}
	if q.League != g.League || q.Season != g.Season {
		jsonError(w, "invalid BRE request or season", 400)
		return
	}
	ctx := r.Context()
	if _, err = h.db.ExecContext(ctx, breSchema); err != nil {
		jsonError(w, "BRE storage unavailable", 500)
		return
	}
	var res protocol.BREResponse
	switch q.Action {
	case "send":
		if q.Packet == nil {
			jsonError(w, "missing BRE packet", 400)
			return
		}
		p := *q.Packet
		from, to, e := p.Route(g)
		dst := g.Boards[to]
		if e != nil || g.Boards[from] != node || h.subscribers.GetPubKey(dst, network) == nil {
			jsonError(w, "invalid BRE delivery", 403)
			return
		}
		res.ID = p.ID()
		// Bound the season ledger as well as outstanding bytes, per sender.
		var id string
		err = h.db.QueryRowContext(ctx, `INSERT INTO bre_queue(network,league,season,src,dst,id,name,data)
 SELECT ?1,?2,?3,?4,?5,?6,?7,?8 WHERE
 (SELECT count(*) FROM bre_queue WHERE network=?1 AND league=?2 AND season=?3 AND src=?4)<100000
 AND (SELECT count(*) FROM bre_queue WHERE network=?1 AND league=?2 AND season=?3 AND src=?4 AND data IS NOT NULL)<512
 ON CONFLICT DO NOTHING RETURNING id`, network, queue, g.Season, node, dst, res.ID, p.Name, p.Data).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			err = h.db.QueryRowContext(ctx, `SELECT id FROM bre_queue WHERE network=? AND league=? AND season=? AND src=? AND dst=? AND id=?`, network, queue, g.Season, node, dst, res.ID).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				jsonError(w, "BRE queue full", 429)
				return
			}
		}
	case "poll":
		var p protocol.BREPacket
		var src string
		err = h.db.QueryRowContext(ctx, `SELECT src,id,name,data FROM bre_queue WHERE network=? AND league=? AND season=? AND dst=? AND data IS NOT NULL ORDER BY seq LIMIT 1`, network, queue, g.Season, node).Scan(&src, &res.ID, &p.Name, &p.Data)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		} else if err == nil {
			from, to, e := p.Route(g)
			if e != nil || g.Boards[from] != src || g.Boards[to] != node || h.subscribers.GetPubKey(src, network) == nil {
				jsonError(w, "BRE roster changed; inspect queue", 409)
				return
			}
			res.Packet = &p
		}
	case "ack":
		err = h.db.QueryRowContext(ctx, `UPDATE bre_queue SET data=NULL WHERE network=? AND league=? AND season=? AND dst=? AND id=? RETURNING id`, network, queue, g.Season, node, q.Receipt).Scan(&res.ID)
		if errors.Is(err, sql.ErrNoRows) {
			jsonError(w, "unknown BRE receipt", 404)
			return
		}
	default:
		jsonError(w, "unknown BRE operation", 400)
		return
	}
	if err != nil {
		jsonError(w, "BRE queue operation failed", 500)
		return
	}
	writeJSON(w, 200, res)
}
