package store

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"hackos/internal/model"
)

// The demo shop. Dates are relative to the day the shop is created, so a
// fresh clone always shows the same situations:
//   - the four original demo lines: Sugar 25 kg, Parle-G 48, five items low
//     (Moong Dal, Tata Salt, Maggi, Amul Milk, Besan);
//   - Maggi: only old-MRP stock (₹14) while the current MRP is ₹15;
//   - Bread expiring in 2 days (discount), Amul Butter slow and expiring in
//     35 days, still inside Gupta Wholesale's 30-day return window (return),
//     Lays with an expired batch, Good Day in two batches;
//   - Harpic and Candles not sold for weeks (dead stock).

const (
	// aliasSourceSeed marks aliases that come with the demo data.
	aliasSourceSeed = "seed"
	// historyDays of past sales are generated so sales speed works at once.
	historyDays = 28
	// noExpiry marks a seed batch without an expiry date.
	noExpiry = math.MinInt
	// historyNoonHour is the time of day given to generated past sales.
	historyNoonHour = 12
	// minDailyFactor and maxDailyFactor bound the day-to-day variation of
	// generated sales around a product's usual rate.
	minDailyFactor = 0.5
	maxDailyFactor = 1.5
	// rngSeedA and rngSeedB make generated history identical for every shop.
	rngSeedA = 2026
	rngSeedB = 11
)

type seedSupplier struct {
	name       string
	leadDays   int
	returnDays int
}

// seedSuppliers; seedProduct.supplier indexes into this list.
var seedSuppliers = []seedSupplier{
	{name: "Agarwal Traders", leadDays: 2, returnDays: 45},
	{name: "Gupta Wholesale", leadDays: 1, returnDays: 30},
	{name: "Shree Distributors", leadDays: 3, returnDays: 60},
}

type seedBatch struct {
	qty         int64 // base units
	mrp         int64 // paise; 0 = product MRP
	cost        int64 // paise; 0 = product cost
	expiresIn   int   // days from today; negative = already expired; noExpiry = none
	receivedAgo int   // days ago
}

type seedProduct struct {
	name     string
	nameHi   string
	unit     model.Unit
	mrp      int64   // paise per display unit
	cost     int64   // paise per display unit
	lowAt    int64   // base units
	supplier int     // index into seedSuppliers
	perDay   float64 // usual sales, display units per day; 0 = dead stock
	batches  []seedBatch
	aliases  []string
}

// one is a single batch with no expiry, received a week ago.
func one(qty int64) []seedBatch {
	return []seedBatch{{qty: qty, expiresIn: noExpiry, receivedAgo: 7}}
}

// lasting is a single batch with an expiry, received 10 days ago.
func lasting(qty int64, expiresIn int) []seedBatch {
	return []seedBatch{{qty: qty, expiresIn: expiresIn, receivedAgo: 10}}
}

// staleReceivedAgo puts dead stock's delivery well before the dead-stock window.
const staleReceivedAgo = 60

// stale is a single batch received long ago that hasn't sold since.
func stale(qty int64, expiresIn int) []seedBatch {
	return []seedBatch{{qty: qty, expiresIn: expiresIn, receivedAgo: staleReceivedAgo}}
}

