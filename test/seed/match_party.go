package seed

import (
	"math/rand/v2"

	"github.com/goplease-game/content-server/test/factory/random"
	game "github.com/goplease-game/game-server"
	"github.com/goplease-game/game-server/ability"
	gsds "github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/party"
)

// randomPartySnapshot is the default party with random abilities that fit
// each unit, as a game server snapshots it. The loser's units all died;
// at least one of the winner's survived.
func randomPartySnapshot(won bool) *party.MatchSnapshot {
	p := party.Default()
	for i := range p.Units {
		u := &p.Units[i]
		actives, passives := fittingAbilities(u)
		rand.Shuffle(len(actives), func(a, b int) { actives[a], actives[b] = actives[b], actives[a] })

		u.Abilities = map[party.Slot]ability.ID{}
		for j, slot := range []party.Slot{party.Active1, party.Active2, party.Active3} {
			if j < len(actives) {
				u.Abilities[slot] = actives[j]
			}
		}
		if len(passives) > 0 {
			u.Abilities[party.Passive] = random.Element(passives)
		}
	}

	snap := game.NewMatchSnapshot(game.StartingUnits(gsds.NewID(), p))
	for i := range snap.Units {
		snap.Units[i].Survived = won && random.Bool()
	}
	if won {
		snap.Units[random.Int(0, len(snap.Units)-1)].Survived = true
	}

	return snap
}

// fittingAbilities returns the active and passive abilities u can take.
func fittingAbilities(u *party.Unit) (actives, passives []ability.ID) {
	for _, ab := range ability.All() {
		req := ab.Requirement()
		if req != ability.AttackAny && string(req) != string(u.AttackType) {
			continue
		}
		switch ab.Kind() {
		case ability.KindActive:
			actives = append(actives, ab.ID)
		case ability.KindPassive:
			passives = append(passives, ab.ID)
		case ability.KindBasic:
		}
	}

	return actives, passives
}
