package command

import (
	"context"
	"time"

	"hackos/internal/insight"
	"hackos/internal/model"
)

// Severity orders suggestions on the Home strip.
type Severity string

const (
	SeverityHigh   Severity = "high"
	SeverityMedium Severity = "medium"
	SeverityLow    Severity = "low"
)

// SuggestionAction is what a suggestion asks the shopkeeper to do. The
// client turns it into a short English label.
type SuggestionAction string

const (
	SuggestRemove    SuggestionAction = "remove"
	SuggestDiscount  SuggestionAction = "discount"
	SuggestReturn    SuggestionAction = "return"
	SuggestSellFirst SuggestionAction = "sell_first"
	SuggestOrder     SuggestionAction = "order"
	SuggestDead      SuggestionAction = "dead"
)

// urgentDaysLeft: a reorder whose stock lasts less than this is high severity.
const urgentDaysLeft = 1

// Suggestion is one insight for the Home strip, with its reason in English.
type Suggestion struct {
	ProductID int64            `json:"product_id"`
	Product   string           `json:"product"`
	Action    SuggestionAction `json:"action"`
	Reason    string           `json:"reason"`
	Severity  Severity         `json:"severity"`
}

// Insights groups the Home strip's suggestions.
type Insights struct {
	Expiring []Suggestion `json:"expiring"`
	Reorder  []Suggestion `json:"reorder"`
	Dead     []Suggestion `json:"dead"`
}

// Insights computes the suggestions the role should see, with English
// reasons written by the same templates as spoken replies.
func (s *Service) Insights(ctx context.Context, shopID string, role model.Role) (Insights, error) {
	ins, err := s.allInsights(ctx, shopID)
	if err != nil || role.SeesBusiness() {
		return ins, err
	}
	var mine []Suggestion
	for _, sg := range ins.Expiring {
		if helperActs(sg.Action) {
			mine = append(mine, sg)
		}
	}
	return Insights{Expiring: append([]Suggestion{}, mine...), Reorder: []Suggestion{}, Dead: []Suggestion{}}, nil
}

// helperActs reports whether a helper can act on the suggestion without a
// business decision: take expired stock off the shelf, sell a batch first.
func helperActs(a SuggestionAction) bool { return a == SuggestRemove || a == SuggestSellFirst }

func (s *Service) allInsights(ctx context.Context, shopID string) (Insights, error) {
	t := &turn{s: s, shopID: shopID, today: model.Today(time.Now())}
	products, err := s.Store.ListProducts(ctx, shopID)
	if err != nil {
		return Insights{}, err
	}
	t.products = products
	in, err := t.insights(ctx)
	if err != nil {
		return Insights{}, err
	}

	out := Insights{Expiring: []Suggestion{}, Reorder: []Suggestion{}, Dead: []Suggestion{}}
	for _, r := range insight.ExpiryRisks(in) {
		sg := Suggestion{
			ProductID: r.Product.ID, Product: r.Product.Name,
			Reason: tRisk(r)(formEnglish), Severity: SeverityMedium,
		}
		switch r.Action {
		case insight.ActRemove:
			sg.Action, sg.Severity = SuggestRemove, SeverityHigh
		case insight.ActDiscount:
			sg.Action, sg.Severity = SuggestDiscount, SeverityHigh
		case insight.ActReturn:
			sg.Action = SuggestReturn
		default:
			sg.Action = SuggestSellFirst
		}
		out.Expiring = append(out.Expiring, sg)
	}
	for _, r := range insight.Reorders(in) {
		sev := SeverityMedium
		if r.Sellable == 0 || (r.DaysLeft >= 0 && r.DaysLeft < urgentDaysLeft) {
			sev = SeverityHigh
		}
		out.Reorder = append(out.Reorder, Suggestion{
			ProductID: r.Product.ID, Product: r.Product.Name, Action: SuggestOrder,
			Reason: tReorder(r)(formEnglish), Severity: sev,
		})
	}
	for _, d := range insight.DeadStock(in) {
		out.Dead = append(out.Dead, Suggestion{
			ProductID: d.Product.ID, Product: d.Product.Name, Action: SuggestDead,
			Reason: tDead(d)(formEnglish), Severity: SeverityLow,
		})
	}
	return out, nil
}

// PerDay returns each product's usual sales in base units per day.
func (s *Service) PerDay(ctx context.Context, shopID string) (map[int64]float64, error) {
	today := model.Today(time.Now())
	sales, err := s.Store.SalesSince(ctx, shopID, today.AddDays(-insight.HistoryDays))
	if err != nil {
		return nil, err
	}
	return insight.PerDay(sales, today), nil
}