var seedProducts = []seedProduct{
	{"Sugar", "चीनी", model.UnitKg, 4500, 4000, 5000, 0, 3, one(25000), []string{"cheeni", "chini", "shakkar", "sugar"}},
	{"Basmati Rice", "बासमती चावल", model.UnitKg, 9000, 7800, 5000, 0, 1.5, one(30000), []string{"basmati", "basmati chawal"}},
	{"Regular Rice", "चावल", model.UnitKg, 4000, 3400, 10000, 0, 4, one(40000), []string{"chawal", "rice"}},
	{"Atta", "आटा", model.UnitKg, 4200, 3600, 10000, 0, 5, lasting(50000, 60), []string{"aata", "gehu ka atta", "wheat flour"}},
	{"Toor Dal", "तूर दाल", model.UnitKg, 16000, 14000, 3000, 0, 1.2, one(12000), []string{"arhar", "arhar dal", "toor", "tur dal"}},
	{"Moong Dal", "मूंग दाल", model.UnitKg, 12000, 10500, 3000, 0, 0.6, one(2000), []string{"moong", "mung dal"}},
	{"Chana Dal", "चना दाल", model.UnitKg, 9000, 7800, 3000, 0, 0.5, one(8000), []string{"chana"}},
	{"Masoor Dal", "मसूर दाल", model.UnitKg, 10000, 8700, 2000, 0, 0.4, one(6000), []string{"masoor", "lal dal"}},
	{"Mustard Oil", "सरसों का तेल", model.UnitL, 18000, 15500, 5000, 1, 1.5, lasting(24000, 240), []string{"sarson", "sarson ka tel", "sarson tel"}},
	{"Sunflower Oil", "सूरजमुखी तेल", model.UnitL, 16000, 14000, 5000, 1, 1, lasting(15000, 200), []string{"refined", "refined oil", "sunflower"}},
	{"Desi Ghee", "देसी घी", model.UnitL, 60000, 52000, 2000, 1, 0.2, lasting(6000, 150), []string{"ghee", "ghi"}},
	{"Tata Salt", "टाटा नमक", model.UnitPacket, 2800, 2400, 10, 2, 3, lasting(3, 300), []string{"namak", "salt", "tata namak"}},
	{"Parle-G", "पारले-जी", model.UnitPacket, 1000, 850, 20, 2, 8, lasting(48, 120), []string{"biscuit", "parle", "parle g", "parle ji"}},
	{"Good Day", "गुड डे", model.UnitPacket, 3000, 2550, 10, 2, 3, []seedBatch{
		{qty: 10, expiresIn: 20, receivedAgo: 40},
		{qty: 20, expiresIn: 120, receivedAgo: 5},
	}, []string{"gud day"}},
	{"Maggi", "मैगी", model.UnitPacket, 1500, 1200, 12, 2, 9, []seedBatch{
		{qty: 4, mrp: 1400, cost: 1150, expiresIn: 25, receivedAgo: 30},
	}, []string{"maggie", "noodles"}},
	{"Surf Excel 1kg", "सर्फ एक्सेल", model.UnitPacket, 14000, 12200, 4, 2, 1, lasting(12, 365), []string{"sarf", "sarf excel", "surf", "surf excel"}},
	{"Lifebuoy Soap", "लाइफबॉय साबुन", model.UnitPiece, 3500, 2900, 12, 2, 2, lasting(36, 500), []string{"lifebuoy", "lifeboy"}},
	{"Lux Soap", "लक्स साबुन", model.UnitPiece, 4000, 3300, 10, 2, 1, lasting(20, 500), []string{"lux"}},
	{"Colgate 100g", "कोलगेट", model.UnitPiece, 6000, 5000, 6, 2, 1, lasting(15, 400), []string{"colgate", "manjan", "toothpaste"}},
	{"Amul Butter 100g", "अमूल बटर", model.UnitPacket, 6000, 5200, 5, 1, 0.4, lasting(20, 35), []string{"butter", "makhan"}},
	{"Amul Milk 500ml", "अमूल दूध", model.UnitPacket, 3400, 3100, 10, 1, 6, lasting(2, 1), []string{"doodh", "dudh", "milk"}},
	{"Bread", "ब्रेड", model.UnitPacket, 4500, 3800, 5, 1, 2.5, lasting(12, 2), []string{"double roti"}},
	{"Eggs", "अंडे", model.UnitPiece, 700, 580, 30, 1, 15, lasting(90, 6), []string{"anda", "ande", "egg"}},
	{"Tata Tea 250g", "चाय पत्ती", model.UnitPacket, 14000, 12000, 5, 2, 1.5, lasting(18, 270), []string{"chai", "chai patti", "tea"}},
	{"Haldi Powder 100g", "हल्दी", model.UnitPacket, 3500, 2800, 5, 0, 0.8, lasting(14, 300), []string{"haldi", "turmeric"}},
	{"Red Chilli Powder 100g", "लाल मिर्च", model.UnitPacket, 4500, 3600, 5, 0, 0.7, lasting(12, 300), []string{"lal mirch", "mirchi", "chilli"}},
	{"Dhaniya Powder 100g", "धनिया पाउडर", model.UnitPacket, 3000, 2400, 5, 0, 0.5, lasting(10, 300), []string{"dhaniya", "coriander"}},
	{"Jeera 100g", "जीरा", model.UnitPacket, 6000, 4900, 4, 0, 0.4, lasting(9, 300), []string{"jeera", "zeera", "cumin"}},
	{"Poha", "पोहा", model.UnitKg, 6000, 5000, 2000, 0, 0.5, lasting(6000, 120), []string{"chivda"}},
	{"Besan", "बेसन", model.UnitKg, 9000, 7600, 2000, 0, 0.6, lasting(1500, 90), []string{"gram flour"}},
	{"Suji", "सूजी", model.UnitKg, 5000, 4200, 2000, 0, 0.4, lasting(5000, 120), []string{"rava", "rawa", "sooji"}},
	{"Maida", "मैदा", model.UnitKg, 4000, 3300, 2000, 0, 0.5, lasting(7000, 120), []string{"all purpose flour"}},
	{"Kurkure", "कुरकुरे", model.UnitPacket, 2000, 1650, 10, 2, 4, lasting(40, 75), nil},
	{"Lays", "लेज़", model.UnitPacket, 2000, 1650, 10, 2, 4, []seedBatch{
		{qty: 5, expiresIn: -3, receivedAgo: 70},
		{qty: 30, expiresIn: 90, receivedAgo: 4},
	}, []string{"chips"}},
	{"Coca-Cola 750ml", "कोका-कोला", model.UnitPiece, 4000, 3300, 6, 2, 2, lasting(24, 150), []string{"coca cola", "coke", "cold drink", "thanda"}},
	{"Matchbox", "माचिस", model.UnitPacket, 200, 150, 10, 2, 3, one(50), []string{"maachis", "machis"}},
	{"Agarbatti", "अगरबत्ती", model.UnitPacket, 5000, 4000, 5, 2, 1, one(25), []string{"dhoop"}},
	{"Vim Bar", "विम बार", model.UnitPiece, 1000, 820, 6, 2, 1, lasting(18, 500), []string{"bartan sabun", "vim"}},
	{"Harpic 500ml", "हार्पिक", model.UnitPiece, 10000, 8500, 3, 2, 0, stale(6, 500), []string{"harpic"}},
	{"Candles", "मोमबत्ती", model.UnitPacket, 3000, 2400, 3, 2, 0, stale(10, noExpiry), []string{"candle", "mombatti"}},
}

