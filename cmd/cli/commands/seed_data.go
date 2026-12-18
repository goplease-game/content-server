package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/goplease-game/content-server/cli"
	"github.com/goplease-game/content-server/test/seed"
)

var (
	errInvalidDataName = errors.New("invalid seed data")
)

var seedAvailableData = []string{
	"all", "users", "matches", "endless", "feedback", "posts",
}

// NewSeedDataCmd returns a CLI command to seed the database with test data.
func NewSeedDataCmd() cli.Command {
	return cli.Command{
		Name:  "seed_data",
		Alias: "sd",
		Help: []string{
			"Seeds DB with test data",
			"data: Data to seed",
			"Options: " + strings.Join(seedAvailableData, ", "),
			"count: Amount of data to seed",
		},
		Handler: &seedDataCmd{},
	}
}

type seedDataCmd struct {
	Data  *string `arg:"data" default:"all"`
	Count *int    `arg:"count" default:"100"`
}

func (cmd *seedDataCmd) Handle(ctx context.Context) (err error) {
	s := seed.New(db())

	if cmd.Data == nil {
		cmd.Data = new("all")
	}

	switch *cmd.Data {
	case "all":
		err = s.All(ctx, *cmd.Count)
	case "users":
		err = s.Users(ctx, *cmd.Count)
	case "matches":
		err = s.Matches(ctx, *cmd.Count)
	case "endless":
		err = s.EndlessRuns(ctx, *cmd.Count)
	case "feedback":
		err = s.Feedback(ctx, *cmd.Count)
	case "posts":
		err = s.Posts(ctx, *cmd.Count)
	default:
		err = errInvalidDataName
	}
	if err != nil {
		return err
	}

	fmt.Println("Done!")
	return nil
}
