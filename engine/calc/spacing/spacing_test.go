package spacing

import (
	"math"
	"testing"

	"github.com/ethsmith/eco-rating/engine/fact"
	"github.com/ethsmith/eco-rating/engine/match"
	"github.com/ethsmith/eco-rating/engine/round"
	"github.com/ethsmith/eco-rating/engine/row"
)

func at(id uint64, side fact.Side, x float64) fact.Player {
	return fact.Player{Steam64: id, Side: side, Alive: true, Pos: [3]float64{x, 0, 0}}
}

// kill is an enemy kill of victim by killer, with alive the members alive after it.
func kill(tick int, killer, victim fact.Player, alive []fact.Player, avenged ...round.Death) round.Event {
	return round.Event{
		Event:   match.Event{Fact: fact.Kill{Snapshot: fact.Snapshot{Tick: tick}, Killer: &killer, Victim: &victim}, Live: true},
		Context: round.Context{Expected: true, Victim: true, Killer: true, Enemy: true, Alive: alive, Avenged: avenged},
	}
}

// frame is a positioning sample of ps.
func frame(tick int, ps ...fact.Player) round.Event {
	var ro match.Roster
	for i, p := range ps {
		if p.Side == fact.SideT {
			ro.T = append(ro.T, i)
		} else {
			ro.CT = append(ro.CT, i)
		}
	}
	return round.Event{Event: match.Event{Fact: fact.Frame{Tick: tick}, Live: true,
		Sample: &fact.Snapshot{Tick: tick, Players: ps}, Roster: ro}}
}

