package connector

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// compareOrders holds the orders a full read gave, counted by the month of
// processed_at (YYYY-MM, UTC), against Shopify's own count: a bulk read's
// result can leave orders out that its rootObjectCount leaves out too. The
// month the read began in (now) and later ones are not compared, as orders
// still arrive in them. It takes at most half the time the attempt has left,
// which leaves the rest to publish what was read.
func (c *shopifyClient) compareOrders(ctx context.Context, now time.Time, read map[string]int, to Shortfaller) error {
	now = now.UTC()
	current := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	first := current
	for _, month := range slices.Sorted(maps.Keys(read)) {
		if at, err := time.Parse("2006-01", month); err == nil && at.Before(first) {
			first = at
			break
		}
	}
	spare, cancel := ctx, func() {}
	if end, ok := ctx.Deadline(); ok {
		spare, cancel = context.WithTimeout(ctx, time.Until(end)/2)
	}
	defer cancel()
	bound := func(at time.Time) string { return "'" + at.Format(time.RFC3339) + "'" }
	// An order created since the read began can carry an earlier processed_at.
	created := " created_at:<" + bound(now)
	var short []string
	compare := func(label, query string, have int) error {
		var data struct {
			Count struct {
				Count int `json:"count"`
			} `json:"ordersCount"`
		}
		if err := c.graphql(spare, "query OrdersCount($query: String) { ordersCount(query: $query, limit: null) { count } }",
			map[string]any{"query": query + created}, &data); err != nil {
			return err
		}
		if data.Count.Count > have {
			short = append(short, fmt.Sprintf("%s (Shopify counts %d, %d read)", label, data.Count.Count, have))
		}
		return nil
	}
	// Months with no order read are asked too: a whole month can be missing.
	err := compare("before "+first.Format("2006-01"), "processed_at:<"+bound(first), 0)
	for month := first; err == nil && month.Before(current); month = month.AddDate(0, 1, 0) {
		label := month.Format("2006-01")
		err = compare(label, "processed_at:>="+bound(month)+" processed_at:<"+bound(month.AddDate(0, 1, 0)), read[label])
	}
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		short = append(short, "not every month could be checked: "+err.Error())
	}
	if len(short) > 0 {
		to.Short("table orders may be incomplete by month of processed_at: " + strings.Join(short, ", "))
	}
	return nil
}
