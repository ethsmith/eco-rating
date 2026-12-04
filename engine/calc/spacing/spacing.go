// Package spacing is the spacing family (row.Spacing): how a player spaces with teammates near
// the enemy, how often they take their trade opportunities, and how fast they trade. It is a tier
// 2 calculator: it reads the round's lurker from positioning's results in out.
//
// Distances are straight lines between players' positions, in all three axes, as positioning
// measures them. The thresholds come from S21 Challenger regulation (100 maps): a death with a
// teammate within 500 units was traded 30-50% of the time, falling to about 10% by 1,000 units.
//
// Spacing is sampled at positioning's samples (every 4 s) rather than at deaths: a player's ~120
// deaths a season left the share of deaths near a teammate mostly noise (a season reliability of
// 0.02), while their ~1,400 samples near an enemy measure it at 0.36. Samples near an enemy are
// the ones that matter for trading; spacing during setups and rotations is mostly the team's plan.
package spacing

import (
	"math"

	"github.com/ethsmith/eco-rating/engine/fact"
	"github.com/ethsmith/eco-rating/engine/round"
	"github.com/ethsmith/eco-rating/engine/row"
)

const (
	// closeUnits is close enough for a teammate to trade: the spacing stat's threshold.
	closeUnits = 500
	// contactUnits is near an enemy: a sample with an enemy this close counts for spacing, and a
	// teammate's death is the player's trade opportunity if they were this close to the killer.
	contactUnits = 1500
)

// Calc writes each player's row.Spacing.
func Calc(r *round.Round, out *row.Round) {
	trades(r, out)
	samples(r, out)
}

// chance is a trade opportunity: a teammate's death while the player was near the killer.
type chance struct {
	trader uint64
	death  round.Death
}

// trades writes the trade opportunities and the time to trade.
//
// Opportunities: at an enemy kill (D67) of a round member before the round was decided, each human
// teammate alive just after it and within contactUnits of the killer has one. The trade is the
// deriver's (D22): a kill of the killer within the 5 s window, each death traded once. The
// opportunity is taken if the player made that trade and missed if nobody did; if another teammate
// traded first, it was never the player's to take and doesn't count. Distance to the killer, not
// to the victim, is what decides whether the player could trade: it measured more consistently
// per player (0.22 against 0.13 for 1,200 units from the victim).
//
// Time to trade: every death the player traded, at any distance and even after the round was
// decided (the deriver's trades), with the seconds from the death to the player's trade kill.
func trades(r *round.Round, out *row.Round) {
	var chances []chance
	tradedBy := map[round.Death]uint64{} // each traded death's trader
	for _, e := range r.Events[:r.Commit] {
		f, ok := e.Fact.(fact.Kill)
		if !ok || e.Dropped || !e.Expected || !e.Enemy {
			continue
		}
		killer := out.Players[f.Killer.Steam64]
		for _, a := range e.Avenged {
			tradedBy[a] = f.Killer.Steam64
			if !f.Killer.IsBot && killer != nil {
				killer.TradesTimed++
				killer.TradeSecondsSum += float64(f.Tick-a.Tick) / fact.TickRate
			}
		}
		if e.Before.Phase == round.Decided {
			continue
		}
		v := f.Victim
		death := round.Death{Steam: v.Steam64, Tick: f.Tick}
		for _, m := range e.Alive {
			if m.Side != v.Side || m.IsBot || out.Players[m.Steam64] == nil {
				continue
			}
			if distance(f.Killer.Pos, m.Pos) < contactUnits {
				chances = append(chances, chance{m.Steam64, death})
			}
		}
	}
	for _, c := range chances {
		by, traded := tradedBy[c.death]
		if traded && by != c.trader {
			continue
		}
		p := out.Players[c.trader]
		p.TradeChances++
		if traded {
			p.TradeChancesTaken++
		}
	}
}

// samples writes the spacing samples. At each positioning sample after the round's first 18 s
// (positioning's start, past the spawn) and before the round was decided, each living human with a
// row, except the round's lurker (alone by design), counts if a living enemy is within
// contactUnits and a living teammate (bots included) exists; it is close if the nearest teammate
// is within closeUnits. Being close is never penalised.
func samples(r *round.Round, out *row.Round) {
	for _, e := range r.Events[:r.Commit] {
		f, ok := e.Fact.(fact.Frame)
		if !ok || e.Dropped || e.Sample == nil || e.After.Phase == round.Decided ||
			f.Tick <= 18*fact.TickRate+r.StartTick {
			continue
		}
		var alive []fact.Player
		for _, side := range []fact.Side{fact.SideT, fact.SideCT} {
			for _, p := range e.Roster.Members(*e.Sample, side) {
				if p.Alive && out.Players[p.Steam64] != nil {
					alive = append(alive, p)
				}
			}
		}
		for _, p := range alive {
			pr := out.Players[p.Steam64]
			if p.IsBot || pr.LurkRounds == 1 {
				continue
			}
			mate, enemy := math.Inf(1), math.Inf(1)
			for _, q := range alive {
				if round.Actor(&q) == round.Actor(&p) {
					continue
				}
				if d := distance(p.Pos, q.Pos); q.Side == p.Side {
					mate = min(mate, d)
				} else {
					enemy = min(enemy, d)
				}
			}
			if math.IsInf(mate, 1) || enemy >= contactUnits {
				continue
			}
			pr.SpacingSamples++
			if mate < closeUnits {
				pr.SpacingClose++
			}
		}
	}
}

func distance(a, b [3]float64) float64 {
	x, y, z := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return math.Sqrt(x*x + y*y + z*z)
}
