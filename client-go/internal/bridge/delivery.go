package bridge

import (
	"sort"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
)

// Called with deliveryMu held. The WAV is the game's ready notification and
// must come last: a load-on-demand slot can only be consumed once per UI load.
func (c *Client) deliverTerminal(key string, reply protocol.Reply) {
	if err := c.Publisher.Publish(key, reply); err != nil {
		return
	}
	if err := c.Publisher.Signal("sig", reply.ID, true); err != nil {
		return
	}
	_ = c.State.DropPendingReply(key, reply.ID)
}

func (c *Client) retryTerminalReplies() {
	c.deliveryMu.Lock()
	defer c.deliveryMu.Unlock()
	pending := c.State.UndeliveredReplies()
	if len(pending) == 0 {
		return
	}
	// A previous attempt may have failed to persist the dedup marker itself.
	if err := c.State.Save(); err != nil {
		return
	}
	keys := make([]string, 0, len(pending))
	for k := range pending {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return pending[keys[i]].ID < pending[keys[j]].ID
	})
	for _, key := range keys {
		c.deliverTerminal(key, pending[key])
	}
}
