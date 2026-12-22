// Package events holds the public integration event contracts and topic names
// published by the expenses bounded context.
package events

// TopicExpenseApprovedV1 is retained solely as a deprecated contract tombstone.
//
// Deprecated: use TopicExpenseApprovedV2.
const TopicExpenseApprovedV1 = "expenses.integration.expense_approved.v1"

// TopicExpenseApprovedV2 is the broker topic for expenses.integration.expense_approved.v2.
const TopicExpenseApprovedV2 = "expenses.integration.expense_approved.v2"

//go:generate buf generate -o ../../../../../../.. --template ../../../../../../../contracts/protos/buf.gen.yaml ../../../../../../../contracts/protos
