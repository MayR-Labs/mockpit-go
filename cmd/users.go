package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/console"
	"github.com/MayR-Labs/mockpit-go/internal/history"
	"github.com/MayR-Labs/mockpit-go/internal/server"
)

var (
	usersDB     string
	usersConfig []string
)

var usersCmd = &cobra.Command{
	Use:   "users",
	Short: "Manage console accounts (server.console.auth: password)",
	Long: `Adds, lists and removes the accounts that sign in to the console when
server.console.auth is password, and resets passwords. Use it when nobody can
sign in, or to script accounts. Locked out entirely? Set
server.console.auth back to token in the config file.

The database is the one mockpit run uses: --db or $MOCKPIT_DATABASE_URL, else
.mockpit/db.sqlite next to the config (-c to name the config files).`,
}

func openUsersDB() (history.Store, error) {
	dsn := usersDB
	if dsn == "" {
		dsn = os.Getenv("MOCKPIT_DATABASE_URL")
	}
	if dsn == "" && len(EmbeddedPaths) > 0 {
		dsn = embeddedDB()
	}
	if dsn == "" {
		paths := usersConfig
		if len(paths) == 0 {
			paths = EmbeddedPaths
		}
		set, err := config.Load(paths)
		if err != nil {
			return nil, err
		}
		if err := server.EnsureStateDir(set.StateDir()); err != nil {
			return nil, err
		}
		dsn = set.HistoryPath()
	}
	return history.Open(dsn, 0)
}

func readPassword(prompt string) (string, error) {
	if pw := os.Getenv("MOCKPIT_PASSWORD"); pw != "" {
		return pw, nil
	}
	if !canPrompt() {
		return "", fmt.Errorf("set MOCKPIT_PASSWORD to pass the password without a prompt")
	}
	pw, err := promptSecret(prompt)
	if err != nil {
		return "", err
	}
	again, err := promptSecret("Repeat it")
	if err != nil {
		return "", err
	}
	if pw != again {
		return "", fmt.Errorf("the passwords don't match")
	}
	return pw, nil
}

func userCmd(use, short string, n int, run func(st history.Store, args []string) error) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: cobra.ExactArgs(n), RunE: func(cmd *cobra.Command, args []string) error {
		st, err := openUsersDB()
		if err != nil {
			return err
		}
		defer st.Close()
		return run(st, args)
	}}
}

func init() {
	usersCmd.PersistentFlags().StringVar(&usersDB, "db", "", "database path or URL (default: $MOCKPIT_DATABASE_URL, else .mockpit/db.sqlite)")
	usersCmd.PersistentFlags().StringSliceVarP(&usersConfig, "config", "c", nil, "config file(s), to find .mockpit/")
	usersCmd.AddCommand(
		userCmd("list", "List accounts", 0, func(st history.Store, _ []string) error {
			list, err := st.ListUsers()
			if err != nil {
				return err
			}
			if len(list) == 0 {
				info("No accounts yet: the first visit to the console creates one")
			}
			for _, u := range list {
				plain("%-24s created %s", u.Username, u.Created.Format("2006-01-02 15:04"))
			}
			return nil
		}),
		userCmd("add <username>", "Add an account (password from a prompt or $MOCKPIT_PASSWORD)", 1, func(st history.Store, a []string) error {
			if err := console.CheckUsername(a[0]); err != nil {
				return err
			}
			pw, err := readPassword("Password for " + a[0])
			if err != nil {
				return err
			}
			hash, err := console.HashPassword(pw)
			if err != nil {
				return err
			}
			if err := st.CreateUser(a[0], hash); err != nil {
				return err
			}
			success("Added %s", a[0])
			return nil
		}),
		userCmd("passwd <username>", "Set an account's password and sign it out everywhere", 1, func(st history.Store, a []string) error {
			pw, err := readPassword("New password for " + a[0])
			if err != nil {
				return err
			}
			hash, err := console.HashPassword(pw)
			if err != nil {
				return err
			}
			if err := st.SetPassword(a[0], hash); err != nil {
				return fmt.Errorf("%s: %w", a[0], err)
			}
			_ = st.DeleteSessions(a[0])
			success("Changed the password of %s", a[0])
			return nil
		}),
		userCmd("delete <username>", "Remove an account", 1, func(st history.Store, a []string) error {
			if err := st.DeleteUser(a[0]); err != nil {
				return fmt.Errorf("%s: %w", a[0], err)
			}
			success("Removed %s", a[0])
			return nil
		}),
	)
	rootCmd.AddCommand(usersCmd)
}
