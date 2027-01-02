package leaf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/ViSiON-3/vision-3-bbs/internal/v3net/protocol"
)

// ErrBREQueueFull indicates that the signed hub declined a packet for lack of queue capacity.
var ErrBREQueueFull = errors.New("hub: BRE queue full")

// ExchangeBRE sends one signed queue operation and requires a pinned hub.
func (l *Leaf) ExchangeBRE(ctx context.Context, req protocol.BRERequest) (protocol.BREResponse, error) {
	return l.exchangeGame(ctx, req, "bre")
}

// ExchangeInterLORD uses the pinned hub's separate Inter-LORD queue.
func (l *Leaf) ExchangeInterLORD(ctx context.Context, req protocol.BRERequest) (protocol.BREResponse, error) {
	return l.exchangeGame(ctx, req, "interlord")
}

func (l *Leaf) exchangeGame(ctx context.Context, req protocol.BRERequest, game string) (protocol.BREResponse, error) {
	var reply protocol.BREResponse
	if _, ok := l.pinnedHubPubKey(); !ok {
		return reply, fmt.Errorf("BRE requires a valid pinned hub key")
	}
	data, err := json.Marshal(req)
	if err != nil {
		return reply, err
	}
	body, err := l.signedCall(ctx, http.MethodPost, "/v3net/v1/"+l.cfg.Network+"/"+game, data)
	if err != nil {
		return reply, err
	}
	err = json.Unmarshal(body, &reply)
	return reply, err
}

// BREParticipants lists potential league members using the operator-only nodes API.
func (l *Leaf) BREParticipants(ctx context.Context) ([]protocol.NodeInfo, error) {
	if _, ok := l.pinnedHubPubKey(); !ok {
		return nil, fmt.Errorf("BRE requires a valid pinned hub key")
	}
	data, err := l.signedCall(ctx, http.MethodGet, "/v3net/v1/"+l.cfg.Network+"/nodes", nil)
	if err != nil {
		return nil, err
	}
	var nodes []protocol.NodeInfo
	err = json.Unmarshal(data, &nodes)
	return nodes, err
}

// ExchangeGlobalWar uses the pinned hub's Global War queue.
func (l *Leaf) ExchangeGlobalWar(ctx context.Context, req protocol.BRERequest) (protocol.BREResponse, error) {
	return l.exchangeGame(ctx, req, "globalwar")
}

// ExchangeFalconsEye uses the pinned hub's Falcon's Eye queue.
func (l *Leaf) ExchangeFalconsEye(ctx context.Context, req protocol.BRERequest) (protocol.BREResponse, error) {
	return l.exchangeGame(ctx, req, "falconseye")
}

// ExchangeIronOx uses the pinned hub's Iron Ox queue.
func (l *Leaf) ExchangeIronOx(ctx context.Context, req protocol.BRERequest) (protocol.BREResponse, error) {
	return l.exchangeGame(ctx, req, "ironox")
}
