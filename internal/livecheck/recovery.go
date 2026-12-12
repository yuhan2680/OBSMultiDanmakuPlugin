package livecheck

// Recovery counts only a single disrupted output while the two peers
// continued writing both tracks throughout the observation. LastWindowMS
// includes sample boundaries and confirmation, not just network downtime.
type Recovery struct {
	Automatic    int   `json:"automatic"`
	Reconfigured int   `json:"reconfigured"`
	LastWindowMS int64 `json:"lastWindowMs"`
}

type recoveryTrial struct {
	channel             string
	sinceMS             int64
	retry, reconfigured bool
}

type trackProgress struct {
	steady, retry, reconfigured bool
}

// A new trial requires a positive interval on all three outputs. A peer
// interruption, even between samples, or a sampling gap invalidates it.
// A single silent sample without a retry or publisher change cannot pass.
func (c *Tracker) recordRecovery(progress [len(platforms)]trackProgress, previousMS int64, continuous bool) {
	if !continuous {
		c.trial = recoveryTrial{}
		return
	}
	var disturbed string
	for i, p := range progress {
		if p.steady {
			continue
		}
		id := platforms[i]
		if disturbed != "" || c.trial.channel != "" && c.trial.channel != id {
			c.trial = recoveryTrial{}
			return
		}
		disturbed = id
		if c.trial.channel == "" {
			if c.r.AV.CurrentMS <= 0 {
				return
			}
			c.trial = recoveryTrial{channel: id, sinceMS: previousMS}
		}
		c.trial.retry = c.trial.retry || p.retry
		c.trial.reconfigured = c.trial.reconfigured || p.reconfigured
	}
	if disturbed != "" || c.trial.channel == "" {
		return
	}

	// All channels have now advanced both audio and video across a full
	// interval after the interruption. A replacement takes precedence
	// over retries on the earlier connection.
	done := c.trial
	c.trial = recoveryTrial{}
	if !done.retry && !done.reconfigured {
		return
	}
	ch := c.r.Channels[done.channel]
	if done.reconfigured {
		ch.Recovery.Reconfigured++
	} else {
		ch.Recovery.Automatic++
	}
	ch.Recovery.LastWindowMS = c.r.ElapsedMS - done.sinceMS
	c.r.Channels[done.channel] = ch
}
