package baseline

import (
	"github.com/ante-rg/ante-app/api/internal/fakeartifacts"
)

const datasetVersion = "ANTE financial CSV v4 (2026-11-23)"

func Card(version string, ds fakeartifacts.Dataset) fakeartifacts.Card {
	return fakeartifacts.Card{
		ModelVersion:   version,
		Synthetic:      false,
		DayZero:        ds.DayZero,
		DefaultDay:     ds.DefaultDay,
		DatasetVersion: datasetVersion,
		Summary: "A rule baseline, not a model. The score rises with the player's deposits in the last 30 days, " +
			"as deposits / (deposits + 2,000 €), using only data available before that Monday. Night and loss-chasing reasons are " +
			"shown as context and do not change the score. It is a signal for human review, never a diagnosis.",
		LabelDefinition: "Self-exclusion is marked in the export, but this baseline is not evaluated against it. " +
			"Chase sessions follow the data science team's proxy (2 hours or longer, 3 or more deposits, net loss) " +
			"and are provisional until the team freezes them.",
		IntendedUse: "Running and demonstrating the app on the team's current export until ante-research publishes a model.",
		DataProtection: "Operator account and brand IDs are replaced by pseudonyms and brand codes. Activity is kept by UTC date, " +
			"without exact times. No rows from the export are kept in the repository.",
		EthicalRisks: "Deposits alone miss other signs of harm and can flag high-spending players who are not at risk. " +
			"The score must not be read as a diagnosis.",
		Limits: []string{
			"Amounts are converted to EUR with one fixed rate per currency (snapshot eur-nbk-2026-11-26-v1, National Bank of Kazakhstan, 26 November 2026), the same snapshot as the data preparation pipeline.",
			"Sessions follow the data preparation rule activity-v1: eligible rounds and non-zero deposits or withdrawals, split after more than 60 minutes or at a gap in the provider's event order.",
			"Net result counts complete rounds only; free-round and unmatched game wins are not included.",
			"Night uses the UTC hour; the player's timezone is unknown.",
			"balance_after mixes wallets and is not fully reconciled.",
			"A session counts on the UTC day of its end plus 1 hour, the protocol's availability rule.",
			"Self-exclusion events are used only to decide who is in the weekly queue.",
			"Look-back windows of 7 and 30 days start 1 hour earlier than the protocol's, because activity is stored per day.",
			"In a queue of fewer than 20 players the high band can be one player, which is more than 5% of the queue, so an early high date can come from a small queue.",
			"The default week, " + zeroTime.AddDate(0, 0, int(ds.DefaultDay)).Format("2 January 2006") +
				", has no complete 30-day follow-up in the data and is outside the evaluation.",
			"No evaluation yet.",
		},
		Metrics: []fakeartifacts.CardMetric{},
	}
}
