package commands

import (
	"context"
	"fmt"

	"github.com/goplease-game/content-server/cli"
)

// NewSyncAbilitiesCmd returns a CLI command that mirrors the game server's
// abilities and default party into the database. The server does the same
// on every start.
func NewSyncAbilitiesCmd() cli.Command {
	return cli.Command{
		Name:  "sync_abilities",
		Alias: "sa",
		Help: []string{
			"Mirrors the game server's abilities into the DB and rechecks every stored party,",
			"then updates the default party. The server also runs it on start.",
		},
		Handler: syncAbilitiesCmd{},
	}
}

type syncAbilitiesCmd struct{}

func (syncAbilitiesCmd) Handle(ctx context.Context) error {
	s := services()

	err := s.SyncAbilities(ctx)
	if err != nil {
		return err
	}

	err = s.SyncDefaultParty(ctx)
	if err != nil {
		return err
	}

	fmt.Println("Done!")
	return nil
}
