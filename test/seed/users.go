//nolint:mnd
package seed

import (
	"context"
	"fmt"
	"time"

	fake "github.com/brianvoe/gofakeit/v7"
	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/test/factory"
	"github.com/goplease-game/content-server/test/factory/random"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/sync/errgroup"
)

// Users seeds the database with `count` random users.
//
// It generates unique usernames and emails, assigns randomized timestamps
// (created/updated/deleted), and inserts users concurrently using the factory.
func (s *Seed) Users(ctx context.Context, count int) (err error) {
	if count < 1 {
		return fmt.Errorf("seed users: %w", ErrInvalidCount)
	}

	uniqueUsername := func(from string) (string, error) {
		return factory.LookupUnique(ctx, s.db, "users", "username", from, func(s string) string {
			return s + "." + random.String(5)
		})
	}

	uniqueEmail := func(from string) (string, error) {
		return factory.LookupUnique(ctx, s.db, "users", "email", from, func(s string) string {
			return random.String(5) + "." + s
		})
	}

	var eg errgroup.Group

	for range count {
		eg.Go(func() error {
			createdAt := fake.DateRange(time.Now().AddDate(0, -12, 0), time.Now())
			// nil or after createdAt
			updatedAt := random.NilOrValue(fake.DateRange(createdAt.AddDate(0, -12, -25), createdAt), 75)
			// nil or after createdAt
			deletedAt := random.NilOrValue(fake.DateRange(createdAt.AddDate(0, -12, -25), createdAt), 75)

			u := ds.User{
				Username:       fake.Username(),
				Email:          fake.Email(),
				EmailConfirmed: random.Bool(),
				CreatedAt:      createdAt,
				UpdatedAt:      updatedAt,
				DeletedAt:      deletedAt,
			}

			// err is local: the goroutines must not share the function's
			// named result, or one of them can see another's error.
			var err error

		createUser:
			_, err = s.factory.CreateUser(u)
			if column, ok := app.IsUniqueViolation(err); ok {
				switch column {
				case "username":
					u.Username, err = uniqueUsername(u.Username)
					if err != nil {
						return err
					}
				case "email":
					u.Email, err = uniqueEmail(u.Email)
					if err != nil {
						return err
					}
				default:
					return fmt.Errorf("%w: column: %q", app.ErrUniqueViolation, column)
				}

				goto createUser
			}

			return err
		})
	}

	err = eg.Wait()
	if err != nil {
		return
	}

	return s.ensureTestUser(ctx)
}

// ensureTestUser makes sure there is a user "test" with password "test",
// so we can easily do manual tests. If it already exists (the seed ran
// before), it is restored to a usable state; otherwise a random user is
// turned into it.
func (s *Seed) ensureTestUser(ctx context.Context) error {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte("test"), bcrypt.MinCost)
	if err != nil {
		return err
	}

	const setSQL = `SET username='test', email='test', email_confirmed=true, deleted_at=NULL, password=$1`

	tag, err := s.db.Exec(ctx, `UPDATE users `+setSQL+` WHERE username='test' OR email='test'`, string(passwordHash))
	if err != nil {
		return fmt.Errorf("restore test user: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}

	_, err = s.db.Exec(ctx, `UPDATE users `+setSQL+` WHERE id=(SELECT id FROM users ORDER BY RANDOM() LIMIT 1)`, string(passwordHash))
	if err != nil {
		return fmt.Errorf("create test user: %w", err)
	}

	return nil
}
