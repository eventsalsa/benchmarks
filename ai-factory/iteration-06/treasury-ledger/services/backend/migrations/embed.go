// Package migrations embeds PostgreSQL DDL for the expenses and payouts schemas.
package migrations

import "embed"

//go:embed *.sql
var files embed.FS

// Read returns the embedded SQL migration identified by name.
func Read(name string) (string, error) {
	data, err := files.ReadFile(name)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ExpensesSQL returns the expenses schema migration SQL.
func ExpensesSQL() (string, error) {
	return Read("001_expenses.sql")
}

// PayoutsSQL returns the payouts schema migration SQL.
func PayoutsSQL() (string, error) {
	return Read("002_payouts.sql")
}

// CostCenterSQL returns the Wave 2 cost_center migration SQL.
func CostCenterSQL() (string, error) {
	return Read("003_cost_center.sql")
}