func seedShop(ctx context.Context, tx *sql.Tx, shopID string, now time.Time) error {
	today := model.Today(now)
	supplierIDs := make([]int64, len(seedSuppliers))
	for i, sup := range seedSuppliers {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO suppliers (shop_id, name, lead_days, return_days) VALUES (?, ?, ?, ?)`,
			shopID, sup.name, sup.leadDays, sup.returnDays)
		if err != nil {
			return fmt.Errorf("seed supplier: %w", err)
		}
		if supplierIDs[i], err = res.LastInsertId(); err != nil {
			return err
		}
	}

	history, err := tx.PrepareContext(ctx,
		`INSERT INTO movements (shop_id, product_id, kind, delta, price_paise, cost_paise, role, happened_on, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer history.Close()
	rng := rand.New(rand.NewPCG(rngSeedA, rngSeedB))

	for _, p := range seedProducts {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO products (shop_id, name, name_hi, unit, mrp_paise, cost_paise, low_stock_at, supplier_id)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			shopID, p.name, p.nameHi, string(p.unit), p.mrp, p.cost, p.lowAt, supplierIDs[p.supplier])
		if err != nil {
			return fmt.Errorf("seed product %s: %w", p.name, err)
		}
		productID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for _, a := range p.aliases {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO aliases (shop_id, product_id, alias, source) VALUES (?, ?, ?, ?)`,
				shopID, productID, a, aliasSourceSeed); err != nil {
				return fmt.Errorf("seed alias %s: %w", a, err)
			}
		}
		for _, b := range p.batches {
			expires := ""
			if b.expiresIn != noExpiry {
				expires = string(today.AddDays(b.expiresIn))
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO batches (shop_id, product_id, qty, mrp_paise, cost_paise, expires_on, received_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				shopID, productID, b.qty, orDefault(b.mrp, p.mrp), orDefault(b.cost, p.cost), expires,
				today.AddDays(-b.receivedAgo).Time().Unix()); err != nil {
				return fmt.Errorf("seed batch %s: %w", p.name, err)
			}
		}

		// Past sales, so sales speed, reorder and dead-stock work from day one.
		if p.perDay == 0 {
			continue
		}
		for ago := historyDays; ago >= 1; ago-- {
			factor := minDailyFactor + rng.Float64()*(maxDailyFactor-minDailyFactor)
			qty := int64(math.Round(p.perDay * factor * float64(p.unit.BaseFactor())))
			if qty <= 0 {
				continue
			}
			day := today.AddDays(-ago)
			role := model.RoleOwner
			if ago%2 == 0 {
				role = model.RoleHelper
			}
			at := day.Time().Add(historyNoonHour * time.Hour)
			if _, err := history.ExecContext(ctx, shopID, productID, string(model.MoveSale), -qty,
				p.mrp, p.cost, string(role), string(day), at.Unix()); err != nil {
				return fmt.Errorf("seed history %s: %w", p.name, err)
			}
		}
	}
	return nil
}

func orDefault(v, fallback int64) int64 {
	if v == 0 {
		return fallback
	}
	return v
}
