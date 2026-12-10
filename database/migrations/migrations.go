package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_09_212317_add_github_to_users_table", Run: addGithubToUsersTable},
	{Name: "2026_12_09_212320_create_messages_table", Run: createMessagesTable},
	{Name: "2026_12_10_121258_slim_users_to_github_table", Run: slimUsersToGithubTable},
}
