package factories

import (
	"go.laravel.com/factory"

	"app/models"
)

var User = factory.New(func(fake *factory.Faker) models.User {
	return models.User{
		GitHubID: int64(fake.Unique().Number(1, 1_000_000_000)),
		Login:    fake.Unique().UserName(),
		Name:     fake.Name(),
	}
})