func rows(ids ...uint64) *row.Round {
	out := &row.Round{Players: map[uint64]*row.Player{}}
	for _, id := range ids {
		out.Players[id] = &row.Player{}
	}
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestTradeChances(t *testing.T) {
	// CT 8 at x=100 kills T 1 at 0. T 2 (200 from the killer) and T 3 (1,200) have opportunities;
	// T 4 (1,550) doesn't. T 2 trades it.
	t1, t2, t3, t4 := at(1, fact.SideT, 0), at(2, fact.SideT, 300), at(3, fact.SideT, 1300), at(4, fact.SideT, -1450)
	ct8, ct9 := at(8, fact.SideCT, 100), at(9, fact.SideCT, 1200)
	r := &round.Round{Events: []round.Event{
		kill(100, ct8, t1, []fact.Player{t2, t3, t4, ct8, ct9}),
		kill(150, t2, ct8, []fact.Player{t2, t3, t4, ct9}, round.Death{Steam: 1, Tick: 100}),
		// CT 9 at 1,200 kills T 2: T 3 is 100 from it, T 4 2,650. Nobody trades.
		kill(200, ct9, t2, []fact.Player{t3, t4, ct9}),
	}, Commit: 3}
	out := rows(1, 2, 3, 4, 8, 9)
	Calc(r, out)
	if p := out.Players[2].Spacing; p.TradeChances != 1 || p.TradeChancesTaken != 1 {
		t.Errorf("player 2 traded T 1: %+v", p)
	}
	// T 3's opportunity on T 1 went to T 2's trade and doesn't count; the one on T 2 was missed.
	if p := out.Players[3].Spacing; p.TradeChances != 1 || p.TradeChancesTaken != 0 {
		t.Errorf("player 3: %+v", p)
	}
	if p := out.Players[4].Spacing; p.TradeChances != 0 {
		t.Errorf("player 4 was far from both killers: %+v", p)
	}
	// 50 ticks from the death to T 2's trade kill.
	if p := out.Players[2].Spacing; p.TradesTimed != 1 || !near(p.TradeSecondsSum, 50.0/fact.TickRate) {
		t.Errorf("player 2 time to trade: %+v", p)
	}
	if p := out.Players[3].Spacing; p.TradesTimed != 0 {
		t.Errorf("player 3 made no trade: %+v", p)
	}
}

func TestTradeChanceSkips(t *testing.T) {
	t1, t2 := at(1, fact.SideT, 0), at(2, fact.SideT, 100)
	ct := at(9, fact.SideCT, 50)
	decided := kill(10, ct, t1, []fact.Player{t2, ct})
	decided.Before.Phase = round.Decided
	teamKill := kill(10, t2, t1, []fact.Player{t2, ct})
	teamKill.Enemy = false
	dropped := kill(10, ct, t1, []fact.Player{t2, ct})
	dropped.Dropped = true
	for name, e := range map[string]round.Event{"after the round was decided": decided, "a team kill": teamKill, "dropped": dropped} {
		out := rows(1, 2, 9)
		Calc(&round.Round{Events: []round.Event{e}, Commit: 1}, out)
		if p := out.Players[2].Spacing; p != (row.Spacing{}) {
			t.Errorf("%s: %+v", name, p)
		}
	}
	out := rows(1, 2, 9)
	Calc(&round.Round{Events: []round.Event{kill(10, ct, t1, []fact.Player{t2, ct})}, Commit: 0}, out)
	if p := out.Players[2].Spacing; p != (row.Spacing{}) {
		t.Errorf("after the commit: %+v", p)
	}

	// A bot's death still gives a human teammate an opportunity; a bot gets none.
	bot := fact.Player{Steam64: 0, IsBot: true, UserID: 7, Side: fact.SideT, Alive: true}
	out = rows(0, 2, 9)
	Calc(&round.Round{Events: []round.Event{kill(10, ct, bot, []fact.Player{t2, ct})}, Commit: 1}, out)
	if p := out.Players[2].Spacing; p.TradeChances != 1 {
		t.Errorf("a bot died near player 2: %+v", p)
	}
	out = rows(0, 1, 9)
	Calc(&round.Round{Events: []round.Event{kill(10, ct, t1, []fact.Player{bot, ct})}, Commit: 1}, out)
	if p := out.Players[0].Spacing; p != (row.Spacing{}) {
		t.Errorf("bot row: %+v", p)
	}
}

func TestTradeAfterDecided(t *testing.T) {
	// A trade still counts when the trading kill comes after the round was decided (the deriver's
	// trades don't stop there), for both the opportunity and the time to trade.
	t1, t2 := at(1, fact.SideT, 0), at(2, fact.SideT, 300)
	ct := at(9, fact.SideCT, 50)
	trade := kill(100+fact.TickRate, t2, ct, []fact.Player{t2}, round.Death{Steam: 1, Tick: 100})
	trade.Before.Phase = round.Decided
	out := rows(1, 2, 9)
	Calc(&round.Round{Events: []round.Event{kill(100, ct, t1, []fact.Player{t2, ct}), trade}, Commit: 2}, out)
	if p := out.Players[2].Spacing; p.TradeChances != 1 || p.TradeChancesTaken != 1 || p.TradesTimed != 1 || !near(p.TradeSecondsSum, 1) {
		t.Errorf("player 2: %+v", p)
	}
}

func TestSamples(t *testing.T) {
	late := 19 * fact.TickRate // past the first 18 s
	// CT 9 at 1,000. T 1 at 0: T 2 at 400 is close (the dead T 4 at 10 doesn't count), CT 9 is
	// near. T 2: T 1 at 400, CT 9 at 600. T 5 at -700: T 1 at 700, not close; CT 9 at 1,700, not
	// near, so no sample. T 3 at 5,000: no enemy near.
	t1, t2, t3, t5 := at(1, fact.SideT, 0), at(2, fact.SideT, 400), at(3, fact.SideT, 5000), at(5, fact.SideT, -700)
	ct := at(9, fact.SideCT, 1000)
	dead := at(4, fact.SideT, 10)
	dead.Alive = false
	early := frame(10*fact.TickRate, t1, t2, ct)
	decided := frame(late+1, t1, t2, ct)
	decided.After.Phase = round.Decided
	r := &round.Round{Events: []round.Event{early, frame(late, t1, t2, t3, dead, t5, ct), decided}, Commit: 3}
	out := rows(1, 2, 3, 4, 5, 9)
	Calc(r, out)
	for id, w := range map[uint64][2]int{1: {1, 1}, 2: {1, 1}, 3: {0, 0}, 5: {0, 0}, 9: {0, 0}} {
		if p := out.Players[id].Spacing; p.SpacingSamples != w[0] || p.SpacingClose != w[1] {
			t.Errorf("player %d: %d samples, %d close; want %v", id, p.SpacingSamples, p.SpacingClose, w)
		}
	}

	// Near an enemy without a close teammate: a sample, not close.
	far := at(2, fact.SideT, -800)
	out = rows(1, 2, 9)
	Calc(&round.Round{Events: []round.Event{frame(late, t1, far, ct)}, Commit: 1}, out)
	if p := out.Players[1].Spacing; p.SpacingSamples != 1 || p.SpacingClose != 0 {
		t.Errorf("teammate 800 away: %+v", p)
	}

	lurk := rows(1, 2, 3, 4, 5, 9)
	lurk.Players[1].LurkRounds = 1
	Calc(r, lurk)
	if p := lurk.Players[1].Spacing; p.SpacingSamples != 0 {
		t.Errorf("the lurker: %+v", p)
	}
}
